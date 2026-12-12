import { IDBFactory } from 'fake-indexeddb'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn(), showInfo: vi.fn() })
}))

describe('studio pro features', () => {
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 42 }))
    localStorage.setItem('auth_token', 'test-token')
    vi.stubGlobal('indexedDB', new IDBFactory())
  })

  afterEach(() => {
    window.dispatchEvent(new Event('studio-session-ended'))
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('persists custom chat roles per account and resolves both builtin and custom roles', async () => {
    const custom = await import('../studioCustomRoles')
    custom.reloadCustomChatRoles()
    expect(custom.customChatRoles.value).toEqual([])

    const created = custom.saveCustomChatRole({
      name: '短剧导演',
      description: '专注爽点节奏与情绪钩子',
      icon: 'play',
      system: '你是短剧导演，每个镜头都给景别与台词',
      skills: ['帮我拆解一段 30 秒反转短剧分镜']
    })
    expect(created).not.toBeNull()
    expect(created!.id).toMatch(/^custom:/)
    expect(custom.customChatRoles.value).toHaveLength(1)

    const identityT = (key: string) => key
    const resolved = custom.resolveStudioChatRole(created!.id, identityT)
    expect(resolved?.builtin).toBe(false)
    expect(resolved?.system).toContain('短剧导演')

    const builtin = custom.resolveStudioChatRole('storyboard', identityT)
    expect(builtin?.builtin).toBe(true)

    const updated = custom.saveCustomChatRole({
      id: created!.id,
      name: '竖屏短剧导演',
      description: '更新后的描述',
      icon: 'sparkles',
      system: '更新后的系统提示词',
      skills: []
    })
    expect(updated?.id).toBe(created!.id)
    expect(custom.customChatRoles.value[0].name).toBe('竖屏短剧导演')

    // Isolated by account
    localStorage.setItem('auth_user', JSON.stringify({ id: 99 }))
    custom.reloadCustomChatRoles()
    expect(custom.customChatRoles.value).toEqual([])

    localStorage.setItem('auth_user', JSON.stringify({ id: 42 }))
    custom.reloadCustomChatRoles()
    expect(custom.customChatRoles.value).toHaveLength(1)

    expect(custom.deleteCustomChatRole(created!.id)).toBe(true)
    expect(custom.customChatRoles.value).toEqual([])
  })

  it('forks chats, adopts/dismisses comparison alternatives, and builds clean Markdown export', async () => {
    const chat = await import('../useStudioChat')
    await chat.initStudioChat()

    chat.newChat()
    const session = chat.activeChat.value!
    session.roleId = 'storyboard'
    session.title = '咖啡广告分镜'
    session.messages.push(
      { id: 'u1', role: 'user', content: '写一段手冲咖啡 15 秒广告', status: 'done' },
      {
        id: 'a1',
        role: 'assistant',
        content: '原版回答内容',
        model: 'gpt-5',
        status: 'done',
        alternatives: [
          {
            id: 'alt-1',
            model: 'claude-4',
            content: '更精炼的对比模型回答',
            reasoning: '先定节奏再给景别',
            status: 'done',
            startedAt: 1000
          }
        ]
      },
      { id: 'u2', role: 'user', content: '再加一句结尾字幕', status: 'done' }
    )

    // Fork from message a1 (index 1)
    const forked = await chat.forkChatFromMessage('a1')
    expect(forked).toBeTruthy()
    expect(forked?.messages).toHaveLength(2)
    expect(forked?.messages[1].content).toBe('原版回答内容')

    // Switch back to original and adopt comparison alternative
    chat.selectChat(session.id)
    await chat.adoptChatAlternative('a1', 'alt-1')
    const adopted = session.messages.find((m) => m.id === 'a1')!
    expect(adopted.content).toBe('更精炼的对比模型回答')
    expect(adopted.model).toBe('claude-4')
    expect(adopted.alternatives?.[0].model).toBe('gpt-5')
    expect(adopted.alternatives?.[0].content).toBe('原版回答内容')

    // Dismiss the swapped-out alternative
    await chat.dismissChatAlternative('a1', adopted.alternatives![0].id)
    expect(adopted.alternatives).toBeUndefined()

    // Markdown export includes title, user & assistant turns
    const md = chat.buildChatMarkdown(session)
    expect(md).toContain('# 咖啡广告分镜')
    expect(md).toContain('写一段手冲咖啡 15 秒广告')
    expect(md).toContain('更精炼的对比模型回答')
    expect(md).toContain('claude-4')
  })

  it('composes video camera motion suffixes cleanly without exceeding prompt limit or duplicating', async () => {
    const { VIDEO_CAMERA_MOTIONS, applyCameraMotionToPrompt } = await import('../videoFrameCapture')
    expect(VIDEO_CAMERA_MOTIONS.length).toBeGreaterThanOrEqual(7)
    expect(VIDEO_CAMERA_MOTIONS[0].id).toBe('')

    const zh = applyCameraMotionToPrompt('海边礁石与日落浪花', '镜头平稳缓慢向前推进', 500)
    expect(zh).toBe('海边礁石与日落浪花，镜头平稳缓慢向前推进')

    const dedup = applyCameraMotionToPrompt(zh, '镜头平稳缓慢向前推进', 500)
    expect(dedup).toBe(zh)

    const en = applyCameraMotionToPrompt('Neon rainy alley at dusk', 'Slow steady dolly-in', 500)
    expect(en).toBe('Neon rainy alley at dusk, Slow steady dolly-in')

    const capped = applyCameraMotionToPrompt('A'.repeat(20), 'Slow dolly-in', 22)
    expect(capped).toBe('A'.repeat(20))
  })

  it('builds deduplicated visual style recipe prompt suffixes', async () => {
    const { buildRecipePromptSuffix } = await import(
      '@/components/canvas/chatdraw/StudioStyleRecipePicker.vue'
    )
    const fakeT = (key: string) => {
      if (key === 'canvasChat.recipeStyleFilmVal') return '35mm 胶片质感'
      if (key === 'canvasChat.recipeLightTyndallVal') return '丁达尔体积光'
      return key
    }
    const suffix = buildRecipePromptSuffix(['film', 'tyndall', 'film'], fakeT)
    expect(suffix).toBe('35mm 胶片质感，丁达尔体积光')
    expect(buildRecipePromptSuffix([], fakeT)).toBe('')
  })

  it('extracts, renders, and resolves prompt template variables cleanly', async () => {
    const tpl = await import('../studioPromptTemplates')
    const raw = '商业棚拍 {{产品名}} 放在 {{场景材质}} 上，再次突出 {{产品名}}'
    expect(tpl.hasTemplateVariables(raw)).toBe(true)
    expect(tpl.extractTemplateVariables(raw)).toEqual(['产品名', '场景材质'])
    expect(tpl.renderPromptTemplate(raw, { 产品名: '陶瓷咖啡杯', 场景材质: '浅灰岩板' })).toBe(
      '商业棚拍 陶瓷咖啡杯 放在 浅灰岩板 上，再次突出 陶瓷咖啡杯'
    )

    // No variables resolves immediately
    expect(await tpl.requestPromptTemplateFill('plain prompt')).toBe('plain prompt')

    // With variables opens pending state and resolves via submit
    const pendingPromise = tpl.requestPromptTemplateFill('Hello {{Name}}', 'Greeting')
    expect(tpl.activeTemplateFill.value?.variables).toEqual(['Name'])
    tpl.submitPromptTemplateFill({ Name: 'World' })
    expect(await pendingPromise).toBe('Hello World')
    expect(tpl.activeTemplateFill.value).toBeNull()

    // Cancellation resolves to null
    const cancelled = tpl.requestPromptTemplateFill('Hello {{Name}}')
    tpl.cancelPromptTemplateFill()
    expect(await cancelled).toBeNull()
  })

  it('manages video storyboard queue items cleanly', async () => {
    const q = await import('../studioVideoQueue')
    q.clearVideoStoryboardQueue()
    expect(q.enqueueVideoStoryboardShots(['Shot 1', '  ', 'Shot 2'])).toBe(2)
    expect(q.videoStoryboardQueue.value).toHaveLength(2)
    const firstId = q.videoStoryboardQueue.value[0].id
    q.updateVideoQueueItem(firstId, 'Shot 1 edited')
    q.toggleVideoQueueItem(firstId)
    expect(q.videoStoryboardQueue.value[0].prompt).toBe('Shot 1 edited')
    expect(q.videoStoryboardQueue.value[0].included).toBe(false)
    q.removeVideoQueueItem(firstId)
    expect(q.videoStoryboardQueue.value).toHaveLength(1)
    q.clearVideoStoryboardQueue()
    expect(q.videoStoryboardQueue.value).toEqual([])
  })

  it('builds valid store-mode ZIP archives with IEEE CRC-32 and deduplicated UTF-8 names', async () => {
    const { crc32, buildZipBytes } = await import('../studioZipExport')
    const encoder = new TextEncoder()
    expect(crc32(encoder.encode('123456789'))).toBe(0xcbf43926)

    const zip = buildZipBytes([
      { name: '作品.txt', data: encoder.encode('hello') },
      { name: '作品.txt', data: encoder.encode('world') }
    ])
    const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength)
    // Local file header signature
    expect(view.getUint32(0, true)).toBe(0x04034b50)
    // End of central directory signature in final 22 bytes
    expect(view.getUint32(zip.length - 22, true)).toBe(0x06054b50)
    // Entry count = 2
    expect(view.getUint16(zip.length - 12, true)).toBe(2)
    // Deduplicated second filename present
    const decoded = new TextDecoder().decode(zip)
    expect(decoded).toContain('作品.txt')
    expect(decoded).toContain('作品-2.txt')
  })

  it('isolates pinned chat and draw sessions by account', async () => {
    const pins = await import('../studioPinnedSessions')
    pins.reloadPinnedSessions()
    expect(pins.togglePinnedChat('c1')).toBe(true)
    expect(pins.isChatPinned('c1')).toBe(true)
    expect(pins.togglePinnedDraw('d1')).toBe(true)
    expect(pins.isDrawPinned('d1')).toBe(true)

    localStorage.setItem('auth_user', JSON.stringify({ id: 777 }))
    pins.reloadPinnedSessions()
    expect(pins.isChatPinned('c1')).toBe(false)
    expect(pins.isDrawPinned('d1')).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 42 }))
    pins.reloadPinnedSessions()
    expect(pins.isChatPinned('c1')).toBe(true)
    expect(pins.togglePinnedChat('c1')).toBe(false)
    expect(pins.isChatPinned('c1')).toBe(false)
  })
})
