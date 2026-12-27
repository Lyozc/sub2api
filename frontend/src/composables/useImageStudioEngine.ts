/**
 * 生图工作台引擎(模块级单例)。
 *
 * SPA 路由切换会销毁页面组件,但模块实例常驻 —— 把批量生成任务、
 * 历史记录、提示词草稿等状态全部放在这里,用户切走再回来时进度原样恢复,
 * 进行中的生成在后台照常完成并自动入库。页面组件只是本引擎的"显示器"。
 */
import { computed, ref, toRaw } from 'vue'
import { i18n } from '@/i18n'
import { useAppStore } from '@/stores/app'
import { sessionOwnerKey, StudioSessionChangedError } from './studioSession'
import { isGrokImageModel } from './studioModels'
import { openStudioHistoryDb } from './studioHistory'
import { catalogFailure, downloadedImage, finishImageTask, imageRequestFailure, isImageTaskID, rasterMime, recoverImageDelivery, type ImageCapabilities } from './imageDelivery'
import { studioId } from './studioIdentity'

const t = i18n.global.t

// ===== 常量 =====
export const MODES = [
  { value: 't2i' as const, label: 'imageStudio.modeText2Image' },
  { value: 'i2i' as const, label: 'imageStudio.modeImage2Image' }
]
export const QUALITIES = ['auto', 'high', 'medium', 'low'] as const
export const FORMATS = ['png', 'jpeg', 'webp'] as const
export const CLARITIES = [
  { value: '1k' as const, label: '1K' },
  { value: '2k' as const, label: '2K' },
  { value: '4k' as const, label: '4K' }
]
export const RATIOS = [
  { value: '1:1', w: 1, h: 1 },
  { value: '16:9', w: 16, h: 9 },
  { value: '9:16', w: 9, h: 16 },
  { value: '4:3', w: 4, h: 3 },
  { value: '3:4', w: 3, h: 4 },
  { value: '3:2', w: 3, h: 2 },
  { value: '2:3', w: 2, h: 3 },
  { value: '21:9', w: 21, h: 9 }
]
export const QUANTITIES = [1, 4, 8, 16, 32, 50]
export const MAX_REFS = 8
const MAX_PROMPT_BOXES = 8
export const IMAGE_MODEL_PATTERN = /(image|dall|flux|seedream|banana|diffusion)/i
export const FALLBACK_MODELS = ['gpt-image-2.6-flare', 'gpt-image-2.5-flare', 'gpt-image-2', 'gpt-image-1']
const CLARITY_BASE: Record<string, number> = { '1k': 1024, '2k': 2048, '4k': 4096 }

// 模型选项带所属分组:工作台密钥按分组各一把(gpt/grok 生图同台),
// 生成时经 X-Image-Studio-Group 头路由到对应分组。
export interface ImageModelOption {
  id: string
  group_id: number
  group_name: string
  platform?: string
  unit_prices?: Record<string, number>
  provider?: string
  image_capabilities?: ImageCapabilities
}

function toOptions(ids: string[]): ImageModelOption[] {
  return ids.map(id => ({ id, group_id: 0, group_name: '' }))
}

// ===== 类型 =====
export interface PromptBox { id: number; text: string; status: 'draft' | 'done' }
export interface BatchSlot {
  slotId: number
  receiptId?: string
  remoteId?: string
  status: 'queued' | 'running' | 'done' | 'failed' | 'blocked' | 'cancelled'
  prompt: string
  label?: string
  size: string
  actualSize?: string
  blob?: Blob
  url?: string
  error?: string
  ms?: number
}
export interface HistoryImage { blob: Blob; failed: boolean }
export interface HistoryItem {
  id: number
  ts: number
  model: string
  quality: string
  format: string
  size: string
  actualSize?: string
  prompt: string
  mode: 't2i' | 'i2i'
  images: HistoryImage[]
  starred: boolean
}
export interface RefItem { file: File; url: string }

// ===== 设置状态 =====
export const models = ref<ImageModelOption[]>(toOptions(FALLBACK_MODELS))
export const model = ref(FALLBACK_MODELS[0])
export const initError = ref('')
export const mode = ref<'t2i' | 'i2i'>('t2i')
export const quality = ref<'auto' | 'high' | 'medium' | 'low'>('auto')
export const outputFormat = ref<'png' | 'jpeg' | 'webp'>('png')
export const clarity = ref<'1k' | '2k' | '4k'>('1k')
export const size = ref<string>('auto')
export const quantity = ref(1)
export const imageSetEnabled = ref(false)
export const detailPrompts = ref<string[]>([])
export const MAX_DETAIL_IMAGES = 7
export const plannedImageCount = computed(() => imageSetEnabled.value
  ? 1 + detailPrompts.value.filter(text => text.trim()).length
  : quantity.value)
export const validImagePlan = computed(() => imageSetEnabled.value
  ? detailPrompts.value.length <= MAX_DETAIL_IMAGES && plannedImageCount.value > 1
  : Number.isInteger(quantity.value) && quantity.value >= 1 && quantity.value <= 50)

export function initializeImageSet() {
  if (!detailPrompts.value.length) {
    detailPrompts.value = [1, 2, 3, 4].map(n => t(`imageStudio.detailDefault${n}`))
  }
  imageSetEnabled.value = true
}

// ===== 提示词框 =====
export const promptBoxes = ref<PromptBox[]>([{ id: 1, text: '', status: 'draft' }])
export const activeBoxId = ref(1)
let boxSeq = 1
export const activeBox = computed(() => promptBoxes.value.find(b => b.id === activeBoxId.value))
export const prompt = computed({
  get: () => activeBox.value?.text ?? '',
  set: (v: string) => { if (activeBox.value) activeBox.value.text = v }
})

// ===== 参考图 =====
export const refItems = ref<RefItem[]>([])

// ===== 批量生成 =====
export const batch = ref<BatchSlot[]>([])
export const generating = ref(false)
export const batchCancelRequested = ref(false)
export const elapsed = ref(0)
let slotSeq = 0
let elapsedTimer: number | null = null
let sessionEpoch = 0

// ===== 历史 =====
export const history = ref<HistoryItem[]>([])
export const historySearch = ref('')
const objectUrlCache = new Map<number, string>()
export const storageUsed = ref(0)
export const storageQuota = ref(0)

function appStore() {
  return useAppStore()
}

interface StudioSession { owner: string; sessionEpoch: number }

function currentSession(): StudioSession {
  return { owner: sessionOwnerKey(), sessionEpoch }
}

function isCurrentSession(session: StudioSession): boolean {
  return session.sessionEpoch === sessionEpoch && session.owner === sessionOwnerKey()
}

function sessionAuthHeader(session: StudioSession): Record<string, string> {
  if (!isCurrentSession(session)) throw new StudioSessionChangedError()
  return { Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}` }
}

function gatewayBase(): string {
  return window.location.origin
}

export const computedSize = computed(() => {
  if (size.value === 'auto') {
    // 画幅 auto 时清晰度也要生效:2K/4K 请求方形大图(1K 保持 auto 由上游默认)
    if (clarity.value !== '1k') {
      const base = CLARITY_BASE[clarity.value] || 1024
      return `${base}x${base}`
    }
    return 'auto'
  }
  // The canvas editor supplies explicit pixels; older ratio controls use ':'.
  if (/^\d+x\d+$/.test(size.value)) return size.value
  const [wStr, hStr] = size.value.split(':')
  const w = Number(wStr)
  const h = Number(hStr)
  if (!w || !h) return 'auto'
  const base = CLARITY_BASE[clarity.value] || 1024
  const ratio = w / h
  let width = base
  let height = base
  if (ratio >= 1) height = Math.round(base / ratio)
  else width = Math.round(base * ratio)
  return `${width}x${height}`
})

export const filteredHistory = computed(() => {
  const kw = historySearch.value.trim().toLowerCase()
  if (!kw) return history.value
  return history.value.filter(it => it.prompt.toLowerCase().includes(kw) || it.model.toLowerCase().includes(kw))
})
export const starredItems = computed(() => history.value.filter(it => it.starred))
export const storagePercent = computed(() => (storageQuota.value > 0 ? Math.min(100, (storageUsed.value / storageQuota.value) * 100) : 0))

function startElapsed() {
  elapsed.value = 0
  stopElapsed()
  elapsedTimer = window.setInterval(() => { elapsed.value++ }, 1000)
}
function stopElapsed() {
  if (elapsedTimer !== null) {
    window.clearInterval(elapsedTimer)
    elapsedTimer = null
  }
}

// ===== 提示词框 =====
export function addPromptBox() {
  if (promptBoxes.value.length >= MAX_PROMPT_BOXES) return
  const id = ++boxSeq
  promptBoxes.value = [...promptBoxes.value, { id, text: '', status: 'draft' }]
  activeBoxId.value = id
}
export function removePromptBox(id: number) {
  if (promptBoxes.value.length <= 1) return
  const idx = promptBoxes.value.findIndex(b => b.id === id)
  promptBoxes.value = promptBoxes.value.filter(b => b.id !== id)
  if (activeBoxId.value === id) {
    const next = promptBoxes.value[Math.max(0, idx - 1)]
    activeBoxId.value = next ? next.id : promptBoxes.value[0]?.id ?? 1
  }
}

// ===== 参考图 =====
// 中转对请求体约 1MB 限制：参考图超 600KB 先在前端压一道（后端 API Key
// 路径还有同源压缩兜底），避免大图直发被不透明 400 拒绝。
const REF_MAX_BYTES = 600 * 1024
export async function compressRefFile(f: File): Promise<File> {
  if (f.size <= REF_MAX_BYTES) return f
  try {
    const bitmap = await createImageBitmap(f)
    const scale = Math.min(1, 2048 / Math.max(bitmap.width, bitmap.height))
    const w = Math.max(1, Math.round(bitmap.width * scale))
    const h = Math.max(1, Math.round(bitmap.height * scale))
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    canvas.getContext('2d')?.drawImage(bitmap, 0, 0, w, h)
    bitmap.close()
    const blob = await new Promise<Blob | null>(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.85))
    if (!blob || blob.size >= f.size) return f
    const base = f.name.replace(/\.[^.]+$/, '') || 'ref'
    return new File([blob], `${base}.jpg`, { type: 'image/jpeg' })
  } catch {
    return f
  }
}
export async function addRefFiles(incoming: File[]) {
  const images = incoming.filter(f => f.type.startsWith('image/'))
  if (!images.length) return
  const room = MAX_REFS - refItems.value.length
  if (room <= 0) {
    appStore().showError(t('imageStudio.maxRefs'))
    return
  }
  const accepted = images.slice(0, room)
  for (const f of accepted) {
    const file = await compressRefFile(f)
    refItems.value.push({ file, url: URL.createObjectURL(file) })
  }
  mode.value = 'i2i'
  if (images.length > accepted.length) appStore().showError(t('imageStudio.maxRefs'))
}
export function removeRefItem(idx: number) {
  const item = refItems.value[idx]
  if (!item) return
  URL.revokeObjectURL(item.url)
  refItems.value = refItems.value.filter((_, i) => i !== idx)
}

// ===== 模型(会话直通,无需 API Key) =====
export function retryInit() {
  initError.value = ''
  void loadModels()
}
export async function loadModels() {
  const session = currentSession()
  initError.value = ''
  try {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 15000)
    const res = await fetch(`${gatewayBase()}/api/v1/image-studio/models`, {
      headers: sessionAuthHeader(session),
      signal: controller.signal
    })
    window.clearTimeout(timer)
    const body = await res.json().catch(() => null) as { message?: string; error?: { message?: string }; data?: ImageModelOption[] } | null
    if (!isCurrentSession(session)) return
    if (!res.ok) {
      throw new Error(catalogFailure(res.status, body))
    }
    if (!Array.isArray(body?.data)) throw new Error(t('imageStudio.modelListUnavailable'))
    const options = body.data.filter(o => o && o.id &&
      (o.image_capabilities || IMAGE_MODEL_PATTERN.test(o.id) || ((o.platform === 'grok' || o.platform === 'composite') && isGrokImageModel(o.id))))
    if (!options.length) {
      models.value = []
      initError.value = t('imageStudio.noImageModels')
      return
    }
    models.value = options
    if (!models.value.some(o => o.id === model.value)) model.value = models.value[0]?.id || FALLBACK_MODELS[0]
  } catch (err: unknown) {
    if (!isCurrentSession(session)) return
    const msg = err instanceof DOMException && err.name === 'AbortError'
      ? t('imageStudio.timeout')
      : (err instanceof Error ? err.message : t('imageStudio.noKeys'))
    initError.value = msg
    models.value = []
  }
}

// ===== IndexedDB =====
function openIdb(owner = sessionOwnerKey()): Promise<IDBDatabase> {
  return openStudioHistoryDb('image', owner)
}
function plainHistoryItem(item: HistoryItem): HistoryItem {
  const raw = toRaw(item)
  return {
    ...raw,
    images: Array.isArray(raw.images)
      ? raw.images.map(img => {
          const rawImg = toRaw(img)
          return { ...rawImg, blob: toRaw(rawImg.blob) }
        })
      : []
  }
}
async function idbPut(item: HistoryItem, owner = sessionOwnerKey()) {
  const db = await openIdb(owner)
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction('history', 'readwrite')
    tx.objectStore('history').put(plainHistoryItem(item))
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}
async function idbPutMany(items: HistoryItem[], owner = sessionOwnerKey()) {
  const db = await openIdb(owner)
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction('history', 'readwrite')
    const store = tx.objectStore('history')
    for (const it of items) store.put(plainHistoryItem(it))
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}
async function idbAll(owner = sessionOwnerKey()): Promise<HistoryItem[]> {
  const db = await openIdb(owner)
  const items = await new Promise<HistoryItem[]>((resolve, reject) => {
    const req = db.transaction('history', 'readonly').objectStore('history').getAll()
    req.onsuccess = () => resolve(req.result as HistoryItem[])
    req.onerror = () => reject(req.error)
  })
  db.close()
  return items
}
async function idbDelete(id: number) {
  const db = await openIdb()
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction('history', 'readwrite')
    tx.objectStore('history').delete(id)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}
async function idbClear() {
  const db = await openIdb()
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction('history', 'readwrite')
    tx.objectStore('history').clear()
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}

export async function loadHistory() {
  const session = currentSession()
  try {
    const items = await idbAll(session.owner)
    if (!isCurrentSession(session)) return
    // 过滤早期版本写入的不完整记录(缺少 images 数组会导致渲染崩溃)
    history.value = items
      .filter(it => it && Array.isArray(it.images))
      .sort((a, b) => b.ts - a.ts)
  } catch {
    if (isCurrentSession(session)) history.value = []
  }
}

export function updateStorageMeter() {
  const session = currentSession()
  if (navigator.storage?.estimate) {
    void navigator.storage.estimate().then(est => {
      if (!isCurrentSession(session)) return
      storageUsed.value = est.usage ?? 0
      storageQuota.value = est.quota ?? 0
    })
  }
}
export function fmtMB(n: number): string {
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

export function objectUrlFor(item: HistoryItem): string {
  if (!item || !Array.isArray(item.images)) return ''
  const cached = objectUrlCache.get(item.id)
  if (cached) return cached
  const first = item.images.find(img => img && !img.failed)
  if (!first) return ''
  const url = URL.createObjectURL(first.blob)
  objectUrlCache.set(item.id, url)
  return url
}

export async function toggleHistoryStar(item: HistoryItem) {
  item.starred = !item.starred
  await idbPut(item).catch(() => undefined)
}
export async function deleteHistory(id: number): Promise<boolean> {
  try {
    await idbDelete(id)
  } catch {
    return false
  }
  const cached = objectUrlCache.get(id)
  if (cached) {
    URL.revokeObjectURL(cached)
    objectUrlCache.delete(id)
  }
  history.value = history.value.filter(it => it.id !== id)
  updateStorageMeter()
  return true
}
export async function deleteHistoryImages(id: number, indices: number[]): Promise<boolean> {
  const target = history.value.find(it => it.id === id)
  if (!target) return true
  const removeSet = new Set(indices)
  if (!removeSet.size) return true
  const nextImages = target.images.filter((_, i) => !removeSet.has(i))
  const remainingValid = nextImages.filter(img => img && img.blob && !img.failed)
  if (!remainingValid.length) {
    return deleteHistory(id)
  }
  const updated: HistoryItem = { ...target, images: nextImages }
  try {
    await idbPut(updated)
  } catch {
    return false
  }
  const cached = objectUrlCache.get(id)
  if (cached) {
    URL.revokeObjectURL(cached)
    objectUrlCache.delete(id)
  }
  history.value = history.value.map(it => (it.id === id ? updated : it))
  updateStorageMeter()
  return true
}
export async function deleteHistoryImage(id: number, index: number): Promise<boolean> {
  return deleteHistoryImages(id, [index])
}
export async function clearAllHistory() {
  if (!window.confirm(t('imageStudio.clearAllConfirm'))) return
  objectUrlCache.forEach(url => URL.revokeObjectURL(url))
  objectUrlCache.clear()
  history.value = []
  await idbClear().catch(() => undefined)
  updateStorageMeter()
}
export function restoreHistory(item: HistoryItem) {
  batch.value.forEach(s => { if (s.url) URL.revokeObjectURL(s.url) })
  batch.value = item.images.map(img => ({
    slotId: ++slotSeq,
    status: (img.failed ? 'failed' : 'done') as BatchSlot['status'],
    prompt: item.prompt,
    size: item.size,
    actualSize: img.failed ? undefined : item.actualSize,
    blob: img.failed ? undefined : img.blob,
    url: img.failed ? undefined : URL.createObjectURL(img.blob),
    error: img.failed ? t('imageStudio.generateFailed') : undefined
  }))
  if (activeBox.value) activeBox.value.text = item.prompt
  if (models.value.some(o => o.id === item.model)) model.value = item.model
  appStore().showSuccess(t('imageStudio.restored'))
}

// ===== ZIP 导出 / 导入 =====
export async function exportZip() {
  if (!history.value.length) return
  const session = currentSession()
  const { default: JSZip } = await import('jszip')
  const zip = new JSZip()
  const metas: Record<string, unknown>[] = []
  for (const item of history.value) {
    const folder = zip.folder(String(item.ts))
    if (!folder) continue
    for (let i = 0; i < item.images.length; i++) {
      const img = item.images[i]
      const ext = img.failed ? 'txt' : (item.format || 'png')
      if (img.failed) {
        folder.file(`image-${i + 1}-failed.txt`, t('imageStudio.generateFailed'))
      } else {
        folder.file(`image-${i + 1}.${ext}`, img.blob)
      }
    }
    metas.push({
      ts: item.ts, model: item.model, quality: item.quality, format: item.format,
      size: item.size, actualSize: item.actualSize, prompt: item.prompt, mode: item.mode, starred: item.starred
    })
  }
  zip.file('meta.json', JSON.stringify(metas, null, 2))
  const blob = await zip.generateAsync({ type: 'blob' })
  if (!isCurrentSession(session)) return
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `image-studio-${Date.now()}.zip`
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 30000)
}
export async function onImportZipChange(event: Event) {
  const input = event.target as HTMLInputElement
  if (!input.files || !input.files[0]) return
  const session = currentSession()
  try {
    const { default: JSZip } = await import('jszip')
    const zip = await JSZip.loadAsync(input.files[0])
    let metas: Record<string, unknown>[] = []
    const metaFile = zip.file('meta.json')
    if (metaFile) {
      try { metas = JSON.parse(await metaFile.async('string')) as Record<string, unknown>[] } catch { metas = [] }
    }
    const folders = new Set<string>()
    Object.keys(zip.files).forEach(path => {
      const seg = path.split('/')[0]
      if (/^\d+$/.test(seg)) folders.add(seg)
    })
    const items: HistoryItem[] = []
    for (const folder of folders) {
      const meta = metas.find(m => String(m.ts) === folder) || {}
      const images: HistoryImage[] = []
      for (const path of Object.keys(zip.files)) {
        if (!path.startsWith(`${folder}/image-`) || zip.files[path].dir) continue
        if (path.endsWith('.txt')) {
          images.push({ blob: new Blob([await zip.files[path].async('string')], { type: 'text/plain' }), failed: true })
          continue
        }
        const blob = await zip.files[path].async('blob')
        images.push({ blob, failed: path.includes('-failed') })
      }
      if (!images.length) continue
      items.push({
        id: Number(folder) || Date.now() + items.length,
        ts: Number(meta.ts) || Date.now(),
        model: String(meta.model || 'unknown'),
        quality: String(meta.quality || 'auto'),
        format: String(meta.format || 'png'),
        size: String(meta.size || '1024x1024'),
        actualSize: meta.actualSize ? String(meta.actualSize) : undefined,
        prompt: String(meta.prompt || ''),
        mode: (meta.mode as 't2i' | 'i2i') || 't2i',
        images,
        starred: Boolean(meta.starred)
      })
    }
    if (items.length) {
      if (!isCurrentSession(session)) return
      await idbPutMany(items, session.owner)
      if (!isCurrentSession(session)) return
      await loadHistory()
      if (!isCurrentSession(session)) return
      appStore().showSuccess(t('imageStudio.importDone', { n: items.length }))
      updateStorageMeter()
    }
  } catch {
    if (isCurrentSession(session)) appStore().showError(t('imageStudio.importFailed'))
  } finally {
    input.value = ''
  }
}

// ===== 生成 =====
export function blobFromB64(b64: string): Blob {
  const bin = atob(b64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  const type = rasterMime(bytes)
  if (!type) throw new Error(t('imageStudio.invalidImage'))
  return new Blob([bytes], { type })
}
async function blobFromUrl(url: string, session: StudioSession, signal?: AbortSignal): Promise<Blob> {
  if (!isCurrentSession(session)) throw new StudioSessionChangedError()
  // 优先直连;上游 CDN 无 CORS 头(如 imgen.x.ai)时走后端代理下载
  try {
    const blob = await downloadedImage(await fetch(url, { signal }))
    if (blob) return blob
  } catch { /* CORS/网络错误,走代理 */ }
  const proxied = await fetch(`${gatewayBase()}/api/v1/image-studio/asset?u=${encodeURIComponent(url)}`, {
    headers: sessionAuthHeader(session), signal
  })
  const blob = await downloadedImage(proxied)
  if (!blob) throw new Error(t('imageStudio.invalidImage'))
  return blob
}

// 解码图片 Blob 的真实像素尺寸(请求的清晰度只是参数,实际以输出为准)
async function imageSizeOf(blob: Blob): Promise<string> {
  try {
    const bmp = await createImageBitmap(blob)
    const s = `${bmp.width}x${bmp.height}`
    bmp.close()
    return s
  } catch {
    return ''
  }
}

async function generateOne(spec: BatchSpec, promptText: string, refList: File[], receiptId: string): Promise<{ blob: Blob | null; error?: string; uncertain?: boolean; remoteId?: string }> {
  // 按模型所属分组路由:工作台密钥每分组一把,X 头让 relay 选对应密钥/分组
  if (!isCurrentSession(spec)) return { blob: null }
  const headers = sessionAuthHeader(spec)
  headers['X-Image-Submission-ID'] = receiptId
  if (spec.platform === 'kling') headers['Idempotency-Key'] = receiptId
  if (spec.groupId && spec.groupId > 0) headers['X-Image-Studio-Group'] = String(spec.groupId)
  // Grok(xAI) 上游只接受 model/prompt/n,带 size/quality/output_format 会 400
  const isGrok = spec.platform === 'grok' ||
    ((!spec.platform || spec.platform === 'composite') && (isGrokImageModel(spec.model) || /^grok/i.test(spec.model)))
  const controller = new AbortController()
  let timer = window.setTimeout(() => controller.abort(), 300000)
  const resetTimeout = () => {
    window.clearTimeout(timer)
    timer = window.setTimeout(() => controller.abort(), 300000)
  }
  try {
    let res: Response
    if (spec.mode === 'i2i' && refList.length) {
      const form = new FormData()
      form.append('model', spec.model)
      form.append('prompt', promptText)
      if (spec.size !== 'auto') form.append('size', spec.size)
      if (!isGrok) {
        if (spec.quality !== 'auto') form.append('quality', spec.quality)
        form.append('output_format', spec.format)
      }
      for (const f of refList) form.append('image', f)
      res = await fetch(`${gatewayBase()}/api/v1/image-studio/edits`, {
        method: 'POST',
        headers,
        body: form,
        signal: controller.signal
      })
    } else {
      const payload: Record<string, unknown> = isGrok || spec.platform === 'kling'
        ? { model: spec.model, prompt: promptText, size: spec.size === 'auto' ? undefined : spec.size, n: 1 }
        : {
            model: spec.model,
            prompt: promptText,
            size: spec.size === 'auto' ? undefined : spec.size,
            quality: spec.quality === 'auto' ? undefined : spec.quality,
            output_format: spec.format,
            n: 1
          }
      res = await fetch(`${gatewayBase()}/api/v1/image-studio/generations`, {
        method: 'POST',
        headers: {
          ...headers,
          'Content-Type': 'application/json'
        },
        body: JSON.stringify(payload),
        signal: controller.signal
      })
    }
    if (!controller.signal.aborted) resetTimeout()
    const body = await res.json().catch(err => {
      if (controller.signal.aborted || (err instanceof DOMException && err.name === 'AbortError')) throw err
      return null
    }) as { id?: string; error?: { message?: string }; message?: string; data?: Array<{ b64_json?: string; url?: string }> } | null
    if (!isCurrentSession(spec)) return { blob: null }
    if (!body) return { blob: null, uncertain: true }
    if (res.ok && !body.error && spec.platform === 'kling' && isImageTaskID(body.id)) return { blob: null, remoteId: body.id }
    if (!res.ok || body.error || !body.data?.length) return { blob: null, error: imageRequestFailure(res.status, body) }
    const first = body.data[0]
    const blob = first?.b64_json
      ? blobFromB64(first.b64_json)
      : (first?.url ? await blobFromUrl(first.url, spec, controller.signal) : null)
    if (!blob) return { blob: null, uncertain: true }
    return { blob }
  } catch {
    return { blob: null, uncertain: true }
  } finally {
    window.clearTimeout(timer)
  }
}

// 生成参数快照:批量开始时定格,中途改设置不影响进行中的批次
export interface BatchSpec {
  model: string
  mode: 't2i' | 'i2i'
  quality: 'auto' | 'high' | 'medium' | 'low'
  format: 'png' | 'jpeg' | 'webp'
  size: string
  owner: string
  sessionEpoch: number
  groupId?: number
  platform?: string
}
interface ImageTaskContext {
  spec: BatchSpec
  refs: File[]
  source?: BatchSlot
  historyId?: number
}
const taskContexts = new Map<number, ImageTaskContext>()
let historySeq = 0

export function cancelBatch() {
  if (generating.value) batchCancelRequested.value = true
}

export function clearFailed() {
  if (generating.value) return
  batch.value = batch.value.filter(s => !['failed', 'blocked', 'cancelled'].includes(s.status))
}
export function removeSlot(slotId: number) {
  const slot = batch.value.find(s => s.slotId === slotId)
  if (slot?.url) URL.revokeObjectURL(slot.url)
  batch.value = batch.value.filter(s => s.slotId !== slotId)
}
export function starSlot(slotId: number, blob?: Blob) {
  const slot = batch.value.find(s => s.slotId === slotId)
  const b = blob || slot?.blob
  if (!b) return
  const item: HistoryItem = {
    id: Date.now(),
    ts: Date.now(),
    model: model.value,
    quality: quality.value,
    format: outputFormat.value,
    size: slot?.size || computedSize.value,
    actualSize: slot?.actualSize,
    prompt: slot?.prompt || '',
    mode: mode.value,
    images: [{ blob: b, failed: false }],
    starred: true
  }
  history.value = [item, ...history.value]
  void idbPut(item)
  updateStorageMeter()
  appStore().showSuccess(t('imageStudio.starredSaved'))
}
export async function copySlotImage(slotId: number) {
  const slot = batch.value.find(s => s.slotId === slotId)
  if (!slot?.blob) return
  try {
    const type = slot.blob.type || 'image/png'
    await navigator.clipboard.write([new ClipboardItem({ [type]: slot.blob })])
    appStore().showSuccess(t('imageStudio.copied'))
  } catch {
    appStore().showError(t('imageStudio.copyFailed'))
  }
}
export function setRefFromSlot(slotId: number) {
  const slot = batch.value.find(s => s.slotId === slotId)
  if (!slot?.blob) return
  const file = new File([slot.blob], `ref-${slotId}.${outputFormat.value}`, { type: slot.blob.type || 'image/png' })
  addRefFiles([file])
  appStore().showSuccess(t('imageStudio.refAdded'))
}
export async function retrySlot(slotId: number, regenerate = false) {
  const slot = batch.value.find(s => s.slotId === slotId)
  const context = taskContexts.get(slotId)
  if (!slot || !['failed', 'blocked', 'cancelled'].includes(slot.status) || generating.value || !context || !isCurrentSession(context.spec)) return
  if (context.source && !context.source.blob) {
    appStore().showError(t('imageStudio.overviewRequired'))
    return
  }
  if (regenerate) { slot.receiptId = undefined; slot.remoteId = undefined }
  slot.status = 'queued'
  // Retrying the overview resumes only the detail tasks that never ran.
  const retry = [slot]
  for (const child of batch.value) {
    if (taskContexts.get(child.slotId)?.source?.slotId === slot.slotId && child.status === 'blocked') {
      child.status = 'queued'
      retry.push(child)
    }
  }
  await runImageQueue(retry, context.spec)
}

async function saveSlotHistory(slot: BatchSlot, context: ImageTaskContext) {
  if (!slot.blob || !isCurrentSession(context.spec)) return
  const spec = context.spec
  // Reserve distinct IDs even when multiple images finish in one millisecond.
  context.historyId ??= historySeq = Math.max(Date.now(), historySeq + 1)
  const item: HistoryItem = {
    id: context.historyId, ts: Date.now(), model: spec.model, quality: spec.quality,
    format: spec.format, size: spec.size, actualSize: slot.actualSize,
    prompt: slot.prompt, mode: spec.mode,
    images: [{ blob: slot.blob, failed: false }], starred: false
  }
  await idbPut(item, spec.owner).catch(() => undefined)
  if (!isCurrentSession(spec)) return
  history.value = [item, ...history.value.filter(existing => existing.id !== item.id)]
  updateStorageMeter()
}

async function runImageSlot(slot: BatchSlot, context: ImageTaskContext) {
  const { spec } = context
  if (context.source) {
    if (!context.source.blob) {
      slot.status = 'blocked'
      slot.error = t('imageStudio.overviewRequired')
      batch.value = [...batch.value]
      return
    }
    // Every detail uses the same overview, never another detail or a changed
    // upload. One reference also works with upstreams that limit image count.
    context.refs = [new File([context.source.blob], `overview.${spec.format}`, {
      type: context.source.blob.type || `image/${spec.format}`
    })]
  }
  slot.status = 'running'
  slot.error = undefined
  batch.value = [...batch.value]
  const started = performance.now()
  const receiptId = slot.receiptId || studioId()
  let result = slot.receiptId
    ? { blob: null as Blob | null, uncertain: true, error: t('imageStudio.originalUnavailable') }
    : await generateOne(spec, slot.prompt, context.refs, receiptId)
  if (!isCurrentSession(spec)) return
  if (result.remoteId) slot.remoteId = result.remoteId
  if (result.uncertain && !slot.remoteId) {
    slot.receiptId = receiptId
    const image = await recoverImageDelivery(receiptId, () => sessionAuthHeader(spec))
    if (!isCurrentSession(spec)) return
    try {
      if (isImageTaskID(image?.id)) slot.remoteId = image.id
      if (image?.b64_json) result.blob = blobFromB64(image.b64_json)
      else if (image?.url) result.blob = await blobFromUrl(image.url, spec, AbortSignal.timeout(30000))
    } catch { /* Preserve the receipt for later recovery. */ }
    result.error = result.blob ? undefined : result.error || t('canvasChat.deliveryUnknownHint')
    if (result.blob) slot.receiptId = undefined
  }
  if (!isCurrentSession(spec)) return
  if (slot.remoteId) {
    slot.receiptId = receiptId
    const delivered = await finishImageTask(slot.remoteId, () => sessionAuthHeader(spec))
    if (!isCurrentSession(spec)) return
    result = { blob: delivered.blob || null, error: delivered.error || (delivered.deliveryUnknown ? t('canvasChat.deliveryUnknownHint') : undefined) }
    if (!delivered.deliveryUnknown) { slot.receiptId = undefined; slot.remoteId = undefined }
  }
  const actualSize = result.blob ? await imageSizeOf(result.blob) : undefined
  if (!isCurrentSession(spec)) return
  slot.ms = Math.round(performance.now() - started)
  slot.status = result.blob ? 'done' : 'failed'
  slot.error = result.error
  if (result.blob) {
    slot.blob = result.blob
    slot.url = URL.createObjectURL(result.blob)
    slot.actualSize = actualSize
  }
  batch.value = [...batch.value]
  if (result.blob) await saveSlotHistory(slot, context)
}

async function runImageQueue(slots: BatchSlot[], spec: BatchSpec) {
  generating.value = true
  batchCancelRequested.value = false
  startElapsed()
  let okCount = 0
  try {
    for (const slot of slots) {
      if (!isCurrentSession(spec)) return
      if (batchCancelRequested.value) {
        slot.status = 'cancelled'
        continue
      }
      const context = taskContexts.get(slot.slotId)
      if (!context) continue
      await runImageSlot(slot, context)
      if (!isCurrentSession(spec)) return
      if (slot.status === 'done') okCount++
    }
    batch.value = [...batch.value]
    if (batchCancelRequested.value) {
      appStore().showSuccess(t('imageStudio.batchCancelled', { ok: okCount }))
    } else if (okCount > 0) {
      appStore().showSuccess(t('imageStudio.batchDone', { ok: okCount, total: slots.length }))
    }
  } finally {
    if (isCurrentSession(spec)) {
      generating.value = false
      stopElapsed()
    }
  }
}

export async function generateBatch() {
  const box = activeBox.value
  if (!box || initError.value || !box.text.trim() || generating.value || !validImagePlan.value) return
  const selectedOption = models.value.find(o => o.id === model.value)
  if (selectedOption?.image_capabilities && (mode.value !== 't2i' || imageSetEnabled.value || quantity.value !== 1 ||
      Array.from(box.text.trim()).length > selectedOption.image_capabilities.prompt_max)) {
    appStore().showError(t('imageStudio.textOnlyHint'))
    return
  }
  const spec: BatchSpec = {
    model: model.value,
    mode: mode.value,
    quality: quality.value,
    format: outputFormat.value,
    size: selectedOption?.image_capabilities ? size.value : computedSize.value,
    owner: sessionOwnerKey(),
    sessionEpoch,
    groupId: selectedOption?.group_id,
    platform: selectedOption?.platform
  }
  const promptText = box.text.trim()
  const refs = spec.mode === 'i2i' ? refItems.value.map(r => r.file) : []
  const setEnabled = imageSetEnabled.value
  const details = detailPrompts.value.map(text => text.trim()).filter(Boolean)
  batch.value.forEach(s => { if (s.url) URL.revokeObjectURL(s.url) })
  taskContexts.clear()
  const slots: BatchSlot[] = []
  const add = (text: string, label: string, source?: BatchSlot) => {
    const slot: BatchSlot = { slotId: ++slotSeq, status: 'queued', prompt: text, label, size: spec.size }
    slots.push(slot)
    taskContexts.set(slot.slotId, { spec: source ? { ...spec, mode: 'i2i' } : spec, refs, source })
    return slot
  }
  if (setEnabled) {
    const overview = add(promptText, t('imageStudio.overviewImage'))
    details.forEach((detail, index) => add(
      t('imageStudio.detailRequest', { overview: promptText, detail }),
      t('imageStudio.detailImageN', { n: index + 1 }), overview
    ))
  } else {
    for (let i = 0; i < quantity.value; i++) add(promptText, t('imageStudio.imageN', { n: i + 1 }))
  }
  batch.value = slots
  await runImageQueue(slots, spec)
  if (isCurrentSession(spec) && slots.every(slot => slot.status === 'done')) box.status = 'done'
}

/** Stop the old user's queue and remove all in-memory studio data on logout/account change. */
export function resetImageStudioSession() {
  sessionEpoch++
  batchCancelRequested.value = true
  generating.value = false
  elapsed.value = 0
  storageUsed.value = 0
  storageQuota.value = 0
  stopElapsed()
  batch.value.forEach(slot => { if (slot.url) URL.revokeObjectURL(slot.url) })
  batch.value = []
  refItems.value.forEach(item => URL.revokeObjectURL(item.url))
  refItems.value = []
  objectUrlCache.forEach(url => URL.revokeObjectURL(url))
  objectUrlCache.clear()
  history.value = []
  historySearch.value = ''
  promptBoxes.value = [{ id: ++boxSeq, text: '', status: 'draft' }]
  activeBoxId.value = promptBoxes.value[0].id
  taskContexts.clear()
  imageSetEnabled.value = false
  detailPrompts.value = []
  quantity.value = 1
  initError.value = ''
  models.value = toOptions(FALLBACK_MODELS)
  model.value = FALLBACK_MODELS[0]
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', resetImageStudioSession)
}
