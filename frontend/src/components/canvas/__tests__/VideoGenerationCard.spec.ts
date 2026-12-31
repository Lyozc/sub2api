import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import VideoGenerationCard from '../VideoGenerationCard.vue'
import { upgradeKlingDraft, retryTask, stopWaiting, type VideoTask } from '@/composables/useVideoStudioEngine'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => params?.cost ? `${key}:${params.cost}` : key }) }))
vi.mock('@/composables/useVideoStudioEngine', () => ({
  upgradeKlingDraft: vi.fn(), klingUpgradePrice: (source: VideoTask, now: number) => source.draftExpiresAt! > now ? 0.3 : undefined,
  formatVideoUsdAmount: (price: number) => '$' + price.toFixed(2), retryTask: vi.fn(), stopWaiting: vi.fn(), archiveVideoTask: vi.fn(), recordVideoMetadata: vi.fn() }))
const task = (data: Partial<VideoTask> = {}): VideoTask => ({
  taskId: 12, remoteId: '', status: 'pending', prompt: 'test video',
  model: 'kling-v4-flash', seconds: 10, resolution: '720p', submittedAt: 1, ...data
})

describe('video generation receipt presentation', () => {
  it('asks for confirmation with the final price before upgrading and hides expired drafts', async () => {
    const source = task({ status: 'done', model: 'kling-v4-5-preview', resolution: '480p', draftId: 'draft-0', draftExpiresAt: 3000 })
    const wrapper = mount(VideoGenerationCard, {
      props: { now: 2000, task: source },
      global: { stubs: { ConfirmDialog: { props: ['message'], template: '<button class="confirm" @click="$emit(\'confirm\')">{{message}}</button>' } } }
    })
    await wrapper.get('[data-testid="kling-upgrade"]').trigger('click')
    expect(upgradeKlingDraft).not.toHaveBeenCalled()
    expect(wrapper.get('.confirm').text()).toContain('$3.00')
    await wrapper.get('.confirm').trigger('click')
    expect(upgradeKlingDraft).toHaveBeenCalledWith(source, 0.3)
    await wrapper.setProps({ now: 3000 })
    expect(wrapper.find('[data-testid="kling-upgrade"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('shows acknowledgement recovery separately from a queued video and allows stopping', async () => {
    const value = reactive(task({ submissionRecovering: true, submissionUnconfirmed: true }))
    const wrapper = mount(VideoGenerationCard, { props: { task: value, now: 2000 } })
    expect(wrapper.text()).toContain('videoStudio.checkingSubmission')
    expect(wrapper.text()).not.toContain('videoStudio.queued')
    await wrapper.get('button.text-action').trigger('click')
    expect(stopWaiting).toHaveBeenCalledWith(12)
    value.submissionRecovering = false
    value.remoteId = 'original-job'
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('videoStudio.queued')
    wrapper.unmount()
  })

  it('keeps an upstream error visible and offers checking the original uncertain task', async () => {
    const wrapper = mount(VideoGenerationCard, { props: { now: 2000, task: task({ status: 'failed', submissionUnconfirmed: true, error: 'Official Kling CLI request failed\nCheck the original task' }) } })
    expect(wrapper.get('.task-error').text()).toContain('Official Kling CLI request failed')
    expect(wrapper.text()).toContain('videoStudio.checkSubmission')
    expect(wrapper.text()).not.toContain('videoStudio.regenerate')
    await wrapper.get('button.action.primary').trigger('click')
    expect(retryTask).toHaveBeenCalledWith(12)
    wrapper.unmount()
  })

  it('displays actual billed cost when generation finishes with known API unit price', () => {
    const doneWrapper = mount(VideoGenerationCard, {
      props: { now: 2000, task: task({ status: 'done', seconds: 6, unitPrice: 0.05 }) }
    })
    expect(doneWrapper.get('[data-testid="video-billed-cost"]').text()).toBe('videoStudio.billedCost:$0.30')
    doneWrapper.unmount()

    const pendingWrapper = mount(VideoGenerationCard, {
      props: { now: 2000, task: task({ status: 'processing', seconds: 6, unitPrice: 0.05 }) }
    })
    expect(pendingWrapper.find('[data-testid="video-billed-cost"]').exists()).toBe(false)
    pendingWrapper.unmount()
  })

  it('offers switch-model retry on failed cards and frame actions on completed videos', async () => {
    const failedWrapper = mount(VideoGenerationCard, {
      props: { now: 2000, task: task({ status: 'failed', error: 'Upstream busy' }) }
    })
    await failedWrapper.get('[data-testid="video-switch-model-retry"]').trigger('click')
    expect(failedWrapper.emitted('switchModelRetry')).toHaveLength(1)
    failedWrapper.unmount()

    const doneWrapper = mount(VideoGenerationCard, {
      props: { now: 2000, task: task({ status: 'done', videoUrl: 'blob:demo-video' }) }
    })
    expect(doneWrapper.find('[data-testid="video-extend-frame"]').exists()).toBe(true)
    await doneWrapper.get('[data-testid="video-star-btn"]').trigger('click')
    expect(doneWrapper.emitted('toggleStar')).toHaveLength(1)
    await doneWrapper.get('[data-testid="video-more-actions"]').trigger('click')
    expect(doneWrapper.find('[data-testid="video-frame-to-image"]').exists()).toBe(true)
    await doneWrapper.get('[data-testid="video-save-prompt"]').trigger('click')
    expect(doneWrapper.emitted('savePrompt')).toEqual([['test video']])
    await doneWrapper.get('[data-testid="video-more-actions"]').trigger('click')
    await doneWrapper.get('[data-testid="video-delete-btn"]').trigger('click')
    expect(doneWrapper.emitted('delete')).toHaveLength(1)
    doneWrapper.unmount()
  })
})
