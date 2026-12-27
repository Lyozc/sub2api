import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import StudioCloudControls from '../StudioCloudControls.vue'
import StudioCloudTabs from '../StudioCloudTabs.vue'
import { provideCloud, useCloudStart } from '../studioCloud'
import { activeTab } from '@/composables/useInfiniteCanvas'
import { castFiles, loadCast } from '@/components/home/welcomeCast'

vi.mock('@/components/home/welcomeCast', () => ({
  castFiles: { './cast/layers.json': 'layers.json' },
  characters: ['Claude', 'GPT', 'Gemini', 'DeepSeek'],
  loadCast: vi.fn(async () => [{ name: 'claude', start: -100 }])
}))
vi.mock('@/composables/useInfiniteCanvas', async () => {
  const { ref } = await import('vue')
  return { activeTab: ref('conversation') }
})
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

let wrapper: VueWrapper | undefined
let cloud: ReturnType<typeof provideCloud>
function render(standalone = false) {
  vi.stubGlobal('matchMedia', () => ({ matches: true }))
  activeTab.value = 'conversation'
  wrapper = mount(defineComponent({
    components: { StudioCloudControls, StudioCloudTabs },
    setup() {
      cloud = provideCloud(computed(() => standalone), ref({ video: { running: 2, done: false } }), null)
    },
    template: '<div><StudioCloudControls /><StudioCloudTabs /></div>'
  }), { global: { stubs: { Icon: true } } })
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  vi.clearAllMocks()
})

describe('Cloud studio', () => {
  it.each([
    [0, 'Claude'], [0.25, 'GPT'], [0.5, 'Gemini'], [0.99999, 'DeepSeek']
  ] as const)('selects a single character for the random draw %s (%s)', (draw, name) => {
    vi.spyOn(Math, 'random').mockReturnValue(draw)
    const w = render()
    const selected = w.findAll('.cloud-controls button[aria-pressed="true"]')
    expect(selected).toHaveLength(1)
    expect(selected[0].attributes('title')).toBe(name)
  })

  it('draws again on studio entry but keeps the current character across modes', async () => {
    const random = vi.spyOn(Math, 'random').mockReturnValue(0.3)
    const w = render()
    random.mockReturnValue(0.9)
    for (const tab of w.findAll('.studio-mode')) {
      await tab.trigger('click')
      expect(cloud.selected.value).toBe(1)
    }
    cloud.randomizeCharacter()
    await nextTick()
    expect(w.get('.cloud-controls button[aria-pressed="true"]').attributes('title')).toBe('DeepSeek')
  })

  it('respects reduced motion and keeps a manual selection across tabs', async () => {
    vi.spyOn(Math, 'random').mockReturnValue(0)
    const w = render()
    const buttons = w.findAll('.cloud-controls button[aria-pressed]')
    expect(buttons).toHaveLength(4)
    expect(buttons[0].attributes('aria-pressed')).toBe('true')
    expect(cloud.paused.value).toBe(true)
    await buttons[2].trigger('click')
    expect(cloud.paused.value).toBe(true)
    await w.get('.cloud-pause').trigger('click')
    expect(cloud.paused.value).toBe(false)
    await w.findAll('.studio-mode')[2].trigger('click')
    expect(activeTab.value).toBe('video')
    expect(w.get('[data-testid="mode-running-video"]').text()).toBe('2')
    expect(buttons[2].attributes('aria-pressed')).toBe('true')
    await w.get('.cloud-tabs > button').trigger('click')
    expect(activeTab.value).toBe('prompts')
  })

  it('handles both loading and cached modes and never reopens a consumed start request', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: false }))
    activeTab.value = 'conversation'
    const ready = ref(false)
    const start = vi.fn()
    const child = defineComponent({
      setup() {
        useCloudStart('conversation', ready, start)
        return () => h('div')
      }
    })
    wrapper = mount(defineComponent({
      setup() {
        cloud = provideCloud(computed(() => false), ref({}), 'conversation')
        return () => h(child)
      }
    }))
    expect(start).not.toHaveBeenCalled()
    ready.value = true
    await nextTick()
    expect(start).toHaveBeenCalledTimes(1)
    activeTab.value = 'video'
    await nextTick()
    activeTab.value = 'conversation'
    await nextTick()
    expect(start).toHaveBeenCalledTimes(1)
    cloud.showStart('conversation')
    await nextTick()
    expect(start).toHaveBeenCalledTimes(2)
    cloud.showStart('video')
    await nextTick()
    expect(activeTab.value).toBe('video')
    expect(start).toHaveBeenCalledTimes(2)
  })

  it('shares decoded art without leaking movement state between cached composers', async () => {
    render()
    const a = await cloud.actors()
    a[0].start = 8
    expect((await cloud.actors())[0].start).toBe(-100)
    expect(loadCast).toHaveBeenCalledTimes(1)
  })

  it('shows the studio and mode tabs without advertising missing character art', () => {
    const layers = castFiles['./cast/layers.json']
    delete castFiles['./cast/layers.json']
    try {
      const w = render()
      expect(cloud.enabled.value).toBe(true)
      expect(w.find('.cloud-tabs').exists()).toBe(true)
      expect(w.find('.cloud-controls').exists()).toBe(false)
      expect(loadCast).not.toHaveBeenCalled()
    } finally {
      castFiles['./cast/layers.json'] = layers
    }
  })

  it('leaves standalone controls alone and loads no artwork', () => {
    const w = render(true)
    expect(w.find('.cloud-tabs').exists()).toBe(false)
    expect(w.find('.cloud-controls').exists()).toBe(false)
    expect(loadCast).not.toHaveBeenCalled()
  })
})
