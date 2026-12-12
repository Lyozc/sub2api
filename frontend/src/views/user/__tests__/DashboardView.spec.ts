import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import { ref } from 'vue'
import type { RecentStudioCreation } from '@/composables/useRecentStudioCreations'

const state = vi.hoisted(() => ({
  keys: [] as Array<{ id: number; name: string; key: string; status: string }>,
  creations: [] as RecentStudioCreation[],
  totalRequests: 0,
  paymentEnabled: false,
  simpleMode: false,
  copy: vi.fn()
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ locale: { value: 'zh-CN' }, t: (key: string) => key }) }
})
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ cachedPublicSettings: { api_base_url: '' }, showSuccess: vi.fn(), showError: vi.fn() })
}))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ user: { id: 1, balance: 0, concurrency: 5 }, isSimpleMode: state.simpleMode, refreshUser: vi.fn().mockResolvedValue(undefined) })
}))
vi.mock('@/api', () => ({
  keysAPI: {
    list: vi.fn(async () => ({ items: state.keys })),
    create: vi.fn(async (name: string) => ({ id: 99, name, key: 'sk-' + 'z'.repeat(48), status: 'active' }))
  },
  redeemAPI: { redeem: vi.fn() }
}))
vi.mock('@/api/usage', () => ({
  usageAPI: {
    getDashboardStats: vi.fn(async () => ({ total_requests: state.totalRequests, total_tokens: 0, today_actual_cost: 0, today_cost: 0 })),
    getDashboardTrend: vi.fn(async () => ({ trend: [] })),
    getDashboardModels: vi.fn(async () => ({ models: [] })),
    getByDateRange: vi.fn(async () => ({ items: [] }))
  }
}))
vi.mock('@/api/user', () => ({ getMyPlatformQuotas: vi.fn(async () => ({ platform_quotas: [] })) }))
vi.mock('@/utils/featureFlags', () => ({
  FeatureFlags: { payment: { key: 'payment_enabled' } },
  isFeatureFlagEnabled: () => state.paymentEnabled
}))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: state.copy }) }))
vi.mock('@/composables/useRecentStudioCreations', () => ({
  useRecentStudioCreations: () => ({
    recentCreations: ref(state.creations),
    loadingCreations: ref(false),
    reloadCreations: vi.fn()
  })
}))

import DashboardView from '../DashboardView.vue'

const KEY = { id: 3, name: 'laptop', key: 'sk-' + 'a'.repeat(64), status: 'active' }

async function mountView() {
  vi.stubGlobal('fetch', vi.fn(async () => ({ ok: true })))
  const wrapper = mount(DashboardView, {
    global: {
      stubs: { AppLayout: { template: '<div><slot /></div>' }, Icon: true, LoadingSpinner: true, EmptyState: true, Teleport: true, RouterLink: { props: ['to'], template: '<a :data-to="JSON.stringify(to)"><slot /></a>' } }
    }
  })
  await flushPromises()
  return wrapper
}

describe('user DashboardView', () => {
  beforeEach(() => {
    state.keys = []
    state.creations = []
    state.totalRequests = 0
    state.paymentEnabled = false
    state.simpleMode = false
    state.copy.mockReset().mockResolvedValue(true)
  })

  it('shows the getting-started steps to a new user with no key', async () => {
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('cyberOs.start.title')
    expect(wrapper.text()).toContain('cyberOs.start.stepKey')
    // first step links straight to the create-key dialog
    expect(wrapper.html()).toContain('&quot;create&quot;:&quot;1&quot;')
  })

  it('hides the getting-started card once the user has a key and real usage', async () => {
    state.keys = [KEY]
    state.totalRequests = 12
    const wrapper = await mountView()
    expect(wrapper.text()).not.toContain('cyberOs.start.title')
  })

  it('does not let a user copy a config without a real key', async () => {
    const wrapper = await mountView()
    const copyButtons = wrapper.findAll('button').filter((b) => b.text().includes('cyberOs.bento.copySnippet'))
    expect(copyButtons.length).toBeGreaterThan(0)
    for (const b of copyButtons) expect(b.attributes('disabled')).toBeDefined()
    expect(state.copy).not.toHaveBeenCalled()
  })

  it('copies the full key (not the masked one) when a key exists', async () => {
    state.keys = [KEY]
    const wrapper = await mountView()
    const copy = wrapper.findAll('button').find((b) => b.text().includes('cyberOs.bento.copySnippet') && b.attributes('disabled') === undefined)
    await copy!.trigger('click')
    expect(state.copy).toHaveBeenCalledTimes(1)
    expect(state.copy.mock.calls[0][0]).toContain(KEY.key)
    // the page itself only shows the masked key
    expect(wrapper.text()).not.toContain(KEY.key)
  })

  it('hides the top-up button when online payment is off', async () => {
    const off = await mountView()
    expect(off.text()).not.toContain('cyberOs.bento.topUpNow')
    state.paymentEnabled = true
    const on = await mountView()
    expect(on.text()).toContain('cyberOs.bento.topUpNow')
  })

  it('shows recent creations or empty studio CTA on dashboard and respects simple mode', async () => {
    const emptyWrapper = await mountView()
    expect(emptyWrapper.find('[data-testid="dashboard-creations-empty"]').exists()).toBe(true)
    expect(JSON.parse(emptyWrapper.get('[data-testid="dashboard-open-studio"]').attributes('data-to')!)).toBe('/studio')

    state.creations = [
      { id: 'img-1', kind: 'image', tab: 'chat', title: 'Cedar forest', subtitle: 'gpt-image-1', ts: Date.now() },
      { id: 'vid-1', kind: 'video', tab: 'video', title: 'Neon rain', subtitle: 'veo-3.1 · 6s', ts: Date.now() - 1000 }
    ]
    const filledWrapper = await mountView()
    const destinations = filledWrapper.findAll('.dashboard-creation-item').map(link => JSON.parse(link.attributes('data-to')!))
    expect(destinations).toEqual([
      { path: '/studio', query: { tab: 'chat' } },
      { path: '/studio', query: { tab: 'video' } }
    ])

    state.simpleMode = true
    const simple = await mountView()
    expect(simple.findAll('a').some(link => link.attributes('data-to')?.includes('/studio'))).toBe(false)
  })

  it('creates a default key and copies the real snippet in one click when the user has no key', async () => {
    const wrapper = await mountView()
    const quickBtn = wrapper.get('[data-testid="quick-create-key-copy"]')
    await quickBtn.trigger('click')
    await flushPromises()
    expect(state.copy).toHaveBeenCalledTimes(1)
    expect(state.copy.mock.calls[0][0]).toContain('sk-' + 'z'.repeat(48))
    expect(wrapper.find('[data-testid="quick-create-key-copy"]').exists()).toBe(false)
  })
})
