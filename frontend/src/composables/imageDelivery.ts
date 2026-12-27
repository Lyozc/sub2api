import { i18n } from '@/i18n'
import { confirmStudio } from './useStudioConfirm'
import { videoPhase, mediaHeader } from './videoDelivery'

const t = i18n.global.t

interface GatewayMessage {
  error?: { message?: string; type?: string; code?: string; param?: string } | string
  message?: string
  code?: string
}

export function catalogFailure(status: number, body: GatewayMessage | null): string {
  const message = typeof body?.error === 'string' ? body.error : body?.error?.message || body?.message || ''
  const code = typeof body?.error === 'object' ? body.error?.code : body?.code
  if (status === 401) return t('imageStudio.sessionExpired')
  if (status === 402 || /quota|balance|credit|exhausted|insufficient|额度|余额/i.test([code, message].join(' '))) return t('imageStudio.modelQuota')
  if (status === 403) return t('imageStudio.modelAccess')
  return t('imageStudio.modelListUnavailable')
}

export function imageRequestFailure(status: number, body: GatewayMessage | null): string {
  const error = body?.error
  const message = (typeof error === 'string' ? error : error?.message) || body?.message || ''
  const detail = typeof error === 'object' ? error : undefined
  const code = [detail?.code, detail?.type, body?.code, message].join(' ')
  if (/content[ _-]?(policy|filter)|policy[ _-]?violation|moderation|safety[ _-]?(filter|system|policy|violation)|安全策略|安全系统|内容审核|违规内容/i.test(code)) return t('imageStudio.safetyRefusal')
  if ([401, 402, 403].includes(status)) return catalogFailure(status, body)
  if (status === 429) return t('imageStudio.busy')
  if (/invalid[_ ]?(request|parameter)|validation[_ ]?error|rejected the generation parameters|参数错误|参数校验/i.test(code) || status === 400 || status === 422) {
    const field = detail?.param
    return field && /^[\w.[\]-]{1,64}$/.test(field) ? t('imageStudio.invalidField', { field }) : t('imageStudio.invalidParameters')
  }
  if (status >= 500 || /upstream[_ ]?(error|unavailable)|service unavailable|server[_ ]error/i.test(code)) return t('imageStudio.upstreamUnavailable')
  if (typeof message !== 'string' || /<(!doctype|html|body|head)\b/i.test(message)) return t('imageStudio.generateFailed')
  return message.slice(0, 240) || t('imageStudio.generateFailed')
}

// GET only. Never regenerate when an acknowledgement, proxy or download fails.
export async function recoverImageDelivery(id: string, headers: () => Record<string, string>, signal?: AbortSignal) {
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) return
  signal?.addEventListener('abort', abort, { once: true })
  const timeout = window.setTimeout(abort, 30000)
  try {
    const res = await fetch(new URL('/api/v1/image-studio/submissions/' + encodeURIComponent(id), window.location.origin).toString(), {
      method: 'GET', headers: headers(), signal: controller.signal, cache: 'no-store'
    })
    if (!res.ok || res.status !== 200) return
    const body = await res.json()
    if (isImageTaskID(body?.id)) return { id: body.id } as ImageReceipt
    if (!Array.isArray(body?.data) || body.error) return
    const image = body.data[0]
    if (typeof image?.b64_json === 'string' || typeof image?.url === 'string') {
      return image as ImageReceipt
    }
  } catch {
    // Unknown delivery remains recoverable by the same id.
  } finally {
    window.clearTimeout(timeout)
    signal?.removeEventListener('abort', abort)
  }
}

export async function downloadedImage(response: Response): Promise<Blob | undefined> {
  if (!response.ok || response.status === 206) return
  const blob = await response.blob()
  if (!blob.size || blob.size > 64 * 1024 * 1024) return
  if (blob.type && !/^(image\/(png|gif|webp|jpe?g)|application\/octet-stream)(;|$)/i.test(blob.type)) return
  const head = await mediaHeader(blob)
  const type = rasterMime(head)
  if (type) return blob.type === type ? blob : blob.slice(0, blob.size, type)
}

export function rasterMime(bytes: Uint8Array): string | undefined {
  if (bytes.length >= 6 && new DataView(bytes.buffer, bytes.byteOffset).getUint32(0) === 0x47494638 && (bytes[4] === 0x37 || bytes[4] === 0x39) && bytes[5] === 0x61) return 'image/gif'
  if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47 && bytes[4] === 13 && bytes[5] === 10 && bytes[6] === 26 && bytes[7] === 10) return 'image/png'
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) return 'image/jpeg'
  if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 && bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return 'image/webp'
}


interface ImageReceipt { id?: string; b64_json?: string; url?: string }

export interface ImageCapabilities {
  resolutions: string[]
  ratios: string[]
  default_resolution: string
  prompt_max: number
  approval: boolean
}

export function isImageTaskID(id: unknown): id is string {
  return typeof id === 'string' && /^(dreamina|kling-image):[a-zA-Z0-9_-]{1,160}$/.test(id)
}

export interface ImageRecovery {
  blob?: Blob
  error?: string
  deliveryUnknown?: boolean
}

function pollDelay(signal: AbortSignal) {
  return new Promise<void>(resolve => {
    const finish = () => {
      window.clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = window.setTimeout(finish, 4000)
    signal.addEventListener('abort', finish, { once: true })
    if (signal.aborted) finish()
  })
}

// Once an asynchronous provider accepts a request, only operate on its
// original ID. Approving a displayed quote is the sole paid action here.
export async function finishImageTask(id: string, auth: () => Record<string, string>, outer?: AbortSignal): Promise<ImageRecovery> {
  if (!isImageTaskID(id)) return { error: t('imageStudio.invalidImage') }
  const path = '/api/v1/image-studio/tasks/' + encodeURIComponent(id)
  const deadline = Date.now() + 15 * 60 * 1000
  const controller = new AbortController()
  const stop = () => controller.abort()
  if (outer?.aborted) return { deliveryUnknown: true }
  outer?.addEventListener('abort', stop, { once: true })
  const signal = controller.signal
  let approved = false
  const timer = window.setTimeout(stop, 15 * 60 * 1000)
  try {
    while (!signal.aborted && Date.now() < deadline) {
      const response = await fetch(path, { headers: auth(), signal, cache: 'no-store' })
      if (!response.ok) return { deliveryUnknown: true }
      const task = await response.json()
      if (!task || task.id !== id || signal.aborted) return { deliveryUnknown: true }
      if (task.status === 'awaiting_approval') {
        if (approved || !id.startsWith('dreamina:') || !Number.isSafeInteger(task.max_credits) || task.max_credits < 0 ||
            !Number.isFinite(task.price_estimate) || task.price_estimate < 0) return { deliveryUnknown: true }
        auth()
        if (!(await confirmStudio({
          title: t('imageStudio.quoteTitle'),
          message: t('imageStudio.quoteMessage', { credits: task.max_credits, price: '$' + task.price_estimate.toFixed(4) }),
          confirmText: t('imageStudio.approveQuote')
        }))) return { error: t('imageStudio.quoteDeclined') }
        if (signal.aborted) return { deliveryUnknown: true }
        approved = true
        const ack = await fetch(path + '/approve', {
          method: 'POST', headers: { ...auth(), 'Content-Type': 'application/json' }, signal,
          body: JSON.stringify({ approved_credit_ceiling: task.max_credits })
        })
        if (!ack.ok) return { deliveryUnknown: true }
        continue
      }
      const phase = videoPhase(task.status)
      if (phase === 'failed') return { error: imageRequestFailure(response.status, task) }
      if (!phase || task.error) return { deliveryUnknown: true }
      if (phase === 'done') {
        const content = await fetch(path + '/content', { headers: auth(), signal, cache: 'no-store' })
        const blob = await downloadedImage(content)
        return blob ? { blob } : { deliveryUnknown: true }
      }
      await pollDelay(signal)
    }
  } catch {
    // An interrupted approval or status lookup can be checked again by ID.
  } finally {
    window.clearTimeout(timer)
    outer?.removeEventListener('abort', stop)
  }
  return { deliveryUnknown: true }
}
