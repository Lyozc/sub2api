/**
 * 视频工作台引擎(模块级单例)。
 *
 * 与 useImageStudioEngine 同一模式:任务队列、历史、草稿常驻 SPA 生命周期,
 * 切换页面不丢进度。视频生成为异步任务:提交(POST generations)拿 task id,
 * 轮询状态(GET tasks/:id),done 后取内容(GET tasks/:id/content)存 Blob。
 */
import { computed, reactive, ref, toRaw } from 'vue'
import { videoSubmissionKey, studioId } from './studioIdentity'
import { videoPhase, verifiedVideo, maxVideoBytes } from './videoDelivery'
import { catalogFailure } from './imageDelivery'
import { i18n } from '@/i18n'
import { useAppStore } from '@/stores/app'
import { sessionOwnerKey, StudioSessionChangedError } from './studioSession'
import { isGrokImageModel } from './studioModels'
import { openStudioHistoryDb } from './studioHistory'
import { isKling45, GROK_VIDEO_RESOLUTIONS, videoCapabilities, videoDurationAllowed, videoAspectRatio, videoAudioAllowed, videoFrameAcceptsWebp, type VideoCapabilities, type VideoCapabilitySet, type VideoResolution } from './videoModelCapabilities'
import { prepareVideoFirstFrame, VideoFrameError } from './videoFirstFrame'

import { emptyVideoReferences, copyVideoReferences, validateVideoReferences, publicReferenceURL, type VideoReferenceAsset, type VideoReferences } from './videoReferences'

const t = i18n.global.t

// ===== 常量 =====
export const MODES = [
  { value: 't2v' as const, label: 'videoStudio.modeText2Video' },
  { value: 'i2v' as const, label: 'videoStudio.modeImage2Video' }
]
export const RESOLUTIONS = GROK_VIDEO_RESOLUTIONS
export const SECONDS = [6, 10, 12, 15]
export const SIZE_PRESETS = [
  { value: 'auto', label: 'auto' },
  { value: '1280x720', label: 'videoStudio.sizeLandscape' },
  { value: '720x1280', label: 'videoStudio.sizePortrait' },
  { value: '1024x1024', label: 'videoStudio.sizeSquare' },
  { value: '1792x1024', label: 'videoStudio.sizeWide' },
  { value: '1024x1792', label: 'videoStudio.sizeTall' }
]
export const QUANTITIES = [1, 2, 3, 4]
export const MAX_CONCURRENT_VIDEO_TASKS = 6
export const FALLBACK_VIDEO_MODELS = ['grok-imagine-video-1.5', 'grok-imagine-video']
const VIDEO_MODEL_PATTERN = /(video|imagine|seedance|omni-1\.2-flash|veo|sora|kling)/i
const POLL_INTERVAL_MS = 5000
const POLL_TIMEOUT_MS = 45 * 60 * 1000
// 连续轮询错误容忍次数(网络抖动不立即判死)
const MAX_POLL_ERRORS = 3
const SUBMISSION_RECOVERY_TIMEOUT_MS = 5 * 60 * 1000
const SUBMISSION_RECEIPT_TIMEOUT_MS = 15000
const DREAMINA_PATH = '/api/v1/video-studio/dreamina'
const DREAMINA_REQUEST_TIMEOUT_MS = 200000

// ===== 类型 =====
// 模型选项带所属分组:工作台密钥按分组各一把(多个 grok/composite 视频分组同台),
// 生成时经 X-Video-Studio-Group 头路由到对应分组。
export interface VideoModelOption { id: string; group_id: number; group_name: string; platform?: string; provider?: 'dreamina' | 'flow'; capabilities?: VideoCapabilitySet; unit_prices?: Record<string, number>; pro_unit_prices?: Record<string, number> }

function toOptions(ids: string[]): VideoModelOption[] {
  return ids.map(id => ({ id, group_id: 0, group_name: '' }))
}

export interface KlingVideoSettings {
  hdr?: boolean
  mode: 'std' | 'pro'
  resolution: '' | '480p' | '720p' | '1080p' | '4k'
  sound: '' | 'on' | 'off'
  negativePrompt: string
  cfgScale: number | null
}
export const defaultKlingSettings = (): KlingVideoSettings => ({ mode: 'std', resolution: '', sound: '', negativePrompt: '', cfgScale: null })
export const klingSettings = ref<KlingVideoSettings>(defaultKlingSettings())
export function validVideoDuration(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value > 0
}
export function validVideoQuantity(value: unknown): value is number {
  return typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= 4
}

export function formatVideoUsdAmount(amount: number): string {
  if (!Number.isFinite(amount) || amount < 0) return ''
  if (amount === 0) return '$0.00'
  if (amount < 0.01) return `$${amount.toFixed(4)}`
  if (amount < 0.1) return `$${amount.toFixed(3)}`
  return `$${amount.toFixed(2)}`
}

export interface VideoTask {
  taskId: number
  remoteId: string
  flowSourceId?: string
  canExtend?: boolean
  draftId?: string
  draftExpiresAt?: number
  upgradeFrom?: string
  outputIndex?: number
  requestedOutputs?: number
  submissionKey?: string
  submissionUnconfirmed?: boolean
  submissionRecovering?: boolean
  failureKind?: 'submission' | 'polling' | 'download' | 'upstream'
  archived?: boolean
  assetDeleted?: boolean
  billableDuration?: number
  unitPrice?: number
  actualDuration?: number
  actualWidth?: number
  actualHeight?: number
  status: 'pending' | 'processing' | 'awaiting_approval' | 'done' | 'failed'
  prompt: string
  model: string
  provider?: VideoModelOption['provider']
  dreaminaQuoteCredits?: number
  dreaminaPriceEstimate?: number
  dreaminaAssetIds?: string[]
  dreaminaContentUnavailable?: boolean
  seconds: number
  resolution: string
  motion?: KlingMotion
  klingSettings?: KlingVideoSettings
  references?: VideoReferences
  submittedAt: number
  finishedAt?: number
  videoUrl?: string
  blob?: Blob
  error?: string
  billingNote?: string
  groupId?: number
  upstreamDone?: boolean
  upstreamFailed?: boolean
  videoSize?: string
  mode?: 't2v' | 'i2v'
  refImage?: File
  owner?: string
  sessionEpoch?: number
  conversationId?: string
  historyId?: number
}
export interface VideoHistoryItem {
  billableDuration?: number
  unitPrice?: number
  billingNote?: string
  id: number
  ts: number
  model: string
  provider?: VideoModelOption['provider']
  remoteId?: string
  canExtend?: boolean
  draftId?: string
  draftExpiresAt?: number
  upgradeFrom?: string
  outputIndex?: number
  requestedOutputs?: number
  prompt: string
  seconds: number
  resolution: string
  motion?: KlingMotion
  klingSettings?: KlingVideoSettings
  references?: VideoReferences
  blob: Blob
  sizeMB: number
  starred: boolean
  conversationId?: string
  taskId?: number
  groupId?: number
  videoSize?: string
  mode?: 't2v' | 'i2v'
  refImage?: File
}
export interface RefImage { file: File; url: string }

// ===== 设置状态 =====
export const models = ref<VideoModelOption[]>(toOptions(FALLBACK_VIDEO_MODELS))
export const modelsReady = ref(false)
export const model = ref(FALLBACK_VIDEO_MODELS[0])
export const modelGroupId = ref<number | null>(null)
export const initError = ref('')
export const mode = ref<'t2v' | 'i2v'>('t2v')
export const resolution = ref<VideoResolution>('720p')
export const videoSize = ref('auto')
export const seconds = ref(6)
export const quantity = ref(1)
export const prompt = ref('')

// ===== 参考图(图生视频首帧,v1 单张) =====
export const refImages = ref<RefImage[]>([])
export const klingReferences = ref(emptyVideoReferences())
function selectedOption() { return models.value.find(o => o.id === model.value && (modelGroupId.value == null || o.group_id === modelGroupId.value)) }
export const usesDreaminaVideo = computed(() => selectedOption()?.provider === 'dreamina')
export const usesFlowVideo = computed(() => selectedOption()?.platform === 'flow')
export function klingReferenceCapabilities() {
  const supplied = selectedOption()?.capabilities
  return { frames: videoCapabilities(model.value,'i2v',supplied), reference: videoCapabilities(model.value,'reference',supplied) }
}
export function hasKlingReferenceControls() {
  if (!/^kling/i.test(model.value) && !usesDreaminaVideo.value && !usesFlowVideo.value) return false
  const caps = klingReferenceCapabilities()
  return !!(caps.frames.references || caps.reference.references)
}
export function activeKlingReferences(): VideoReferences {
  const draft = klingReferences.value
  const limits = klingReferenceCapabilities()[draft.mode].references
  return {
    mode: draft.mode,
    images: (draft.mode === 'frames' ? draft.frames : draft.images).map(item => ({ name: item.name, url: item.file ? '' : item.url, ...(item.file ? { file: toRaw(item.file) } : {}) })),
    media: draft.mode === 'reference' ? draft.media.map(item => ({ ...toRaw(item), url: item.file ? '' : item.url })) : [],
    keepOriginalSound: draft.mode === 'reference' && draft.keepOriginalSound,
    ...(draft.mode === 'reference' && limits?.prefer_multi_shots ? { preferMultiShots: draft.preferMultiShots } : {})
  }
}
export function selectedReferenceError(refs = activeKlingReferences(), caps: VideoCapabilities = selectedVideoCapabilities()) {
  const error = validateVideoReferences(refs, caps.references, klingSettings.value.sound)
  if (error || (!usesDreaminaVideo.value && !usesFlowVideo.value)) return error
  const files = [...refs.images, ...refs.media]
  if (files.some(item => !item.file)) return 'dreaminaReferenceFilesOnly'
  if (files.length < (caps.min_references ?? 0) ||
      caps.reference_counts?.length && !caps.reference_counts.includes(files.length)) return 'referencesRequired'
  if (caps.requires_image_or_video && !refs.images.length && !refs.media.some(item => item.name.startsWith('video_'))) return 'dreaminaReferenceNeedsImageOrVideo'
  return ''
}

const dreaminaMimeTypes = {
  image: ['image/jpeg', 'image/png', 'image/webp'],
  video: ['video/mp4', 'video/quicktime'],
  audio: ['audio/mpeg', 'audio/wav', 'audio/x-wav']
}
export const dreaminaAssetAccept = (kind: string) => dreaminaMimeTypes[kind === 'video' || kind === 'audio' ? kind : 'image'].join(',')
function validDreaminaAsset(file: File, kind: keyof typeof dreaminaMimeTypes) {
  return file.size > 0 && file.size <= 32 * 1024 * 1024 && dreaminaMimeTypes[kind].includes(file.type)
}
export interface KlingMotion {
  image: string
  video: string
  libraryId: string
  source: 'clip' | 'library'
  orientation: 'video' | 'image'
  keepSound: boolean
}
export const newMotion = (): KlingMotion => ({
  image: '', video: '', libraryId: '', source: 'clip', orientation: 'video', keepSound: false
})
export const motionDraft = ref<KlingMotion>(newMotion())
export const motionEnabled = ref(false)
export const motionAvailable = computed(() => {
  const option = selectedOption()
  return ['kling-v3', 'kling-v2-6'].includes(model.value) && (!option?.capabilities || !!option.capabilities.motion)
})
export const motionActive = computed(() => mode.value === 'i2v' && motionEnabled.value && motionAvailable.value)
export function motionReady() {
  const draft = motionDraft.value
  return (publicReferenceURL(draft.image) || /^data:image\/(png|jpeg);base64,/.test(draft.image))
    && (draft.source === 'clip' ? publicReferenceURL(draft.video)
      : !!selectedVideoCapabilities().motion_library && /^[a-zA-Z0-9._:-]{1,128}$/.test(draft.libraryId))
}

async function uploadKlingMedia(file: File, kind: 'video' | 'audio', session: StudioSession, selectedModel: string, group?: number | null) {
  if (!file.size || file.size > 30 * 1024 * 1024 || !dreaminaMimeTypes[kind].includes(file.type)) throw new Error('klingMediaFormat')
  const headers: Record<string, string> = { ...sessionAuthHeader(session), 'Content-Type': file.type }
  if (group) headers['X-Video-Studio-Group'] = String(group)
  const response = await fetch(api('/api/v1/video-studio/kling/reference-media?model=' + encodeURIComponent(selectedModel)), {
    method: 'POST', headers, body: file, signal: AbortSignal.timeout(360000)
  }).catch(() => { throw new Error('klingUploadError') })
  const result = await response.json().catch(() => null)
  if (!response.ok || result?.code !== 0 || result?.data?.kind !== kind || !publicReferenceURL(result.data.url)) {
    throw new Error(response.status === 415 || response.status === 413 ? 'klingMediaFormat' : 'klingUploadError')
  }
  return result.data.url as string
}

export async function addMotionFile(input: HTMLInputElement, field: 'image' | 'video') {
  const file = input.files?.[0]
  input.value = ''
  if (!file || preparingFirstFrame.value || !motionActive.value) return
  const session = currentSession(), version = ++imagePreparationVersion
  const draft = motionDraft.value, name = model.value, group = modelGroupId.value
  preparingFirstFrame.value = true
  try {
    const url = field === 'video' ? await uploadKlingMedia(file, 'video', session, name, group)
      : await fileToDataUrl(await prepareVideoFirstFrame(file, selectedVideoCapabilities(), false))
    if (isCurrentSession(session) && version === imagePreparationVersion && name === model.value && group === modelGroupId.value && motionActive.value) {
      draft[field] = url
    }
  } catch (err) {
    if (isCurrentSession(session) && version === imagePreparationVersion) appStore().showError(t('videoStudio.' +
      (field === 'image' ? 'imageFormatError' : err instanceof Error && err.message === 'klingMediaFormat' ? 'klingMediaFormat' : 'klingUploadError')))
  } finally {
    if (version === imagePreparationVersion) preparingFirstFrame.value = false
  }
}

export function clearKlingReferences() {
  motionEnabled.value = false
  motionDraft.value = newMotion()
  imagePreparationVersion++
  preparingFirstFrame.value = false
  const draft = klingReferences.value
  for (const item of [...draft.frames,...draft.images]) if (item.file) URL.revokeObjectURL(item.url)
  klingReferences.value = emptyVideoReferences()
}
export function restoreKlingReferences(saved: VideoReferences) {
  clearKlingReferences()
  const draft = klingReferences.value
  draft.mode = saved.mode
  draft[saved.mode === 'frames' ? 'frames' : 'images'] = saved.images.map(item => ({ ...item, url: item.file ? URL.createObjectURL(item.file) : item.url }))
  draft.media = saved.media.map(item => ({ ...item }))
  draft.keepOriginalSound = saved.keepOriginalSound
  draft.preferMultiShots = saved.preferMultiShots ?? true
}
export function removeKlingReference(name: string) {
  const draft = klingReferences.value
  const key = draft.mode === 'frames' ? 'frames' : 'images'
  const item = draft[key].find(item => item.name === name)
  if (item?.file) URL.revokeObjectURL(item.url)
  draft[key] = draft[key].filter(item => item.name !== name)
  draft.media = draft.media.filter(item => item.name !== name)
  renumberReferences()
}
function renumberReferences() {
  const draft = klingReferences.value
  let n=0
  for (const item of draft.frames) if (item.name.startsWith('keyframe_')) item.name = `keyframe_${++n}`
  draft.images.forEach((item,index) => { item.name = `image_${index+1}` })
  for (const prefix of ['video','audio']) draft.media.filter(item => item.name.startsWith(`${prefix}_`)).forEach((item,index) => { item.name = `${prefix}_${index+1}` })
}
export function moveKlingKeyframe(name: string, delta: number) {
  const entries = klingReferences.value.frames
  const keyframes = entries.filter(item=>item.name.startsWith('keyframe_'))
  const index=keyframes.findIndex(item=>item.name === name), next=index+delta
  if (index < 0 || next < 0 || next >= keyframes.length) return
  const from=entries.indexOf(keyframes[index]), to=entries.indexOf(keyframes[next])
  ;[entries[from], entries[to]] = [entries[to], entries[from]]
  renumberReferences()
}
function nextReferenceSlot(kind: string) {
  const draft = klingReferences.value, caps = klingReferenceCapabilities()[draft.mode]
  const list = kind === 'video' ? caps.references?.video_slots : kind === 'audio' ? caps.references?.audio_slots : caps.references?.image_slots
  const used = [...draft[draft.mode === 'frames' ? 'frames' : 'images'],...draft.media]
  return list?.find(name => (kind === 'image' ? name.startsWith('image_') : kind === 'keyframe' ? name.startsWith('keyframe_') : kind === 'input' || kind === 'tail_image' ? name === kind : true) && !used.some(item => item.name === name))
}
export function addKlingReferenceURL(raw: string, kind: 'image' | 'video' | 'audio' | 'input' | 'tail_image' | 'keyframe') {
  if (usesDreaminaVideo.value) return false
  if (!publicReferenceURL(raw.trim())) { appStore().showError(t('videoStudio.referenceInvalidURL')); return false }
  const name = nextReferenceSlot(kind)
  if (!name) { appStore().showError(t('videoStudio.referenceSlotUnsupported')); return false }
  const draft = klingReferences.value
  const entry = { name, url: raw.trim() }
  const list = kind === 'video' || kind === 'audio' ? draft.media : draft[draft.mode === 'frames' ? 'frames' : 'images']
  list.push(entry)
  const refs = activeKlingReferences(), limits = klingReferenceCapabilities()[draft.mode].references
  const error = validateVideoReferences(refs,limits,'')
  if (error && error !== 'referencesRequired') { list.pop(); appStore().showError(t(`videoStudio.${error}`)); return false }
  mode.value = 'i2v'
  return true
}
export async function addKlingReferenceFiles(files: File[], kind = 'image', replace = false) {
  if (preparingFirstFrame.value || !files.length) return false
  const session=currentSession(), version=++imagePreparationVersion
  const selectedModel=model.value, selectedGroup=modelGroupId.value, referenceMode=klingReferences.value.mode
  const caps=klingReferenceCapabilities()[referenceMode]
  if (!caps.references) { appStore().showError(t('videoStudio.referenceUnsupported')); return false }
  preparingFirstFrame.value=true
  const added: VideoReferenceAsset[]=[]
  try {
    const existing=activeKlingReferences()
    const isMedia = kind === 'video' || kind === 'audio'
    if (isMedia && !usesDreaminaVideo.value && !/^kling/i.test(selectedModel)) return false
    if (replace && ['input','tail_image'].includes(kind)) existing.images=existing.images.filter(item=>item.name !== kind)
    const current = isMedia ? existing.media : existing.images
    const slots = kind === 'video' ? caps.references.video_slots : kind === 'audio' ? caps.references.audio_slots : caps.references.image_slots
    const names=new Set(current.map(item=>item.name))
    for (const file of files) {
      const slot=slots.find(name => !names.has(name) && (kind === 'image' ? name.startsWith('image_') : kind === 'keyframe' ? name.startsWith('keyframe_') : isMedia || name === kind))
      if (!slot) throw new Error('referenceLimitExceeded')
      names.add(slot)
      if (usesDreaminaVideo.value && !validDreaminaAsset(file, isMedia ? kind as 'video' | 'audio' : 'image')) throw new Error('dreaminaReferenceError')
      if (isMedia && !usesDreaminaVideo.value) {
        if (version !== imagePreparationVersion || !isCurrentSession(session) || selectedModel !== model.value || selectedGroup !== modelGroupId.value) return false
        const url = await uploadKlingMedia(file, kind, session, selectedModel, selectedGroup)
        added.push({ name: slot, url })
        continue
      }
      const accepted=isMedia ? file : await prepareVideoFirstFrame(file,frameLimits(caps,slot),videoFrameAcceptsWebp(selectedModel))
      added.push({ name:slot,file:accepted,url:'' })
    }
    const proposed = isMedia ? { ...existing, media: [...existing.media, ...added] } : { ...existing, images: [...existing.images, ...added] }
    const error=validateVideoReferences(proposed,caps.references)
    if (error && error !== 'referencesRequired') throw new Error(error)
    if (version !== imagePreparationVersion || !isCurrentSession(session) || selectedModel !== model.value || selectedGroup !== modelGroupId.value || referenceMode !== klingReferences.value.mode) return false
    if (replace && ['input','tail_image'].includes(kind)) removeKlingReference(kind)
    if (!isMedia) for (const entry of added) entry.url=URL.createObjectURL(entry.file!)
    const target = isMedia ? 'media' : referenceMode === 'frames' ? 'frames' : 'images'
    klingReferences.value[target].push(...added)
    mode.value='i2v'
    return true
  } catch(error) {
    if (version === imagePreparationVersion && isCurrentSession(session)) appStore().showError(t(`videoStudio.${error instanceof VideoFrameError ? error.reason : error instanceof Error ? error.message : 'imageFormatError'}`,{ min:error instanceof VideoFrameError ? error.min : 0 }))
    return false
  } finally { if (version === imagePreparationVersion) preparingFirstFrame.value=false }
}


// ===== 任务与历史 =====
export const tasks = ref<VideoTask[]>([])
export const generating = ref(false)
export const activeVideoTaskCount = computed(() =>
  tasks.value.reduce((sum, tk) => sum + (!tk.archived && (tk.status === 'pending' || tk.status === 'processing')
    ? (tk.upstreamDone ? 1 : tk.requestedOutputs ?? 1) : 0), 0)
)
let pendingBatchCount = 0
export const history = ref<VideoHistoryItem[]>([])
export const historySearch = ref('')
export const storageUsed = ref(0)
export const storageQuota = ref(0)
let sessionEpoch = 0
const objectUrlCache = new Map<number, string>()

function appStore() {
  return useAppStore()
}
interface StudioSession { owner?: string; sessionEpoch?: number }

function currentSession(): StudioSession {
  return { owner: sessionOwnerKey(), sessionEpoch }
}

function isCurrentSession(session: StudioSession): boolean {
  return session.sessionEpoch === sessionEpoch && session.owner === sessionOwnerKey()
}

function sessionAuthHeader(session: StudioSession): { Authorization: string } {
  if (!isCurrentSession(session)) throw new StudioSessionChangedError()
  return { Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}` }
}
function api(path: string) {
  return `${window.location.origin}${path}`
}

export const filteredHistory = computed(() => {
  const kw = historySearch.value.trim().toLowerCase()
  if (!kw) return history.value
  return history.value.filter(it => it.prompt.toLowerCase().includes(kw) || it.model.toLowerCase().includes(kw))
})
export const starredItems = computed(() => history.value.filter(it => it.starred))
export const storagePercent = computed(() => (storageQuota.value > 0 ? Math.min(100, (storageUsed.value / storageQuota.value) * 100) : 0))
export function fmtMB(n: number): string {
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

// ===== 模型列表 =====
export function retryInit() {
  initError.value = ''
  void loadModels()
}
export async function loadModels() {
  const session = currentSession()
  modelsReady.value = false
  initError.value = ''
  try {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 15000)
    const res = await fetch(api('/api/v1/video-studio/models'), {
      headers: sessionAuthHeader(session),
      signal: controller.signal
    })
    window.clearTimeout(timer)
    const body = await res.json().catch(() => null) as { message?: string; error?: { message?: string }; data?: VideoModelOption[] } | null
    if (!isCurrentSession(session)) return
    if (!res.ok) {
      throw new Error(catalogFailure(res.status, body))
    }
    if (!Array.isArray(body?.data)) throw new Error(t('imageStudio.modelListUnavailable'))
    const options = body.data.filter(o => o && o.id && VIDEO_MODEL_PATTERN.test(o.id) && !/image/i.test(o.id) && !isGrokImageModel(o.id))
    if (!options.length) throw new Error(t('videoStudio.noModels'))
    models.value = options
    // A draft may refer to a group whose price or availability changed.
    // Preserve its selection until the user explicitly picks a replacement.
    if (modelGroupId.value == null) {
      if (!models.value.some(o => o.id === model.value)) model.value = models.value[0].id
      modelGroupId.value = models.value.find(o => o.id === model.value)?.group_id ?? null
    }
    modelsReady.value = true
  } catch (err: unknown) {
    if (!isCurrentSession(session)) return
    const msg = err instanceof DOMException && err.name === 'AbortError'
      ? t('imageStudio.timeout')
      : (err instanceof Error ? err.message : t('videoStudio.initFailed'))
    models.value = []
    initError.value = msg
  }
}

// The generation endpoint accepts one first frame. Never silently discard extras.
const MAX_REF_IMAGES = 1
export const preparingFirstFrame = ref(false)
let imagePreparationVersion = 0
export function selectedVideoCapabilities() {
  const option = models.value.find(o => o.id === model.value && (modelGroupId.value == null || o.group_id === modelGroupId.value))
  if (motionActive.value) return videoCapabilities(model.value, 'motion', option?.capabilities)
  return videoCapabilities(model.value, mode.value === 'i2v' && hasKlingReferenceControls() && klingReferences.value.mode === 'reference' ? 'reference' : mode.value, option?.capabilities)
}
export async function addRefImages(incoming: File[], replace = false) {
  if (motionActive.value) return false
  if (hasKlingReferenceControls()) return addKlingReferenceFiles(incoming, klingReferences.value.mode === 'reference' ? 'image' : 'input', replace)
  const file = incoming.find(f => f.type.startsWith('image/'))
  if (!file) return false
  if (!replace && refImages.value.length >= MAX_REF_IMAGES) { appStore().showError(t('videoStudio.maxRefImages')); return false }
  const version = ++imagePreparationVersion, session = currentSession()
  preparingFirstFrame.value = true
  try {
    const option = models.value.find(o => o.id === model.value && (modelGroupId.value == null || o.group_id === modelGroupId.value))
    const accepted = await prepareVideoFirstFrame(file, videoCapabilities(model.value, 'i2v', option?.capabilities), videoFrameAcceptsWebp(model.value))
    if (version !== imagePreparationVersion || !isCurrentSession(session)) return false
    refImages.value.forEach(item => URL.revokeObjectURL(item.url))
    refImages.value = [{ file: accepted, url: URL.createObjectURL(accepted) }]
    mode.value = 'i2v'
    if (incoming.length > 1) appStore().showError(t('videoStudio.maxRefImages'))
    return true
  } catch (error) {
    if (version === imagePreparationVersion && isCurrentSession(session)) appStore().showError(t(`videoStudio.${error instanceof VideoFrameError ? error.reason : 'imageFormatError'}`, { min: error instanceof VideoFrameError ? error.min : 0 }))
    return false
  } finally { if (version === imagePreparationVersion) preparingFirstFrame.value = false }
}

export function removeRefImage(index = 0) {
  imagePreparationVersion++
  preparingFirstFrame.value = false
  const item = refImages.value[index]
  if (!item) return
  URL.revokeObjectURL(item.url)
  refImages.value = refImages.value.filter((_, i) => i !== index)
  if (!refImages.value.length) mode.value = 't2v'
}

// ===== 提交 / 轮询 / 内容 =====
async function fileToDataUrl(file: File): Promise<string> {
  return await new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

function frameLimits(caps: VideoCapabilities, slot: string) {
  return slot === 'tail_image' ? { ...caps, image_min_aspect: undefined, image_max_aspect: undefined } : caps
}

async function submitTask(task: VideoTask): Promise<{ remoteId: string }> {
  if (task.motion) {
    const motion = task.motion
    return postVideoTask(task, {
      model: task.model, prompt: task.prompt, video_mode: 'motion', image_url: motion.image,
      ...(motion.source === 'library' ? { motion_id: motion.libraryId } : { video_url: motion.video }),
      character_orientation: motion.orientation, resolution: task.resolution || '720p', keep_original_sound: motion.keepSound
    })
  }
  if (task.upgradeFrom) {
    return postVideoTask(task, { model: task.model, draft_id: task.upgradeFrom, resolution: '1080p' })
  }
  const option = models.value.find(o => o.id === task.model && (task.groupId == null || o.group_id === task.groupId))
  const caps = task.flowSourceId ? option?.capabilities?.extend : videoCapabilities(task.model, task.references?.mode === 'reference' ? 'reference' : task.mode, option?.capabilities)
  if (!caps) throw new Error(t('videoStudio.flowUnavailable'))
  const selectedResolution = /^kling/i.test(task.model) ? task.klingSettings?.resolution || '' : task.resolution
  if (!caps.resolutions.includes(selectedResolution)) throw new Error(t('videoStudio.unsupportedResolution'))
  if (!videoDurationAllowed(task.seconds, caps)) throw new Error(t('videoStudio.invalidModelDuration'))
  const payload: Record<string, unknown> = {
    model: task.model,
    prompt: task.prompt,
    duration: task.seconds
  }
  if (task.requestedOutputs) payload.video_count = task.requestedOutputs
  if (task.flowSourceId) payload.source_task_id = task.flowSourceId
  if (/^kling/i.test(task.model)) {
    const settings = task.klingSettings || defaultKlingSettings()
    payload.resolution = settings.resolution || caps.default_resolution
    if (settings.hdr) payload.hdr = 'hdr'
    if (caps.modes.includes(settings.mode)) payload.mode = settings.mode
    if (caps.sound && settings.sound) payload.sound = settings.sound === 'on' && !videoAudioAllowed(caps,selectedResolution) ? 'off' : settings.sound
    if (caps.negative_prompt && settings.negativePrompt) payload.negative_prompt = settings.negativePrompt
    if (caps.cfg_scale && settings.cfgScale !== null) payload.cfg_scale = settings.cfgScale
  } else if (task.resolution) payload.resolution = task.resolution
  const ratio = videoAspectRatio(task.videoSize || 'auto', /^kling/i.test(task.model))
  // Kling text-to-video treats an omitted ratio as 16:9, so a supported auto is
  // sent. Image-to-video keeps the first frame's ratio when none is sent.
  if (caps.ratios.includes(ratio) && (ratio !== 'auto' || (/^kling/i.test(task.model) && task.mode !== 'i2v'))) payload.aspect_ratio = ratio
  if (task.references) {
    const error = validateVideoReferences(task.references,caps.references,task.klingSettings?.sound)
    if (error) throw new Error(t(`videoStudio.${error}`))
    if (task.references.mode === 'reference' && ratio === 'auto') payload.aspect_ratio = caps.ratios.includes('auto') && (task.references.images.length || task.references.media.some(item=>item.name.startsWith('video_'))) ? 'auto' : '16:9'
    if (caps.sound && (task.references.keepOriginalSound || caps.references?.disable_generated_audio_with_video && task.references.media.some(item=>item.name.startsWith('video_')))) payload.sound = 'off'
    payload.video_mode = task.references.mode
    payload.reference_images = await Promise.all(task.references.images.map(async item => ({ name:item.name, url:item.file ? await fileToDataUrl(await prepareVideoFirstFrame(item.file,frameLimits(caps,item.name),videoFrameAcceptsWebp(task.model))) : item.url })))
    payload.reference_media = task.references.media.map(item=>({ name:item.name,url:item.url }))
    if (caps.references?.keep_original_sound) payload.keep_original_sound=task.references.keepOriginalSound
    if (task.references.preferMultiShots !== undefined) payload.prefer_multi_shots=task.references.preferMultiShots
  }
  if (!task.references && task.mode === 'i2v' && task.refImage) {
    task.refImage = await prepareVideoFirstFrame(task.refImage, caps, videoFrameAcceptsWebp(task.model))
    payload.image = { url: await fileToDataUrl(task.refImage) }
  }
  return postVideoTask(task, payload)
}

async function postVideoTask(task: VideoTask, payload: Record<string, unknown>): Promise<{ remoteId: string }> {
  // 按模型所属分组路由:工作台密钥每分组一把,X 头让 relay 选对应密钥/分组
  const headers: Record<string, string> = { ...sessionAuthHeader(task), 'Content-Type': 'application/json', 'Idempotency-Key': task.submissionKey || '' }
  if (task.groupId && task.groupId > 0) headers['X-Video-Studio-Group'] = String(task.groupId)
  const controller = new AbortController()
  submissionControllers.set(task.taskId, controller)
  const timer = window.setTimeout(() => controller.abort(), 120000)
  try {
    const encoded = JSON.stringify(payload)
    if (new Blob([encoded]).size > 60 * 1024 * 1024) throw new Error(t('videoStudio.referenceRequestTooLarge'))
    task.submissionUnconfirmed = true
    // Persist the uncertainty flag before the paid request can leave the browser.
    // A reload must recover this key, even if no response was received.
    try { await taskPersister?.() } catch (error) { task.submissionUnconfirmed = false; throw error }
    if (!isCurrentSession(task)) throw new StudioSessionChangedError()
    if (stoppedTasks.has(task.taskId)) { task.submissionUnconfirmed = false; throw new Error(t('videoStudio.stoppedWaiting')) }
    const res = await fetch(api('/api/v1/video-studio/generations'), {
      method: 'POST',
      headers,
      body: encoded,
      signal: controller.signal
    })
    const body = await res.json().catch(() => null) as { error?: { message?: string }; message?: string; id?: string; request_id?: string; task_id?: string; billable_duration_seconds?: number; warnings?: string[] } | null
    if (!res.ok) {
      const kept = keptSubmissionId(body)
      if (kept) {
        task.submissionUnconfirmed = false
        appStore().showWarning(body?.error?.message || body?.message || t('videoStudio.submissionUnknown'))
        return { remoteId: kept }
      }
      if (res.status >= 400 && res.status < 500 && ![408,409,429].includes(res.status)) task.submissionUnconfirmed = false
      throw new Error(body?.error?.message || body?.message || t('videoStudio.submitFailed'))
    }
    // 网关/中转的响应 id 字段不统一:xAI 原生为 id,sub2api 链路为 request_id
    const remoteId = body?.id || body?.request_id || body?.task_id
    if (!remoteId) throw new Error(t('videoStudio.submitFailed'))
    task.submissionUnconfirmed = false
    if (/^kling/i.test(task.model) && body?.warnings?.length) task.billingNote = body.warnings.join(' · ')
    if (body?.billable_duration_seconds && (task.motion || task.references?.media.some(item => item.name.startsWith('video_')))) {
      task.billableDuration = body.billable_duration_seconds
      if (task.motion) task.seconds = body.billable_duration_seconds
      else if (!task.requestedOutputs) task.billingNote = t('videoStudio.referenceBillableDuration', { seconds: task.billableDuration })
    }
    return { remoteId }
  } finally {
    window.clearTimeout(timer)
    if (submissionControllers.get(task.taskId) === controller) submissionControllers.delete(task.taskId)
  }
}

interface TaskStatus {
  outputs?: { index: number; id?: string; expires_at?: number }[]
  warnings?: string[]
  can_extend?: boolean
  status?: string
  state?: string
  progress?: number
  error?: string | { message?: string }
  video?: { url?: string }
}

type DreaminaReceipt = TaskStatus & {
  id?: string
  price_estimate?: number
  relay?: { phase?: string; max_credits?: number }
}

function dreaminaURL(task: VideoTask, path: string) {
  if (!task.groupId || task.groupId <= 0) throw new Error(t('videoStudio.chooseModel'))
  const modelQuery = path === 'assets' ? '&model=' + encodeURIComponent(task.model) : ''
  return api(DREAMINA_PATH + '/' + path + '?group_id=' + task.groupId + modelQuery)
}

function dreaminaTaskPath(task: VideoTask) {
  return `tasks/${encodeURIComponent(task.remoteId)}`
}

function applyDreaminaReceipt(task: VideoTask, receipt: DreaminaReceipt) {
  const credits = receipt.relay?.max_credits
  if (typeof credits === 'number' && Number.isSafeInteger(credits) && credits >= 0) task.dreaminaQuoteCredits = credits
  const price = receipt.price_estimate
  if (typeof price === 'number' && Number.isFinite(price) && price >= 0) task.dreaminaPriceEstimate = price
}

async function dreaminaJSON<T extends Pick<TaskStatus, 'error'> & { message?: string }>(
  task: VideoTask, path: string, init?: RequestInit
) {
  const headers = { ...sessionAuthHeader(task), ...init?.headers }
  const response = await fetch(dreaminaURL(task, path), { ...init, headers })
  const body = await response.json().catch(() => null) as T | null
  if (path.startsWith('tasks/')) checkVideoAccess(response.status)
  if (response.ok && !body) throw new Error(t('videoStudio.invalidStatus'))
  if (!response.ok || !body)
    throw new Error((typeof body?.error === 'string' ? body.error : body?.error?.message) || body?.message || `HTTP ${response.status}`)
  return body
}

function dreaminaAssetKind(asset: VideoReferenceAsset): keyof typeof dreaminaMimeTypes {
  return asset.name.startsWith('video_') ? 'video' : asset.name.startsWith('audio_') ? 'audio' : 'image'
}

async function prepareDreaminaQuote(task: VideoTask) {
  const refs = task.references
  const assets = refs?.mode === 'frames'
    ? [...refs.images].sort((a, b) => Number(a.name !== 'input') - Number(b.name !== 'input'))
    : [...(refs?.images || []), ...(refs?.media || [])]
  const controller = new AbortController()
  submissionControllers.set(task.taskId, controller)
  try {
    task.dreaminaAssetIds ||= []
    for (const [index, asset] of assets.entries()) {
      if (task.dreaminaAssetIds[index]) continue
      const kind = dreaminaAssetKind(asset)
      if (!asset.file || !validDreaminaAsset(asset.file, kind)) throw new Error(t('videoStudio.dreaminaReferenceError'))
      const timeout = window.setTimeout(() => controller.abort(), DREAMINA_REQUEST_TIMEOUT_MS)
      try {
        const body = await dreaminaJSON<{ id?: string; mediaType?: string; error?: TaskStatus['error'] }>(task, 'assets', {
          method: 'POST',
          headers: { 'Content-Type': asset.file.type },
          body: asset.file,
          signal: controller.signal
        })
        if (!body.id || body.mediaType !== kind) throw new Error(t('videoStudio.dreaminaReferenceError'))
        task.dreaminaAssetIds.push(body.id)
        await taskPersister?.()
      } finally { window.clearTimeout(timeout) }
    }
    const ratio = videoAspectRatio(task.videoSize || 'auto', true)
    const payload = {
      model: task.model,
      mode: refs?.mode === 'frames' ? 'first_last_frame' : refs ? 'm2v' : 't2v',
      content: [{ type: 'text', text: task.prompt }],
      duration: task.seconds,
      resolution: task.resolution,
      ...(refs?.mode === 'frames' ? {} : { ratio: ratio === 'auto' ? '16:9' : ratio }),
      ...(assets.length ? { references: assets.map((asset, index) => ({ id: task.dreaminaAssetIds?.[index], mediaType: dreaminaAssetKind(asset) })) } : {})
    }
    const timeout = window.setTimeout(() => controller.abort(), DREAMINA_REQUEST_TIMEOUT_MS)
    try {
      const body = await dreaminaJSON<DreaminaReceipt>(task, 'quotes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Idempotency-Key': task.submissionKey || '' },
        body: JSON.stringify(payload),
        signal: controller.signal
      })
      if (!body.id) throw new Error(t('videoStudio.submitFailed'))
      task.remoteId = body.id
      applyDreaminaReceipt(task, body)
      await taskPersister?.()
      return body
    } finally { window.clearTimeout(timeout) }
  } finally {
    if (submissionControllers.get(task.taskId) === controller) submissionControllers.delete(task.taskId)
  }
}

export async function approveDreaminaVideo(taskId: number) {
  const task = tasks.value.find(row => row.taskId === taskId)
  if (!task || task.provider !== 'dreamina' || task.status !== 'awaiting_approval' || !task.remoteId ||
      task.dreaminaQuoteCredits === undefined || task.dreaminaPriceEstimate === undefined || runningTasks.has(taskId)) return
  task.owner ||= sessionOwnerKey()
  task.sessionEpoch ??= sessionEpoch
  if (!isCurrentSession(task)) return
  const approvedCredits = task.dreaminaQuoteCredits
  runningTasks.add(taskId)
  task.status = 'processing'
  task.error = undefined
  const controller = new AbortController()
  submissionControllers.set(taskId, controller)
  const timeout = window.setTimeout(() => controller.abort(), DREAMINA_REQUEST_TIMEOUT_MS)
  try {
    await taskPersister?.()
    const receipt = await dreaminaJSON<DreaminaReceipt>(task, `quotes/${encodeURIComponent(task.remoteId)}/approve`, {
      method: 'POST', signal: controller.signal, headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ approved_credit_ceiling: approvedCredits })
    })
    applyDreaminaReceipt(task, receipt)
  } catch (error) {
    // Check the original task if we lose the approval reply.
    if (isCurrentSession(task)) task.error = errText(error)
  } finally {
    window.clearTimeout(timeout)
    submissionControllers.delete(taskId)
    runningTasks.delete(taskId)
  }
  if (!isCurrentSession(task) || !tasks.value.some(row => row.taskId === taskId)) return
  if (stoppedTasks.delete(taskId)) {
    task.status = 'failed'
    task.error = t('videoStudio.stoppedWaiting')
    return
  }
  await runTask(task)
}

class VideoAccessError extends Error {}

function checkVideoAccess(status: number) {
  if (status === 401) throw new VideoAccessError(t('videoStudio.sessionExpired'))
  if (status === 403) throw new VideoAccessError(t('videoStudio.taskForbidden'))
  if (status === 404 || status === 410) throw new VideoAccessError(t('videoStudio.taskMissing'))
}

function taskPhase(st: TaskStatus): 'pending' | 'processing' | 'done' | 'failed' {
  const phase = videoPhase(st.status || st.state)
  if (!phase || (st.error && phase !== 'failed' && st.status !== 'submission_unknown' && st.state !== 'submission_unknown')) {
    throw new Error(t('videoStudio.invalidStatus'))
  }
  return phase
}

function taskGroupHeaders(task: VideoTask): Record<string, string> {
  // 多视频分组:状态/内容查询必须回到创建时的分组密钥,否则归属绑定解析失败
  return task.groupId && task.groupId > 0 ? { 'X-Video-Studio-Group': String(task.groupId) } : {}
}

async function pollTask(task: VideoTask): Promise<{ phase: VideoTask['status']; statusRaw: TaskStatus }> {
  const controller = new AbortController()
  pollControllers.set(task.taskId, controller)
  const timer = window.setTimeout(() => controller.abort(), 30000)
  try {
    if (task.provider === 'dreamina') {
      const body = await dreaminaJSON<DreaminaReceipt>(task, dreaminaTaskPath(task), { signal: controller.signal })
      applyDreaminaReceipt(task, body)
      return { phase: body.relay?.phase === 'awaiting_approval' ? 'awaiting_approval' : taskPhase(body), statusRaw: body }
    }
    const res = await fetch(api(`/api/v1/video-studio/tasks/${encodeURIComponent(task.remoteId)}`), {
      headers: { ...sessionAuthHeader(task), ...taskGroupHeaders(task) }, signal: controller.signal,
    })
    const body = await res.json().catch(() => null) as (TaskStatus & { message?: string }) | null
    checkVideoAccess(res.status)
    if (!res.ok) throw new Error(typeof body?.error === 'string' ? body.error : body?.error?.message || body?.message || `HTTP ${res.status}`)
    if (!body) throw new Error(t('videoStudio.invalidStatus'))
    return { phase: taskPhase(body), statusRaw: body }
  } finally { window.clearTimeout(timer); pollControllers.delete(task.taskId) }

}

async function fetchVideoBlob(task: VideoTask): Promise<Blob> {
  // 大视频(15s/1080p 可达数十 MB)经网关转发较慢:单次 10 分钟,失败自动重试 3 次
  let lastErr: unknown = new Error(t('videoStudio.contentFailed'))
  task.dreaminaContentUnavailable = false
  for (let attempt = 0; attempt < 3; attempt++) {
    if (!isCurrentSession(task)) throw new StudioSessionChangedError()
    if (attempt > 0) await new Promise(r => setTimeout(r, attempt * 10000))
    if (!isCurrentSession(task)) throw new StudioSessionChangedError()
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 600000)
    try {
      const url = task.provider === 'dreamina'
        ? dreaminaURL(task, `${dreaminaTaskPath(task)}/content`)
        : api(`/api/v1/video-studio/tasks/${encodeURIComponent(task.remoteId)}/content${task.outputIndex == null ? '' : `?index=${task.outputIndex}`}`)
      const res = await fetch(url, {
        headers: { ...sessionAuthHeader(task), ...taskGroupHeaders(task) },
        signal: controller.signal
      })
      if (!res.ok) {
        if (task.provider === 'dreamina' && (res.status === 404 || res.status === 501)) {
          task.dreaminaContentUnavailable = true
          throw new Error(t('videoStudio.dreaminaContentUnavailable'))
        }
        checkVideoAccess(res.status)
        const body = await res.json().catch(() => null) as { error?: { message?: string }; message?: string } | null
        throw new Error(body?.error?.message || body?.message || t('videoStudio.contentFailed'))
      }
      if (res.status === 206 || Number(res.headers?.get('Content-Length')) > maxVideoBytes) {
        await res.body?.cancel().catch(() => undefined)
        throw new VideoAccessError(t('videoStudio.invalidContent'))
      }
      const blob = await verifiedVideo(await res.blob(), res.headers)
      if (!blob) throw new VideoAccessError(t('videoStudio.invalidContent'))
      return blob
    } catch (err) {
      if (!isCurrentSession(task)) throw new StudioSessionChangedError()
      if (task.dreaminaContentUnavailable || err instanceof VideoAccessError) throw err
      lastErr = err instanceof DOMException && err.name === 'AbortError'
        ? new Error(t('videoStudio.downloadTimeout'))
        : err
    } finally {
      window.clearTimeout(timer)
    }
  }
  throw lastErr
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : t('videoStudio.submitFailed')
}

// 手动停止等待的任务:runTask 轮询中检测到即退出
const stoppedTasks = new Set<number>()
const pollControllers = new Map<number, AbortController>()
const submissionControllers = new Map<number, AbortController>()
const runningTasks = new Set<number>()
let taskPersister: (() => Promise<unknown> | undefined) | undefined
export function registerVideoTaskPersistence(persist: typeof taskPersister) { taskPersister = persist }
interface SubmissionReceipt {
  id?: string
  request_id?: string
  task_id?: string
  billable_duration_seconds?: number
  error?: string | { message?: string }
  message?: string
}

function submissionMessage(body: SubmissionReceipt | null, fallback: string): string {
  return (typeof body?.error === 'string' ? body.error : body?.error?.message) || body?.message || fallback
}

/**
 * The studio id of a Kling task that an error response still names in
 * error.data. An accepted task is already billed and an unknown one is billed
 * once polling sees it succeed, so either is polled and never resubmitted.
 */
function keptSubmissionId(body: unknown): string | undefined {
  const data = (body as { error?: { data?: { id?: unknown; submission_state?: unknown } } } | null)?.error?.data
  if (typeof data?.id !== 'string' || !data.id) return undefined
  return data.submission_state === 'accepted' || data.submission_state === 'submission_unknown' ? data.id : undefined
}

/** Wait only for the original receipt. This path never creates another job. */
export async function recoverVideoSubmission(task: VideoTask) {
  if (!task.submissionKey) throw new Error(t('videoStudio.submissionUnknown'))
  const controller = new AbortController()
  submissionControllers.set(task.taskId, controller)
  const deadline = Date.now() + SUBMISSION_RECOVERY_TIMEOUT_MS
  const recoveryTimer = window.setTimeout(() => controller.abort(), SUBMISSION_RECOVERY_TIMEOUT_MS)
  let lastError: Error | undefined
  let attempt = 0
  task.submissionRecovering = true
  const assertCurrent = () => {
    if (!isCurrentSession(task)) throw new StudioSessionChangedError()
    if (stoppedTasks.has(task.taskId)) throw new Error(t('videoStudio.stoppedWaiting'))
    if (controller.signal.aborted) throw lastError || new Error(t('videoStudio.submissionUnknown'))
  }
  try {
    while (Date.now() < deadline) {
      assertCurrent()
      const requestController = new AbortController()
      const abortRequest = () => requestController.abort()
      controller.signal.addEventListener('abort', abortRequest, { once: true })
      const timer = window.setTimeout(() => requestController.abort(), Math.min(SUBMISSION_RECEIPT_TIMEOUT_MS, deadline - Date.now()))
      let terminal = false
      try {
        const res = await fetch(api(`/api/v1/video-studio/submissions/${encodeURIComponent(task.submissionKey)}`), { headers: sessionAuthHeader(task), signal: requestController.signal })
        const body = await res.json().catch(() => null) as SubmissionReceipt | null
        assertCurrent()
        const kept = res.ok ? undefined : keptSubmissionId(body)
        const id = kept || (res.ok ? body?.id || body?.request_id || body?.task_id : undefined)
        if (id) {
          task.remoteId = id
          task.submissionUnconfirmed = false
          task.submissionRecovering = false
          task.error = undefined
          tasks.value = [...tasks.value]
          if (kept) appStore().showWarning(submissionMessage(body, t('videoStudio.submissionUnknown')))
          if (body?.billable_duration_seconds) task.billableDuration = body.billable_duration_seconds
          // Keep the known task ID durable before starting status/content calls.
          await Promise.resolve(taskPersister?.()).catch(() => {
            if (isCurrentSession(task)) appStore().showError(t('videoStudio.saveFailed'))
          })
          return
        }
        lastError = new Error(submissionMessage(body, t('videoStudio.submissionUnknown')))
        // A replayed error is the saved final HTTP result, not a temporary
        // receipt lookup failure. Keep 5xx uncertain and preserve its detail.
        const replayed = res.headers?.get('X-Idempotency-Replayed') === 'true'
        terminal = replayed || (!res.ok && res.status >= 400 && res.status < 500 && ![404, 408, 409, 429].includes(res.status))
        if (replayed && res.status >= 400 && res.status < 500 && ![408, 409, 429].includes(res.status)) task.submissionUnconfirmed = false
      } catch (error) {
        if (error instanceof StudioSessionChangedError) throw error
        lastError = error instanceof Error ? error : new Error(errText(error))
      } finally {
        window.clearTimeout(timer)
        controller.signal.removeEventListener('abort', abortRequest)
      }
      assertCurrent()
      if (terminal) throw lastError
      const delay = Math.min(15000, 5000 * ++attempt, deadline - Date.now())
      await new Promise<void>((resolve, reject) => {
        const finish = () => { controller.signal.removeEventListener('abort', abort); resolve() }
        const timer = window.setTimeout(finish, Math.max(0, delay))
        const abort = () => { window.clearTimeout(timer); controller.signal.removeEventListener('abort', abort); reject(lastError || new Error(t('videoStudio.submissionUnknown'))) }
        controller.signal.addEventListener('abort', abort, { once: true })
        if (controller.signal.aborted) abort()
      })
    }
    throw lastError || new Error(t('videoStudio.submissionUnknown'))
  } finally {
    window.clearTimeout(recoveryTimer)
    if (submissionControllers.get(task.taskId) === controller) submissionControllers.delete(task.taskId)
    task.submissionRecovering = false
  }
}

// runTask:提交 + 轮询 + 取内容 + 入库。独立 async,不阻塞批量循环。
async function runTask(task: VideoTask) {
  if (runningTasks.has(task.taskId)) return
  runningTasks.add(task.taskId)
  let pollErrors = 0
  try {
    let pollImmediately = Boolean(task.remoteId)
    if (!task.remoteId && task.submissionUnconfirmed && task.provider !== 'dreamina') {
      await recoverVideoSubmission(task)
      pollImmediately = Boolean(task.remoteId)
    }
    if (!isCurrentSession(task)) return
    if (!task.remoteId) {
      task.submissionKey ||= videoSubmissionKey()
      await taskPersister?.()
      if (!isCurrentSession(task)) return
      if (task.provider === 'dreamina') {
        const quote = await prepareDreaminaQuote(task)
        if (!isCurrentSession(task)) return
        if (quote.relay?.phase === 'awaiting_approval') {
          task.status = 'awaiting_approval'
          task.error = undefined
          return
        }
        pollImmediately = true
      } else {
        try {
          const submitted = await submitTask(task)
          if (!isCurrentSession(task)) return
          task.remoteId = submitted.remoteId
          await Promise.resolve(taskPersister?.()).catch(() => {
            if (isCurrentSession(task)) appStore().showError(t('videoStudio.saveFailed'))
          })
        } catch (error) {
          if (!isCurrentSession(task)) return
          if (!task.submissionUnconfirmed || stoppedTasks.has(task.taskId)) throw error
          // The acknowledgement may arrive after the browser/CDN gave up. Use
          // its existing idempotency key instead of posting another generation.
          task.error = errText(error)
          await recoverVideoSubmission(task)
          pollImmediately = true
        }
        if (!isCurrentSession(task)) return
        task.error = undefined
        tasks.value = [...tasks.value]
      }
    }
    const deadline = Date.now() + (isKling45(task.model) ? 24 * 60 * 60 * 1000 : POLL_TIMEOUT_MS)
    for (;;) {
      if (!isCurrentSession(task)) return
      if (stoppedTasks.has(task.taskId)) throw new Error(t('videoStudio.stoppedWaiting'))
      if (Date.now() > deadline) throw new Error(t('videoStudio.pollTimeout'))
      const age = Date.now() - task.submittedAt
      const interval = isKling45(task.model) && age > 120000 ? (age > 3600000 ? 300000 : 60000) : POLL_INTERVAL_MS
      if (!pollImmediately) await new Promise(r => setTimeout(r, Math.max(interval, Math.min(30000, POLL_INTERVAL_MS * 2 ** pollErrors))))
      pollImmediately = false
      if (!isCurrentSession(task)) return
      if (stoppedTasks.has(task.taskId)) throw new Error(t('videoStudio.stoppedWaiting'))
      let phase: VideoTask['status']
      let statusRaw: TaskStatus
      try {
        const polled = await pollTask(task)
        if (!isCurrentSession(task)) return
        if (stoppedTasks.has(task.taskId)) throw new Error(t('videoStudio.stoppedWaiting'))
        phase = polled.phase
        statusRaw = polled.statusRaw
        pollErrors = 0
      } catch (pollErr) {
        if (!isCurrentSession(task)) return
        // 网络抖动容错:连续多次失败才判死
        pollErrors++
        if (pollErr instanceof VideoAccessError || pollErrors >= MAX_POLL_ERRORS) throw pollErr
        continue
      }
      if (statusRaw.status === 'submission_unknown' || statusRaw.state === 'submission_unknown') {
        task.submissionUnconfirmed = true
        const raw = statusRaw.error
        throw new Error(typeof raw === 'string' ? raw : raw?.message || t('videoStudio.submissionUnknown'))
      }
      task.submissionUnconfirmed = false
      if (phase === 'awaiting_approval') {
        task.status = phase
        return
      }
      if (task.provider === 'dreamina') task.error = undefined
      if (phase === 'done') {
        // 视频已生成并计费:下载失败只影响取片,不把上游任务整个判死
        task.upstreamDone = true
        const delivered = isKling45(task.model) || task.requestedOutputs ? klingOutputs(task, statusRaw) : [task]
        if (task.provider === 'flow') task.canExtend = statusRaw.can_extend === true
        tasks.value = [...tasks.value]
        await Promise.resolve(taskPersister?.()).catch(() => {
          if (isCurrentSession(task)) appStore().showError(t('videoStudio.saveFailed'))
        })
        await Promise.all(delivered.map(finishDownload))
        return
      }
      if (phase === 'failed') {
        task.upstreamFailed = true
        task.failureKind = 'upstream'
        const raw = statusRaw.error
        task.error = typeof raw === 'string' ? raw : (raw?.message || t('videoStudio.generateFailed'))
        task.status = 'failed'
        tasks.value = [...tasks.value]
        return
      }
      task.status = phase
      tasks.value = [...tasks.value]
    }
  } catch (e) {
    if (!isCurrentSession(task)) return
    task.status = 'failed'
    task.failureKind = task.remoteId ? 'polling' : 'submission'
    const detail = stoppedTasks.has(task.taskId) ? t('videoStudio.stoppedWaiting') : errText(e)
    // Temporary receipt errors must not hide the original upstream response.
    const details = task.submissionUnconfirmed
      ? [task.error, detail, t('videoStudio.submissionUnknown')]
      : [detail]
    task.error = [...new Set(details.flatMap(value => value?.split('\n') || []).filter(Boolean))].join('\n')
    tasks.value = [...tasks.value]
  } finally {
    stoppedTasks.delete(task.taskId)
    runningTasks.delete(task.taskId)
  }
}

/** 手动停止等待:轮询循环在 5 秒内退出并把任务标记为失败 */
export function stopWaiting(taskId: number) {
  const task = tasks.value.find(tk => tk.taskId === taskId)
  if (!task || (task.status !== 'pending' && task.status !== 'processing')) return
  stoppedTasks.add(taskId)
  pollControllers.get(taskId)?.abort()
  submissionControllers.get(taskId)?.abort()
  pruneStoppedTasks()
}

/** 修剪 stoppedTasks 中已不在任务列表里的 id,防长期驻留泄漏 */
function pruneStoppedTasks() {
  if (stoppedTasks.size < 64) return
  const alive = new Set(tasks.value.map(tk => tk.taskId))
  for (const id of stoppedTasks) {
    if (!alive.has(id)) stoppedTasks.delete(id)
  }
}

export function cancelPending() {
  // 前端标记取消:仅停止后续轮询提示;已提交的上游任务无法撤销,完成后照常入库
  tasks.value.forEach(tk => {
    if (tk.status === 'pending') {
      tk.status = 'failed'
      tk.error = t('videoStudio.cancelled')
    }
  })
  tasks.value = [...tasks.value]
}

// A single paid submission can yield several independently downloadable drafts.
// Persist all output identities before downloading so recovery only retries GETs.
function klingOutputs(task: VideoTask, status: TaskStatus) {
  if (status.warnings?.length) task.billingNote = status.warnings.join(' · ')
  const outputs = status.outputs?.slice(0, task.requestedOutputs ?? 1)
  if (!outputs?.length) return [task]
  const perOutput = task.billableDuration && task.requestedOutputs ? task.billableDuration / task.requestedOutputs : task.billableDuration
  const delivered = outputs.map((output, index) => {
    const row = index === 0 ? task : reactive<VideoTask>({
      ...task, taskId: Number.parseInt(studioId().replace(/-/g, '').slice(0, 13), 16),
      submittedAt: task.submittedAt + index, submissionKey: undefined, requestedOutputs: undefined
    })
    row.billableDuration = perOutput
    row.outputIndex = index
    row.draftId = row.resolution === '480p' && output.expires_at ? output.id : undefined
    row.draftExpiresAt = row.draftId ? output.expires_at : undefined
    return row
  })
  tasks.value = [...delivered.slice(1), ...tasks.value]
  return delivered
}

export function klingUpgradePrice(source: VideoTask, now: number) {
  if (!isKling45(source.model) || source.resolution !== '480p' || !source.draftId ||
      !source.draftExpiresAt || source.draftExpiresAt <= now || !source.groupId ||
      source.status !== 'done' || source.assetDeleted || source.archived) return
  const option = models.value.find(o => o.id === source.model && o.group_id === source.groupId)
  const price = option?.unit_prices?.['1080p']
  if (price != null && Number.isFinite(price) && price >= 0) return price
}

export function upgradeKlingDraft(source: VideoTask, quotedPrice: number) {
  const price = klingUpgradePrice(source, Date.now())
  if (price == null || price !== quotedPrice || !tasks.value.some(row => row.taskId === source.taskId && row.draftId === source.draftId) ||
      tasks.value.some(row => row.upgradeFrom === source.draftId && row.groupId === source.groupId && !row.upstreamFailed)) {
    appStore().showError(t('videoStudio.draftUnavailable'))
    return false
  }
  if (activeVideoTaskCount.value >= MAX_CONCURRENT_VIDEO_TASKS) {
    appStore().showError(t('videoStudio.concurrencyLimit', { max: MAX_CONCURRENT_VIDEO_TASKS }))
    return false
  }
  const task = reactive<VideoTask>({
    taskId: Number.parseInt(studioId().replace(/-/g, '').slice(0, 13), 16),
    remoteId: '', submissionKey: videoSubmissionKey(), status: 'pending', upgradeFrom: source.draftId,
    model: source.model, groupId: source.groupId, videoSize: source.videoSize, resolution: '1080p',
    unitPrice: price, prompt: source.prompt, seconds: source.seconds, mode: 't2v',
    klingSettings: { ...defaultKlingSettings(), resolution: '1080p' },
    submittedAt: Date.now(), ...currentSession(), conversationId: source.conversationId
  })
  tasks.value = [task, ...tasks.value]
  void runTask(task)
  return true
}

export function flowExtensionOptions(task: VideoTask) {
  if (task.provider !== 'flow' || !task.canExtend || !task.remoteId || task.status !== 'done' ||
      Date.now() - task.submittedAt >= 86400000) return
  const option = models.value.find(o => o.platform === 'flow' && o.id === task.model && o.group_id === task.groupId)
  const caps = option?.capabilities?.extend
  const price = option?.unit_prices?.[task.resolution]
  if (caps && price != null && caps.resolutions.includes(task.resolution)) return { caps, price }
}

export function extendFlow(source: VideoTask, text: string, duration: number) {
  const option = flowExtensionOptions(source)
  if (!option || !option.caps.durations.includes(duration) || !text.trim() || text.trim().length > option.caps.prompt_max) {
    appStore().showError(t('videoStudio.flowUnavailable'))
    return false
  }
  if (activeVideoTaskCount.value >= MAX_CONCURRENT_VIDEO_TASKS) {
    appStore().showError(t('videoStudio.concurrencyLimit', { max: MAX_CONCURRENT_VIDEO_TASKS }))
    return false
  }
  const task = reactive<VideoTask>({
    taskId: Number.parseInt(studioId().replace(/-/g, '').slice(0, 13), 16),
    remoteId: '', submissionKey: videoSubmissionKey(), status: 'pending', provider: 'flow',
    flowSourceId: source.remoteId, model: source.model, groupId: source.groupId, videoSize: source.videoSize,
    resolution: source.resolution, unitPrice: option.price, prompt: text.trim(), seconds: duration,
    mode: 't2v', submittedAt: Date.now(), owner: sessionOwnerKey(), sessionEpoch,
    conversationId: source.conversationId
  })
  tasks.value = [task, ...tasks.value]
  void runTask(task)
  return true
}

export function submitBatch(conversationId?: string, overrideQuantity?: number): VideoTask[] {
  if (initError.value || preparingFirstFrame.value) return []
  const caps = selectedVideoCapabilities()
  // Some image-to-video models animate the first frame without a prompt.
  if (!prompt.value.trim() && !(mode.value === 'i2v' && caps.prompt_optional)) return []
  if (!videoDurationAllowed(seconds.value, caps)) {
    appStore().showError(t('videoStudio.invalidModelDuration'))
    return []
  }
  if (motionActive.value && !motionReady()) { appStore().showError(t('videoStudio.motionRequired')); return [] }
  const n = motionActive.value ? 1 : overrideQuantity ?? quantity.value
  if (!validVideoQuantity(n) || (usesDreaminaVideo.value && n !== 1)) {
    appStore().showError(t('videoStudio.outputHint'))
    return []
  }
  if (activeVideoTaskCount.value + n > MAX_CONCURRENT_VIDEO_TASKS) {
    appStore().showError(t('videoStudio.concurrencyLimit', { max: MAX_CONCURRENT_VIDEO_TASKS }))
    return []
  }
  if (!caps.resolutions.includes(/^kling/i.test(model.value) ? klingSettings.value.resolution : resolution.value)) {
    appStore().showError(t('videoStudio.unsupportedResolution'))
    return []
  }
  const selectedOption = models.value.find(o => o.id === model.value && o.group_id === modelGroupId.value)
    || (modelGroupId.value == null ? models.value.find(o => o.id === model.value) : undefined)
  if (modelGroupId.value != null && !selectedOption) { appStore().showError(t('videoStudio.chooseModel')); return [] }
  if (Array.from(prompt.value.trim()).length > caps.prompt_max) { appStore().showError(t('videoStudio.promptTooLong',{ max: caps.prompt_max })); return [] }
  const references = !motionActive.value && mode.value === 'i2v' && hasKlingReferenceControls() ? activeKlingReferences() : undefined
  if (references) {
    const error=selectedReferenceError(references,caps)
    if (error) { appStore().showError(t(`videoStudio.${error}`)); return [] }
  }
  const promptText = prompt.value.trim()
  const batch = /^kling/i.test(model.value) && n > 1 && n <= (caps.max_outputs ?? 1)
  let submissionKeys: string[]
  try { submissionKeys = Array.from({ length: batch ? 1 : n }, videoSubmissionKey) }
  catch (error) { appStore().showError(errText(error)); return [] }
  const created: VideoTask[] = []
  const owner = sessionOwnerKey()
  const batchEpoch = sessionEpoch
  const refImage = !motionActive.value && mode.value === 'i2v' ? refImages.value[0]?.file : undefined
  const effResolution = (/^kling/i.test(model.value) ? klingSettings.value.resolution : resolution.value) || caps.default_resolution
  const isProMode = selectedOption?.platform === 'kling' && caps.modes.includes(klingSettings.value.mode) && klingSettings.value.mode === 'pro'
  const rawPriceTable = isProMode ? selectedOption?.pro_unit_prices : selectedOption?.unit_prices
  const rawUnitPrice = rawPriceTable?.[effResolution]
  const snapshotUnitPrice = typeof rawUnitPrice === 'number' && Number.isFinite(rawUnitPrice) && rawUnitPrice >= 0 ? rawUnitPrice : undefined
  if (selectedOption?.platform === 'flow' && snapshotUnitPrice == null) {
    appStore().showError(t('videoStudio.flowUnavailable'))
    return []
  }
  for (let i = 0; i < submissionKeys.length; i++) {
    const task = reactive<VideoTask>({
      motion: motionActive.value ? { ...motionDraft.value } : undefined,
      requestedOutputs: batch ? n : undefined,
      taskId: Number.parseInt(studioId().replace(/-/g, '').slice(0, 13), 16),
      remoteId: '',
      submissionKey: submissionKeys[i],
      status: 'pending',
      unitPrice: snapshotUnitPrice,
      prompt: promptText,
      model: model.value,
      provider: selectedOption?.provider,
      seconds: seconds.value,
      resolution: /^kling/i.test(model.value) ? klingSettings.value.resolution : resolution.value,
      klingSettings: /^kling/i.test(model.value) ? {
        ...(caps.hdr && klingSettings.value.hdr && ['1080p', '4k'].includes(effResolution) ? { hdr: true } : {}),
        mode: caps.modes.includes(klingSettings.value.mode) ? klingSettings.value.mode : 'std',
        resolution: klingSettings.value.resolution,
        sound: caps.sound ? klingSettings.value.sound : '',
        negativePrompt: caps.negative_prompt ? klingSettings.value.negativePrompt : '',
        cfgScale: caps.cfg_scale ? klingSettings.value.cfgScale : null,
      } : undefined,
      submittedAt: Date.now(),
      groupId: selectedOption && selectedOption.group_id > 0 ? selectedOption.group_id : undefined,
      videoSize: videoSize.value,
      mode: mode.value,
      refImage,
      references: references ? { ...references,images: references.images.map(item=>({...item})),media:references.media.map(item=>({...item})) } : undefined,
      owner,
      sessionEpoch: batchEpoch,
      conversationId
    })
    created.push(task)
  }
  pendingBatchCount++
  generating.value = true
  tasks.value = [...created, ...tasks.value]
  // 并发提交:每张独立异步跑,允许在已有视频轮询期间继续提交下一镜头（受 MAX_CONCURRENT_VIDEO_TASKS 上限保护）
  void Promise.all(created.map(tk => runTask(tk))).finally(() => {
    if (!isCurrentSession({ owner, sessionEpoch: batchEpoch })) return
    pendingBatchCount = Math.max(0, pendingBatchCount - 1)
    generating.value = pendingBatchCount > 0
    const ok = batch
      ? tasks.value.filter(tk => tk.remoteId && tk.remoteId === created[0].remoteId && tk.groupId === created[0].groupId && tk.status === 'done').length
      : created.filter(tk => tk.status === 'done').length
    if (ok > 0) appStore().showSuccess(t('videoStudio.batchDone', { ok, total: n }))
  })
  return created
}

/** 上游已完成任务的下载+入库;下载失败仅标记失败,不影响已计费的生成结果 */
async function finishDownload(task: VideoTask) {
  try {
    const blob = await fetchVideoBlob(task)
    if (!isCurrentSession(task)) return
    task.error = undefined
    task.failureKind = undefined
    task.blob = blob
    task.videoUrl = URL.createObjectURL(blob)
    task.status = 'done'
    task.finishedAt = Date.now()
    tasks.value = [...tasks.value]
    await saveHistory(task)
  } catch (e) {
    if (!isCurrentSession(task)) return
    task.status = 'failed'
    task.failureKind = 'download'
    task.error = errText(e)
    tasks.value = [...tasks.value]
  }
}

export function retryTask(taskId: number) {
  const task = tasks.value.find(tk => tk.taskId === taskId)
  if (!task || task.assetDeleted || task.status !== 'failed') return
  // Tasks created by older builds do not have session snapshot fields.
  task.sessionEpoch ??= sessionEpoch
  task.owner ||= sessionOwnerKey()
  if (!isCurrentSession(task)) return
  task.videoSize ||= 'auto'
  task.mode ||= 't2v'
  // Only a confirmed upstream terminal failure requires a new generation.
  // Polling/network failures retain the remote task to avoid duplicate billing.
  if (task.upstreamFailed) {
    task.remoteId = ''
    task.submissionKey = videoSubmissionKey()
    task.submissionUnconfirmed = false
    task.upstreamDone = false
    task.upstreamFailed = false
    task.dreaminaQuoteCredits = undefined
    task.dreaminaPriceEstimate = undefined
  }
  // 上游已生成(已计费)的任务:重试仅重新下载,不会重复提交计费
  if (task.upstreamDone && task.remoteId) {
    task.status = 'processing'
    task.error = undefined
    tasks.value = [...tasks.value]
    void finishDownload(task)
    return
  }
  if (!task.remoteId && !task.submissionUnconfirmed && task.provider !== 'dreamina') task.submissionKey = videoSubmissionKey()
  task.status = 'pending'
  task.error = undefined
  tasks.value = [...tasks.value]
  void runTask(task)
}

export function resumeVideoTask(task: VideoTask) {
  if (task.provider === 'dreamina' && task.dreaminaContentUnavailable) return
  if (task.remoteId && !task.upstreamFailed || task.submissionUnconfirmed && task.submissionKey) retryTask(task.taskId)
}
export function archiveVideoTask(task: VideoTask) {
  task.archived = true
  tasks.value = [...tasks.value]
}
export function removeTask(taskId: number) {
  const task = tasks.value.find(tk => tk.taskId !== undefined && tk.taskId === taskId)
  if (task?.videoUrl) URL.revokeObjectURL(task.videoUrl)
  // 未完成任务被移除时同步停止其后台轮询
  if (task && (task.status === 'pending' || task.status === 'processing')) stoppedTasks.add(taskId)
  tasks.value = tasks.value.filter(tk => tk.taskId !== taskId)
}

export function clearFailed() {
  tasks.value = tasks.value.filter(tk => tk.status !== 'failed')
}

// ===== IndexedDB(视频库) =====
function openIdb(owner = sessionOwnerKey()): Promise<IDBDatabase> {
  return openStudioHistoryDb('video', owner)
}
async function idbPut(item: VideoHistoryItem, owner = sessionOwnerKey()) {
  const db = await openIdb(owner)
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(['history', 'metadata'], 'readwrite')
    const deleted = tx.objectStore('metadata').get(`deleted-asset:${item.id}`)
    deleted.onsuccess = () => { if (!deleted.result) tx.objectStore('history').put(item) }
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}
async function idbAll(owner = sessionOwnerKey()): Promise<VideoHistoryItem[]> {
  const db = await openIdb(owner)
  const items = await new Promise<VideoHistoryItem[]>((resolve, reject) => {
    const req = db.transaction('history', 'readonly').objectStore('history').getAll()
    req.onsuccess = () => resolve(req.result as VideoHistoryItem[])
    req.onerror = () => reject(req.error)
  })
  db.close()
  return items
}
async function idbDelete(id: number, owner = sessionOwnerKey()) {
  const db = await openIdb(owner)
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(['history', 'metadata'], 'readwrite')
    tx.objectStore('metadata').put(true, `deleted-asset:${id}`)
    tx.objectStore('history').delete(id)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
  db.close()
}

async function saveHistory(task: VideoTask) {
  if (!task.blob || !isCurrentSession(task)) return
  const item: VideoHistoryItem = {
    id: task.historyId || task.taskId,
    ts: Date.now(),
    model: task.model,
    provider: task.provider,
    remoteId: task.provider === 'flow' || isKling45(task.model) ? task.remoteId : undefined,
    draftId: task.draftId, draftExpiresAt: task.draftExpiresAt, upgradeFrom: task.upgradeFrom, outputIndex: task.outputIndex,
    canExtend: task.canExtend,
    prompt: task.prompt,
    seconds: task.seconds,
    resolution: task.resolution,
    motion: task.motion ? { ...task.motion } : undefined,
    klingSettings: task.klingSettings ? { ...task.klingSettings } : undefined,
    blob: task.blob,
    sizeMB: Number((task.blob.size / 1024 / 1024).toFixed(1)),
    starred: false,
    conversationId: task.conversationId,
    taskId: task.taskId,
    groupId: task.groupId,
    videoSize: task.videoSize,
    mode: task.mode,
    refImage: task.refImage,
    references: copyVideoReferences(task.references),
    billableDuration: task.billableDuration,
    unitPrice: task.unitPrice,
    billingNote: task.billingNote
  }
  const owner = task.owner || sessionOwnerKey()
  await idbPut(item, owner).catch(() => {
    if (isCurrentSession(task)) appStore().showError(t('videoStudio.saveFailed'))
  })
  if (!isCurrentSession(task)) return
  const deletedAssets = await deletedVideoAssetIds(owner)
  if (!isCurrentSession(task)) return
  if (task.assetDeleted || deletedAssets.has(item.id)) {
    task.assetDeleted = true; task.archived = true
    if (task.videoUrl) URL.revokeObjectURL(task.videoUrl)
    task.videoUrl = undefined; task.blob = undefined
    return
  }
  task.historyId = item.id
  history.value = [item, ...history.value.filter(it => it.id !== item.id)]
  tasks.value = [...tasks.value]
  updateStorageMeter()
}

export async function loadHistory(strict = false) {
  const session = currentSession()
  try {
    const items = await idbAll(session.owner)
    if (!isCurrentSession(session)) return
    history.value = items
      .filter(it => it && it.blob instanceof Blob)
      .sort((a, b) => b.ts - a.ts)
  } catch (error) {
    if (isCurrentSession(session)) history.value = []
    if (strict) throw error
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

export function historyVideoUrl(item: VideoHistoryItem): string {
  const cached = objectUrlCache.get(item.id)
  if (cached) return cached
  const url = URL.createObjectURL(item.blob)
  objectUrlCache.set(item.id, url)
  return url
}

export async function toggleHistoryStar(item: VideoHistoryItem) {
  item.starred = !item.starred
  await idbPut(item).catch(() => undefined)
}

export function isVideoTaskStarred(task: VideoTask): boolean {
  const matched = history.value.find(
    (item) => (task.historyId != null && item.id === task.historyId) || item.taskId === task.taskId
  )
  return Boolean(matched?.starred)
}

export async function toggleVideoTaskStar(task: VideoTask): Promise<boolean> {
  if (!history.value.length) await loadHistory().catch(() => undefined)
  const matched = history.value.find(
    (item) => (task.historyId != null && item.id === task.historyId) || item.taskId === task.taskId
  )
  if (!matched) return false
  await toggleHistoryStar(matched)
  return matched.starred
}

export async function deleteHistory(id: number) {
  const session = currentSession()
  const item = history.value.find(it => it.id === id)
  const matching = tasks.value.filter(task => task.historyId === id || task.taskId === item?.taskId)
  // Durable tombstones also protect against stale snapshots in another tab.
  await idbDelete(id, session.owner)
  if (!isCurrentSession(session)) return
  for (const task of matching) task.assetDeleted = true
  await Promise.resolve(taskPersister?.()).catch(() => { if (isCurrentSession(session)) appStore().showError(t('videoStudio.saveFailed')) })
  if (!isCurrentSession(session)) return
  for (const task of matching) {
    if (task.videoUrl) URL.revokeObjectURL(task.videoUrl)
    task.videoUrl = undefined
    task.blob = undefined
    task.archived = true
  }
  tasks.value = [...tasks.value]
  await Promise.resolve(taskPersister?.()).catch(() => { if (isCurrentSession(session)) appStore().showError(t('videoStudio.saveFailed')) })
  const cached = objectUrlCache.get(id)
  if (cached) {
    URL.revokeObjectURL(cached)
    objectUrlCache.delete(id)
  }
  history.value = history.value.filter(it => it.id !== id)
  updateStorageMeter()
}

export async function clearAllHistory() {
  if (!window.confirm(t('videoStudio.clearAllConfirm'))) return
  const session = currentSession()
  for (const item of [...history.value]) {
    if (!isCurrentSession(session)) return
    await deleteHistory(item.id)
  }
  if (isCurrentSession(session)) updateStorageMeter()
}

/** Stop the old user's polling and remove all in-memory studio data. */
export function resetVideoStudioSession() {
  sessionEpoch++
  imagePreparationVersion++
  preparingFirstFrame.value = false
  pollControllers.forEach(controller => controller.abort())
  pollControllers.clear()
  submissionControllers.forEach(controller => controller.abort())
  submissionControllers.clear()
  runningTasks.clear()
  klingSettings.value = defaultKlingSettings()
  clearKlingReferences()
  quantity.value = 1
  tasks.value.forEach(task => stoppedTasks.add(task.taskId))
  tasks.value.forEach(task => { if (task.videoUrl) URL.revokeObjectURL(task.videoUrl) })
  tasks.value = []
  pendingBatchCount = 0
  generating.value = false
  storageUsed.value = 0
  storageQuota.value = 0
  refImages.value.forEach(item => URL.revokeObjectURL(item.url))
  refImages.value = []
  objectUrlCache.forEach(url => URL.revokeObjectURL(url))
  objectUrlCache.clear()
  history.value = []
  historySearch.value = ''
  prompt.value = ''
  initError.value = ''
  models.value = toOptions(FALLBACK_VIDEO_MODELS)
  modelsReady.value = false
  model.value = FALLBACK_VIDEO_MODELS[0]
  modelGroupId.value = null
  mode.value = 't2v'
  pruneStoppedTasks()
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', resetVideoStudioSession)
}

export function recordVideoMetadata(taskId: number, duration: number, width: number, height: number) {
  const task = tasks.value.find(task => task.taskId === taskId)
  if (!task) return
  if (Number.isFinite(duration) && duration > 0) task.actualDuration = duration
  if (width > 0 && height > 0) { task.actualWidth = width; task.actualHeight = height }
}

export async function deletedVideoAssetIds(owner = sessionOwnerKey()): Promise<Set<number>> {
  const db = await openIdb(owner)
  try {
    return await new Promise((resolve, reject) => {
      const req = db.transaction('metadata').objectStore('metadata').getAllKeys()
      req.onsuccess = () => resolve(new Set(req.result.flatMap(key => typeof key === 'string' && key.startsWith('deleted-asset:') ? [Number(key.slice(14))] : [])))
      req.onerror = () => reject(req.error)
    })
  } finally { db.close() }
}

export function isVideoTaskRunning(taskId: number) { return runningTasks.has(taskId) }
