import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import StudioModeSwitch from '../StudioModeSwitch.vue'

let wrapper: VueWrapper | null = null

function mountSwitch(active: string) {
  wrapper = mount(StudioModeSwitch, {
    props: { active: active as never },
    attachTo: document.body,
    global: { stubs: { Icon: true } }
  })
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
})

describe('StudioModeSwitch', () => {
  it('offers chat, image and video as the three creation modes', () => {
    const w = mountSwitch('conversation')
    expect(w.findAll('.studio-mode').map((b) => b.text())).toEqual([
      'canvas.modeConversation',
      'canvas.modeImage',
      'canvas.modeVideo'
    ])
    expect(w.get('nav').attributes('aria-label')).toBe('canvas.modeNav')
  })

  it('marks the active mode and switches on click', async () => {
    const w = mountSwitch('chat')
    const buttons = w.findAll('.studio-mode')
    expect(buttons[1].attributes('aria-current')).toBe('page')
    expect(buttons[0].attributes('aria-current')).toBeUndefined()
    await buttons[2].trigger('click')
    expect(w.emitted('select')?.[0]).toEqual(['video'])
  })

  it('moves between modes with the arrow keys and wraps around', async () => {
    const w = mountSwitch('conversation')
    const buttons = w.findAll('.studio-mode')
    ;(buttons[0].element as HTMLButtonElement).focus()
    await buttons[0].trigger('keydown', { key: 'ArrowLeft' })
    expect(w.emitted('select')?.[0]).toEqual(['video'])
    expect(document.activeElement).toBe(buttons[2].element)
    await buttons[2].trigger('keydown', { key: 'ArrowRight' })
    expect(w.emitted('select')?.[1]).toEqual(['conversation'])
  })

  it('hides the selection highlight while a secondary tool is open', () => {
    const w = mountSwitch('assets')
    expect(w.get('.studio-mode-thumb').classes()).toContain('is-hidden')
    expect(w.findAll('.studio-mode[aria-current]')).toHaveLength(0)
  })

  it('shows running counts and unseen completion dots on inactive creation modes', () => {
    wrapper = mount(StudioModeSwitch, {
      props: {
        active: 'conversation',
        indicators: {
          conversation: { running: 0, done: true },
          chat: { running: 0, done: true },
          video: { running: 2, done: false }
        }
      },
      attachTo: document.body,
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.find('[data-testid="mode-done-conversation"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="mode-done-chat"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="mode-running-video"]').text()).toBe('2')
  })
})
