import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, reactive } from 'vue'
import { mount } from '@vue/test-utils'

const state = vi.hoisted(() => ({
  path: '/dashboard',
  simple: false,
  flags: {} as Record<string, boolean>,
  menu: [] as Array<{ id: string; label: string; icon_svg: string; url: string; visibility: 'user' | 'admin'; sort_order: number }>
}))

vi.mock('vue-router', () => ({ useRoute: () => reactive({ get path() { return state.path } }) }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ get cachedPublicSettings() { return { custom_menu_items: state.menu } } }),
  useAuthStore: () => ({ get isSimpleMode() { return state.simple } })
}))
vi.mock('@/utils/featureFlags', () => ({
  FeatureFlags: {
    modelPlaza: { key: 'model_plaza_enabled' },
    availableChannels: { key: 'available_channels_enabled' },
    channelMonitor: { key: 'channel_monitor_enabled' }
  },
  isFeatureFlagEnabled: (flag: { key: string }) => state.flags[flag.key] === true
}))
vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import { useClientNav } from '../useClientNav'

function run() {
  let result!: ReturnType<typeof useClientNav>
  mount(defineComponent({ setup() { result = useClientNav(); return () => h('div') } }))
  return result
}

describe('useClientNav', () => {
  beforeEach(() => {
    state.path = '/dashboard'
    state.simple = false
    state.flags = {}
    state.menu = []
  })

  it('keeps available channels reachable after channel status when the model plaza is also enabled', () => {
    state.flags = { model_plaza_enabled: true, available_channels_enabled: true, channel_monitor_enabled: true }
    const { hubs, matrixLinks } = run()
    expect(matrixLinks.value.map((l) => l.path)).toEqual(['/model-plaza', '/monitor', '/available-channels'])
    expect(hubs.value.find((h) => h.key === 'plaza')?.path).toBe('/model-plaza')
  })

  it('defaults the rail entry and first tab to channel status before available channels when model plaza is off', () => {
    state.flags = { model_plaza_enabled: false, available_channels_enabled: true, channel_monitor_enabled: true }
    state.path = '/monitor'
    const { hubs, matrixLinks } = run()
    expect(matrixLinks.value.map((l) => l.path)).toEqual(['/monitor', '/available-channels'])
    const hub = hubs.value.find((h) => h.key === 'plaza')
    expect(hub?.shortLabel).toBe('nav.channelStatus')
    expect(hub?.label).toBe('nav.channelStatus')
    expect(hub?.path).toBe('/monitor')
    expect(hub?.active).toBe(true)
  })

  it('keeps the seven requested sidebar destinations in order, including status when models are available', () => {
    state.flags = { model_plaza_enabled: true, available_channels_enabled: true, channel_monitor_enabled: true }
    state.path = '/monitor'
    const { railHubs, matrixLinks } = run()
    expect(railHubs.value.map(link => link.path)).toEqual([
      '/studio', '/dashboard', '/monitor', '/keys', '/usage', '/vault', '/docs'
    ])
    expect(railHubs.value.filter(link => link.active).map(link => link.label)).toEqual(['nav.channelStatus'])
    expect(matrixLinks.value[0].path).toBe('/model-plaza')
  })

  it('keeps the mobile dock to five items and uses the same channel destination as the rail', () => {
    state.flags = { model_plaza_enabled: true, channel_monitor_enabled: true }
    state.path = '/monitor'
    const { dockHubs } = run()
    expect(dockHubs.value.map(link => link.path)).toEqual([
      '/studio', '/dashboard', '/monitor', '/keys', '/usage'
    ])
    expect(dockHubs.value.filter(link => link.active).map(link => link.path)).toEqual(['/monitor'])
  })

  it('honors the channel switches in the sidebar', () => {
    state.flags = { channel_monitor_enabled: false, available_channels_enabled: false }
    expect(run().railHubs.value.some(link => link.path === '/monitor')).toBe(false)
  })

  it('marks the matrix hub active on any of its pages', () => {
    state.flags = { model_plaza_enabled: true, available_channels_enabled: true }
    state.path = '/available-channels'
    const { hubs } = run()
    expect(hubs.value.find((h) => h.key === 'plaza')?.active).toBe(true)
  })

  it('shows user-visible custom pages in sort order and skips admin-only ones', () => {
    state.menu = [
      { id: 'b', label: 'Second', icon_svg: '', url: '', visibility: 'user', sort_order: 2 },
      { id: 'x', label: 'Admin only', icon_svg: '', url: '', visibility: 'admin', sort_order: 0 },
      { id: 'a', label: 'First', icon_svg: '<svg/>', url: '', visibility: 'user', sort_order: 1 }
    ]
    const { customPages } = run()
    expect(customPages.value.map((p) => p.to)).toEqual(['/custom/a', '/custom/b'])
  })

  it('uses plain page names for every hub and puts the creation studio first', () => {
    state.flags = { model_plaza_enabled: true }
    const { hubs } = run()
    expect(hubs.value.map((h) => h.shortLabel)).toEqual([
      'cyberOs.rail.studio',
      'cyberOs.rail.dashboard',
      'cyberOs.rail.plaza',
      'cyberOs.rail.keys',
      'cyberOs.rail.usage',
      'cyberOs.rail.wallet',
      'videoDocs.nav'
    ])
  })

  it('places usage directly below keys and highlights it instead of dashboard on /usage', () => {
    state.flags = { model_plaza_enabled: true }
    state.path = '/usage'
    const { hubs } = run()
    const keysIndex = hubs.value.findIndex((h) => h.key === 'keys')
    const usageIndex = hubs.value.findIndex((h) => h.key === 'usage')
    expect(keysIndex).toBeGreaterThan(-1)
    expect(usageIndex).toBe(keysIndex + 1)
    expect(hubs.value[usageIndex]?.active).toBe(true)
    expect(hubs.value.find((h) => h.key === 'dashboard')?.active).toBe(false)
  })

  it('names the plaza hub after its landing page when the model plaza is off', () => {
    state.flags = { channel_monitor_enabled: true }
    const { hubs } = run()
    const hub = hubs.value.find((h) => h.key === 'plaza')
    expect(hub?.path).toBe('/monitor')
    expect(hub?.shortLabel).toBe('nav.channelStatus')
  })

  it('follows simple mode: hides studio, wallet and available channels, keeps plaza and status', () => {
    state.simple = true
    state.flags = { model_plaza_enabled: true, available_channels_enabled: true, channel_monitor_enabled: true }
    const { hubs, dockHubs, matrixLinks, studioActions } = run()
    expect(dockHubs.value).toEqual(hubs.value)
    expect(hubs.value.map((h) => h.key)).toEqual(['dashboard', 'plaza', 'keys'])
    expect(matrixLinks.value.map((l) => l.key)).toEqual(['plaza', 'monitor'])
    expect(studioActions.value).toEqual([])
  })

  it('exposes quick creation actions for ⌘K in standard mode', () => {
    const { studioActions } = run()
    expect(studioActions.value.map((a) => a.to)).toEqual([
      { path: '/studio', query: { tab: 'conversation', new: '1' } },
      { path: '/studio', query: { tab: 'chat' } },
      { path: '/studio', query: { tab: 'video' } }
    ])
  })
})
