import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import TurnstileWidget from '../TurnstileWidget.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key })
}))

const scriptSelector = 'script[src*="challenges.cloudflare.com/turnstile"]'
let wrapper: VueWrapper | undefined

function installSDK() {
  const render = vi.fn<NonNullable<typeof window.turnstile>['render']>(() => 'widget-1')
  window.turnstile = { render, reset: vi.fn(), remove: vi.fn() }
  return render
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  delete window.turnstile
  vi.useRealTimers()
  document.querySelectorAll(scriptSelector).forEach((script) => script.remove())
  vi.restoreAllMocks()
})

describe('TurnstileWidget', () => {
  it('shows a loading placeholder until the SDK initializes the widget', async () => {
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })

    expect(wrapper.get('[role="status"]').text()).toBe('auth.captchaLoading')
    expect(document.querySelector(scriptSelector)).not.toBeNull()
    const container = wrapper.get('.turnstile-container').element

    const render = installSDK()
    document.querySelector(scriptSelector)!.dispatchEvent(new Event('load'))
    await flushPromises()

    expect(render).toHaveBeenCalledWith(container, expect.objectContaining({ sitekey: 'site-key' }))
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.get('.turnstile-container').element).toBe(container)
  })

  it('initializes an already loaded SDK and still forwards verification', async () => {
    const render = installSDK()
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })
    await flushPromises()

    expect(render).toHaveBeenCalledOnce()
    expect(document.querySelector(scriptSelector)).toBeNull()
    expect(wrapper.find('[role="status"]').exists()).toBe(false)

    render.mock.calls[0]![1].callback('verified-token')
    expect(wrapper.emitted('verify')).toEqual([['verified-token']])
  })

  it('ends loading and reports a script load failure', async () => {
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })

    document.querySelector(scriptSelector)!.dispatchEvent(new Event('error'))
    await flushPromises()

    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(wrapper.emitted('error')).toEqual([[]])
  })

  it('clears a failed challenge and re-renders it without granting verification', async () => {
    const render = installSDK()
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })
    await flushPromises()
    render.mock.calls[0]![1]['error-callback']?.('110200')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('110200')
    expect(wrapper.emitted('error')).toHaveLength(1)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(window.turnstile?.remove).toHaveBeenCalledWith('widget-1')
    expect(render).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('verify')).toBeUndefined()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    render.mock.calls[1]![1].callback('new-token')
    expect(wrapper.emitted('verify')).toEqual([['new-token']])
  })

  it('retries a stalled script and ignores the previous widget after a network change', async () => {
    vi.useFakeTimers()
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })
    const original = document.querySelector(scriptSelector)!
    await vi.advanceTimersByTimeAsync(15000)
    expect(original.isConnected).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toContain('auth.turnstileScriptError')
    await wrapper.get('button').trigger('click')
    const render = installSDK()
    original.dispatchEvent(new Event('load'))
    expect(render).not.toHaveBeenCalled()
    document.querySelector(scriptSelector)!.dispatchEvent(new Event('load'))
    await flushPromises()
    const first = render.mock.calls[0]![1]
    first['error-callback']?.('200500')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('auth.turnstileFrameError')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    first.callback('stale')
    expect(wrapper.emitted('verify')).toBeUndefined()
    render.mock.calls[1]![1].callback('fresh')
    expect(wrapper.emitted('verify')).toEqual([['fresh']])
  })

  it('shares the pending script across login and registration without rendering an unmounted form', async () => {
    const previous = mount(TurnstileWidget, { props: { siteKey: 'login' } })
    const script = document.querySelector(scriptSelector)!
    previous.unmount()
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'registration' } })
    expect(document.querySelectorAll(scriptSelector)).toHaveLength(1)
    const render = installSDK()
    script.dispatchEvent(new Event('load'))
    await flushPromises()
    expect(render).toHaveBeenCalledOnce()
    expect(render.mock.calls[0]![1].sitekey).toBe('registration')
  })

  it('offers a retry for a slow iframe but does not interrupt an interactive challenge', async () => {
    vi.useFakeTimers()
    const render = installSDK()
    wrapper = mount(TurnstileWidget, { props: { siteKey: 'site-key' } })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(15000)
    expect(wrapper.get('[role="alert"]').text()).toContain('auth.turnstileSlow')
    expect(wrapper.emitted('verify')).toBeUndefined()
    const options = render.mock.calls[0]![1]
    options['before-interactive-callback']?.()
    await vi.advanceTimersByTimeAsync(30000)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(window.turnstile?.reset).not.toHaveBeenCalled()
    options.callback('verified')
    options['expired-callback']?.()
    expect(wrapper.emitted('expire')).toHaveLength(1)
  })

  it('does not show a placeholder or load the SDK without a site key', async () => {
    wrapper = mount(TurnstileWidget, { props: { siteKey: '' } })
    await flushPromises()

    expect(wrapper.find('.turnstile-wrapper').exists()).toBe(false)
    expect(wrapper.find('[role="status"]').exists()).toBe(false)
    expect(document.querySelector(scriptSelector)).toBeNull()
  })
})
