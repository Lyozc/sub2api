import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'

import HomeView from '../HomeView.vue'
import { castSide, characters, initialFront, partner, castFiles, resolveCastFiles } from '@/components/home/welcomeCast'

const { appStore, authStore } = vi.hoisted(() => ({
  appStore: {
    cachedPublicSettings: {} as Record<string, unknown>,
    siteName: 'Fallback site',
    siteLogo: '',
    docUrl: '',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
  authStore: {
    isAuthenticated: false,
    isAdmin: false,
    user: null as { email?: string } | null,
    checkAuth: vi.fn(),
  },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => appStore,
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

function mountHome(settings: Record<string, unknown> = {}) {
  appStore.cachedPublicSettings = {
    site_name: 'Test site',
    site_subtitle: 'Test subtitle',
    ...settings,
  }

  return mount(HomeView, {
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
        LocaleSwitcher: { template: '<div data-testid="locale-switcher" />' },
        Icon: { template: '<span data-testid="icon" />' },
      },
    },
  })
}

function compactDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper.get('[data-testid="compact-home"]').findComponent(RouterLinkStub).props('to')
}

function modelPlazaDestination(wrapper: ReturnType<typeof mountHome>) {
  return wrapper
    .findAllComponents(RouterLinkStub)
    .find((link) => link.props('to') === '/model-plaza')
    ?.props('to')
}

describe('HomeView compact mode', () => {
  beforeEach(() => {
    authStore.isAuthenticated = false
    authStore.isAdmin = false
    authStore.user = null
    authStore.checkAuth.mockClear()
    appStore.fetchPublicSettings.mockClear()
    localStorage.clear()
    sessionStorage.clear()
    vi.spyOn(window, 'matchMedia').mockReturnValue({ matches: false } as MediaQueryList)
  })

  it('renders custom HTML ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: '<section id="custom-home">Custom home</section>',
    })

    expect(wrapper.get('#custom-home').text()).toBe('Custom home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('renders custom URL content ahead of compact mode', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      home_content: ' https://example.com/home ',
    })

    expect(wrapper.get('iframe').attributes('src')).toBe('https://example.com/home')
    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
  })

  it('treats whitespace-only custom content as empty and selects compact mode', () => {
    const wrapper = mountHome({ compact_home_enabled: true, home_content: ' \n\t ' })

    expect(wrapper.get('[data-testid="compact-home"]').text()).toContain('Test site')
  })

  it.each([undefined, false])('selects the default home when compact mode is %s', (enabled) => {
    const settings = enabled === undefined ? {} : { compact_home_enabled: enabled }
    const wrapper = mountHome(settings)

    expect(wrapper.find('[data-testid="compact-home"]').exists()).toBe(false)
    expect(wrapper.find('.orbit-home').exists()).toBe(true)
    expect(wrapper.find('.cast-heading').exists()).toBe(true)
    expect(wrapper.find('video').exists()).toBe(false)
    expect(wrapper.find('.proof-theme-option').exists()).toBe(false)
    expect(wrapper.get('.proof-home-figure h1').text()).toBe('Test site')
    expect(wrapper.get('#home-login-password').attributes('type')).toBe('password')
  })

  it('uses the complete persistent pack before bundled assets and ignores incomplete bundles', () => {
    const incomplete = { './cast/claude.webp': '/stale.webp' }
    expect(resolveCastFiles(incomplete, false)).toEqual({})
    const external = resolveCastFiles(incomplete, true)
    expect(Object.keys(external)).toHaveLength(16)
    expect(external['./cast/layers.json']).toBe('/studio-cast/v1/layers.json')
    expect(external['./cast/claude.webp']).toBe('/studio-cast/v1/claude.webp')
    expect(external['./cast/credits.txt']).toBe('/studio-cast/v1/credits.txt')
    expect(resolveCastFiles(external, false)).toEqual(external)
  })

  it('starts with Claude and GPT in front and swaps within each side', () => {
    expect(initialFront.map(i => characters[i])).toEqual(['Claude', 'GPT'])
    expect(initialFront.map(i => characters[partner(i)])).toEqual(['DeepSeek', 'Gemini'])
    initialFront.forEach((i, side) => {
      expect(castSide(i)).toBe(side)
      expect(castSide(partner(i))).toBe(side)
      expect(partner(partner(i))).toBe(i)
    })
  })

  it('does not show artwork credits in the footer', () => {
    const wrapper = mountHome({})
    expect(wrapper.find('footer a').exists()).toBe(false)
    if (castFiles['./cast/poster.webp'] && castFiles['./cast/credits.txt']) {
      expect(wrapper.get('.orbit-brand a').attributes('href')).toBe(castFiles['./cast/credits.txt'])
    }
  })

  it('links unauthenticated visitors to login', () => {
    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/login')
  })

  it('links authenticated users to the creation studio, their home page', () => {
    authStore.isAuthenticated = true

    expect(compactDestination(mountHome({ compact_home_enabled: true }))).toBe('/studio')
  })

  it('links administrators to the admin dashboard', () => {
    authStore.isAuthenticated = true
    authStore.isAdmin = true

    const wrapper = mountHome({ compact_home_enabled: true })
    expect(compactDestination(wrapper)).toBe('/admin/dashboard')
    expect(authStore.checkAuth).toHaveBeenCalledOnce()
    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
  })

  it('shows the model plaza link to anonymous visitors when public access is enabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link from anonymous visitors when sign-in is required', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows the model plaza link to authenticated visitors when sign-in is required', () => {
    authStore.isAuthenticated = true

    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: true,
      model_plaza_require_auth: true,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('shows the model plaza link in the default home header', () => {
    const wrapper = mountHome({
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBe('/model-plaza')
  })

  it('hides the model plaza link when the feature is disabled', () => {
    const wrapper = mountHome({
      compact_home_enabled: true,
      model_plaza_enabled: false,
      model_plaza_require_auth: false,
    })

    expect(modelPlazaDestination(wrapper)).toBeUndefined()
  })

  it('shows a multiline site subtitle inside the auth panel without the trial composer', () => {
    const subtitle = 'First line\nSecond line'
    const wrapper = mountHome({ site_subtitle: subtitle })
    expect(wrapper.get('#home-auth-card .welcome-subtitle').text()).toBe(subtitle)
    expect(wrapper.find('.cast-heading p').exists()).toBe(false)
    expect(wrapper.find('.orbit-intro').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-trial-composer"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="home-trial-input"]').exists()).toBe(false)
  })

  it.each(['  ', 'Subscription to API Conversion Platform'])('uses the localized introduction for %j', (subtitle) => {
    const wrapper = mountHome({ site_subtitle: subtitle })
    expect(wrapper.get('#home-auth-card .welcome-subtitle').text()).toBe('home.hero.introduction')
  })
})
