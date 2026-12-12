import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import StudioConfirmDialog from '@/components/canvas/StudioConfirmDialog.vue'
import { confirmStudio } from '../useStudioConfirm'
import {
  reloadStudioPreferences,
  setStudioAutoOpenHistory,
  setStudioDefaultMode,
  setStudioSendKey,
  shouldSendOnKeydown,
  studioPreferences
} from '../useStudioPreferences'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

vi.mock('@/composables/useInfiniteCanvas', () => ({
  studioTheme: 'dark'
}))

describe('studio preferences and confirm dialog', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 1 }))
    reloadStudioPreferences()
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('persists studio preferences per account and honors send key setting', () => {
    expect(studioPreferences.defaultMode).toBe('conversation')
    expect(studioPreferences.sendKey).toBe('enter')
    expect(studioPreferences.autoOpenHistory).toBe(false)

    setStudioDefaultMode('video')
    setStudioSendKey('mod_enter')
    setStudioAutoOpenHistory(true)

    expect(shouldSendOnKeydown(new KeyboardEvent('keydown', { key: 'Enter' }))).toBe(false)
    expect(shouldSendOnKeydown(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }))).toBe(true)

    localStorage.setItem('auth_user', JSON.stringify({ id: 2 }))
    reloadStudioPreferences()
    expect(studioPreferences.defaultMode).toBe('conversation')
    expect(studioPreferences.sendKey).toBe('enter')
    expect(studioPreferences.autoOpenHistory).toBe(false)

    localStorage.setItem('auth_user', JSON.stringify({ id: 1 }))
    reloadStudioPreferences()
    expect(studioPreferences.defaultMode).toBe('video')
    expect(studioPreferences.sendKey).toBe('mod_enter')
    expect(studioPreferences.autoOpenHistory).toBe(true)
  })

  it('resolves confirmStudio via the mounted in-app StudioConfirmDialog', async () => {
    const wrapper = mount(StudioConfirmDialog, {
      attachTo: document.body,
      global: { stubs: { Icon: true } }
    })

    const accepted = confirmStudio({ message: 'Delete item?', danger: true })
    await flushPromises()
    const okBtn = document.body.querySelector<HTMLButtonElement>('[data-testid="studio-confirm-ok"]')
    expect(okBtn).not.toBeNull()
    okBtn!.click()
    expect(await accepted).toBe(true)

    const cancelled = confirmStudio({ message: 'Clear session?' })
    await flushPromises()
    const cancelBtn = document.body.querySelector<HTMLButtonElement>('[data-testid="studio-confirm-cancel"]')
    expect(cancelBtn).not.toBeNull()
    cancelBtn!.click()
    expect(await cancelled).toBe(false)

    wrapper.unmount()
  })
})
