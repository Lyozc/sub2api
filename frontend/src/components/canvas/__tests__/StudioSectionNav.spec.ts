import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import StudioSectionNav from '../StudioSectionNav.vue'

function labels(batchAllowed?: boolean, active: 'video' | 'prompts' = 'video') {
  const wrapper = mount(StudioSectionNav, {
    props: { active, ...(batchAllowed === undefined ? {} : { batchAllowed }) },
    global: { stubs: { Icon: true } }
  })
  return wrapper.findAll('.studio-section-link[aria-label]').map((b) => b.attributes('aria-label'))
}

describe('StudioSectionNav batch tab', () => {
  it('hides the batch workshop unless the user has batch-image access', () => {
    expect(labels()).not.toContain('cyberOs.studioBatch.tabLabel')
    expect(labels(false)).not.toContain('cyberOs.studioBatch.tabLabel')
  })

  it('shows the batch workshop for users with batch-image access', () => {
    expect(labels(true)).toContain('cyberOs.studioBatch.tabLabel')
  })

  it('omits duplicate prompts button from inline topbar during core modes and highlights it when active', () => {
    expect(labels(false, 'video')).not.toContain('canvas.tabPrompts')
    expect(labels(false, 'prompts')).toContain('canvas.tabPrompts')
  })
})
