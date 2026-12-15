import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import StudioAgentHome from '../StudioAgentHome.vue'
import StudioPolloShowcase from '../StudioPolloShowcase.vue'
import {
  applyStudioShowcaseConfig,
  resetStudioShowcaseStateForTests
} from '@/composables/useStudioShowcase'
import { createDefaultStudioShowcaseConfig } from '@/api/studioShowcase'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

vi.mock('@/api/studioShowcase', async () => {
  const actual = await vi.importActual<typeof import('@/api/studioShowcase')>('@/api/studioShowcase')
  return {
    ...actual,
    getPublicStudioShowcaseConfig: vi.fn(async () => actual.createDefaultStudioShowcaseConfig())
  }
})

describe('Dynamic Studio Showcase rendering', () => {
  beforeEach(() => {
    resetStudioShowcaseStateForTests()
  })

  it('keeps the built-in image and video covers distinct and previews without picking a prompt', async () => {
    applyStudioShowcaseConfig(createDefaultStudioShowcaseConfig())
    const images = mount(StudioPolloShowcase, { props: { kind: 'image' } })
    const covers = images.findAll('.pollo-card-media img').map(img => img.attributes('src'))
    expect(new Set(covers).size).toBe(3)
    const videos = mount(StudioPolloShowcase, { props: { kind: 'video' } })
    const clips = videos.findAll('video')
    expect(clips).toHaveLength(3)
    for (const clip of clips) {
      expect(covers).not.toContain(clip.attributes('poster'))
      expect(clip.attributes('preload')).toBe('none')
      clip.element.play = vi.fn().mockResolvedValue(undefined)
      clip.element.pause = vi.fn()
    }
    const controls = videos.findAll('.pollo-video-badge')
    await controls[0].trigger('click')
    expect(clips[0].element.play).toHaveBeenCalledOnce()
    await controls[1].trigger('click')
    expect(clips[0].element.pause).toHaveBeenCalledOnce()
    expect(videos.emitted('pick')).toBeUndefined()
    await videos.get('.pollo-card-try').trigger('click')
    expect(videos.emitted('pick')).toHaveLength(1)
    images.unmount()
    videos.unmount()
  })

  it('renders custom chat examples and supports hiding the chat showcase', async () => {
    const cfg = createDefaultStudioShowcaseConfig()
    cfg.chat.use_custom = true
    cfg.chat.items = [
      { id: 'c1', role_id: 'storyboard', title: 'Custom Shot', prompt: 'Make 3 drone shots', image_url: 'https://cdn.example.com/1.webp' },
      { id: 'c2', role_id: '', title: 'General Prompt', prompt: 'Write a slogan', image_url: '' }
    ]
    applyStudioShowcaseConfig(cfg)

    const wrapper = mount(StudioAgentHome, { props: { disabled: false } })
    expect(wrapper.findAll('.agent-skill')).toHaveLength(2)
    expect(wrapper.findAll('.agent-skill-art')[0].classes()).toContain('is-custom')
    expect(wrapper.findAll('.agent-skill-art')[0].attributes('src')).toBe('https://cdn.example.com/1.webp')
    await wrapper.get('.agent-description').trigger('click')
    expect(wrapper.get('.agent-description').attributes('aria-expanded')).toBe('true')
    expect(wrapper.emitted('use')).toBeUndefined()

    await wrapper.get('[data-testid="agent-skill-c2"]').trigger('click')
    expect(wrapper.emitted('use')).toEqual([[null, 'Write a slogan']])

    // Hiding chat module removes showcase completely
    cfg.chat.enabled = false
    applyStudioShowcaseConfig(cfg)
    await nextTick()
    expect(wrapper.find('.agent-home').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders custom image/video chips, cards, hover video preview, and falls back on video error', async () => {
    const cfg = createDefaultStudioShowcaseConfig()
    cfg.video.use_custom_chips = true
    cfg.video.chips = [{ id: 'vc1', icon: 'play', label: 'Aerial Orbit', prompt: 'Orbit around mountain peak' }]
    cfg.video.use_custom_cards = true
    cfg.video.cards = [
      {
        id: 'vd1',
        tag: 'Cinema',
        title: 'Ocean Cliff',
        subtitle: 'Golden hour glide',
        prompt: 'Golden hour coastal highway',
        image_url: 'https://cdn.example.com/cliff.webp',
        video_url: 'https://cdn.example.com/cliff.mp4'
      }
    ]
    applyStudioShowcaseConfig(cfg)

    const wrapper = mount(StudioPolloShowcase, { props: { kind: 'video' } })
    expect(wrapper.findAll('.pollo-quick-chip')).toHaveLength(1)
    expect(wrapper.find('.pollo-quick-chip').text()).toContain('Aerial Orbit')
    expect(wrapper.find('video.pollo-card-video').attributes('src')).toBe('https://cdn.example.com/cliff.mp4')
    expect(wrapper.find('video.pollo-card-video').attributes('poster')).toBe('https://cdn.example.com/cliff.webp')

    await wrapper.get('.pollo-feature-card').trigger('click')
    expect(wrapper.emitted('pick')).toEqual([['Golden hour coastal highway']])

    // Video error falls back cleanly to static img cover
    await wrapper.get('video.pollo-card-video').trigger('error')
    await nextTick()
    expect(wrapper.find('video.pollo-card-video').exists()).toBe(false)
    expect(wrapper.find('.pollo-card-media img').attributes('src')).toBe('https://cdn.example.com/cliff.webp')

    // Disabling video showcase hides it
    cfg.video.enabled = false
    applyStudioShowcaseConfig(cfg)
    await nextTick()
    expect(wrapper.find('.pollo-showcase-wrap').exists()).toBe(false)
    wrapper.unmount()
  })
})
