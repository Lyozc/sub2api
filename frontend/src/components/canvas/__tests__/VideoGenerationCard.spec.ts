import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import VideoGenerationCard from '../VideoGenerationCard.vue'
import { retryTask, stopWaiting, type VideoTask } from '@/composables/useVideoStudioEngine'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => params?.cost ? `${key}:${params.cost}` : key }) }))
vi.mock('@/composables/useVideoStudioEngine', () => ({ retryTask: vi.fn(), stopWaiting: vi.fn(), archiveVideoTask: vi.fn(), recordVideoMetadata: vi.fn() }))
const task = (data: Partial<VideoTask> = {}): VideoTask => ({
  taskId: 12, remoteId: '', status: 'pending', prompt: 'test video',
  model: 'kling-v4-flash', seconds: 10, resolution: '720p', submittedAt: 1, ...data
})

describe('video generation receipt presentation', () => {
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
