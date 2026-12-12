import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { computed, nextTick } from 'vue'

const { redeem, listKeys, getModelPlaza, push, showSuccess, showError, refreshUser, navState } = vi.hoisted(() => ({
  redeem: vi.fn(),
  listKeys: vi.fn(),
  getModelPlaza: vi.fn(),
  push: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
  refreshUser: vi.fn(),
  navState: {
    includeStudio: false
  }
}))

vi.mock('@/api', () => ({
  redeemAPI: { redeem },
  keysAPI: { list: listKeys }
}))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn().mockResolvedValue(true) }) }))
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showSuccess, showError }),
  useAuthStore: () => ({ isAuthenticated: true, refreshUser })
}))
vi.mock('@/composables/useClientNav', () => ({
  useClientNav: () => ({
    hubs: computed(() => [
      ...(navState.includeStudio
        ? [{ key: 'studio', shortLabel: 'Studio', label: 'Studio', icon: 'sparkles' as const, path: '/studio', to: '/studio', active: false }]
        : []),
      { key: 'dashboard', shortLabel: 'Dashboard', label: 'Dashboard', icon: 'grid' as const, path: '/dashboard', to: '/dashboard', active: false },
      { key: 'keys', shortLabel: 'API Keys', label: 'API Keys', icon: 'key' as const, path: '/keys', to: '/keys', active: false }
    ]),
    studioActions: computed(() =>
      navState.includeStudio
        ? [
            { key: 'studio-new-chat', label: 'cyberOs.cmdk.actionNewChat', icon: 'chat' as const, path: '/studio?tab=conversation&new=1', to: { path: '/studio', query: { tab: 'conversation', new: '1' } }, active: false },
            { key: 'studio-generate-image', label: 'cyberOs.cmdk.actionGenerateImage', icon: 'sparkles' as const, path: '/studio?tab=chat', to: { path: '/studio', query: { tab: 'chat' } }, active: false },
            { key: 'studio-generate-video', label: 'cyberOs.cmdk.actionGenerateVideo', icon: 'play' as const, path: '/studio?tab=video', to: { path: '/studio', query: { tab: 'video' } }, active: false }
          ]
        : []
    ),
    matrixLinks: computed(() => []),
    customPages: computed(() => [{ id: 'docs', label: 'Team Docs', iconSvg: '', to: '/custom/docs', active: false }])
  })
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import CyberCommandPalette from '../CyberCommandPalette.vue'

const VALID_CODE = '3f9a2c4e8b1d7f6a0c5e9b2d4f8a1c3e'

let wrapper: VueWrapper | null = null

async function openPalette() {
  wrapper = mount(CyberCommandPalette, {
    props: { open: false },
    attachTo: document.body,
    global: { stubs: { Icon: true, transition: false } }
  })
  await wrapper.setProps({ open: true })
  await flushPromises()
  await nextTick()
  return wrapper
}

function input() {
  return document.body.querySelector<HTMLInputElement>('input[role="combobox"]')!
}

async function typeAndPress(value: string, key: string) {
  const el = input()
  el.value = value
  el.dispatchEvent(new Event('input'))
  await nextTick()
  el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
  await flushPromises()
}

describe('CyberCommandPalette', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    navState.includeStudio = false
    listKeys.mockResolvedValue({ items: [{ id: 7, name: 'Main key', key: 'sk-abcdef1234567890abcdef', status: 'active' }] })
    getModelPlaza.mockResolvedValue({
      groups: [{ id: 1, name: 'Pro', rate_multiplier: 0.6, models: [{ name: 'gemini-2.5-pro' }] }]
    })
    redeem.mockResolvedValue({ message: 'ok' })
    refreshUser.mockResolvedValue(undefined)
  })

  afterEach(() => {
    wrapper?.unmount()
    wrapper = null
    document.body.innerHTML = ''
  })

  it('labels the dialog and focuses the search input on open', async () => {
    await openPalette()
    const dialog = document.body.querySelector('[role="dialog"]')!
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    expect(dialog.getAttribute('aria-label')).toBe('common.search')
    expect(document.activeElement).toBe(input())
  })

  it('does not submit a model search term as a redeem code on Enter', async () => {
    await openPalette()
    await typeAndPress('gemini-2.5-pro', 'Enter')
    expect(redeem).not.toHaveBeenCalled()
    expect(push).toHaveBeenCalledWith({ path: '/studio', query: { model: 'gemini-2.5-pro' } })
  })

  it('does not call the redeem API for an unmatched search term', async () => {
    await openPalette()
    await typeAndPress('no-such-thing-here', 'Enter')
    expect(redeem).not.toHaveBeenCalled()
    expect(push).not.toHaveBeenCalled()
  })

  it('redeems input that matches a system-generated code format', async () => {
    await openPalette()
    await typeAndPress(VALID_CODE, 'Enter')
    expect(redeem).toHaveBeenCalledWith(VALID_CODE)
  })

  it('moves the highlighted option with the arrow keys and runs it on Enter', async () => {
    await openPalette()
    const el = input()
    const first = el.getAttribute('aria-activedescendant')
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    await nextTick()
    const second = el.getAttribute('aria-activedescendant')
    expect(second).not.toBe(first)
    expect(document.getElementById(second!)?.getAttribute('aria-selected')).toBe('true')
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await flushPromises()
    expect(push).toHaveBeenCalledWith('/keys')
  })

  it('lists admin custom pages and never matches keys by their secret value', async () => {
    await openPalette()
    expect(document.body.textContent).toContain('Team Docs')
    await typeAndPress('abcdef1234', 'ArrowUp')
    expect(document.body.textContent).not.toContain('Main key')
  })

  it('closes on Escape and returns focus to the element that opened it', async () => {
    const opener = document.createElement('button')
    document.body.appendChild(opener)
    opener.focus()
    const w = await openPalette()
    document.body.querySelector('[role="dialog"]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    expect(w.emitted('close')).toBeTruthy()
    await w.setProps({ open: false })
    await nextTick()
    await nextTick()
    expect(document.activeElement).toBe(opener)
  })

  it('runs creation quick actions (new chat, generate image, generate video) from ⌘K', async () => {
    navState.includeStudio = true
    await openPalette()
    await typeAndPress('actionNewChat', 'Enter')
    expect(push).toHaveBeenLastCalledWith({ path: '/studio', query: { tab: 'conversation', new: '1' } })

    await typeAndPress('actionGenerateVideo', 'Enter')
    expect(push).toHaveBeenLastCalledWith({ path: '/studio', query: { tab: 'video' } })
  })
})
