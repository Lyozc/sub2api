import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import TopbarAnnouncementTicker, { stripAnnouncementMarkdown } from '../TopbarAnnouncementTicker.vue'
import type { UserAnnouncement } from '@/types'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params?.title ? `${key}:${params.title}` : key
  })
}))

function notice(overrides: Partial<UserAnnouncement> = {}): UserAnnouncement {
  return {
    id: 1,
    title: '系统通知',
    content: '新模型已上线，欢迎体验',
    notify_mode: 'silent',
    created_at: '2026-12-09T00:00:00Z',
    updated_at: '2026-12-09T00:00:00Z',
    ...overrides
  }
}

describe('TopbarAnnouncementTicker', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('strips markdown syntax cleanly for single-line ticker display', () => {
    expect(stripAnnouncementMarkdown('## 升级说明\n查看 **[文档](https://example.com)** ![img](a.png)')).toBe(
      '升级说明 查看 文档'
    )
  })

  it('keeps short announcements static without cloning when content fits the viewport', async () => {
    const wrapper = mount(TopbarAnnouncementTicker, {
      props: { announcements: [notice()] }
    })
    const viewport = wrapper.get('.client-ticker-viewport').element as HTMLElement
    const items = wrapper.get('.client-ticker-items').element as HTMLElement
    Object.defineProperty(viewport, 'clientWidth', { configurable: true, value: 420 })
    Object.defineProperty(items, 'scrollWidth', { configurable: true, value: 180 })

    await wrapper.setProps({ announcements: [notice({ content: '短公告内容' })] })
    await nextTick()
    await new Promise((r) => window.requestAnimationFrame(r))
    await nextTick()

    expect(wrapper.get('[data-testid="topbar-announcement-ticker"]').classes()).not.toContain('is-scrolling')
    expect(wrapper.find('.client-ticker-clone').exists()).toBe(false)
    await wrapper.get('.client-ticker-item').trigger('click')
    expect(wrapper.emitted('select')?.[0]?.[0]).toMatchObject({ id: 1, content: '短公告内容' })
    wrapper.unmount()
  })

  it('activates seamless marquee scrolling when announcement content overflows the viewport', async () => {
    const wrapper = mount(TopbarAnnouncementTicker, {
      props: { announcements: [notice({ content: '这是一条非常长的系统维护与模型升级公告内容，宽度会超出顶栏容器' })] }
    })
    const viewport = wrapper.get('.client-ticker-viewport').element as HTMLElement
    const items = wrapper.get('.client-ticker-items').element as HTMLElement
    Object.defineProperty(viewport, 'clientWidth', { configurable: true, value: 320 })
    Object.defineProperty(items, 'scrollWidth', { configurable: true, value: 780 })

    await wrapper.setProps({
      announcements: [notice({ id: 2, content: '这是一条非常长的系统维护与模型升级公告内容，宽度会超出顶栏容器并自动平滑滚动' })]
    })
    await nextTick()
    await new Promise((r) => window.requestAnimationFrame(r))
    await nextTick()

    expect(wrapper.get('[data-testid="topbar-announcement-ticker"]').classes()).toContain('is-scrolling')
    expect(wrapper.find('.client-ticker-clone').exists()).toBe(true)
    expect(wrapper.get('.client-ticker-track').attributes('style')).toContain('--ticker-duration:')
    wrapper.unmount()
  })

  it('renders nothing when there are no active announcements', () => {
    const wrapper = mount(TopbarAnnouncementTicker, { props: { announcements: [] } })
    expect(wrapper.find('[data-testid="topbar-announcement-ticker"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows unread dot and emits openAll when clicking the announcement badge', async () => {
    const wrapper = mount(TopbarAnnouncementTicker, {
      props: { announcements: [notice()], unreadCount: 2 }
    })
    expect(wrapper.find('.client-ticker-unread').exists()).toBe(true)
    await wrapper.get('[data-testid="topbar-ticker-open-list"]').trigger('click')
    expect(wrapper.emitted('openAll')).toHaveLength(1)
    wrapper.unmount()
  })
})
