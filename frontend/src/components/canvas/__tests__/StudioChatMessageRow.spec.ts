import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { marked } from 'marked'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { StudioChatMessage } from '@/composables/studioChatStorage'
import StudioChatMessageRow from '../StudioChatMessageRow.vue'

const fillPrompt = vi.hoisted(() => vi.fn())
vi.mock('@/composables/useStudioPromptHandoff', () => ({
  useStudioPromptHandoff: () => ({ fillPrompt }), STUDIO_MEDIA_PROMPT_LIMIT: 4000
}))
vi.mock('@/components/home/welcomeCast', () => ({
  castFiles: { './cast/icon-astra.webp': '/astra.webp', './cast/icon-claude.webp': '/claude.webp' }
}))
vi.mock('@/composables/useInfiniteCanvas', () => ({ studioTheme: 'dark' }))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: { seconds?: number; id?: string }) => params ? String(params.seconds ?? params.id) : key
  })
}))

function row(message: StudioChatMessage) {
  return mount(StudioChatMessageRow, {
    props: {
      message,
      last: true,
      copied: false,
      retryDisabled: false,
      previewVisible: false,
      previewCreated: false,
      zoomed: false
    }
  })
}

afterEach(() => {
  vi.restoreAllMocks()
  vi.useRealTimers()
})

describe('studio chat rendering', () => {
  it('reflects the model on each reply and falls back when no portrait is available', async () => {
    const message = { id: 'reply', role: 'assistant', content: 'Hello', status: 'done' } as const
    const wrapper = row({ ...message, model: 'openai/gpt-6.2-astra' })
    expect(wrapper.get('.chat-avatar img').attributes('src')).toBe('/astra.webp')
    await wrapper.setProps({ message: { ...message, model: 'Claude Sonnet' } })
    expect(wrapper.get('.chat-avatar img').attributes('src')).toBe('/claude.webp')
    await wrapper.setProps({ message: { ...message, model: 'unlisted' } })
    expect(wrapper.find('.chat-avatar img').exists()).toBe(false)
    expect(wrapper.get('.chat-message-heading').text()).toContain('unlisted')
    wrapper.unmount()
  })

  it('passes one edited shot to a video draft and keeps edits if replacing the existing draft is declined', async () => {
    fillPrompt.mockReset().mockResolvedValueOnce(undefined).mockResolvedValueOnce(true)
    const content = 'Overview\n\n```video-prompt\nTracking shot\n```\n\n```video-prompt\nClose-up\n```\n\n```js\nOther code\n```'
    const wrapper = row({ id: 'shot', role: 'assistant', roleId: 'storyboard', content, status: 'done' })
    await wrapper.get('[aria-haspopup="dialog"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(document.body.querySelector('form[role="dialog"]')).not.toBeNull())
    const dialog = new DOMWrapper(document.body.querySelector<HTMLFormElement>('form[role="dialog"]')!)
    const editor = dialog.get('textarea')
    expect(editor.element.value).toBe('Tracking shot')
    await dialog.get('[data-testid="handoff-choice"]').trigger('click')
    await flushPromises()
    const options = dialog.findAll('[role="option"]')
    expect(options).toHaveLength(3)
    await options[1].trigger('click')
    await flushPromises()
    expect(editor.element.value).toBe('Close-up')
    await editor.setValue('Close-up of the product')
    await dialog.trigger('submit')
    expect(fillPrompt).toHaveBeenCalledWith('video', 'Close-up of the product')
    expect(document.body.querySelector('form[role="dialog"]')).not.toBeNull()
    await dialog.trigger('submit')
    await flushPromises()
    expect(document.body.querySelector('form[role="dialog"]')).toBeNull()
    wrapper.unmount()
  })

  it('allows editing a nonstandard photo reply down to the destination limit before applying it', async () => {
    fillPrompt.mockReset().mockResolvedValue(true)
    const content = 'x'.repeat(4001)
    const wrapper = row({ id: 'photo', role: 'assistant', roleId: 'photographer', content, status: 'done' })
    await wrapper.get('[aria-haspopup="dialog"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(document.body.querySelector('form[role="dialog"]')).not.toBeNull())
    const dialog = new DOMWrapper(document.body.querySelector<HTMLFormElement>('form[role="dialog"]')!)
    expect(dialog.get('textarea').element.value).toBe(content)
    expect(dialog.get('[type="submit"]').attributes('disabled')).toBeDefined()
    await dialog.trigger('submit')
    expect(fillPrompt).not.toHaveBeenCalled()
    await dialog.get('textarea').setValue('Photograph the bottle against a white background')
    await dialog.trigger('submit')
    expect(fillPrompt).toHaveBeenCalledWith('image', 'Photograph the bottle against a white background')
    wrapper.unmount()
  })

  it('offers both image and video handoff buttons for general assistant replies', async () => {
    fillPrompt.mockReset().mockResolvedValue(true)
    const wrapper = row({ id: 'general', role: 'assistant', content: 'A rainy neon alley at dusk', status: 'done' })
    expect(wrapper.find('[data-testid="chat-handoff-image"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chat-handoff-video"]').exists()).toBe(true)
    await wrapper.get('[data-testid="chat-handoff-video"]').trigger('click')
    await flushPromises()
    await vi.waitFor(() => expect(document.body.querySelector('form[role="dialog"]')).not.toBeNull())
    const dialog = new DOMWrapper(document.body.querySelector<HTMLFormElement>('form[role="dialog"]')!)
    await dialog.trigger('submit')
    expect(fillPrompt).toHaveBeenCalledWith('video', 'A rainy neon alley at dusk')
    wrapper.unmount()
  })

  it('explains message-only HTTP/2 failures in saved chats, with retry guidance only on the last reply', async () => {
    const message = reactive<StudioChatMessage>({
      id: 'reply', role: 'assistant', status: 'failed', content: '', error: 'Upstream HTTP/2 stream failed'
    })
    const wrapper = row(message)
    expect(wrapper.get('[role="alert"]').text()).toContain('studioChat.http2Interrupted')
    expect(wrapper.get('[role="alert"]').text()).toContain('studioChat.interruptedRetry')
    expect(wrapper.find('.chat-message-note').exists()).toBe(false)
    message.content = 'Partial answer'
    message.clientRequestId = 'incident-123'
    await wrapper.setProps({ last: false })
    expect(wrapper.get('[role="alert"]').text()).toBe('studioChat.http2InterruptedPartial')
    expect(wrapper.get('.chat-markdown').text()).toBe('Partial answer')
    expect(wrapper.get('.chat-message-note').text()).toContain('incident-123')
    message.error = 'Insufficient balance'
    await nextTick()
    expect(wrapper.get('[role="alert"]').text()).toBe('Insufficient balance')
    wrapper.unmount()
  })

  it('shows growing replies as text and only formats each settled message once', async () => {
    const parse = vi.spyOn(marked, 'parse')
    const message = reactive<StudioChatMessage>({ id: 'reply', role: 'assistant', status: 'streaming', content: '' })
    const wrapper = row(message)

    for (const part of ['## Result\n\n', 'x'.repeat(24_000), '<img src=x onerror="boom">']) {
      message.content += part
      await nextTick()
      expect(wrapper.get('.chat-live-text').text()).toBe(message.content.trim())
      expect(wrapper.find('img').exists()).toBe(false)
    }
    expect(parse).not.toHaveBeenCalled()
    message.status = 'done'
    await nextTick()
    expect(wrapper.find('.chat-live-text').exists()).toBe(false)
    expect(wrapper.get('.chat-markdown h2').text()).toBe('Result')
    expect(wrapper.find('img').exists()).toBe(false)
    await wrapper.setProps({ copied: true })
    await wrapper.setProps({ last: false })
    expect(parse).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('opens the live reasoning and collapses it when the answer starts', async () => {
    const message = reactive<StudioChatMessage>({ id: 'reply', role: 'assistant', status: 'streaming', content: '' })
    const wrapper = row(message)
    expect(wrapper.find('details').exists()).toBe(false)
    message.reasoning = '<img src=x onerror="boom">'
    await nextTick()
    expect(wrapper.get('details').attributes()).toHaveProperty('open')
    expect(wrapper.get('.chat-reasoning-text').text()).toBe(message.reasoning)
    expect(wrapper.find('img').exists()).toBe(false)
    message.content = '回答'
    await nextTick()
    expect(wrapper.get('details').attributes()).not.toHaveProperty('open')
    expect(wrapper.get('.chat-live-text').text()).toBe('回答')
    wrapper.unmount()
  })

  it('updates elapsed time during silence and clears the timer on the first text', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-25T10:00:00Z'))
    const message = reactive<StudioChatMessage>({
      id: 'pending', role: 'assistant', status: 'streaming', content: '', startedAt: Date.now() - 10_000
    })
    const wrapper = row(message)
    expect(wrapper.get('[role="timer"]').text()).toBe('10')
    vi.advanceTimersByTime(4_000)
    await nextTick()
    expect(wrapper.get('[role="timer"]').text()).toBe('14')
    message.content = 'First characters'
    await nextTick()
    expect(wrapper.find('[role="timer"]').exists()).toBe(false)
    expect(vi.getTimerCount()).toBe(0)
    wrapper.unmount()
  })

  it('secures external markdown links, adds code copy controls, and supports regenerating done replies', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-25T10:00:00Z'))
    const message = reactive<StudioChatMessage>({
      id: 'done-reply',
      role: 'assistant',
      status: 'streaming',
      content: '',
      reasoning: 'step 1',
      startedAt: Date.now() - 8_000
    })
    const wrapper = row(message)
    expect(wrapper.get('[role="timer"]').text()).toBe('8')
    message.content = 'Visit [Docs](https://example.com) or [Top](#top)\n\n```js\nconsole.log(1)\n```'
    message.status = 'done'
    await nextTick()
    expect(wrapper.get('details summary').text()).toContain('8')
    const links = wrapper.findAll('.chat-markdown a')
    expect(links[0].attributes('target')).toBe('_blank')
    expect(links[0].attributes('rel')).toBe('noopener noreferrer')
    expect(links[1].attributes('target')).toBeUndefined()
    expect(wrapper.find('.chat-markdown pre button[data-copy-code]').exists()).toBe(true)
    expect(wrapper.get('.chat-markdown pre code').text()).toBe('console.log(1)')
    const regen = wrapper.get('[data-testid="chat-regenerate"]')
    expect(regen.text()).toContain('studioChat.regenerate')
    await regen.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders direct action cards on video-prompt blocks and dispatches direct handoff', async () => {
    fillPrompt.mockReset().mockResolvedValue(true)
    const content = '```video-prompt\nSlow dolly-in on a ceramic cup\n```'
    const wrapper = row({ id: 'direct', role: 'assistant', roleId: 'storyboard', content, status: 'done' })
    const btn = wrapper.get('button[data-direct-handoff="video"]')
    await btn.trigger('click')
    await flushPromises()
    expect(fillPrompt).toHaveBeenCalledWith('video', 'Slow dolly-in on a ceramic cup')
    wrapper.unmount()
  })

  it('supports editing & resending user messages, forking, and adopting comparison model replies', async () => {
    const userWrap = row({ id: 'u-1', role: 'user', content: 'Original prompt', status: 'done' })
    await userWrap.get('[data-testid="chat-edit-user"]').trigger('click')
    await userWrap.get('.chat-edit-form textarea').setValue('Updated prompt')
    await userWrap.get('.chat-edit-form').trigger('submit')
    expect(userWrap.emitted('editResend')).toEqual([['Updated prompt']])
    userWrap.unmount()

    const aiWrap = mount(StudioChatMessageRow, {
      props: {
        message: {
          id: 'a-1',
          role: 'assistant',
          model: 'gpt-5',
          content: 'Primary answer',
          status: 'done',
          alternatives: [
            { id: 'alt-9', model: 'claude-4', content: 'Alt answer', status: 'done', startedAt: 1 }
          ]
        },
        last: true,
        copied: false,
        retryDisabled: false,
        previewVisible: false,
        previewCreated: false,
        zoomed: false,
        availableModels: ['gpt-5', 'claude-4', 'gemini-3']
      }
    })
    await aiWrap.get('[data-testid="chat-adopt-claude-4"]').trigger('click')
    expect(aiWrap.emitted('adoptAlt')).toEqual([['alt-9']])
    await aiWrap.get('[data-testid="chat-fork-msg"]').trigger('click')
    expect(aiWrap.emitted('fork')).toHaveLength(1)
    aiWrap.unmount()
  })

  it('emits queueVideoShots when a reply contains multiple video-prompt blocks', async () => {
    const content = '```video-prompt\nShot A\n```\n\n```video-prompt\nShot B\n```'
    const wrapper = row({ id: 'multi-vid', role: 'assistant', roleId: 'storyboard', content, status: 'done' })
    const btn = wrapper.get('[data-testid="chat-queue-video-shots"]')
    await btn.trigger('click')
    expect(wrapper.emitted('queueVideoShots')).toEqual([[['Shot A', 'Shot B']]])
    wrapper.unmount()
  })

  it('renders throttled sanitized markdown during streaming and supports stopping PK compare & deleting messages', async () => {
    vi.useFakeTimers()
    const message = reactive<StudioChatMessage>({
      id: 'stream-md',
      role: 'assistant',
      model: 'gpt-5',
      status: 'streaming',
      content: ''
    })
    const wrapper = row(message)
    message.content = '## Live Title\n\n**Bold** <img src=x onerror="xss">'
    await nextTick()
    // Before 160ms throttle elapses, still plain text
    expect(wrapper.find('.chat-live-text').exists()).toBe(true)
    vi.advanceTimersByTime(170)
    await nextTick()
    expect(wrapper.find('.chat-streaming-markdown h2').text()).toBe('Live Title')
    expect(wrapper.find('.chat-streaming-markdown strong').text()).toBe('Bold')
    expect(wrapper.find('.chat-streaming-markdown img').exists()).toBe(false)
    expect(wrapper.find('[onerror]').exists()).toBe(false)
    wrapper.unmount()

    const pkWrap = mount(StudioChatMessageRow, {
      props: {
        message: {
          id: 'pk-1',
          role: 'assistant',
          model: 'gpt-5',
          content: 'Primary',
          status: 'done',
          alternatives: [{ id: 'alt-run', model: 'claude-4', content: 'Halfway', status: 'streaming', startedAt: 1 }]
        },
        last: true,
        copied: false,
        retryDisabled: false,
        previewVisible: false,
        previewCreated: false,
        zoomed: false
      }
    })
    await pkWrap.get('[data-testid="chat-compare-stop"]').trigger('click')
    expect(pkWrap.emitted('stopAlt')).toEqual([['alt-run']])
    await pkWrap.get('[data-testid="chat-delete-msg"]').trigger('click')
    expect(pkWrap.emitted('deleteMsg')).toHaveLength(1)
    pkWrap.unmount()
  })
})
