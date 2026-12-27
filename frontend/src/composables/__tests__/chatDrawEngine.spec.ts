import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { IDBFactory, IDBKeyRange } from 'fake-indexeddb'
import { ref } from 'vue'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}
const tick = () => new Promise(r => setTimeout(r, 0))
async function settle(n = 20) { for (let i = 0; i < n; i++) await tick() }

const h = vi.hoisted(() => ({
  compress: vi.fn(async (f: File) => f),
  enhance: vi.fn(async (_k: string, p: string) => p),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))

vi.mock('@/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: h.showSuccess, showError: h.showError })
}))
vi.mock('../useImageStudioEngine', () => ({
  MAX_REFS: 8,
  QUALITIES: ['auto', 'high', 'medium', 'low'],
  models: ref([{ id: 'gpt-image-2', group_id: 1, group_name: 'g' }]),
  model: ref('gpt-image-2'),
  initError: ref(''),
  loadModels: vi.fn(async () => undefined),
  blobFromB64: (b64: string) => new Blob([b64], { type: 'image/png' }),
  compressRefFile: h.compress
}))
vi.mock('../useAIPrompt', () => ({
  aiEnhancePrompt: h.enhance,
  aiKeyId: ref(1),
  aiModel: ref('chat')
}))

function switchAccount(id: number) {
  const oldValue = localStorage.getItem('auth_user')
  const newValue = JSON.stringify({ id })
  localStorage.setItem('auth_user', newValue)
  localStorage.setItem('auth_token', `token-${id}`)
  window.dispatchEvent(new StorageEvent('storage', { key: 'auth_user', oldValue, newValue }))
}
const png = (name = 'a.png') => new File(['x'], name, { type: 'image/png' })

describe('chat draw engine races', () => {
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 1 }))
    localStorage.setItem('auth_token', 'token-1')
    vi.stubGlobal('indexedDB', new IDBFactory())
    vi.stubGlobal('IDBKeyRange', IDBKeyRange)
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn().mockReturnValue('blob:test')
      static revokeObjectURL = vi.fn()
    })
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 1, height: 1, close() {} })))
    h.compress.mockReset().mockImplementation(async (f: File) => f)
    h.enhance.mockReset().mockImplementation(async (_k: string, p: string) => p)
    h.showError.mockReset()
  })
  afterEach(() => {
    window.dispatchEvent(new Event('studio-session-ended'))
    vi.unstubAllGlobals()
  })

  it('calculates every ratio at the selected resolution with pixel alignment', async () => {
    const e = await import('../useChatDrawEngine')
    const expected = [
      ['1:1', '1024x1024', '2048x2048', '3840x3840'],
      ['3:2', '1024x688', '2048x1360', '3840x2560'],
      ['2:3', '688x1024', '1360x2048', '2560x3840'],
      ['4:3', '1024x768', '2048x1536', '3840x2880'],
      ['3:4', '768x1024', '1536x2048', '2880x3840'],
      ['16:9', '1024x576', '2048x1152', '3840x2160'],
      ['9:16', '576x1024', '1152x2048', '2160x3840'],
      ['21:9', '1024x432', '2048x880', '3840x1648']
    ]
    for (const [ratio, ...sizes] of expected) {
      e.CHAT_RESOLUTIONS.slice(1).forEach((resolution, index) => {
        expect(e.sizeForRatio(ratio, resolution)).toBe(sizes[index])
      })
    }
    expect(e.sizeForRatio('16:9', 'auto')).toBe('auto')
    expect(e.sizeForRatio('auto', '1k')).toBe('auto')
    expect(e.sizeForRatio('auto', 'auto')).toBe('auto')
  })

  it('persists resolution per account and defaults missing or invalid settings to auto', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    expect(e.resolution.value).toBe('auto')
    e.ratio.value = '16:9'
    e.resolution.value = '1k'
    e.saveSettings()
    expect(JSON.parse(localStorage.getItem('chat_draw_settings:user-1')!)).toMatchObject({ ratio: '16:9', resolution: '1k' })
    switchAccount(2)
    await e.initChatDraw()
    expect(e.resolution.value).toBe('auto')
    localStorage.setItem('chat_draw_settings:user-3', JSON.stringify({ resolution: '4k' }))
    switchAccount(3)
    await e.initChatDraw()
    expect(e.resolution.value).toBe('4k')
    localStorage.setItem('chat_draw_settings:user-4', JSON.stringify({ resolution: '8k' }))
    switchAccount(4)
    await e.initChatDraw()
    expect(e.resolution.value).toBe('auto')
    switchAccount(1)
    await e.initChatDraw()
    expect(e.resolution.value).toBe('1k')
    expect(e.ratio.value).toBe('16:9')
  })

  it.each([
    ['2k', '16:9', '2048x1152', false],
    ['2k', '9:16', '1152x2048', true],
    ['4k', '16:9', '3840x2160', true],
    ['4k', '9:16', '2160x3840', false]
  ] as const)('sends %s at %s as %s and keeps it when redrawing', async (resolution, ratio, size, withRefs) => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    e.ratio.value = ratio
    e.resolution.value = resolution
    e.draftText.value = 'landscape'
    if (withRefs) await e.addDraftRefs([png()])
    await e.sendDraft()
    e.resolution.value = 'auto'
    await e.redrawTurn(e.turns.value[0])
    expect(e.turns.value.map(turn => turn.size)).toEqual([size, size])
    expect(fetchMock).toHaveBeenCalledTimes(2)
    for (const [, init] of fetchMock.mock.calls) {
      expect(withRefs ? (init.body as FormData).get('size') : JSON.parse(init.body as string).size).toBe(size)
    }
  })

  it('uses the requested tier price only when configured', async () => {
    const e = await import('../useChatDrawEngine')
    const option = { unit_prices: { '1k': 0.01, auto: 0.02, '2k': 0.03, '4k': 0.05 } }
    expect(e.resolveImageUnitPrice(option, '4k')).toBe(0.05)
    expect(e.resolveImageUnitPrice(option, '2k')).toBe(0.03)
    expect(e.resolveImageUnitPrice({ unit_prices: { auto: 0.02, '1k': 0.01 } }, '4k')).toBeNull()
    expect(e.effectiveResolution('4k', '1:1', 'svg', false)).toBe('auto')
    expect(e.effectiveResolution('4k', 'auto', 'png', false)).toBe('auto')
    const tier = e.effectiveResolution('auto', '16:9', 'png', false, 'nano-banana-3')
    expect(tier).toBe('1k')
    expect(e.sizeForRatio('16:9', tier)).toBe('1024x576')
    expect(e.resolveImageUnitPrice({ unit_prices: { auto: 1, '1k': 0.5 } }, tier)).toBe(0.5)
    expect(e.effectiveResolution('auto', 'auto', 'png', false, 'nano-banana-3')).toBe('auto')
    expect(e.effectiveResolution('2k', '16:9', 'png', false, 'nano-banana-3')).toBe('2k')
  })

  it.each([true, false])('passes Grok geometry to the gateway without OpenAI-only parameters (refs: %s)', async withRefs => {
    const studio = await import('../useImageStudioEngine')
    studio.models.value = [{ id: 'grok-imagine-image', group_id: 1, group_name: 'g', platform: 'composite' }]
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    e.model.value = 'grok-imagine-image'
    e.ratio.value = '16:9'
    e.resolution.value = '2k'
    e.quality.value = 'high'
    e.format.value = 'png'
    e.draftText.value = 'landscape'
    if (withRefs) await e.addDraftRefs([png()])
    await e.sendDraft()
    const body = fetchMock.mock.calls[0][1].body
    const fields = withRefs ? Object.fromEntries((body as FormData).entries()) : JSON.parse(body as string)
    expect(fields.size).toBe('2048x1152')
    expect(fields).not.toHaveProperty('quality')
    expect(fields).not.toHaveProperty('output_format')
    expect(e.effectiveResolution('4k', '16:9', 'png', true)).toBe('auto')
  })

  it('keeps the submitted size for requests and redraws after resolution changes', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    e.ratio.value = '16:9'
    e.resolution.value = '1k'
    e.draftText.value = 'landscape'
    const sending = e.sendDraft()
    e.resolution.value = 'auto'
    await sending
    expect(e.turns.value[0].size).toBe('1024x576')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string).size).toBe('1024x576')
    await e.redrawTurn(e.turns.value[0])
    expect(e.turns.value[1].size).toBe('1024x576')
    expect(JSON.parse(fetchMock.mock.calls[1][1].body as string).size).toBe('1024x576')
  })

  it.each([false, true])('omits size for auto ratio or resolution (with references: %s)', async withRefs => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    e.ratio.value = 'auto'
    e.resolution.value = '1k'
    e.draftText.value = 'automatic framing'
    if (withRefs) await e.addDraftRefs([png()])
    await e.sendDraft()
    expect(e.turns.value[0].size).toBe('auto')
    const body = fetchMock.mock.calls[0][1].body
    if (withRefs) expect((body as FormData).has('size')).toBe(false)
    else expect(JSON.parse(body as string)).not.toHaveProperty('size')
  })

  it('P1-1 drops refs whose compression finishes after an account switch', async () => {
    const e = await import('../useChatDrawEngine')
    const gate = deferred<File>()
    h.compress.mockImplementationOnce(() => gate.promise)
    const pending = e.addDraftRefs([png()])
    switchAccount(2)
    gate.resolve(png())
    await pending
    expect(e.draftRefs.value).toHaveLength(0)
  })

  it('P2-6 concurrent adds never exceed MAX_REFS', async () => {
    const e = await import('../useChatDrawEngine')
    const gates = Array.from({ length: 12 }, () => deferred<File>())
    gates.forEach(g => h.compress.mockImplementationOnce(() => g.promise))
    const a = e.addDraftRefs(Array.from({ length: 6 }, () => png()))
    const b = e.addDraftRefs(Array.from({ length: 6 }, () => png()))
    for (let i = 0; i < 12; i++) { gates[i].resolve(png()); await tick() }
    await Promise.all([a, b])
    expect(e.draftRefs.value.length).toBeLessThanOrEqual(8)
    expect(h.showError).toHaveBeenCalledWith('imageStudio.maxRefs')
  })

  it('P2-3 blocks sending until the first load finishes and keeps new turns', async () => {
    const e = await import('../useChatDrawEngine')
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => undefined)))
    const first = e.initChatDraw()
    const second = e.initChatDraw()
    e.draftText.value = 'hello'
    expect(e.busy.value).toBe(true)
    await e.sendDraft()
    expect(e.turns.value).toHaveLength(0)
    await Promise.all([first, second])
    expect(e.loaded.value).toBe(true)
    void e.sendDraft()
    await settle()
    expect(e.turns.value).toHaveLength(1)
    // Returning to the tab must not re-read the DB and wipe the running turn.
    await e.initChatDraw()
    expect(e.turns.value).toHaveLength(1)
  })

  it('P2-2 cleared turns do not come back after their request aborts', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', vi.fn((_u: string, init: RequestInit) => new Promise((_res, rej) => {
      init.signal?.addEventListener('abort', () => rej(new DOMException('aborted', 'AbortError')))
    })))
    e.draftText.value = 'cat'
    const sending = e.sendDraft()
    await settle()
    await e.clearConversation()
    await sending
    await settle()
    expect(e.turns.value).toHaveLength(0)
    window.dispatchEvent(new Event('studio-session-ended'))
    await e.initChatDraw()
    expect(e.turns.value).toHaveLength(0)
  })

  it('polishDraft: 旧账号的润色完成不得写入新账号输入框', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    e.draftText.value = 'old'
    const oldPolish = deferred<string>()
    h.enhance.mockImplementationOnce(() => oldPolish.promise)
    const p1 = e.polishDraft()
    switchAccount(2)
    await e.initChatDraw()
    e.draftText.value = 'new'
    const newPolish = deferred<string>()
    h.enhance.mockImplementationOnce(() => newPolish.promise)
    const p2 = e.polishDraft()
    expect(e.polishing.value).toBe(true)
    oldPolish.resolve('old polished')
    await p1
    expect(e.draftText.value).toBe('new')
    newPolish.resolve('new polished')
    await p2
    expect(e.draftText.value).toBe('new polished')
  })

  it('P2-7 edits made while polishing are not mixed into the request or cleared', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => undefined)))
    await e.addDraftRefs([png('first.png')])
    e.polishEnabled.value = true
    const polish = deferred<string>()
    h.enhance.mockImplementationOnce(() => polish.promise)
    e.draftText.value = 'first'
    const sending = e.sendDraft()
    e.draftText.value = 'second draft'
    await e.addDraftRefs([png('second.png')])
    polish.resolve('first polished')
    await settle()
    expect(e.turns.value[0].prompt).toBe('first')
    expect(e.turns.value[0].refs).toHaveLength(1)
    expect((e.turns.value[0].refs[0] as File).name).toBe('first.png')
    expect(e.draftText.value).toBe('second draft')
    expect(e.draftRefs.value).toHaveLength(1)
    void sending
  })
})

/** 每次请求返回一张图;gate 不为空时按顺序等待放行 */
function okFetch(gates: Array<Promise<void>> = []) {
  let i = 0
  return vi.fn(async (_u: string, init: RequestInit) => {
    const gate = gates[i++]
    if (gate) {
      await new Promise<void>((res, rej) => {
        init.signal?.addEventListener('abort', () => rej(new DOMException('aborted', 'AbortError')))
        void gate.then(res)
      })
    }
    return new Response(JSON.stringify({ data: [{ b64_json: 'AAAA' }] }), { status: 200 })
  })
}

describe('chat draw engine sessions', () => {
  let urlSeq = 0
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 1 }))
    localStorage.setItem('auth_token', 'token-1')
    vi.stubGlobal('indexedDB', new IDBFactory())
    vi.stubGlobal('IDBKeyRange', IDBKeyRange)
    urlSeq = 0
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn(() => `blob:test-${++urlSeq}`)
      static revokeObjectURL = vi.fn()
    })
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 1, height: 1, close() {} })))
    h.compress.mockReset().mockImplementation(async (f: File) => f)
    h.enhance.mockReset().mockImplementation(async (_k: string, p: string) => p)
    h.showError.mockReset()
  })
  afterEach(() => {
    window.dispatchEvent(new Event('studio-session-ended'))
    vi.unstubAllGlobals()
  })

  async function send(e: typeof import('../useChatDrawEngine'), text: string) {
    e.draftText.value = text
    await e.sendDraft()
    await settle()
  }
  async function reload(e: typeof import('../useChatDrawEngine')) {
    window.dispatchEvent(new Event('studio-session-ended'))
    await e.initChatDraw()
    await settle()
  }

  it('starts with one unsaved session that is not persisted until the first turn', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    expect(e.sessions.value).toHaveLength(1)
    expect(e.activeSession.value?.title).toBe('')
    // 空会话不落库:重载后仍只有一个新的内存会话
    const first = e.activeSessionId.value
    await reload(e)
    expect(e.sessions.value).toHaveLength(1)
    expect(e.activeSessionId.value).not.toBe(first)
  })

  it('titles a session from its first prompt and persists sessions with counts', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    const long = '一只在月光下奔跑的橘色小猫穿过竹林和溪流'
    await send(e, long)
    expect(e.activeSession.value?.title).toBe(e.buildSessionTitle(long))
    expect(e.activeSession.value?.title.endsWith('…')).toBe(true)
    await send(e, 'second prompt')
    // 标题只取首轮
    expect(e.activeSession.value?.title).toBe(e.buildSessionTitle(long))
    expect(e.activeSession.value?.turnCount).toBe(2)
    expect(e.activeSession.value?.imageCount).toBe(2)
    expect(e.totalImages.value).toBe(2)
    await reload(e)
    expect(e.sessions.value).toHaveLength(1)
    expect(e.turns.value).toHaveLength(2)
    expect(e.totalImages.value).toBe(2)
  })

  it('creates, switches and restores sessions with their own turns', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await send(e, 'alpha')
    const a = e.activeSessionId.value
    const b = e.newSession()
    expect(b).not.toBe(a)
    expect(e.turns.value).toHaveLength(0)
    // 空的新会话上再点"新对话"复用它
    expect(e.newSession()).toBe(b)
    await send(e, 'beta')
    expect(e.sessions.value.map(s => s.id)).toEqual([b, a])
    await e.selectSession(a)
    expect(e.turns.value.map(x => x.prompt)).toEqual(['alpha'])
    await e.selectSession(b)
    expect(e.turns.value.map(x => x.prompt)).toEqual(['beta'])
    await reload(e)
    // 记住上次所在会话
    expect(e.activeSessionId.value).toBe(b)
    expect(e.turns.value.map(x => x.prompt)).toEqual(['beta'])
  })

  it('drops an empty unsaved session when switching away', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await send(e, 'alpha')
    const a = e.activeSessionId.value
    e.newSession()
    expect(e.sessions.value).toHaveLength(2)
    await e.selectSession(a)
    expect(e.sessions.value.map(s => s.id)).toEqual([a])
  })

  it('keeps a background session running and lands results in it with a notice', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const gate = deferred<void>()
    vi.stubGlobal('fetch', okFetch([gate.promise]))
    e.draftText.value = 'slow'
    const sending = e.sendDraft()
    await settle()
    const a = e.activeSessionId.value
    expect(e.runningSessionIds.value.has(a)).toBe(true)
    const b = e.newSession()
    // 另一个会话不受 a 的生成阻塞
    expect(e.busy.value).toBe(false)
    gate.resolve()
    await sending
    await settle()
    expect(e.activeSessionId.value).toBe(b)
    expect(e.turns.value).toHaveLength(0)
    expect(e.sessionNotices.value[a]).toBe('done')
    await e.selectSession(a)
    expect(e.sessionNotices.value[a]).toBeUndefined()
    expect(e.turns.value[0].status).toBe('done')
    expect(e.turns.value[0].images[0].status).toBe('done')
  })

  it('generates in two conversations concurrently and persists each result in its own conversation', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const first = deferred<void>(), second = deferred<void>()
    const fetchMock = okFetch([first.promise, second.promise])
    vi.stubGlobal('fetch', fetchMock)
    const a = e.activeSessionId.value
    e.draftText.value = 'first conversation'
    const sendingA = e.sendDraft()
    const b = e.newSession()
    e.draftText.value = 'second conversation'
    const sendingB = e.sendDraft()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(e.runningSessionIds.value).toEqual(new Set([a, b]))

    second.resolve()
    await sendingB
    expect(e.turns.value.map(turn => [turn.prompt, turn.status])).toEqual([['second conversation', 'done']])
    expect(e.runningSessionIds.value).toEqual(new Set([a]))
    first.resolve()
    await sendingA
    await settle()
    expect(e.activeSessionId.value).toBe(b)
    expect(e.sessionNotices.value[a]).toBe('done')
    await reload(e)
    expect(e.turns.value.map(turn => [turn.prompt, turn.status])).toEqual([['second conversation', 'done']])
    await e.selectSession(a)
    expect(e.turns.value.map(turn => [turn.prompt, turn.status])).toEqual([['first conversation', 'done']])
    expect(e.totalImages.value).toBe(2)
  })

  it('stops only the selected conversation while another conversation keeps generating', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const first = deferred<void>(), second = deferred<void>()
    vi.stubGlobal('fetch', okFetch([first.promise, second.promise]))
    const a = e.activeSessionId.value
    e.draftText.value = 'continue in background'
    const sendingA = e.sendDraft()
    const b = e.newSession()
    e.draftText.value = 'stop this conversation'
    const sendingB = e.sendDraft()
    e.stopAll()
    await sendingB
    expect(e.turns.value[0].status).toBe('cancelled')
    expect(e.runningSessionIds.value).toEqual(new Set([a]))
    first.resolve()
    await sendingA
    expect(e.activeSessionId.value).toBe(b)
    await e.selectSession(a)
    expect(e.turns.value[0].status).toBe('done')
  })

  it('keeps polishing state per conversation and lets another conversation generate', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const polish = deferred<string>()
    h.enhance.mockImplementationOnce(() => polish.promise)
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    const a = e.activeSessionId.value
    e.draftText.value = 'polish in background'
    const polishingA = e.polishDraft()
    expect(e.polishing.value).toBe(true)
    e.newSession()
    expect(e.polishing.value).toBe(false)
    expect(e.busy.value).toBe(false)
    await send(e, 'generate independently')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(e.turns.value[0].status).toBe('done')
    polish.resolve('background polished')
    await polishingA
    expect(e.draftText.value).toBe('')
    await e.selectSession(a)
    expect(e.polishing.value).toBe(false)
    expect(e.busy.value).toBe(false)
  })

  it('does not start another image worker for a busy background conversation', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const gate = deferred<void>()
    const fetchMock = okFetch([gate.promise])
    vi.stubGlobal('fetch', fetchMock)
    e.draftText.value = 'only one worker for this turn'
    const sending = e.sendDraft()
    const backgroundTurn = e.turns.value[0]
    e.newSession()
    expect(e.busy.value).toBe(false)
    await e.variantOf(backgroundTurn)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(backgroundTurn.images).toHaveLength(1)
    gate.resolve()
    await sending
  })

  it('a deleted session does not come back after its request aborts', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch([new Promise(() => undefined)]))
    e.draftText.value = 'doomed'
    const sending = e.sendDraft()
    await settle()
    const a = e.activeSessionId.value
    await e.deleteSession(a)
    await sending
    await settle()
    expect(e.sessions.value.some(s => s.id === a)).toBe(false)
    expect(e.activeSessionId.value).not.toBe(a)
    expect(e.turns.value).toHaveLength(0)
    await reload(e)
    expect(e.sessions.value.some(s => s.id === a)).toBe(false)
    expect(e.turns.value).toHaveLength(0)
  })

  it('a polish result for a deleted session is discarded and the draft not carried over', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    e.polishEnabled.value = true
    const polish = deferred<string>()
    h.enhance.mockImplementationOnce(() => polish.promise)
    e.draftText.value = 'gone'
    const sending = e.sendDraft()
    const a = e.activeSessionId.value
    await e.deleteSession(a)
    polish.resolve('gone polished')
    await sending
    await settle()
    expect(e.sessions.value.some(s => s.id === a)).toBe(false)
    expect(e.turns.value).toHaveLength(0)
    // 删除会话后已切走:快照草稿不得归还,避免串入新会话(codex 审查修复)
    expect(e.draftText.value).toBe('')
  })

  it('polishDraft: 等待期间输入被修改则不覆盖,清空后不回填', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    e.draftText.value = 'keep me'
    const polish = deferred<string>()
    h.enhance.mockImplementationOnce(() => polish.promise)
    const p = e.polishDraft()
    e.draftText.value = 'edited meanwhile'
    polish.resolve('polished text')
    await p
    expect(e.draftText.value).toBe('edited meanwhile')
    // 清空后再润色：正常写回
    const polish2 = deferred<string>()
    h.enhance.mockImplementationOnce(() => polish2.promise)
    e.draftText.value = 'again'
    const p2 = e.polishDraft()
    polish2.resolve('again polished')
    await p2
    expect(e.draftText.value).toBe('again polished')
  })

  it('keeps an image deletion when another engine completes work from a stale turn', async () => {
    const first = await import('../useChatDrawEngine')
    await first.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    first.count.value = 2
    await send(first, 'two images')
    await settle()
    const deletedId = first.turns.value[0].images[0].id
    const turnId = first.turns.value[0].id
    vi.resetModules()
    const second = await import('../useChatDrawEngine')
    await second.initChatDraw()
    expect(second.turns.value[0].images).toHaveLength(2)
    await first.deleteChatAsset(turnId, deletedId)
    await second.variantOf(second.turns.value[0])
    await settle()
    const stored = await second.listChatAssetTurns()
    expect(stored[0].images.some(image => image.id === deletedId)).toBe(false)
    expect(stored[0].images.filter(image => image.status === 'done')).toHaveLength(2)
  })

  it('deleting a turn updates session counts and survives reload', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await send(e, 'one')
    await send(e, 'two')
    await e.deleteTurn(e.turns.value[0].id)
    expect(e.activeSession.value?.turnCount).toBe(1)
    expect(e.activeSession.value?.imageCount).toBe(1)
    await settle()
    await reload(e)
    expect(e.turns.value.map(x => x.prompt)).toEqual(['two'])
    expect(e.totalImages.value).toBe(1)
  })

  it('clearAllSessions wipes everything including in-flight turns', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await send(e, 'one')
    e.newSession()
    vi.stubGlobal('fetch', okFetch([new Promise(() => undefined)]))
    e.draftText.value = 'pending'
    const sending = e.sendDraft()
    await settle()
    await e.clearAllSessions()
    await sending
    await settle()
    expect(e.sessions.value).toHaveLength(1)
    expect(e.totalImages.value).toBe(0)
    await reload(e)
    expect(e.sessions.value).toHaveLength(1)
    expect(e.turns.value).toHaveLength(0)
  })

  it('keeps ref urls shared with a redraw turn and revokes them once the session is evicted', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await e.addDraftRefs([png('ref.png')])
    await send(e, 'one')
    const a = e.activeSessionId.value
    const refUrl = e.blobUrl(e.turns.value[0].refs[0])
    const imgUrl = e.blobUrl(e.turns.value[0].images[0].blob)
    await e.redrawTurn(e.turns.value[0])
    await settle()
    const revoke = (URL as unknown as { revokeObjectURL: ReturnType<typeof vi.fn> }).revokeObjectURL
    revoke.mockClear()
    // 删原轮:独占的结果图释放,与重绘轮共用的参考图保留
    await e.deleteTurn(e.turns.value[0].id)
    expect(revoke).toHaveBeenCalledWith(imgUrl)
    expect(revoke).not.toHaveBeenCalledWith(refUrl)
    expect(e.blobUrl(e.turns.value[0].refs[0])).toBe(refUrl)
    const redrawUrl = e.blobUrl(e.turns.value[0].images[0].blob)
    revoke.mockClear()
    // 新建会话后 a 空闲,被逐出内存,其地址全部释放
    e.newSession()
    expect(revoke).toHaveBeenCalledWith(refUrl)
    expect(revoke).toHaveBeenCalledWith(redrawUrl)
    // 切回 a:从库重新读出
    await e.selectSession(a)
    expect(e.turns.value.map(x => x.origin)).toEqual(['redraw'])
  })

  it('migrates v2 single-conversation turns into a legacy session', async () => {
    await new Promise<void>((resolve, reject) => {
      const req = indexedDB.open('chat-draw-db-user-1', 2)
      req.onupgradeneeded = () => {
        const st = req.result.createObjectStore('turns', { keyPath: 'id' })
        st.createIndex('ts', 'ts')
        const base = { refs: [], model: 'gpt-image-2', ratio: '1:1', size: '1024x1024', quality: 'auto', count: 1 }
        st.put({ ...base, id: 't1', ts: 1, prompt: 'old first', status: 'done', images: [{ id: 'i1', status: 'done', blob: new Blob(['x']) }] })
        st.put({ ...base, id: 't2', ts: 2, prompt: 'old second', status: 'running', images: [{ id: 'i2', status: 'pending' }] })
      }
      req.onsuccess = () => { req.result.close(); resolve() }
      req.onerror = () => reject(req.error)
    })
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    await settle()
    expect(e.sessions.value.map(s => s.id)).toEqual([e.LEGACY_SESSION_ID])
    expect(e.activeSession.value?.title).toBe('old first')
    expect(e.activeSession.value?.imageCount).toBe(1)
    expect(e.turns.value.map(x => x.prompt)).toEqual(['old first', 'old second'])
    expect(e.turns.value[1].status).toBe('cancelled')
    expect(e.turns.value[1].images[0].status).toBe('failed')
  })
})

describe('chat draw svg/gif output', () => {
  const GOOD = '<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100"><rect width="200" height="100" fill="#fa0"/></svg>'

  it('validateSvg accepts plain static vectors with w3.org namespace', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.validateSvg(GOOD)).toBe(true)
    expect(e.validateSvg('<svg viewBox="0 0 64 64"><circle cx="32" cy="32" r="30"/></svg>')).toBe(true)
  })

  it('validateSvg rejects dynamic content, external links and embedded rasters', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.validateSvg('<svg width="10" height="10"><script>alert(1)</script></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10" onload="a()"/>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><rect fill="url(javascript:x)"/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><image href="https://evil/x.png"/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><foreignObject/></svg>')).toBe(false)
    // 非 w3.org 命名空间以外的外链一律拒绝
    expect(e.validateSvg('<svg width="10" height="10"><a href="http://evil"><text>x</text></a></svg>')).toBe(false)
  })

  it('validateSvg rejects missing/oversized dimensions and empty input', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.validateSvg('')).toBe(false)
    expect(e.validateSvg('<svg><rect/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="20000" height="20000"/>')).toBe(false)
  })

  it('extractSvgDocument picks the first valid document, skipping invalid ones and fences', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.extractSvgDocument(`好的,如下:\n\`\`\`svg\n${GOOD}\n\`\`\``)).toBe(GOOD)
    const bad = '<svg width="0" height="0"/>'
    expect(e.extractSvgDocument(`${bad}\n${GOOD}`)).toBe(GOOD)
    expect(e.extractSvgDocument('没有内容')).toBe(null)
    expect(e.extractSvgDocument('<svg width="10" height="10">未闭合')).toBe(null)
  })

  it('clamps gif frame count and frame delay into range', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.clampGifFrames(1)).toBe(2)
    expect(e.clampGifFrames(99)).toBe(16)
    expect(e.clampGifFrames(8)).toBe(8)
    expect(e.clampGifFrames('abc')).toBe(16)
    expect(e.clampGifFrameMs(10)).toBe(80)
    expect(e.clampGifFrameMs(99999)).toBe(2000)
    expect(e.clampGifFrameMs(200)).toBe(200)
  })
})

describe('chat draw svg bypass hardening', () => {
  it('rejects protocol-relative links, data/blob URLs, @import and unknown elements', async () => {
    const e = await import('../useChatDrawEngine')
    expect(e.validateSvg('<svg width="10" height="10"><a href="//evil">x</a></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><object data="data:text/html,x"/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><style>@import url(//evil/x)</style></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><rect fill="url(blob:x)"/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><animate attributeName="x"/></svg>')).toBe(false)
    expect(e.validateSvg('<svg width="10" height="10"><use xlink:href="http://evil/#x"/></svg>')).toBe(false)
  })

  it('extractSvgDocument enforces tag boundary so pseudo roots like <svgx> are skipped', async () => {
    const e = await import('../useChatDrawEngine')
    const good = '<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="20" height="20"/></svg>'
    expect(e.extractSvgDocument(`<svgx width="1" height="1"></svgx>${good}`)).toBe(good)
  })

  it('accepts internal anchor references and gradients', async () => {
    const e = await import('../useChatDrawEngine')
    const doc = '<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64"><defs><linearGradient id="g"><stop offset="0" stop-color="#fff"/></linearGradient></defs><rect width="64" height="64" fill="url(#g)"/></svg>'
    expect(e.validateSvg(doc)).toBe(true)
  })
})

describe('chat draw real-world workflow upgrades', () => {
  let urlSeq = 0
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 1 }))
    localStorage.setItem('auth_token', 'token-1')
    vi.stubGlobal('indexedDB', new IDBFactory())
    vi.stubGlobal('IDBKeyRange', IDBKeyRange)
    urlSeq = 0
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn(() => `blob:workflow-${++urlSeq}`)
      static revokeObjectURL = vi.fn()
    })
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 1, height: 1, close() {} })))
    h.compress.mockReset().mockImplementation(async (f: File) => f)
    h.enhance.mockReset().mockImplementation(async (_k: string, p: string) => p)
    h.showError.mockReset()
  })
  afterEach(() => {
    window.dispatchEvent(new Event('studio-session-ended'))
    vi.unstubAllGlobals()
  })

  async function send(e: typeof import('../useChatDrawEngine'), text: string) {
    e.draftText.value = text
    await e.sendDraft()
    await settle()
  }

  it('preserves per-session draft text and refs across session switches', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await send(e, 'session one')
    const a = e.activeSessionId.value
    const b = e.newSession()
    await send(e, 'session two')
    await e.selectSession(a)
    e.draftText.value = 'unsent prompt for A'
    await e.addDraftRefs([png()])
    await e.selectSession(b)
    expect(e.draftText.value).toBe('')
    expect(e.draftRefs.value).toHaveLength(0)
    await e.selectSession(a)
    expect(e.draftText.value).toBe('unsent prompt for A')
    expect(e.draftRefs.value).toHaveLength(1)
  })

  it('keeps draft refs after send when lockDraftRefs is enabled', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', okFetch())
    await e.addDraftRefs([png()])
    e.lockDraftRefs.value = true
    e.draftText.value = 'keep my subject'
    await e.sendDraft()
    await settle()
    expect(e.draftText.value).toBe('')
    expect(e.draftRefs.value).toHaveLength(1)
  })

  it('keeps the delivered image, hides proxy HTML and only sends a new request on explicit retry', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const html = '<!DOCTYPE html> <!--[if lt IE 7]> <html class="no-js ie6 oldie">'
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(html, { status: 524 }))
      .mockResolvedValueOnce(new Response(' \n \n{"data":[{"b64_json":"AAAA"}]}'))
      .mockResolvedValueOnce(new Response('{}', { status: 404 }))
      .mockResolvedValueOnce(new Response('{"data":[{"b64_json":"BBBB"}]}'))
    vi.stubGlobal('fetch', fetchMock)
    e.count.value = 2
    e.draftText.value = 'two shots'
    await e.sendDraft()
    await settle()
    const turn = e.turns.value[0]
    const [missing, delivered] = turn.images
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[2][1].method).toBe('GET')
    expect(fetchMock.mock.calls[2][0]).toContain('/submissions/' + missing.receiptId)
    expect(delivered.status).toBe('done')
    expect(missing.error).toBe('HTTP 524')
    expect(e.imageDeliveryUnknown(missing)).toBe(true)
    expect(e.imageFailureMessage(missing)).toBe('canvasChat.deliveryUnknownHint (HTTP 524)')
    const old = { ...missing, deliveryUnknown: undefined, error: html }
    expect(e.imageFailureMessage(old)).toBe('canvasChat.deliveryUnknownHint')
    await e.retryImage(turn, missing)
    expect(fetchMock).toHaveBeenCalledTimes(4)
    expect(missing.status).toBe('done')
    expect(missing.deliveryUnknown).toBeUndefined()
    expect(turn.images[1].blob).toBe(delivered.blob)
  })

  it('distinguishes a late JSON error after a heartbeat from an undelivered result', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', vi.fn(async () => new Response(' \n{"error":{"message":"Muse rejected the generation parameters"}}')))
    e.draftText.value = 'rejected input'
    await e.sendDraft()
    const img = e.turns.value[0].images[0]
    expect(e.imageDeliveryUnknown(img)).toBe(false)
    expect(e.imageFailureMessage(img)).toBe('imageStudio.invalidParameters')
  })

  it('retries all failed images in a turn concurrently via retryFailedTurn', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    let calls = 0
    vi.stubGlobal('fetch', vi.fn(async () => {
      calls++
      if (calls <= 2) return new Response(JSON.stringify({ error: { message: 'rate limit' } }), { status: 429 })
      return new Response(JSON.stringify({ data: [{ b64_json: 'AAAA' }] }), { status: 200 })
    }))
    e.count.value = 2
    e.draftText.value = 'two shots'
    await e.sendDraft()
    await settle()
    const turn = e.turns.value[0]
    expect(turn.images.filter(i => i.status === 'failed')).toHaveLength(2)
    await e.retryFailedTurn(turn)
    await settle()
    expect(turn.images.filter(i => i.status === 'done')).toHaveLength(2)
  })

  it('forwards explicit aspect ratio as 1k pixel size for nano-banana/gemini models even when resolution is auto', async () => {
    const studio = await import('../useImageStudioEngine')
    studio.models.value = [
      { id: 'gpt-image-2', group_id: 1, group_name: 'g' },
      { id: 'nano-banana-3', group_id: 2, group_name: 'gpt' }
    ]
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    const fetchMock = okFetch()
    vi.stubGlobal('fetch', fetchMock)
    e.model.value = 'nano-banana-3'
    e.modelGroupId.value = 2
    e.resolution.value = 'auto'
    e.ratio.value = '16:9'
    e.draftText.value = 'editorial portrait'
    await e.sendDraft()
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string).size).toBe('1024x576')
    e.ratio.value = 'auto'
    e.draftText.value = 'auto ratio portrait'
    await e.sendDraft()
    expect(JSON.parse(fetchMock.mock.calls[1][1].body as string)).not.toHaveProperty('size')
    studio.models.value = [{ id: 'gpt-image-2', group_id: 1, group_name: 'g' }]
  })

  it('reports stopped/timeout instead of generic generateFailed when body download is aborted after 200 headers', async () => {
    const e = await import('../useChatDrawEngine')
    await e.initChatDraw()
    vi.stubGlobal('fetch', vi.fn((_u: string, init: RequestInit) => Promise.resolve({
      ok: true,
      status: 200,
      text: () => new Promise<string>((_res, rej) => {
        init.signal?.addEventListener('abort', () => rej(new DOMException('aborted', 'AbortError')))
      })
    } as unknown as Response)))
    e.draftText.value = 'slow body'
    const sending = e.sendDraft()
    await settle()
    e.stopAll()
    await sending
    await settle()
    expect(e.turns.value[0].images[0].error).toBe('canvasChat.stopped')
  })
})
