import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import StudioShowcaseSettingsPanel from '../StudioShowcaseSettingsPanel.vue'
import { createDefaultStudioShowcaseConfig } from '@/api/studioShowcase'
import {
  resetStudioShowcaseStateForTests,
  studioShowcaseConfig
} from '@/composables/useStudioShowcase'

const mocks = vi.hoisted(() => ({
  getStudioShowcaseConfig: vi.fn(),
  updateStudioShowcaseConfig: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

vi.mock('@/stores', () => ({
  useAppStore: () => ({
    showSuccess: mocks.showSuccess,
    showError: mocks.showError
  })
}))

vi.mock('@/api/admin/settings', () => ({
  getStudioShowcaseConfig: mocks.getStudioShowcaseConfig,
  updateStudioShowcaseConfig: mocks.updateStudioShowcaseConfig
}))

describe('StudioShowcaseSettingsPanel', () => {
  beforeEach(() => {
    resetStudioShowcaseStateForTests()
    mocks.getStudioShowcaseConfig.mockReset().mockResolvedValue(createDefaultStudioShowcaseConfig())
    mocks.updateStudioShowcaseConfig.mockReset().mockImplementation(async (cfg) => JSON.parse(JSON.stringify(cfg)))
    mocks.showSuccess.mockReset()
    mocks.showError.mockReset()
  })

  it('loads defaults, customizes video cards, validates required fields, and saves cleanly', async () => {
    const wrapper = mount(StudioShowcaseSettingsPanel, {
      props: { active: true },
      global: {
        stubs: { ConfirmDialog: true }
      }
    })
    await flushPromises()
    expect(mocks.getStudioShowcaseConfig).toHaveBeenCalledTimes(1)

    // Switch to Video sub-tab
    await wrapper.get('[data-testid="showcase-subtab-video"]').trigger('click')
    await wrapper.get('[data-testid="showcase-video-cards-customize"]').trigger('click')
    await wrapper.get('[data-testid="showcase-video-cards-add"]').trigger('click')

    // Newly added blank card triggers client validation error before hitting API
    await wrapper.get('[data-testid="studio-showcase-save"]').trigger('click')
    expect(mocks.showError).toHaveBeenCalledWith('admin.settings.studioShowcase.validationCardRequired')
    expect(mocks.updateStudioShowcaseConfig).not.toHaveBeenCalled()

    // Fill the newly added 4th card and save
    const inputs = wrapper.findAll('input[maxlength="80"]')
    const textareas = wrapper.findAll('textarea[maxlength="4000"]')
    await inputs[inputs.length - 1].setValue('Custom Sunset Shot')
    await textareas[textareas.length - 1].setValue('Cinematic drone push over sunset canyon')

    await wrapper.get('[data-testid="studio-showcase-save"]').trigger('click')
    await flushPromises()

    expect(mocks.updateStudioShowcaseConfig).toHaveBeenCalledTimes(1)
    const savedArg = mocks.updateStudioShowcaseConfig.mock.calls[0][0]
    expect(savedArg.video.use_custom_cards).toBe(true)
    expect(savedArg.video.cards).toHaveLength(4)
    expect(savedArg.video.cards[3].title).toBe('Custom Sunset Shot')
    expect(studioShowcaseConfig.value.video.cards).toHaveLength(4)
    expect(mocks.showSuccess).toHaveBeenCalledWith('admin.settings.studioShowcase.saveSuccess')
    wrapper.unmount()
  })

  it('does not fetch config while inactive', async () => {
    const wrapper = mount(StudioShowcaseSettingsPanel, {
      props: { active: false },
      global: { stubs: { ConfirmDialog: true } }
    })
    await flushPromises()
    expect(mocks.getStudioShowcaseConfig).not.toHaveBeenCalled()

    await wrapper.setProps({ active: true })
    await flushPromises()
    expect(mocks.getStudioShowcaseConfig).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('disables saving and shows error banner when loading fails so stored config cannot be overwritten', async () => {
    mocks.getStudioShowcaseConfig.mockRejectedValueOnce(new Error('DB unavailable'))
    const wrapper = mount(StudioShowcaseSettingsPanel, {
      props: { active: true },
      global: { stubs: { ConfirmDialog: true } }
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="studio-showcase-load-error"]').exists()).toBe(true)
    const saveBtn = wrapper.get('[data-testid="studio-showcase-save"]')
    expect(saveBtn.attributes('disabled')).toBeDefined()
    await saveBtn.trigger('click')
    expect(mocks.updateStudioShowcaseConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('renders localized chip icon options with live icon preview and updates chip icon cleanly', async () => {
    const wrapper = mount(StudioShowcaseSettingsPanel, {
      props: { active: true },
      global: {
        stubs: { ConfirmDialog: true, Teleport: true }
      }
    })
    await flushPromises()

    await wrapper.get('[data-testid="showcase-subtab-image"]').trigger('click')
    await wrapper.get('[data-testid="showcase-image-chips-customize"]').trigger('click')

    const firstSelect = wrapper.findAll('[data-testid="showcase-chip-icon-select"]')[0]
    expect(firstSelect.text()).toContain('admin.settings.studioShowcase.chipIcons.')
    expect(firstSelect.find('svg').exists()).toBe(true)

    await firstSelect.get('button').trigger('click')
    const boltOption = wrapper
      .findAll('[role="option"]')
      .find((el) => el.text().includes('admin.settings.studioShowcase.chipIcons.bolt'))
    expect(boltOption).toBeDefined()
    expect(boltOption!.find('svg').exists()).toBe(true)

    await boltOption!.trigger('click')
    expect(firstSelect.text()).toContain('admin.settings.studioShowcase.chipIcons.bolt')
    wrapper.unmount()
  })
})
