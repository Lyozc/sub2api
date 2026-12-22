import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { agentExample, agentRoot } from '@/utils/agentDocs'
import ApiDocsView from '../ApiDocsView.vue'

const copy = vi.hoisted(() => vi.fn())
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: copy }) }))
vi.mock('@/utils/featureFlags', () => ({ FeatureFlags: { modelPlaza: {} }, isFeatureFlagEnabled: () => true }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ apiBaseUrl: 'https://api.example.org/v1/', fetchPublicSettings: vi.fn() }),
  useAuthStore: () => ({ isAuthenticated: false })
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: {} }))
vi.mock('@/components/common/LocaleSwitcher.vue', () => ({ default: { template: '<span />' } }))
vi.mock('../VideoApiPlayground.vue', () => ({ default: { template: '<div id="debug" />' } }))

describe('Agent setup documentation', () => {
  const origin = 'https://site.example.org'
  it('keeps reverse proxy prefixes, never pastes query strings or shell expressions', () => {
    expect(agentRoot('https://api.example.org/proxy/v1/', origin)).toBe('https://api.example.org/proxy')
    expect(agentRoot('/gateway/v1beta', origin)).toBe(origin + '/gateway')
    for (const value of ['javascript:alert(1)', '/$(id)', 'https://$(id).example', '/?key=value', 'https://user:pass@example.org']) {
      expect(agentRoot(value, origin)).toBe(origin)
    }
  })

  it('matches native client paths and terminal syntax', () => {
    const claude = agentExample('claude-code', origin, 'claude-test', 'bash')
    expect(claude.command).toContain('export ANTHROPIC_BASE_URL="' + origin + '"')
    expect(claude.command).toContain('claude --model claude-test')
    const gemini = agentExample('gemini', origin, 'gemini-test', 'powershell')
    expect(gemini.command).toContain('$env:GEMINI_API_KEY="$env:SUB2API_KEY"')
    expect(gemini.address).toBe(origin)
    const codex = agentExample('codex', origin, 'gpt-test', 'powershell')
    expect(codex.path).toBe('%USERPROFILE%\\.codex\\config.toml')
    expect(codex.config).toContain('wire_api = "responses"')
    expect(codex.config).toContain('env_key = "SUB2API_KEY"')
    expect(codex.address).toBe(origin + '/v1')
    expect(agentExample('cline', origin, 'gpt-test', 'bash')).toEqual({ address: origin + '/v1' })
  })

  it('uses the correct provider and key reference for each JSON schema', () => {
    const config = (agent: 'opencode' | 'openclaw', legacy = false) =>
      JSON.parse(agentExample(agent, origin, 'gpt-test', 'bash', legacy).config!)
    expect(config('opencode').providers.sub2api.key).toBe('{env:SUB2API_KEY}')
    expect(config('opencode', true).provider.sub2api.options.baseURL).toBe(origin + '/v1')
    expect(config('openclaw').models.providers.sub2api.apiKey).toBe('${SUB2API_KEY}')
  })

  it('shares only the selected guide and family, validates IDs and retains video deep links', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: ApiDocsView }]
    })
    await router.push('/docs?agent=opencode&family=claude&key=private')
    const wrapper = mount(ApiDocsView, { global: { plugins: [router] } })
    expect(wrapper.get('article').text()).toContain('https://api.example.org/v1')
    expect(wrapper.get('article').text()).not.toContain('/v1/v1')
    await wrapper.get('input').setValue('foo; echo bad')
    expect(wrapper.find('[role=alert]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('foo; echo bad')
    await wrapper.get('input').setValue('claude-custom')
    expect(wrapper.text()).toContain('sub2api/claude-custom')
    await wrapper.get('[aria-label="videoDocs.share"]').trigger('click')
    expect(copy).toHaveBeenCalledWith(window.location.origin + '/docs?agent=opencode&family=claude')
    await router.push('/docs?agent=codex&family=claude')
    expect(wrapper.text()).toContain('gpt-5.4')
    await router.push('/docs/video?provider=dreamina&model=seedance_2.0_mini')
    expect(wrapper.find('article').exists()).toBe(false)
    expect(wrapper.find('#approve').exists()).toBe(true)
    expect(wrapper.text()).toContain('seedance_2.0_mini')
    wrapper.unmount()
  })
})
