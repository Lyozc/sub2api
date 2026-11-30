import { mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { marked } from 'marked'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { StudioChatMessage } from '@/composables/studioChatStorage'
import StudioChatMessageRow from '../StudioChatMessageRow.vue'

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
    const regen = wrapper.findAll('.chat-message-actions button').at(-1)!
    expect(regen.text()).toContain('studioChat.regenerate')
    await regen.trigger('click')
    expect(wrapper.emitted('retry')).toHaveLength(1)
    wrapper.unmount()
  })
})
