import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ChatDrawImageActions from '../chatdraw/ChatDrawImageActions.vue'
import { streamColumns, streamGridClass, streamGridWidth, streamSingleWidth } from '../chatdraw/format'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

describe('chat draw stream layout helpers', () => {
  it('lays results out horizontally with responsive columns', () => {
    expect(streamColumns(1)).toBe(1)
    expect(streamColumns(3)).toBe(3)
    expect(streamColumns(8)).toBe(4)
    expect(streamGridClass(1)).toBe('')
    expect(streamGridClass(2)).toBe('grid-cols-2')
    expect(streamGridClass(3)).toBe('grid-cols-2 sm:grid-cols-3')
    expect(streamGridClass(4)).toBe('grid-cols-2 md:grid-cols-4')
  })

  it('keeps portrait rows narrower than landscape rows so a turn never grows too tall', () => {
    const portrait = parseFloat(streamGridWidth('9:16', 4).replace('min(100%, ', ''))
    const landscape = parseFloat(streamGridWidth('16:9', 4).replace('min(100%, ', ''))
    expect(portrait).toBeLessThan(landscape)
    expect(streamGridWidth('auto', 2)).toBe('min(100%, 40.63rem)')
    expect(streamSingleWidth('9:16')).toContain('calc(30rem * 9 / 16)')
    expect(streamSingleWidth('auto')).toContain('calc(30rem * 1 / 1)')
  })
})

describe('ChatDrawImageActions', () => {
  it('emits continue-edit, star and download, and reflects the starred state', async () => {
    const wrapper = mount(ChatDrawImageActions, { props: { starred: true, refsFull: false } })
    await wrapper.get('[data-testid="image-continue-edit"]').trigger('click')
    const star = wrapper.find('button[aria-pressed]')
    expect(star.attributes('aria-pressed')).toBe('true')
    expect(star.attributes('aria-label')).toBe('canvasChat.unstarImage')
    await star.trigger('click')
    await wrapper.get('button[aria-label="imageStudio.download"]').trigger('click')
    expect(Object.keys(wrapper.emitted())).toEqual(expect.arrayContaining(['continue', 'star', 'download']))
  })

  it('disables continue-edit when the reference slots are full', async () => {
    const wrapper = mount(ChatDrawImageActions, { props: { starred: false, refsFull: true } })
    const btn = wrapper.get('[data-testid="image-continue-edit"]')
    expect(btn.attributes('disabled')).toBeDefined()
    await btn.trigger('click')
    expect(wrapper.emitted('continue')).toBeUndefined()
  })
})
