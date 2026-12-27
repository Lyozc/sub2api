/**
 * 对话生图引擎(模块级单例,多会话)。
 *
 * 把生图做成聊天式多轮迭代:每一轮 = 用户提示词(+参考图) → 助手结果图(可多张)。
 * 请求方式与生图工作台一致(会话直通 /api/v1/image-studio/*,按模型分组带
 * X-Image-Studio-Group 头),结果按"每张完成即显示"流式回填到所属会话的轮次。
 *
 * 多会话:
 *   - sessions 表记录会话元信息(标题=首轮提示词截断 / 轮数 / 生图数 / lastTs)
 *   - 每个会话的轮次按需从 IndexedDB 懒加载进 turnStore;`turns` 是当前会话的视图
 *   - 切走的会话若仍在生成/润色,会被"钉住"留在内存里继续跑(后台完成后打角标)
 *   - 新建会话先只存在于内存,发出首轮后才落库;空的未保存会话切走即丢弃
 *
 * 持久化:按用户隔离的 IndexedDB `chat-draw-db-<owner>`;切换账号/登出时中止请求并清空内存。
 *
 * 代际:
 *   - sessionEpoch:登出/切账号时递增,旧账号的任何异步回调都不得再改共享状态
 *   - sessionGen[sid]:清空/删除某会话时递增,该会话旧轮次的 worker 不得再写库/改状态
 */
import { computed, ref, toRaw, watch } from 'vue'
import { notifyStudioChange, onStudioChange } from './studioBroadcast'
import { imageFileExtension } from './studioMedia'
import { studioId } from './studioIdentity'
import { downloadedImage, finishImageTask, imageRequestFailure, isImageTaskID, recoverImageDelivery } from './imageDelivery'
import { i18n } from '@/i18n'
import { useAppStore } from '@/stores/app'
import { sessionOwnerKey, StudioSessionChangedError } from './studioSession'
import { isGrokImageModel } from './studioModels'
import { activeTab, clearRequestedStudioModel, requestedStudioModel } from './useInfiniteCanvas'
import {
  MAX_REFS, models, model as studioModel, initError, loadModels,
  blobFromB64, compressRefFile
} from './useImageStudioEngine'
import { aiEnhancePrompt, aiKeyId, aiModel } from './useAIPrompt'

const t = i18n.global.t

// ===== 常量 =====
export { MAX_REFS }
export const QUALITIES = ['auto', 'low', 'medium', 'high'] as const
export type ChatQuality = typeof QUALITIES[number]
export type ChatFormat = 'auto' | 'png' | 'jpeg' | 'webp' | 'gif' | 'svg'
/** GIF 输出:帧数与帧间隔的范围(与参照项目 Studio 一致,帧间隔毫秒) */
export const GIF_FRAMES_MIN = 2
export const GIF_FRAMES_MAX = 16
export const GIF_FRAME_MS_MIN = 80
export const GIF_FRAME_MS_MAX = 2000
export const CHAT_RESOLUTIONS = ['auto', '1k', '2k', '4k'] as const
export type ChatResolution = typeof CHAT_RESOLUTIONS[number] | '1.5k' | '8k'
// 与网关 4K 测试尺寸保持一致，16:9 对应 3840×2160。
const RESOLUTION_BASES: Record<Exclude<ChatResolution, 'auto'>, number> = { '1k': 1024, '1.5k': 1536, '2k': 2048, '4k': 3840, '8k': 7680 }

export function usesGrokGeometry(model: string, platform?: string): boolean {
  return platform === 'grok' ||
    ((!platform || platform === 'composite') && (isGrokImageModel(model) || /^grok/i.test(model)))
}

export function effectiveResolution(requested: ChatResolution, ratio: string, format: ChatFormat, grok: boolean, modelId = ''): ChatResolution {
  if (ratio === 'auto' || format === 'svg' || (grok && requested === '4k')) return 'auto'
  // Fixed-ratio Gemini/Flow auto requests send 1K dimensions.
  if (requested === 'auto' && /^(nano-banana|gemini-)/i.test(modelId)) return '1k'
  return requested
}

/** 画幅预设:长边像素由分辨率档位决定 */
export const CHAT_RATIOS = [
  { value: '1:1', w: 1, h: 1 },
  { value: '3:2', w: 3, h: 2 },
  { value: '2:3', w: 2, h: 3 },
  { value: '4:3', w: 4, h: 3 },
  { value: '3:4', w: 3, h: 4 },
  { value: '16:9', w: 16, h: 9 },
  { value: '9:16', w: 9, h: 16 },
  { value: '21:9', w: 21, h: 9 }
] as const
export const CHAT_COUNTS = [1, 2, 3, 4] as const
export const MAX_CHAT_COUNT = 8
const PARALLEL = 2
const REQUEST_TIMEOUT_MS = 300000
/** 每个会话首次只加载最近 N 轮,避免全量读出所有图片 Blob */
export const LOAD_LIMIT = 50
/** 会话标题 = 首轮提示词截断 */
export const TITLE_MAX = 18
/** v2 之前的单会话数据迁移到这个会话 */
export const LEGACY_SESSION_ID = 'legacy'

export function sizeForRatio(ratio: string, resolution: ChatResolution = 'auto'): string {
  if (resolution === 'auto') return 'auto'
  const r = CHAT_RATIOS.find(x => x.value === ratio)
  if (!r) return 'auto'
  const snap = (v: number) => Math.max(256, Math.min(8192, Math.round(v / 16) * 16))
  const base = RESOLUTION_BASES[resolution]
  const w = r.w >= r.h ? base : base * r.w / r.h
  const h = r.w >= r.h ? base * r.h / r.w : base
  return `${snap(w)}x${snap(h)}`
}

export function buildSessionTitle(prompt: string): string {
  const s = prompt.trim().replace(/\s+/g, ' ')
  return s.length > TITLE_MAX ? `${s.slice(0, TITLE_MAX)}…` : s
}

export function resolveImageUnitPrice(
  option: { unit_prices?: Record<string, number> } | undefined,
  res: ChatResolution = 'auto',
  fmt: ChatFormat = 'auto'
): number | null {
  if (fmt === 'svg' || !option?.unit_prices) return null
  // 未配置高分辨率单价时由后端按模型定价，不能拿低档价格代替。
  const unit = option.unit_prices[res] ?? (res === 'auto' ? option.unit_prices['1k'] : undefined)
  return typeof unit === 'number' && Number.isFinite(unit) && unit >= 0 ? unit : null
}

export function formatUsdAmount(amount: number): string {
  if (!Number.isFinite(amount) || amount < 0) return ''
  if (amount === 0) return '$0.00'
  if (amount < 0.01) return `$${amount.toFixed(4)}`
  if (amount < 0.1) return `$${amount.toFixed(3)}`
  return `$${amount.toFixed(2)}`
}

// ===== 类型 =====
export interface ChatImage {
  id: string
  status: 'pending' | 'done' | 'failed'
  blob?: Blob
  error?: string
  deliveryUnknown?: boolean
  receiptId?: string
  remoteId?: string
  actualSize?: string
  /** 该图由哪种操作产生:首轮生成 / 重绘 / 变体 */
  kind?: 'variant'
  starred?: boolean
}
export interface ChatTurn {
  id: string
  /** 所属会话 */
  sessionId: string
  ts: number
  /** 用户原始输入 */
  prompt: string
  /** AI 润色后实际发送的提示词(未润色时为空) */
  polished?: string
  refs: Blob[]
  model: string
  groupId?: number
  platform?: string
  relayResolution?: ChatResolution
  ratio: string
  size: string
  quality: ChatQuality
  count: number
  format: ChatFormat
  /** GIF 输出:帧数/帧间隔(毫秒),随轮次快照用于重绘 */
  gifFrames?: number
  gifFrameMs?: number
  /** SVG 输出:生成时使用的润色密钥与模型 */
  aiKeyId?: number
  aiModel?: string
  /** 单张图片预估单价(来自接口 unit_prices;未配置时为空) */
  unitPrice?: number
  /** 来源操作:普通发送 / 重绘 / 变体 */
  origin?: 'redraw' | 'variant'
  status: 'running' | 'done' | 'failed' | 'cancelled'
  images: ChatImage[]
  ms?: number
  /** 本次运行开始时间(用于计时显示) */
  startedAt?: number
}
export interface ChatSession {
  id: string
  /** 空串 = 尚未发首轮,视图显示"新对话" */
  title: string
  createdAt: number
  lastTs: number
  turnCount: number
  /** 该会话成功生成的图片数 */
  imageCount: number
}
export type SessionNotice = 'done' | 'error'
export interface DraftRef { blob: Blob; url: string }

// ===== 状态 =====
const sessionRecords = ref<ChatSession[]>([])
/** 会话列表,按最近活动倒序 */
export const sessions = computed(() => [...sessionRecords.value].sort((a, b) => b.lastTs - a.lastTs || b.createdAt - a.createdAt))
export const activeSessionId = ref('')
export const activeSession = computed(() => sessionRecords.value.find(s => s.id === activeSessionId.value) ?? null)
/** 已加载进内存的会话轮次(sid → turns) */
const turnStore = ref<Record<string, ChatTurn[]>>({})
const EMPTY: ChatTurn[] = []
/** 当前会话的轮次 */
export const turns = computed<ChatTurn[]>(() => turnStore.value[activeSessionId.value] ?? EMPTY)
const olderMap = ref<Record<string, boolean>>({})
/** 当前会话在库里还有比已加载更早的轮次 */
export const hasOlder = computed(() => Boolean(olderMap.value[activeSessionId.value]))
export const loadingOlder = ref(false)
const sessionLimits = new Map<string, number>()
/** 后台会话完成/失败的角标 */
export const sessionNotices = ref<Record<string, SessionNotice>>({})
/** 累计成功生图张数(所有会话) */
export const totalImages = computed(() => sessionRecords.value.reduce((n, s) => n + (s.imageCount || 0), 0))

export const draftText = ref('')
export const draftRefs = ref<DraftRef[]>([])
export const lockDraftRefs = ref(false)
export const ratio = ref<string>('1:1')
export const resolution = ref<ChatResolution>('1k')
export const quality = ref<ChatQuality>('auto')
export const count = ref<number>(1)
export const format = ref<ChatFormat>('auto')
export const gifFrames = ref(8)
export const gifFrameMs = ref(200)
export const model = ref<string>('')
export const modelGroupId = ref<number | null>(null)
export const polishEnabled = ref(false)
const polishingRuns = ref<Record<string, number>>({})
/** Only the selected conversation's polish request blocks its composer. */
export const polishing = computed(() => polishingRuns.value[activeSessionId.value] !== undefined)
/** 每秒跳动的时钟(仅在有进行中的轮次时运行) */
const now = ref(Date.now())

const sessionsLoaded = ref(false)
/** 当前账号的会话列表与当前会话的轮次是否已读完(读完前禁止发送,防止被首次读取覆盖) */
export const loaded = computed(() => sessionsLoaded.value && Boolean(turnStore.value[activeSessionId.value]))

/** 正在生成的会话 id */
export const runningSessionIds = computed(() => {
  const out = new Set<string>()
  for (const [sid, list] of Object.entries(turnStore.value)) {
    if (list.some(x => x.status === 'running')) out.add(sid)
  }
  return out
})
function sessionBusy(sid: string): boolean {
  return !sessionsLoaded.value || !turnStore.value[sid] || polishingRuns.value[sid] !== undefined ||
    turnStore.value[sid].some(turn => turn.status === 'running')
}
export const busy = computed(() => sessionBusy(activeSessionId.value))

/** 当前会话进行中轮次已用秒数 */
export const elapsed = computed(() => {
  const running = turns.value.filter(x => x.status === 'running' && x.startedAt)
  const start = Math.max(0, ...running.map(x => x.startedAt!))
  return start ? Math.max(0, Math.floor((now.value - start) / 1000)) : 0
})
export function elapsedOf(turn: ChatTurn): number {
  return turn.startedAt ? Math.max(0, Math.floor((now.value - turn.startedAt) / 1000)) : 0
}

const controllers = new Map<string, AbortController>()
let sessionEpoch = 0
const sessionGen = new Map<string, number>()
let polishSeq = 0
/** 正在压缩中的参考图名额(并发添加时一并计入上限) */
let pendingRefs = 0
let tickTimer: number | null = null
let initOwner = ''
let initPromise: Promise<void> | null = null
/** 已创建但尚未落库(未发首轮)的会话 */
const unsavedIds = new Set<string>()
const loadPromises = new Map<string, Promise<void>>()

function appStore() {
  return useAppStore()
}
function uid(): string {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8)
}
function genOf(sid: string): number {
  return sessionGen.get(sid) ?? 0
}
function bumpGen(sid: string) {
  sessionGen.set(sid, genOf(sid) + 1)
}
function findSession(sid: string): ChatSession | undefined {
  return sessionRecords.value.find(s => s.id === sid)
}

// ===== 账号 / 代际 =====
interface Session { owner: string; epoch: number }
/** 某一次生成任务的身份:账号 + 账号代际 + 会话 + 会话代际 */
interface Run extends Session { sid: string; gen: number }
function currentSession(): Session {
  return { owner: sessionOwnerKey(), epoch: sessionEpoch }
}
function runFor(sid: string): Run {
  return { ...currentSession(), sid, gen: genOf(sid) }
}
function isCurrent(s: Session): boolean {
  return s.epoch === sessionEpoch && s.owner === sessionOwnerKey()
}
function isLive(r: Run): boolean {
  return isCurrent(r) && r.gen === genOf(r.sid) && Boolean(turnStore.value[r.sid])
}
function authHeaders(s: Session): Record<string, string> {
  if (!isCurrent(s)) throw new StudioSessionChangedError()
  return { Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}` }
}

// ===== 设置与会话草稿持久化(按用户) =====
const LS_SETTINGS = 'chat_draw_settings'
const LS_ACTIVE = 'chat_draw_active'
const LS_DRAFTS = 'chat_draw_drafts'
const sessionDrafts = new Map<string, { text: string; refs: DraftRef[] }>()
let restoringDraft = false

function readStoredDraftTexts(owner: string): Record<string, string> {
  try {
    const parsed = JSON.parse(localStorage.getItem(`${LS_DRAFTS}:${owner}`) || '{}')
    return parsed && typeof parsed === 'object' ? parsed as Record<string, string> : {}
  } catch {
    return {}
  }
}

function writeStoredDraftText(owner: string, sid: string, text: string) {
  if (!owner || !sid) return
  try {
    const map = readStoredDraftTexts(owner)
    if (text.trim()) map[sid] = text.slice(0, 4000)
    else delete map[sid]
    const keys = Object.keys(map)
    if (keys.length > 30) {
      for (const oldKey of keys.slice(0, keys.length - 30)) delete map[oldKey]
    }
    localStorage.setItem(`${LS_DRAFTS}:${owner}`, JSON.stringify(map))
  } catch { /* Ignore quota errors */ }
}

function stashCurrentDraft(sid: string) {
  if (!sid) return
  const text = draftText.value
  const refs = [...draftRefs.value]
  if (text.trim() || refs.length) {
    sessionDrafts.set(sid, { text, refs })
  } else {
    sessionDrafts.delete(sid)
  }
  writeStoredDraftText(sessionOwnerKey(), sid, text)
  restoringDraft = true
  draftText.value = ''
  draftRefs.value = []
  restoringDraft = false
}

function restoreDraft(sid: string, owner = sessionOwnerKey()) {
  restoringDraft = true
  try {
    const stashed = sid ? sessionDrafts.get(sid) : undefined
    if (stashed) {
      sessionDrafts.delete(sid)
      draftText.value = stashed.text
      draftRefs.value = stashed.refs
      return
    }
    const storedText = sid ? readStoredDraftTexts(owner)[sid] || '' : ''
    draftText.value = storedText
    draftRefs.value = []
  } finally {
    restoringDraft = false
  }
}

function discardStashedDraft(sid: string, owner = sessionOwnerKey()) {
  const stashed = sessionDrafts.get(sid)
  if (stashed) {
    stashed.refs.forEach(r => URL.revokeObjectURL(r.url))
    sessionDrafts.delete(sid)
  }
  writeStoredDraftText(owner, sid, '')
}

function discardAllStashedDrafts(owner = sessionOwnerKey()) {
  for (const entry of sessionDrafts.values()) {
    entry.refs.forEach(r => URL.revokeObjectURL(r.url))
  }
  sessionDrafts.clear()
  try { localStorage.removeItem(`${LS_DRAFTS}:${owner}`) } catch { /* ignore */ }
}

watch(draftText, (val) => {
  if (restoringDraft || !sessionsLoaded.value || !activeSessionId.value) return
  writeStoredDraftText(sessionOwnerKey(), activeSessionId.value, val)
})

function loadSettings(owner: string) {
  ratio.value = '1:1'
  resolution.value = 'auto'
  format.value = 'auto'
  count.value = 1
  gifFrames.value = 8
  gifFrameMs.value = 200
  lockDraftRefs.value = false
  try {
    const raw = JSON.parse(localStorage.getItem(`${LS_SETTINGS}:${owner}`) || 'null') as Partial<{
      ratio: string; resolution: ChatResolution; quality: ChatQuality; count: number; format: ChatFormat; model: string; modelGroupId: number; polish: boolean; lockRefs: boolean
      gifFrames: number; gifFrameMs: number
    }> | null
    if (!raw) return
    if (raw.ratio && (raw.ratio === 'auto' || CHAT_RATIOS.some(r => r.value === raw.ratio))) ratio.value = raw.ratio
    if (raw.resolution && (CHAT_RESOLUTIONS as readonly string[]).includes(raw.resolution)) resolution.value = raw.resolution
    if (raw.quality && (QUALITIES as readonly string[]).includes(raw.quality)) quality.value = raw.quality
    if (raw.count !== undefined) count.value = clampCount(raw.count)
    if (raw.format && ['auto', 'png', 'jpeg', 'webp', 'gif', 'svg'].includes(raw.format)) format.value = raw.format
    if (raw.gifFrames !== undefined) gifFrames.value = clampGifFrames(raw.gifFrames)
    if (raw.gifFrameMs !== undefined) gifFrameMs.value = clampGifFrameMs(raw.gifFrameMs)
    if (raw.model) model.value = raw.model
    modelGroupId.value = raw.modelGroupId ?? null
    polishEnabled.value = Boolean(raw.polish)
    lockDraftRefs.value = Boolean(raw.lockRefs)
  } catch { /* 损坏的设置忽略 */ }
}
export function saveSettings() {
  count.value = clampCount(count.value)
  localStorage.setItem(`${LS_SETTINGS}:${sessionOwnerKey()}`, JSON.stringify({
    ratio: ratio.value, resolution: resolution.value, quality: quality.value, count: clampCount(count.value), format: format.value, model: model.value, modelGroupId: modelGroupId.value, polish: polishEnabled.value, lockRefs: lockDraftRefs.value,
    gifFrames: clampGifFrames(gifFrames.value), gifFrameMs: clampGifFrameMs(gifFrameMs.value)
  }))
}

export function clampCount(value: unknown): number {
  const n = Number(value)
  return Number.isFinite(n) ? Math.max(1, Math.min(MAX_CHAT_COUNT, Math.trunc(n))) : 1
}
export function clampGifFrames(value: unknown): number {
  const n = Number(value)
  return Number.isFinite(n) ? Math.max(GIF_FRAMES_MIN, Math.min(GIF_FRAMES_MAX, Math.trunc(n))) : GIF_FRAMES_MAX
}
export function clampGifFrameMs(value: unknown): number {
  const n = Number(value)
  return Number.isFinite(n) ? Math.max(GIF_FRAME_MS_MIN, Math.min(GIF_FRAME_MS_MAX, Math.trunc(n))) : 200
}
function saveActive() {
  localStorage.setItem(`${LS_ACTIVE}:${sessionOwnerKey()}`, activeSessionId.value)
}

// ===== IndexedDB =====
export const DB_VERSION = 4
function openDb(owner: string): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(`chat-draw-db-${owner}`, DB_VERSION)
    req.onupgradeneeded = (ev) => {
      const db = req.result
      const tx = req.transaction!
      if (!db.objectStoreNames.contains('asset-deletions')) {
        const deleted = db.createObjectStore('asset-deletions', { keyPath: 'id' })
        deleted.createIndex('turnId', 'turnId')
      }
      const turnsStore = db.objectStoreNames.contains('turns')
        ? tx.objectStore('turns')
        : db.createObjectStore('turns', { keyPath: 'id' })
      if (!turnsStore.indexNames.contains('ts')) turnsStore.createIndex('ts', 'ts')
      if (!turnsStore.indexNames.contains('session_ts')) turnsStore.createIndex('session_ts', ['sessionId', 'ts'])
      const sessStore = db.objectStoreNames.contains('sessions')
        ? tx.objectStore('sessions')
        : db.createObjectStore('sessions', { keyPath: 'id' })
      // v2 → v3:旧的单会话轮次归入 legacy 会话
      if (ev.oldVersion > 0 && ev.oldVersion < 3) {
        const legacy: ChatSession = { id: LEGACY_SESSION_ID, title: '', createdAt: 0, lastTs: 0, turnCount: 0, imageCount: 0 }
        let firstTs = Infinity
        const cur = turnsStore.openCursor()
        cur.onsuccess = () => {
          const c = cur.result
          if (c) {
            const v = c.value as ChatTurn
            if (!v.sessionId) {
              v.sessionId = LEGACY_SESSION_ID
              c.update(v)
              legacy.turnCount++
              legacy.imageCount += (v.images || []).filter(i => i.status === 'done').length
              legacy.lastTs = Math.max(legacy.lastTs, v.ts || 0)
              if ((v.ts || 0) < firstTs) { firstTs = v.ts || 0; legacy.title = buildSessionTitle(v.prompt || '') }
            }
            c.continue()
          } else if (legacy.turnCount) {
            legacy.createdAt = firstTs === Infinity ? legacy.lastTs : firstTs
            sessStore.put(legacy)
          }
        }
      }
    }
    req.onsuccess = () => {
      req.result.onversionchange = () => req.result.close()
      resolve(req.result)
    }
    req.onerror = () => reject(req.error)
    req.onblocked = () => reject(new Error('Chat draw database upgrade blocked'))
  })
}
type StoreName = 'turns' | 'sessions' | 'asset-deletions'
async function dbTx<T = unknown>(
  owner: string,
  stores: StoreName[],
  mode: IDBTransactionMode,
  run: (tx: IDBTransaction) => IDBRequest | (() => T) | void
): Promise<T> {
  const db = await openDb(owner)
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction(stores, mode)
      const out = run(tx)
      tx.oncomplete = () => resolve((typeof out === 'function' ? out() : out ? out.result : undefined) as T)
      tx.onerror = () => reject(tx.error)
      tx.onabort = () => reject(tx.error)
    })
  } finally {
    db.close()
  }
}
function dbAllSessions(owner: string): Promise<ChatSession[]> {
  return dbTx<ChatSession[]>(owner, ['sessions'], 'readonly', tx => tx.objectStore('sessions').getAll())
}
/** 按时间倒序读某会话最近 limit 条 */
function dbSessionTurns(owner: string, sid: string, limit: number): Promise<ChatTurn[]> {
  return dbTx<ChatTurn[]>(owner, ['turns'], 'readonly', tx => {
    const out: ChatTurn[] = []
    const range = IDBKeyRange.bound([sid, -Infinity], [sid, Infinity])
    const req = tx.objectStore('turns').index('session_ts').openCursor(range, 'prev')
    req.onsuccess = () => {
      const c = req.result
      if (c && out.length < limit) {
        out.push(c.value as ChatTurn)
        c.continue()
      }
    }
    return () => out
  })
}
/** 删除某会话的全部轮次(可选连同会话记录与资产删除墓碑) */
function dbDeleteSession(owner: string, sid: string, removeRecord: boolean) {
  return dbTx(owner, ['turns', 'sessions', 'asset-deletions'], 'readwrite', tx => {
    const range = IDBKeyRange.bound([sid, -Infinity], [sid, Infinity])
    const req = tx.objectStore('turns').index('session_ts').openKeyCursor(range)
    const st = tx.objectStore('turns')
    const delIdx = tx.objectStore('asset-deletions').index('turnId')
    const delSt = tx.objectStore('asset-deletions')
    req.onsuccess = () => {
      const c = req.result
      if (c) {
        const turnId = String(c.primaryKey)
        st.delete(c.primaryKey)
        const delCur = delIdx.openKeyCursor(IDBKeyRange.only(turnId))
        delCur.onsuccess = () => {
          const dc = delCur.result
          if (dc) { delSt.delete(dc.primaryKey); dc.continue() }
        }
        c.continue()
      }
    }
    if (removeRecord) tx.objectStore('sessions').delete(sid)
  })
}

// 写库串行化:每次写都各自开连接,不排队的话 delete 可能先于更早发起的 put 提交
let writeChain: Promise<unknown> = Promise.resolve()
function enqueueWrite(op: () => Promise<unknown>): Promise<unknown> {
  const next = writeChain.then(op, op).then(result => { chatAssetRevision.value++; return result })
  writeChain = next.catch(() => undefined)
  return next
}
let lastSaveErrorAt = 0
function reportSaveError() {
  // 一轮多张图会连续失败,10 秒内只提示一次
  if (Date.now() - lastSaveErrorAt < 10000) return
  lastSaveErrorAt = Date.now()
  appStore().showError(t('canvasChat.saveFailed'))
}

/** 去掉 Vue 代理,保证结构化克隆可写入 IndexedDB */
function plain(turn: ChatTurn): ChatTurn {
  const raw = toRaw(turn)
  return {
    ...raw,
    refs: toRaw(raw.refs).map(b => toRaw(b)),
    images: toRaw(raw.images).map(img => ({ ...toRaw(img), blob: img.blob ? toRaw(img.blob) : undefined }))
  }
}
function persist(turn: ChatTurn, run: Run) {
  if (!isLive(run)) return
  const id = turn.id
  void enqueueWrite(async () => {
    // 排队期间会话可能被清空/删除、该轮被删除:执行时再校验一次,避免已删记录复活
    if (!isLive(run) || !turnStore.value[run.sid]?.some(x => x.id === id)) return
    const saved = await dbTx<ChatTurn | undefined>(run.owner, ['turns', 'asset-deletions'], 'readwrite', tx => {
      const store = tx.objectStore('turns'), current = store.get(turn.id)
      const deleted = tx.objectStore('asset-deletions').index('turnId').getAll(turn.id)
      let result: ChatTurn | undefined
      deleted.onsuccess = () => {
        const excluded = new Set<string>(deleted.result.map((item: { imageId: string }) => item.imageId))
        if (excluded.has('*')) return
        const incoming = plain(turn), previous = current.result as ChatTurn | undefined
        const images = new Map((previous?.images || []).map(image => [image.id, image]))
        for (const image of incoming.images) {
          const old = images.get(image.id)
          if (old?.status === 'done' && image.status !== 'done') continue
          images.set(image.id, image)
        }
        result = { ...incoming, images: [...images.values()].filter(image => !excluded.has(image.id)) }
        store.put(result)
      }
      return () => result
    })
    if (isLive(run)) {
      const live = turnStore.value[run.sid]?.find(item => item.id === id)
      if (live && !saved) {
        turnStore.value[run.sid] = turnStore.value[run.sid].filter(item => item.id !== id)
        releaseBlobs(blobsOf(live))
      }
      if (live && saved) {
        const allowed = new Set(saved.images.map(image => image.id))
        // Preserve active worker objects; only remove durable deletions.
        live.images = live.images.filter(image => allowed.has(image.id) || image.status === 'pending')
      }
      notifyStudioChange('chat', run.owner)
    }
  }).catch(() => { if (isCurrent(run)) reportSaveError() })
}
function persistSession(run: Run) {
  if (!isLive(run) || unsavedIds.has(run.sid)) return
  void enqueueWrite(async () => {
    const s = findSession(run.sid)
    if (!isLive(run) || !s) return
    await dbTx<{ turnCount: number; imageCount: number }>(run.owner, ['turns', 'sessions'], 'readwrite', tx => {
      const req = tx.objectStore('turns').index('session_ts').getAll(IDBKeyRange.bound([run.sid, -Infinity], [run.sid, Infinity]))
      let result = { turnCount: 0, imageCount: 0 }
      req.onsuccess = () => {
        const records = req.result as ChatTurn[]
        result = { turnCount: records.length, imageCount: records.reduce((sum, turn) => sum + turn.images.filter(image => image.status === 'done').length, 0) }
        tx.objectStore('sessions').put({ ...toRaw(s), ...result })
      }
      return () => result
    })
    if (isLive(run)) notifyStudioChange('chat', run.owner)
  }).catch(() => { if (isCurrent(run)) reportSaveError() })
}

// ===== 对象 URL 缓存(Blob → blob: 地址) =====
let urlCache = new WeakMap<Blob, string>()
const liveUrls = new Set<string>()
export function blobUrl(blob?: Blob): string {
  if (!blob) return ''
  const raw = toRaw(blob)
  let url = urlCache.get(raw)
  if (!url) {
    url = URL.createObjectURL(raw)
    urlCache.set(raw, url)
    liveUrls.add(url)
  }
  return url
}
function revokeAllUrls() {
  liveUrls.forEach(u => URL.revokeObjectURL(u))
  liveUrls.clear()
  urlCache = new WeakMap()
}
/** 释放给定 Blob 的地址,但仍被内存中任何会话的轮次引用的(重绘轮共用参考图)保留 */
function releaseBlobs(blobs: Blob[]) {
  const inUse = new Set<Blob>()
  for (const list of Object.values(turnStore.value)) {
    for (const turn of list) {
      turn.refs.forEach(b => inUse.add(toRaw(b)))
      turn.images.forEach(img => { if (img.blob) inUse.add(toRaw(img.blob)) })
    }
  }
  for (const b of blobs) {
    const raw = toRaw(b)
    if (inUse.has(raw)) continue
    const url = urlCache.get(raw)
    if (!url) continue
    URL.revokeObjectURL(url)
    liveUrls.delete(url)
    urlCache.delete(raw)
  }
}
function blobsOf(turn: ChatTurn): Blob[] {
  return [...turn.refs, ...turn.images.flatMap(img => (img.blob ? [img.blob] : []))]
}
/** 把会话从内存移除并释放其不再被引用的 Blob 地址 */
function dropFromStore(sid: string) {
  const list = turnStore.value[sid]
  if (!list) return
  const next = { ...turnStore.value }
  delete next[sid]
  turnStore.value = next
  releaseBlobs(list.flatMap(blobsOf))
}
/** 会话是否必须留在内存(生成中 / 润色等结果中 / 正在读取) */
function isPinned(sid: string): boolean {
  return polishingRuns.value[sid] !== undefined || loadPromises.has(sid) ||
    Boolean(turnStore.value[sid]?.some(x => x.status === 'running'))
}

/** 逐出当前会话以外、未被钉住的会话缓存 */
function evictInactive() {
  for (const sid of Object.keys(turnStore.value)) {
    if (sid === activeSessionId.value || isPinned(sid)) continue
    // 未落库的空会话且无未发草稿时，切走即丢弃
    if (unsavedIds.has(sid) && !sessionDrafts.has(sid)) {
      unsavedIds.delete(sid)
      sessionRecords.value = sessionRecords.value.filter(s => s.id !== sid)
    }
    dropFromStore(sid)
  }
}

// ===== 时钟 =====
function syncTicker() {
  if (controllers.size && tickTimer === null) {
    now.value = Date.now()
    tickTimer = window.setInterval(() => { now.value = Date.now() }, 1000)
  } else if (!controllers.size && tickTimer !== null) {
    window.clearInterval(tickTimer)
    tickTimer = null
  }
}

// ===== 初始化 / 加载 =====
function newMemorySession(): ChatSession {
  const ts = Date.now()
  const s: ChatSession = { id: uid(), title: '', createdAt: ts, lastTs: ts, turnCount: 0, imageCount: 0 }
  unsavedIds.add(s.id)
  sessionRecords.value = [...sessionRecords.value, s]
  turnStore.value = { ...turnStore.value, [s.id]: [] }
  return s
}

/** 懒加载某会话的轮次;同一会话共享一次读取 */
function ensureSessionLoaded(sid: string): Promise<void> {
  if (turnStore.value[sid]) return Promise.resolve()
  const existing = loadPromises.get(sid)
  if (existing) return existing
  const run = runFor(sid)
  const load = (async () => {
    try {
      // 先等排队中的写入落盘,读到的才是最新状态
      await writeChain
      const limit = sessionLimits.get(sid) ?? LOAD_LIMIT
      const recent = await dbSessionTurns(run.owner, sid, limit + 1)
      if (!isCurrent(run) || run.gen !== genOf(sid) || !findSession(sid) || turnStore.value[sid]) return
      const items = recent
        .slice(0, limit)
        .filter(it => it && Array.isArray(it.images))
        .map(it => ({
          ...it,
          // GIF/SVG 输出固定单张;旧 GIF 轮缺帧数/帧间隔字段时回落默认 8 帧/200ms,避免重绘突变
          format: (it.format === 'png' || it.format === 'jpeg' || it.format === 'webp' || it.format === 'gif' || it.format === 'svg') ? it.format : 'auto' as const,
          count: (it.format === 'gif' || it.format === 'svg') ? 1 : clampCount(it.count),
          gifFrames: it.format === 'gif' ? (it.gifFrames ?? 8) : it.gifFrames,
          gifFrameMs: it.format === 'gif' ? (it.gifFrameMs ?? 200) : it.gifFrameMs
        }))
        .sort((a, b) => a.ts - b.ts)
      // 库里仍标记为进行中、但内存里没有对应请求的轮次已无法继续:标记中断,保留已完成的图
      const interrupted: ChatTurn[] = []
      for (const it of items) {
        if (it.status !== 'running' || controllers.has(it.id)) continue
        it.status = 'cancelled'
        it.images.forEach(img => {
          if (img.status === 'pending') { img.status = 'failed'; img.error = t('canvasChat.interrupted'); img.deliveryUnknown = !!img.receiptId }
        })
        interrupted.push(it)
      }
      olderMap.value = { ...olderMap.value, [sid]: recent.length > limit }
      turnStore.value = { ...turnStore.value, [sid]: items }
      const live = runFor(sid)
      interrupted.forEach(it => persist(it, live))
    } catch {
      if (!isCurrent(run)) return
      appStore().showError(t('canvasChat.loadFailed'))
      // 读取失败也放行为空会话,避免永久卡在加载态
      if (findSession(sid) && !turnStore.value[sid]) turnStore.value = { ...turnStore.value, [sid]: [] }
    }
  })()
  const p = load.finally(() => {
    // 账号重置会清空 loadPromises;只删除自己这一次
    if (loadPromises.get(sid) === p) loadPromises.delete(sid)
  })
  loadPromises.set(sid, p)
  return p
}

/** 增量加载当前会话更早的轮次,保留内存中已有轮次与 Blob 引用 */
export async function loadOlderTurns(): Promise<boolean> {
  const sid = activeSessionId.value
  if (!sid || !olderMap.value[sid] || loadingOlder.value) return false
  const run = runFor(sid)
  const nextLimit = (sessionLimits.get(sid) ?? LOAD_LIMIT) + LOAD_LIMIT
  loadingOlder.value = true
  try {
    await writeChain
    const recent = await dbSessionTurns(run.owner, sid, nextLimit + 1)
    if (!isLive(run) || activeSessionId.value !== sid) return false
    sessionLimits.set(sid, nextLimit)
    const existingById = new Map((turnStore.value[sid] || []).map(t => [t.id, t]))
    const merged = recent
      .slice(0, nextLimit)
      .filter(it => it && Array.isArray(it.images))
      .map(it => existingById.get(it.id) ?? ({
        ...it,
        format: (it.format === 'png' || it.format === 'jpeg' || it.format === 'webp' || it.format === 'gif' || it.format === 'svg') ? it.format : 'auto' as const,
        count: (it.format === 'gif' || it.format === 'svg') ? 1 : clampCount(it.count),
        gifFrames: it.format === 'gif' ? (it.gifFrames ?? 8) : it.gifFrames,
        gifFrameMs: it.format === 'gif' ? (it.gifFrameMs ?? 200) : it.gifFrameMs
      }))
      .sort((a, b) => a.ts - b.ts)
    for (const liveTurn of existingById.values()) {
      if (!merged.some(m => m.id === liveTurn.id)) merged.push(liveTurn)
    }
    merged.sort((a, b) => a.ts - b.ts)
    olderMap.value = { ...olderMap.value, [sid]: recent.length > nextLimit }
    turnStore.value = { ...turnStore.value, [sid]: merged }
    return true
  } catch {
    if (isCurrent(run)) appStore().showError(t('canvasChat.loadFailed'))
    return false
  } finally {
    if (isCurrent(run)) loadingOlder.value = false
  }
}

async function loadAccount(s: Session) {
  sessionsLoaded.value = false
  sessionRecords.value = []
  turnStore.value = {}
  olderMap.value = {}
  sessionLimits.clear()
  loadingOlder.value = false
  activeSessionId.value = ''
  loadSettings(s.owner)
  try {
    const list = await dbAllSessions(s.owner)
    if (!isCurrent(s)) return
    sessionRecords.value = list.filter(x => x && typeof x.id === 'string')
  } catch {
    if (isCurrent(s)) appStore().showError(t('canvasChat.loadFailed'))
  }
  if (!isCurrent(s)) return
  const saved = localStorage.getItem(`${LS_ACTIVE}:${s.owner}`) || ''
  const target = findSession(saved) ? saved : (sessions.value[0]?.id || newMemorySession().id)
  activeSessionId.value = target
  if (!draftText.value && !draftRefs.value.length) restoreDraft(target, s.owner)
  await ensureSessionLoaded(target)
}

/** 幂等:同一账号共享一次加载,切标签再回来不会重复读取,也不会提前放行发送 */
export async function initChatDraw() {
  const s = currentSession()
  if (!initPromise || initOwner !== s.owner) {
    initOwner = s.owner
    initPromise = loadAccount(s)
  }
  await initPromise
  if (!isCurrent(s)) return
  await loadModels()
  if (!isCurrent(s)) return
  if (!models.value.some(o => o.id === model.value)) {
    model.value = models.value.some(o => o.id === studioModel.value) ? studioModel.value : (models.value[0]?.id || '')
  }
  if (!models.value.some(o => o.id === model.value && o.group_id === modelGroupId.value)) modelGroupId.value = models.value.find(o => o.id === model.value)?.group_id ?? null
  // 会话与模型都就绪后才放行发送;仅 DB 读完不算完成(模型未加载时 model 可能为空)
  if (isCurrent(s)) sessionsLoaded.value = true
}
watch(
  [sessionsLoaded, models, requestedStudioModel, activeTab],
  ([ready]) => {
    const req = requestedStudioModel.value
    if (!ready || !req || activeTab.value !== 'chat' || !models.value.length) return
    const target = req.model.toLowerCase()
    const matched =
      req.groupId != null
        ? models.value.find(o => o.id.toLowerCase() === target && o.group_id === req.groupId)
        : models.value.find(o => o.id.toLowerCase() === target)
    if (matched) {
      model.value = matched.id
      modelGroupId.value = matched.group_id ?? null
      clearRequestedStudioModel()
    } else if (req.groupId != null) {
      appStore().showError(t('studioChat.requestedGroupNoKey'))
      clearRequestedStudioModel()
    }
  },
  { immediate: true }
)
export { initError }

// ===== 会话操作 =====
/** 切换会话;切走的会话自动暂存当前未发草稿与参考图,空闲轮次从内存逐出 */
export async function selectSession(sid: string) {
  if (!sessionsLoaded.value || sid === activeSessionId.value || !findSession(sid)) return
  stashCurrentDraft(activeSessionId.value)
  activeSessionId.value = sid
  restoreDraft(sid)
  clearNotice(sid)
  saveActive()
  evictInactive()
  await ensureSessionLoaded(sid)
}

/** 新对话:当前已是空的未保存会话时直接复用 */
export function newSession(): string {
  if (!sessionsLoaded.value) return activeSessionId.value
  const cur = activeSessionId.value
  if (unsavedIds.has(cur) && !(turnStore.value[cur]?.length) && !isPinned(cur)) return cur
  stashCurrentDraft(cur)
  const s = newMemorySession()
  activeSessionId.value = s.id
  restoreDraft(s.id)
  saveActive()
  evictInactive()
  return s.id
}

export function renameSession(sid: string, title: string) {
  const s = findSession(sid)
  if (!s) return
  s.title = title.trim().slice(0, 80)
  persistSession(runFor(sid))
}

function abortSession(sid: string) {
  for (const turn of turnStore.value[sid] ?? []) controllers.get(turn.id)?.abort()
}
function forgetControllers(sid: string) {
  for (const turn of turnStore.value[sid] ?? []) controllers.delete(turn.id)
  syncTicker()
}

export async function deleteSession(sid: string) {
  if (!findSession(sid)) return
  const owner = sessionOwnerKey()
  // 递增会话代际:该会话在途 worker 返回后不再改状态/写库
  bumpGen(sid)
  abortSession(sid)
  forgetControllers(sid)
  const pendingPolish = { ...polishingRuns.value }
  delete pendingPolish[sid]
  polishingRuns.value = pendingPolish
  const wasUnsaved = unsavedIds.delete(sid)
  sessionRecords.value = sessionRecords.value.filter(s => s.id !== sid)
  dropFromStore(sid)
  clearNotice(sid)
  const older = { ...olderMap.value }
  delete older[sid]
  olderMap.value = older
  sessionLimits.delete(sid)
  discardStashedDraft(sid, owner)
  if (activeSessionId.value === sid) {
    clearDraftRefs()
    activeSessionId.value = sessions.value[0]?.id || newMemorySession().id
    restoreDraft(activeSessionId.value, owner)
    saveActive()
  }
  const loading = ensureSessionLoaded(activeSessionId.value)
  if (!wasUnsaved) {
    await enqueueWrite(() => dbDeleteSession(owner, sid, true))
      .catch(() => { if (owner === sessionOwnerKey()) reportSaveError() })
  }
  await loading
}

/** 清空全部历史会话 */
export async function clearAllSessions() {
  const owner = sessionOwnerKey()
  for (const s of sessionRecords.value) bumpGen(s.id)
  controllers.forEach(c => c.abort())
  controllers.clear()
  syncTicker()
  polishingRuns.value = {}
  unsavedIds.clear()
  sessionRecords.value = []
  turnStore.value = {}
  olderMap.value = {}
  sessionLimits.clear()
  loadingOlder.value = false
  sessionLimits.clear()
  sessionNotices.value = {}
  revokeAllUrls()
  discardAllStashedDrafts(owner)
  restoringDraft = true
  draftText.value = ''
  clearDraftRefs()
  restoringDraft = false
  activeSessionId.value = newMemorySession().id
  saveActive()
  await enqueueWrite(() => dbTx(owner, ['turns', 'sessions', 'asset-deletions'], 'readwrite', tx => {
    tx.objectStore('turns').clear()
    tx.objectStore('sessions').clear()
    tx.objectStore('asset-deletions').clear()
  })).catch(() => { if (owner === sessionOwnerKey()) appStore().showError(t('canvasChat.saveFailed')) })
}

function setNotice(sid: string, state: SessionNotice) {
  const cur = sessionNotices.value[sid]
  sessionNotices.value = { ...sessionNotices.value, [sid]: cur === 'error' && state === 'done' ? cur : state }
}
function clearNotice(sid: string) {
  if (!sessionNotices.value[sid]) return
  const next = { ...sessionNotices.value }
  delete next[sid]
  sessionNotices.value = next
}

// ===== 参考图 =====
/** 添加参考图;返回实际加入的张数。名额在每张压缩完成后重算,并发添加也不会超过 MAX_REFS */
export async function addDraftRefs(files: Blob[]): Promise<number> {
  const images = files.filter(f => f.type.startsWith('image/'))
  if (!images.length) return 0
  const s = currentSession()
  let added = 0
  let dropped = 0
  const sidAtStart = activeSessionId.value
  for (const f of images) {
    if (!isCurrent(s)) return added
    if (draftRefs.value.length + pendingRefs >= MAX_REFS) { dropped++; continue }
    pendingRefs++
    let blob: Blob
    try {
      const file = f instanceof File ? f : new File([f], `ref.${(f.type.split('/')[1] || 'png')}`, { type: f.type })
      blob = await compressRefFile(file)
    } finally {
      pendingRefs--
    }
    // 压缩期间登出/切账号/切聊天会话:丢弃,不能进入新账号或新会话的草稿
    if (!isCurrent(s) || activeSessionId.value !== sidAtStart) return added
    if (draftRefs.value.length >= MAX_REFS) { dropped++; continue }
    draftRefs.value.push({ blob, url: URL.createObjectURL(blob) })
    added++
  }
  if (dropped) appStore().showError(t('imageStudio.maxRefs'))
  return added
}
/** 手动润色当前草稿:结果直接写回输入框,由用户决定修改或发送。 */
export async function polishDraft(): Promise<void> {
  const text = draftText.value.trim()
  if (!text || polishing.value) return
  const sid = activeSessionId.value
  const run = runFor(sid)
  if (!isLive(run)) return
  const seq = ++polishSeq
  polishingRuns.value = { ...polishingRuns.value, [sid]: seq }
  try {
    const result = await aiEnhancePrompt('image', text, { keyId: aiKeyId.value ?? undefined, model: aiModel.value || undefined })
    if (polishingRuns.value[sid] !== seq || !isLive(run) || activeSessionId.value !== sid) return
    if (draftText.value.trim() === text) {
      draftText.value = result
    } else {
      // 等待期间用户改了输入:不覆盖,提示后可再点一次
      appStore().showError(t('canvasChat.polishInputChanged'))
    }
  } catch (err) {
    if (polishingRuns.value[sid] === seq && isLive(run)) {
      appStore().showError(`${t('canvasChat.polishFailed')}: ${err instanceof Error ? err.message : ''}`)
    }
  } finally {
    if (polishingRuns.value[sid] === seq) {
      const pending = { ...polishingRuns.value }
      delete pending[sid]
      polishingRuns.value = pending
    }
  }
}

export function removeDraftRef(idx: number) {
  const item = draftRefs.value[idx]
  if (!item) return
  URL.revokeObjectURL(item.url)
  draftRefs.value = draftRefs.value.filter((_, i) => i !== idx)
}
export function replaceDraftRef(idx: number, blob: Blob): boolean {
  const item = draftRefs.value[idx]
  if (!item) return false
  URL.revokeObjectURL(item.url)
  const next = [...draftRefs.value]
  next[idx] = { blob, url: URL.createObjectURL(blob) }
  draftRefs.value = next
  return true
}
export function reorderDraftRefs(fromIdx: number, toIdx: number): boolean {
  if (fromIdx === toIdx) return false
  if (fromIdx < 0 || toIdx < 0 || fromIdx >= draftRefs.value.length || toIdx >= draftRefs.value.length) return false
  const next = [...draftRefs.value]
  const [moved] = next.splice(fromIdx, 1)
  next.splice(toIdx, 0, moved)
  draftRefs.value = next
  return true
}
function clearDraftRefs() {
  draftRefs.value.forEach(r => URL.revokeObjectURL(r.url))
  draftRefs.value = []
}
export async function addImageAsRef(img: ChatImage) {
  if (!img.blob) return
  const s = currentSession()
  const added = await addDraftRefs([toRaw(img.blob)])
  if (added && isCurrent(s)) appStore().showSuccess(t('imageStudio.refAdded'))
}

// ===== 请求 =====
interface GenResult { blob?: Blob; error?: string; deliveryUnknown?: boolean; remoteId?: string }

function isHTMLPage(text?: string) {
  return /^\s*(?:<!doctype\s+html\b|<html\b|<head\b|<body\b)/i.test(text || '')
}

// Older IndexedDB records contain the first 300 characters of the proxy page.
export function imageDeliveryUnknown(img: ChatImage) {
  return img.status === 'failed' && (img.deliveryUnknown || isHTMLPage(img.error))
}

export function imageFailureMessage(img: ChatImage): string {
  if (!imageDeliveryUnknown(img)) return img.error || t('imageStudio.generateFailed')
  const code = /^HTTP \d{3}$/.test(img.error || '') ? ` (${img.error})` : ''
  return t('canvasChat.deliveryUnknownHint') + code
}

async function fetchAsset(url: string, s: Session, signal: AbortSignal): Promise<Blob> {
  // 优先直连;上游 CDN 无 CORS 头时走后端代理(与生图工作台一致)
  try {
    const res = await fetch(url, { signal })
    const image = await downloadedImage(res)
    if (image) return image
  } catch (err) {
    if (signal.aborted) throw err
  }
  const proxied = await fetch(`${window.location.origin}/api/v1/image-studio/asset?u=${encodeURIComponent(url)}`, {
    headers: authHeaders(s), signal
  })
  const image = await downloadedImage(proxied)
  if (!image) throw new Error(t('imageStudio.invalidImage'))
  return image
}

// ===== SVG 输出:走对话模型生成矢量代码(与参照项目一致的提取+校验) =====

/** SVG 合法性:仅静态矢量。剔除 xmlns 命名空间声明后再查外链,避免误伤 w3.org 声明 */
const SVG_NS_DECL = /\sxmlns(?::[a-z0-9-]+)?\s*=\s*["']https?:\/\/www\.w3\.org[^"']*["']/gi
/** 协议黑名单:javascript:/data:/blob:/ftp: 与协议相对 //host(在剔除 xmlns 声明后的正文里匹配) */
const SVG_BAD_URL = /(javascript|data|blob|ftp|file):|["']\/\/|=\s*["']\/\/|url\(\s*["']?\/\//i
/** 与参照项目 utils/svg.py 一致的元素白名单(纯静态矢量;不含 script/image/foreignObject/animation),统一小写比对 */
const SVG_ALLOWED_TAGS = new Set([
  'svg', 'g', 'defs', 'path', 'rect', 'circle', 'ellipse', 'line', 'polyline', 'polygon',
  'text', 'tspan', 'title', 'desc', 'metadata', 'style', 'clippath', 'mask', 'pattern',
  'lineargradient', 'radialgradient', 'stop', 'use', 'symbol', 'marker', 'filter',
  'feblend', 'fecolormatrix', 'fecomponenttransfer', 'fecomposite', 'feconvolvematrix',
  'fediffuselighting', 'fedisplacementmap', 'fedistantlight', 'fedropshadow', 'feflood',
  'fefunca', 'fefuncb', 'fefuncg', 'fefuncr', 'fegaussianblur', 'femerge', 'femergenode',
  'femorphology', 'feoffset', 'fepointlight', 'fespecularlighting', 'fespotlight', 'fetile', 'feturbulence'
].map(name => name.toLowerCase()))
/** 节点数上限(防解析/渲染卡顿),对齐参照项目 MAX_SVG_NODES */
const SVG_MAX_TAGS = 100_000

function svgTagNames(source: string): string[] | null {
  const tags: string[] = []
  const re = /<([a-zA-Z][a-zA-Z0-9:-]*)/g
  let m: RegExpExecArray | null
  while ((m = re.exec(source))) {
    tags.push(m[1].split(':').pop()!.toLowerCase())
    if (tags.length > SVG_MAX_TAGS) return null
  }
  return tags
}

export function validateSvg(source: string): boolean {
  if (!source || source.length > 4 * 1024 * 1024) return false
  if (/@import/i.test(source)) return false
  const stripped = source.replace(SVG_NS_DECL, '')
  if (/https?:\/\//i.test(stripped) || SVG_BAD_URL.test(stripped)) return false
  if (/\son[a-z]+\s*=/i.test(stripped)) return false
  // 元素白名单:任何未知/可疑标签(含 script/foreignObject)整体拒绝
  const tags = svgTagNames(stripped)
  if (!tags || !tags.length) return false
  if (tags.some(name => !SVG_ALLOWED_TAGS.has(name))) return false
  // 引用类属性只允许文档内锚点(值以 # 开头),拒绝外链
  if (/(xlink:)?href\s*=\s*["'](?!#)[^"']*["']/i.test(stripped)) return false
  const root = stripped.match(/<svg[\s/>][^>]*>/i)?.[0] ?? ''
  const attr = (name: string) => root.match(new RegExp(`${name}\\s*=\\s*["']([^"']+)["']`, 'i'))?.[1]
  const num = (v?: string) => {
    if (!v) return NaN
    const n = parseFloat(v.replace(/(px|pt|mm|cm)$/i, ''))
    return Number.isFinite(n) ? n : NaN
  }
  let w = num(attr('width'))
  let h = num(attr('height'))
  if (!(w > 0) || !(h > 0)) {
    const vb = (attr('viewBox') || attr('viewbox') || '').trim().split(/[\s,]+/).map(Number)
    if (vb.length === 4 && vb.every(Number.isFinite)) {
      if (!(w > 0)) w = vb[2]
      if (!(h > 0)) h = vb[3]
    }
  }
  if (!(w > 0) || !(h > 0) || w > 8192 || h > 8192 || w * h > 64e6) return false
  return true
}

/** 从对话模型回复文本中提取第一份合法的 <svg>…</svg> 文档 */
export function extractSvgDocument(text: string): string | null {
  const lower = (text || '').toLowerCase()
  let offset = 0
  while (offset <= lower.length) {
    const start = lower.indexOf('<svg', offset)
    if (start < 0) return null
    // 标签边界:<svg 后必须是空白/自闭合/属性,排除 <svgx 之类伪根
    const after = lower[start + 4]
    if (after !== undefined && !/[\s/>]/.test(after)) {
      offset = start + 4
      continue
    }
    const end = lower.indexOf('</svg>', start)
    if (end < 0) return null
    const candidate = text.slice(start, end + '</svg>'.length).trim()
    if (validateSvg(candidate)) return candidate
    offset = start + 4
  }
  return null
}

async function generateSvg(turn: ChatTurn, promptText: string, s: Session, outer: AbortSignal): Promise<GenResult> {
  if (!turn.aiKeyId) return { error: t('canvasChat.svgNeedKey') }
  try {
    const text = await aiEnhancePrompt('svg', promptText, { keyId: turn.aiKeyId, model: turn.aiModel || undefined })
    if (outer.aborted || !isCurrent(s)) return { error: t('canvasChat.stopped') }
    const svg = extractSvgDocument(text)
    if (!svg) return { error: t('canvasChat.svgInvalid') }
    return { blob: new Blob([svg], { type: 'image/svg+xml' }) }
  } catch (err) {
    if (err instanceof StudioSessionChangedError) throw err
    return { error: err instanceof Error ? err.message : t('imageStudio.generateFailed') }
  }
}

// ===== GIF 输出:上游 gif 模型原生生成动图,透传 output_format(与参照项目一致) =====

async function generateGif(turn: ChatTurn, promptText: string, s: Session, outer: AbortSignal, receiptId: string): Promise<GenResult> {
  // 参照项目 build_image_prompt:帧数/帧间隔不进请求体,而是作为提示词约束模型
  const frames = clampGifFrames(turn.gifFrames)
  const frameMs = clampGifFrameMs(turn.gifFrameMs)
  const hint = `\n\n生成格式为 gif。frame_count: ${frames}; frame_duration_ms: ${frameMs}。请输出 ${frames} 帧连贯循环的动画,每帧约 ${frameMs} 毫秒。`
  return generateRaster(turn, promptText + hint, s, outer, receiptId, 'gif')
}

async function generateOne(turn: ChatTurn, promptText: string, s: Session, outer: AbortSignal, receiptId: string): Promise<GenResult> {
  if (turn.format === 'svg') return generateSvg(turn, promptText, s, outer)
  if (turn.format === 'gif') return generateGif(turn, promptText, s, outer, receiptId)
  return generateRaster(turn, promptText, s, outer, receiptId)
}

async function generateRaster(turn: ChatTurn, promptText: string, s: Session, outer: AbortSignal, receiptId: string, forcedFormat?: 'png' | 'gif'): Promise<GenResult> {
  const headers = authHeaders(s)
  headers['X-Image-Submission-ID'] = receiptId
  if (turn.platform === 'kling') headers['Idempotency-Key'] = receiptId
  if (turn.groupId && turn.groupId > 0) headers['X-Image-Studio-Group'] = String(turn.groupId)
  // 网关会将 size 转为 Grok 的 resolution 和 aspect_ratio，其他 OpenAI 专用参数仍需省略。
  const isGrok = usesGrokGeometry(turn.model, turn.platform)
  // 旧记录/兜底模型或 composite 分组按模型前缀识别 OpenAI 图像模型
  const isOpenAI = turn.platform === 'openai' ||
    ((!turn.platform || turn.platform === 'composite') && /^(gpt-image-|dall-e-)/i.test(turn.model))
  // Older drafts may predate the resolved size saved on new turns.
  const effectiveSize = turn.size === 'auto'
    ? sizeForRatio(turn.ratio, effectiveResolution('auto', turn.ratio, turn.format, false, turn.model))
    : turn.size
  // GIF 由上游模型原生输出;普通模式透传用户选择的非 auto 格式(两者都仅 OpenAI 路径支持)
  const chosenFormat = forcedFormat ?? (turn.format !== 'auto' ? turn.format : undefined)
  const outputFormat = isOpenAI && chosenFormat ? chosenFormat : undefined
  const controller = new AbortController()
  const onAbort = () => controller.abort()
  outer.addEventListener('abort', onAbort)
  let timedOut = false
  let timer = window.setTimeout(() => { timedOut = true; controller.abort() }, REQUEST_TIMEOUT_MS)
  const resetTimeout = () => {
    window.clearTimeout(timer)
    timer = window.setTimeout(() => { timedOut = true; controller.abort() }, REQUEST_TIMEOUT_MS)
  }
  try {
    let res: Response
    if (turn.refs.length) {
      const form = new FormData()
      form.append('model', turn.model)
      form.append('prompt', promptText)
      if (effectiveSize !== 'auto') form.append('size', effectiveSize)
      if (!isGrok) {
        if (turn.quality !== 'auto') form.append('quality', turn.quality)
        if (outputFormat) form.append('output_format', outputFormat)
      }
      turn.refs.forEach((b, i) => {
        const raw = toRaw(b)
        form.append('image', new File([raw], `ref-${i + 1}.${raw.type.split('/')[1] || 'png'}`, { type: raw.type || 'image/png' }))
      })
      res = await fetch(`${window.location.origin}/api/v1/image-studio/edits`, {
        method: 'POST', headers, body: form, signal: controller.signal
      })
    } else {
      const payload = {
        model: turn.model,
        prompt: promptText,
        size: turn.relayResolution || effectiveSize === 'auto' ? undefined : effectiveSize,
        resolution: turn.relayResolution,
        quality: isGrok || turn.platform === 'kling' || turn.quality === 'auto' ? undefined : turn.quality,
        aspect_ratio: turn.platform === 'kling' && turn.ratio !== 'auto' ? turn.ratio : undefined,
        output_format: outputFormat,
        n: 1
      }
      res = await fetch(`${window.location.origin}/api/v1/image-studio/generations`, {
        method: 'POST',
        headers: { ...headers, 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
        signal: controller.signal
      })
    }
    if (!controller.signal.aborted) resetTimeout()
    // A proxy can close the connection after the upstream has accepted the work.
    // Never persist its HTML as an error message or automatically repeat the POST.
    const text = await res.text()
    let body: { id?: string; error?: { message?: string } | string; message?: string; data?: Array<{ b64_json?: string; url?: string }> } | null = null
    try { body = text ? JSON.parse(text) : null } catch { body = null }
    const errMsg = (typeof body?.error === 'string' ? body.error : body?.error?.message) || body?.message
    if (isHTMLPage(errMsg) || (!body && (isHTMLPage(text) || !text.trim() || res.ok || res.status >= 500))) {
      return { deliveryUnknown: true, error: res.ok ? undefined : `HTTP ${res.status}` }
    }
    if (!res.ok || body?.error) return { error: imageRequestFailure(res.status, body) }
    if (turn.platform === 'kling' && isImageTaskID(body?.id)) return { remoteId: body.id }
    const first = body?.data?.[0]
    if (!first) return { error: imageRequestFailure(res.status, body) }
    const blob = first.b64_json
      ? blobFromB64(first.b64_json)
      : (first.url ? await fetchAsset(first.url, s, controller.signal) : undefined)
    return blob ? { blob } : { error: t('imageStudio.generateFailed') }
  } catch (err) {
    if (err instanceof StudioSessionChangedError) throw err
    if (controller.signal.aborted || (err instanceof DOMException && err.name === 'AbortError')) {
      return { deliveryUnknown: true, error: timedOut ? undefined : t('canvasChat.stopped') }
    }
    if (err instanceof TypeError || (err instanceof Error && err.message === t('imageStudio.invalidImage'))) return { deliveryUnknown: true }
    return { error: err instanceof Error ? err.message : t('imageStudio.generateFailed') }
  } finally {
    window.clearTimeout(timer)
    outer.removeEventListener('abort', onAbort)
  }
}

async function imageSizeOf(blob: Blob): Promise<string> {
  try {
    const bmp = await createImageBitmap(blob)
    const out = `${bmp.width}x${bmp.height}`
    bmp.close()
    return out
  } catch {
    return ''
  }
}

function findTurn(sid: string, turnId: string): ChatTurn | undefined {
  return turnStore.value[sid]?.find(x => x.id === turnId)
}

/** 为某轮生成指定的待定图片(并发 PARALLEL),每张完成即回填并落盘 */
async function runImages(turnId: string, imageIds: string[], run: Run, recoverOnly = false) {
  if (!isLive(run)) return
  const turn = findTurn(run.sid, turnId)
  if (!turn) return
  const controller = new AbortController()
  controllers.set(turnId, controller)
  turn.status = 'running'
  turn.startedAt = Date.now()
  persist(turn, run)
  syncTicker()
  const started = performance.now()
  const promptText = turn.polished || turn.prompt
  const queue = [...imageIds]
  const worker = async () => {
    while (queue.length) {
      if (!isLive(run)) return
      const id = queue.shift()!
      const img = turn.images.find(x => x.id === id)
      if (!img) continue
      if (controller.signal.aborted) {
        img.status = 'failed'
        img.error = t('canvasChat.stopped')
        continue
      }
      if (!recoverOnly && turn.format !== 'svg') {
        img.receiptId = studioId()
        img.remoteId = undefined
        persist(turn, run)
      }
      let result: GenResult = recoverOnly
        ? { deliveryUnknown: true, error: img.error }
        : await generateOne(turn, promptText, run, controller.signal, img.receiptId || '')
      if (result.deliveryUnknown && !img.remoteId && img.receiptId && isLive(run) && !controller.signal.aborted) {
        const image = await recoverImageDelivery(img.receiptId, () => authHeaders(run), controller.signal)
        if (image && isLive(run) && !controller.signal.aborted) {
          try {
            if (isImageTaskID(image.id)) result = { remoteId: image.id }
            const blob = image.b64_json ? blobFromB64(image.b64_json) : image.url ? await fetchAsset(image.url, run, controller.signal) : null
            if (blob) result = { blob }
          } catch { /* Leave the original receipt available for another lookup. */ }
        }
      }
      if (!isLive(run)) return
      if (result.remoteId) {
        img.remoteId = result.remoteId
        persist(turn, run)
      }
      if (img.remoteId && controller.signal.aborted) result = { deliveryUnknown: true }
      if (img.remoteId && isLive(run) && !controller.signal.aborted) {
        result = await finishImageTask(img.remoteId, () => authHeaders(run), controller.signal)
      }
      // 请求返回时会话已清空/删除或账号已切换:结果作废,不改状态、不写库
      if (!isLive(run)) return
      const actualSize = result.blob ? await imageSizeOf(result.blob) : undefined
      if (!isLive(run)) return
      img.deliveryUnknown = result.deliveryUnknown
      if (!result.deliveryUnknown) img.receiptId = undefined
      if (result.blob) {
        img.actualSize = actualSize
        img.blob = result.blob
        img.status = 'done'
        img.error = undefined
        const s = findSession(run.sid)
        if (s) s.imageCount++
      } else {
        img.status = 'failed'
        img.error = result.error
      }
      persist(turn, run)
    }
  }
  try {
    await Promise.all(Array.from({ length: Math.min(PARALLEL, queue.length) }, worker))
  } catch (err) {
    if (!(err instanceof StudioSessionChangedError)) throw err
  } finally {
    if (controllers.get(turnId) === controller) controllers.delete(turnId)
    syncTicker()
  }
  if (!isLive(run)) return
  turn.ms = Math.round(performance.now() - started)
  turn.status = controller.signal.aborted
    ? 'cancelled'
    : (turn.images.some(img => img.status === 'done') ? 'done' : 'failed')
  persist(turn, run)
  const s = findSession(run.sid)
  if (s) { s.lastTs = Math.max(s.lastTs, Date.now()); persistSession(run) }
  // 后台会话完成:打角标
  if (run.sid !== activeSessionId.value && !controller.signal.aborted) {
    setNotice(run.sid, turn.images.some(img => img.status === 'failed') ? 'error' : 'done')
  }
}

function newImages(n: number, kind?: 'variant'): ChatImage[] {
  return Array.from({ length: n }, () => ({ id: uid(), status: 'pending' as const, kind }))
}

/** 新轮次入会话:更新会话元信息并落库(首轮会让未保存会话正式落库) */
function pushTurn(turn: ChatTurn, run: Run) {
  turnStore.value[run.sid].push(turn)
  const s = findSession(run.sid)
  if (s) {
    if (!s.title) s.title = buildSessionTitle(turn.prompt)
    s.turnCount++
    s.lastTs = Date.now()
  }
  unsavedIds.delete(run.sid)
  persistSession(run)
}

// ===== 对外操作 =====
export async function sendDraft(extraPromptSuffix = '') {
  const rawText = draftText.value.trim()
  if (!rawText || busy.value) return
  const suffix = extraPromptSuffix.trim()
  const text = suffix ? `${rawText}，${suffix}`.slice(0, 4000) : rawText
  const option = models.value.find(o => o.id === model.value && (modelGroupId.value == null || o.group_id === modelGroupId.value))
  if (!option) {
    appStore().showError(initError.value || t('imageStudio.noImageModels'))
    return
  }
  if (option.image_capabilities) {
    const caps = option.image_capabilities
    if (draftRefs.value.length || pendingRefs || format.value !== 'auto' || count.value !== 1 ||
        Array.from(text).length > caps.prompt_max || (ratio.value !== 'auto' && !caps.ratios.includes(ratio.value)) ||
        (resolution.value !== 'auto' && !caps.resolutions.includes(resolution.value))) {
      appStore().showError(t('imageStudio.textOnlyHint'))
      return
    }
  }
  if (!option.image_capabilities && !CHAT_RESOLUTIONS.some(tier => tier === resolution.value)) {
    appStore().showError(t('imageStudio.invalidParameters'))
    return
  }
  // SVG 由对话模型生成,提前拦截未配置润色密钥的情况(此时草稿尚未清空)
  if (format.value === 'svg' && !aiKeyId.value) {
    appStore().showError(t('canvasChat.svgNeedKey'))
    return
  }
  // 参考图压缩尚未完成或已存在时,SVG 不适用:回落 auto 再发送(压缩竞态下 UI watch 可能未触发)
  if (format.value === 'svg' && (draftRefs.value.length || pendingRefs > 0)) {
    format.value = 'auto'
    saveSettings()
  }
  count.value = clampCount(count.value)
  // 提交即快照全部草稿与参数:润色等待期间用户继续编辑的内容属于下一条,不混入本次
  // GIF/SVG 输出固定产出一张(动图/矢量图),张数选择对它们无意义
  const singleOutput = format.value === 'gif' || format.value === 'svg'
  const effCount = singleOutput ? 1 : clampCount(count.value)
  const snapshot = {
    text,
    refs: draftRefs.value.map(r => toRaw(r.blob)),
    option: { ...option },
    ratio: ratio.value,
    resolution: option.image_capabilities ? resolution.value : effectiveResolution(resolution.value, ratio.value, format.value, usesGrokGeometry(option.id, option.platform), option.id),
    quality: quality.value,
    count: effCount,
    format: format.value,
    gifFrames: clampGifFrames(gifFrames.value),
    gifFrameMs: clampGifFrameMs(gifFrameMs.value),
    aiKeyId: aiKeyId.value ?? undefined,
    aiModel: aiModel.value || undefined
  }
  draftText.value = ''
  writeStoredDraftText(sessionOwnerKey(), activeSessionId.value, '')
  if (!lockDraftRefs.value) clearDraftRefs()
  const run = runFor(activeSessionId.value)

  const turn: ChatTurn = {
    id: uid(),
    sessionId: run.sid,
    ts: Date.now(),
    prompt: snapshot.text,
    refs: snapshot.refs,
    model: snapshot.option.id,
    groupId: snapshot.option.group_id,
    platform: snapshot.option.platform,
    relayResolution: snapshot.option.image_capabilities ? snapshot.resolution : undefined,
    ratio: snapshot.ratio,
    size: sizeForRatio(snapshot.ratio, snapshot.resolution),
    quality: snapshot.quality,
    count: snapshot.count,
    format: snapshot.format,
    gifFrames: snapshot.gifFrames,
    gifFrameMs: snapshot.gifFrameMs,
    aiKeyId: snapshot.aiKeyId,
    aiModel: snapshot.aiModel,
    unitPrice: resolveImageUnitPrice(snapshot.option, snapshot.resolution, snapshot.format) ?? undefined,
    status: 'running',
    images: newImages(snapshot.count)
  }
  pushTurn(turn, run)
  await runImages(turn.id, turn.images.map(i => i.id), run)
}

/** 重绘:同参数(提示词/参考图/模型/画幅/质量/张数/格式)在同一会话新开一轮 */
export async function redrawTurn(source: ChatTurn) {
  if (sessionBusy(source.sessionId)) return
  const run = runFor(source.sessionId)
  if (!isLive(run)) return
  const turn: ChatTurn = {
    ...plain(source),
    id: uid(),
    ts: Date.now(),
    origin: 'redraw',
    status: 'running',
    ms: undefined,
    startedAt: undefined,
    count: clampCount(source.count),
    images: newImages(clampCount(source.count))
  }
  pushTurn(turn, run)
  await runImages(turn.id, turn.images.map(i => i.id), run)
}

/** 变体:沿用该轮提示词与参考图,在同一轮追加一张新图(新随机种子) */
export async function variantOf(turn: ChatTurn) {
  if (sessionBusy(turn.sessionId)) return
  const run = runFor(turn.sessionId)
  const extra = newImages(1, 'variant')
  turn.images.push(...extra)
  await runImages(turn.id, extra.map(i => i.id), run)
}

export async function recoverOriginalImage(turn: ChatTurn, img: ChatImage) {
  if (!img.receiptId || sessionBusy(turn.sessionId) || !imageDeliveryUnknown(img)) return
  img.status = 'pending'
  await runImages(turn.id, [img.id], runFor(turn.sessionId), true)
  if (imageDeliveryUnknown(img)) appStore().showError(t('imageStudio.originalUnavailable'))
}

/** 失败图重试:原位重新生成 */
export async function retryImage(turn: ChatTurn, img: ChatImage) {
  if (sessionBusy(turn.sessionId) || img.status !== 'failed') return
  img.status = 'pending'
  img.error = undefined
  img.deliveryUnknown = undefined
  await runImages(turn.id, [img.id], runFor(turn.sessionId))
}

/** 一键重试本轮全部失败图片（并发重跑，无需一张张干等） */
export async function retryFailedTurn(turn: ChatTurn) {
  if (sessionBusy(turn.sessionId)) return
  const failed = turn.images.filter(img => img.status === 'failed')
  if (!failed.length) return
  for (const img of failed) {
    img.status = 'pending'
    img.error = undefined
    img.deliveryUnknown = undefined
  }
  await runImages(turn.id, failed.map(img => img.id), runFor(turn.sessionId))
}

/** 将成品图片直接以 PNG 写入系统剪贴板（便于直接粘贴到微信/文档/对话区） */
export async function copyImageToClipboard(blob: Blob): Promise<boolean> {
  if (typeof navigator === 'undefined' || !navigator.clipboard?.write || typeof ClipboardItem === 'undefined') {
    appStore().showError(t('canvasChat.imageCopyFailed'))
    return false
  }
  try {
    let pngBlob: Blob = blob
    if (blob.type !== 'image/png') {
      const url = URL.createObjectURL(blob)
      try {
        const img = await new Promise<HTMLImageElement>((resolve, reject) => {
          const el = new Image()
          el.onload = () => resolve(el)
          el.onerror = () => reject(new Error('decode failed'))
          el.src = url
        })
        const canvas = document.createElement('canvas')
        canvas.width = img.naturalWidth || img.width || 1024
        canvas.height = img.naturalHeight || img.height || 1024
        const ctx = canvas.getContext('2d')
        if (!ctx) throw new Error('canvas unavailable')
        ctx.drawImage(img, 0, 0)
        pngBlob = await new Promise<Blob>((resolve, reject) => {
          canvas.toBlob(b => (b ? resolve(b) : reject(new Error('toBlob failed'))), 'image/png')
        })
      } finally {
        URL.revokeObjectURL(url)
      }
    }
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': pngBlob })])
    appStore().showSuccess(t('canvasChat.imageCopied'))
    return true
  } catch {
    appStore().showError(t('canvasChat.imageCopyFailed'))
    return false
  }
}

/** 停止当前会话的全部进行中轮次 */
export function stopAll() {
  abortSession(activeSessionId.value)
}

export async function deleteTurn(id: string) {
  if (controllers.has(id)) return
  const sid = Object.keys(turnStore.value).find(k => turnStore.value[k].some(x => x.id === id))
  if (!sid) return
  const run = runFor(sid)
  const target = turnStore.value[sid].find(x => x.id === id)!
  turnStore.value[sid] = turnStore.value[sid].filter(x => x.id !== id)
  releaseBlobs(blobsOf(target))
  const s = findSession(sid)
  if (s) {
    s.turnCount = Math.max(0, s.turnCount - 1)
    s.imageCount = Math.max(0, s.imageCount - target.images.filter(i => i.status === 'done').length)
  }
  await enqueueWrite(async () => {
    await dbTx(run.owner, ['turns', 'sessions', 'asset-deletions'], 'readwrite', tx => {
      tx.objectStore('asset-deletions').put({ id: `${id}:*`, turnId: id, imageId: '*' })
      const turns = tx.objectStore('turns')
      turns.delete(id)
      const req = turns.index('session_ts').getAll(IDBKeyRange.bound([sid, -Infinity], [sid, Infinity]))
      const session = tx.objectStore('sessions').get(sid)
      session.onsuccess = () => {
        if (!session.result) return
        const records = req.result as ChatTurn[]
        tx.objectStore('sessions').put({ ...session.result, turnCount: records.length, imageCount: records.reduce((n, turn) => n + turn.images.filter(image => image.status === 'done').length, 0) })
      }
    })
    if (isCurrent(run)) notifyStudioChange('chat', run.owner)
  }).catch(() => { if (isCurrent(run)) reportSaveError() })
}

/** 清空当前会话的轮次(会话本身保留,标题重置) */
export async function clearConversation() {
  const sid = activeSessionId.value
  if (!sid) return
  // 递增会话代际:旧轮次的 worker 在请求返回后不再改状态/写库
  bumpGen(sid)
  abortSession(sid)
  forgetControllers(sid)
  const pendingPolish = { ...polishingRuns.value }
  delete pendingPolish[sid]
  polishingRuns.value = pendingPolish
  const list = turnStore.value[sid] ?? []
  turnStore.value = { ...turnStore.value, [sid]: [] }
  releaseBlobs(list.flatMap(blobsOf))
  olderMap.value = { ...olderMap.value, [sid]: false }
  sessionLimits.delete(sid)
  clearNotice(sid)
  const s = findSession(sid)
  if (s) { s.title = ''; s.turnCount = 0; s.imageCount = 0 }
  const owner = sessionOwnerKey()
  if (unsavedIds.has(sid)) return
  const record = s ? { ...toRaw(s) } : null
  await enqueueWrite(() => dbTx(owner, ['turns', 'sessions'], 'readwrite', tx => {
    const range = IDBKeyRange.bound([sid, -Infinity], [sid, Infinity])
    const st = tx.objectStore('turns')
    const req = st.index('session_ts').openKeyCursor(range)
    req.onsuccess = () => {
      const c = req.result
      if (c) { st.delete(c.primaryKey); c.continue() }
    }
    if (record) tx.objectStore('sessions').put(record)
  })).catch(() => appStore().showError(t('canvasChat.saveFailed')))
}

export function downloadImage(turn: ChatTurn, img: ChatImage) {
  if (!img.blob) return
  const ext = imageFileExtension(img.blob)
  const a = document.createElement('a')
  a.href = blobUrl(img.blob)
  a.download = `chat-draw-${turn.ts}-${turn.images.indexOf(img) + 1}.${ext}`
  a.click()
}

/** 登出/切换账号:中止请求并清空内存中的全部会话 */
export function resetChatDrawSession() {
  sessionEpoch++
  polishSeq++
  controllers.forEach(c => c.abort())
  controllers.clear()
  syncTicker()
  unsavedIds.clear()
  loadPromises.clear()
  sessionGen.clear()
  polishingRuns.value = {}
  sessionRecords.value = []
  turnStore.value = {}
  olderMap.value = {}
  sessionLimits.clear()
  loadingOlder.value = false
  sessionNotices.value = {}
  activeSessionId.value = ''
  for (const entry of sessionDrafts.values()) entry.refs.forEach(r => URL.revokeObjectURL(r.url))
  sessionDrafts.clear()
  restoringDraft = true
  draftText.value = ''
  clearDraftRefs()
  restoringDraft = false
  revokeAllUrls()
  initOwner = ''
  modelGroupId.value = null
  initPromise = null
  sessionsLoaded.value = false
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', resetChatDrawSession)
}

/** Asset views read all sessions without changing the currently selected chat. */
export const chatAssetRevision = ref(0)
export async function listChatAssetTurns(): Promise<ChatTurn[]> {
  const session = currentSession()
  await writeChain
  const saved = await dbTx<ChatTurn[]>(session.owner, ['turns'], 'readonly', tx => tx.objectStore('turns').getAll())
  if (!isCurrent(session)) return []
  const merged = new Map(saved.map(turn => [turn.id, turn]))
  for (const list of Object.values(turnStore.value)) for (const turn of list) {
    if (!merged.has(turn.id) || controllers.has(turn.id)) merged.set(turn.id, turn)
  }
  return [...merged.values()]
}
export async function toggleChatImageStar(turnId: string, imageId: string): Promise<boolean> {
  const session = currentSession()
  let nextVal = false
  for (const list of Object.values(turnStore.value)) {
    const turn = list.find(item => item.id === turnId)
    const img = turn?.images.find(image => image.id === imageId)
    if (img) {
      img.starred = !img.starred
      nextVal = img.starred
      break
    }
  }
  await enqueueWrite(async () => {
    if (!isCurrent(session)) return
    const saved = await dbTx<boolean | undefined>(session.owner, ['turns'], 'readwrite', tx => {
      const store = tx.objectStore('turns')
      const req = store.get(turnId)
      let result: boolean | undefined
      req.onsuccess = () => {
        const turn = req.result as ChatTurn | undefined
        const img = turn?.images.find(image => image.id === imageId)
        if (!turn || !img) return
        img.starred = !img.starred
        result = img.starred
        store.put(turn)
      }
      return () => result
    })
    if (typeof saved === 'boolean') nextVal = saved
    if (isCurrent(session)) {
      chatAssetRevision.value++
      notifyStudioChange('chat', session.owner)
    }
  }).catch(() => { /* Ignore transient star write failure */ })
  return nextVal
}

export async function deleteChatAsset(turnId: string, imageId: string) {
  const session = currentSession()
  await enqueueWrite(async () => {
    if (!isCurrent(session)) return
    const result = await dbTx<{ turn?: ChatTurn; removed?: Blob; imageCount?: number }>(session.owner, ['turns', 'sessions', 'asset-deletions'], 'readwrite', tx => {
      const turns = tx.objectStore('turns'), request = turns.get(turnId)
      let result: { turn?: ChatTurn; removed?: Blob; imageCount?: number } = {}
      request.onsuccess = () => {
        const turn = request.result as ChatTurn | undefined
        if (!turn) return
        const image = turn.images.find(image => image.id === imageId && image.status === 'done')
        if (!image) return
        tx.objectStore('asset-deletions').put({ id: `${turnId}:${imageId}`, turnId, imageId })
        turn.images = turn.images.filter(image => image.id !== imageId)
        turns.put(turn)
        result = { turn, removed: image.blob }
        const savedSession = tx.objectStore('sessions').get(turn.sessionId)
        savedSession.onsuccess = () => {
          if (!savedSession.result) return
          result.imageCount = Math.max(0, savedSession.result.imageCount - 1)
          tx.objectStore('sessions').put({ ...savedSession.result, imageCount: result.imageCount })
        }
      }
      return () => result
    })
    if (!isCurrent(session) || !result.turn) return
    const live = turnStore.value[result.turn.sessionId]?.find(turn => turn.id === turnId)
    if (live) live.images = live.images.filter(image => image.id !== imageId)
    const record = findSession(result.turn.sessionId)
    if (record && result.imageCount !== undefined) record.imageCount = result.imageCount
    if (result.removed) releaseBlobs([result.removed])
    notifyStudioChange('chat', session.owner)
  })
}

// Refresh only records already loaded by this page. Active workers keep their
// object identity, while deletion marks remove images even from stale workers.
let refreshingAssets = false
onStudioChange('chat', () => { void refreshExternalChatAssets() })
async function refreshExternalChatAssets() {
  if (refreshingAssets) return
  const session = currentSession()
  refreshingAssets = true
  try {
    await writeChain
    const loadedSids = Object.keys(turnStore.value)
    const [savedLists, sessions, deleted] = await Promise.all([
      Promise.all(loadedSids.map(sid => dbSessionTurns(session.owner, sid, (sessionLimits.get(sid) ?? LOAD_LIMIT) + 1))),
      dbAllSessions(session.owner),
      dbTx<{ turnId: string; imageId: string }[]>(session.owner, ['asset-deletions'], 'readonly', tx => tx.objectStore('asset-deletions').getAll())
    ])
    if (!isCurrent(session)) return
    const saved = savedLists.flatMap((list, i) => list.slice(0, sessionLimits.get(loadedSids[i]) ?? LOAD_LIMIT))
    const byId = new Map(saved.map(turn => [turn.id, turn]))
    const oldBlobs = Object.values(turnStore.value).flatMap(list => list.flatMap(blobsOf))
    for (const [sid, list] of Object.entries(turnStore.value)) {
      turnStore.value[sid] = list.flatMap(turn => {
        const current = byId.get(turn.id)
        if (controllers.has(turn.id)) {
          const excluded = new Set(deleted.filter(item => item.turnId === turn.id).map(item => item.imageId))
          if (excluded.has('*')) { controllers.get(turn.id)?.abort(); return [] }
          turn.images = turn.images.filter(image => !excluded.has(image.id))
          return [turn]
        }
        return current ? [current] : []
      })
    }
    releaseBlobs(oldBlobs)
    for (const saved of sessions) {
      const local = findSession(saved.id)
      if (local && !runningSessionIds.value.has(saved.id)) Object.assign(local, saved)
    }
    chatAssetRevision.value++
  } catch { /* A later asset read can retry unavailable storage. */ }
  finally { refreshingAssets = false }
}
