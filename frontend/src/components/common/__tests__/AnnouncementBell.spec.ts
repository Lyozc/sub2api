import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AnnouncementBell from '../AnnouncementBell.vue'
import { useAnnouncementStore } from '@/stores/announcements'

const { markRead, showError, showSuccess } = vi.hoisted(() => ({ markRead: vi.fn(), showError: vi.fn(), showSuccess: vi.fn() }))
vi.mock('@/api', () => ({ announcementsAPI: { markRead } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/utils/format', () => ({ formatRelativeTime: () => 'now', formatRelativeWithDateTime: () => 'now' }))
enableAutoUnmount(afterEach)
beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  vi.spyOn(console, 'error').mockImplementation(() => {})
  useAnnouncementStore().announcements = [{ id: 1, title: 'Notice', content: 'Details', notify_mode: 'silent', created_at: '2026-09-30', updated_at: '2026-09-30' }]
})
afterEach(() => { vi.restoreAllMocks(); document.body.style.overflow = '' })

describe('announcement read confirmation', () => {
  it('keeps a failed read confirmation open and only reports success after retry', async () => {
    markRead.mockRejectedValue(new Error('offline'))
    const wrapper = mount(AnnouncementBell, { global: { stubs: { Teleport: true, Transition: true, Icon: true } } })
    await wrapper.get('button').trigger('click')
    await wrapper.get('.group.relative').trigger('click')
    await flushPromises()
    const confirm = () => wrapper.findAll('button').find(button => button.text() === 'announcements.markRead')!
    await confirm().trigger('click')
    await flushPromises()
    expect(markRead).toHaveBeenCalledTimes(2)
    expect(showSuccess).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalled()
    expect(wrapper.find('.markdown-body').exists()).toBe(true)
    markRead.mockResolvedValue(undefined)
    await confirm().trigger('click')
    await flushPromises()
    expect(showSuccess).toHaveBeenCalledWith('announcements.markedAsRead')
    expect(wrapper.find('.markdown-body').exists()).toBe(false)
    expect(useAnnouncementStore().unreadCount).toBe(0)
  })

  it('hides trigger when hideTrigger is set and supports stepping between announcements', async () => {
    markRead.mockResolvedValue(undefined)
    const store = useAnnouncementStore()
    store.announcements = [
      { id: 1, title: 'First', content: 'Body 1', notify_mode: 'silent', created_at: '2026-09-30', updated_at: '2026-09-30' },
      { id: 2, title: 'Second', content: 'Body 2', notify_mode: 'silent', created_at: '2026-09-29', updated_at: '2026-09-29' }
    ]
    const wrapper = mount(AnnouncementBell, {
      props: { hideTrigger: true },
      global: { stubs: { Teleport: true, Transition: true, Icon: true } }
    })
    expect(wrapper.find('button').exists()).toBe(false)
    ;(wrapper.vm as unknown as { openDetail: (a: (typeof store.announcements)[0]) => void }).openDetail(store.announcements[0])
    await flushPromises()
    expect(wrapper.text()).toContain('First')
    await wrapper.get('[data-testid="announcement-next"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Second')
    await wrapper.get('[data-testid="announcement-back-to-list"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('.announcement-list').exists()).toBe(true)
  })
})
