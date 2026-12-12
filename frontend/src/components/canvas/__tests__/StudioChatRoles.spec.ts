import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import StudioChatRoles from '../StudioChatRoles.vue'

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))

vi.mock('@/composables/useInfiniteCanvas', () => ({ studioTheme: 'dark' }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() })
}))

describe('StudioChatRoles', () => {
  it('keeps saving, using a role and applying its draft separate actions', async () => {
    const wrapper = mount(StudioChatRoles, {
      props: { disabled: false, savedIds: [] },
      attachTo: document.body,
      global: { stubs: { Icon: true, Teleport: true } }
    })
    try {
      const trigger = wrapper.get('[data-testid="chat-role-picker"]')
      await trigger.trigger('click')
      await wrapper.get('[data-testid="chat-role-save-storyboard"]').trigger('click')
      expect(wrapper.emitted('toggleSaved')).toEqual([['storyboard']])
      expect(wrapper.emitted('select')).toBeUndefined()
      await wrapper.setProps({ savedIds: ['storyboard'] })

      const mine = wrapper.get('.role-filters button:nth-child(2)')
      await mine.trigger('click')
      expect(wrapper.find('[data-testid="chat-role-use-photographer"]').exists()).toBe(false)
      await wrapper.get('[data-testid="chat-role-use-storyboard"]').trigger('click')
      expect(wrapper.emitted('select')).toEqual([['storyboard']])
      expect(wrapper.emitted('example')).toBeUndefined()
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(document.activeElement).toBe(trigger.element)

      await wrapper.setProps({ roleId: 'storyboard' })
      await wrapper.get('[data-testid="chat-skill-sixShots"]').trigger('click')
      expect(wrapper.emitted('example')).toEqual([['studioChatRoles.catalog.storyboard.skills.sixShots.prompt']])

      await trigger.trigger('click')
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await nextTick()
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(document.activeElement).toBe(trigger.element)
    } finally {
      wrapper.unmount()
    }
  })
})
