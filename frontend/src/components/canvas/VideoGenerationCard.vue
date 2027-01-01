<template>
  <article class="generation-card" :data-task-id="task.taskId">
    <div class="card-media" @mouseenter="onMediaEnter" @mouseleave="onMediaLeave">
      <video
        v-if="task.status === 'done' && task.videoUrl"
        ref="videoEl"
        :src="task.videoUrl"
        :aria-label="task.prompt"
        controls
        playsinline
        preload="metadata"
        @loadedmetadata="onMetadata"
        @play="onVideoPlay"
        @volumechange="onVideoVolumeChange"
        :style="{ aspectRatio: playerAspect }"
      ></video>
      <div v-else-if="task.status === 'awaiting_approval'" class="result-state" role="status">
        <Icon name="clock" size="lg" />
        <strong>{{ t('videoStudio.dreaminaAwaitingApproval') }}</strong>
        <p v-if="task.dreaminaQuoteCredits !== undefined">{{ t('videoStudio.dreaminaQuotedCredits', { count: task.dreaminaQuoteCredits }) }}</p>
        <p v-if="task.dreaminaPriceEstimate !== undefined">{{ t('videoStudio.estimatedCost', { cost: task.dreaminaPriceEstimate.toFixed(4) }) }}</p>
        <p v-else>{{ t('videoStudio.dreaminaPriceRequired') }}</p>
        <p v-if="task.error" class="task-error">{{ task.error }}</p>
        <button
          type="button" data-testid="dreamina-approve" class="action primary"
          :disabled="task.dreaminaQuoteCredits === undefined || task.dreaminaPriceEstimate === undefined"
          @click="approveDreaminaVideo(task.taskId)"
        >{{ t('videoStudio.dreaminaApprove') }}</button>
      </div>
      <div v-else-if="task.status === 'failed'" class="result-state failed" role="status">
        <Icon name="exclamationCircle" size="lg" /><strong>{{
          task.submissionUnconfirmed
            ? t('videoStudio.submissionPending')
            : task.upstreamFailed
              ? t('videoStudio.generateFailed')
              : task.upstreamDone
                ? t('videoStudio.downloadPending')
                : t('videoStudio.taskPaused')
        }}</strong>
        <p class="task-error">{{ task.error || t('videoStudio.generateFailed') }}</p>
        <p v-if="task.upstreamDone && !task.dreaminaContentUnavailable">
          {{ t('videoStudio.downloadFailedRetry') }}
        </p>
        <div class="failed-actions">
          <button type="button" class="action primary" @click="retryTask(task.taskId)">
            <Icon name="refresh" size="xs" />{{ retryLabel }}
          </button>
          <button
            type="button"
            class="action"
            data-testid="video-switch-model-retry"
            @click="emit('switchModelRetry', task)"
          >
            <Icon name="sparkles" size="xs" />{{ t('videoStudio.switchModelRetry') }}
          </button>
        </div>
      </div>
      <div v-else class="result-state" role="status">
        <img v-if="referenceUrl" :src="referenceUrl" alt="" class="processing-frame" />
        <div class="processing-info">
          <div class="render-orbit"><Icon name="play" size="sm" /></div>
          <strong>{{ statusLabel }}</strong>
          <p>
            {{
              t('videoStudio.waiting', {
                n: Math.max(0, Math.floor((now - task.submittedAt) / 1000))
              })
            }}
          </p>
          <button type="button" class="text-action" @click="stopWaiting(task.taskId)">
            {{ t('videoStudio.stopWaiting') }}
          </button>
        </div>
      </div>
      <span v-if="task.status === 'done'" class="duration-badge">{{ actualDuration }}s</span>
      <button
        v-if="task.status === 'done' && task.videoUrl"
        type="button"
        class="media-star-btn"
        :class="{ starred: starred }"
        data-testid="video-star-btn"
        :aria-pressed="Boolean(starred)"
        :aria-label="t(starred ? 'videoStudio.unstarVideo' : 'videoStudio.starVideo')"
        :title="t(starred ? 'videoStudio.unstarVideo' : 'videoStudio.starVideo')"
        @click.stop="emit('toggleStar', task)"
      >
        <Icon name="star" size="xs" aria-hidden="true" />
      </button>
    </div>
    <div class="card-body">
      <div class="card-label">
        <span class="model-name">{{ task.model }}</span>
        <div class="card-badges">
          <span v-if="billedCostLabel" data-testid="video-billed-cost" class="cost-pill">{{ billedCostLabel }}</span>
          <span class="status" :class="task.status">{{ statusLabel }}</span>
        </div>
      </div>
      <p class="card-prompt" :title="task.prompt">{{ task.prompt }}</p>
      <div class="card-meta">
        <span
          >{{ task.motion ? t('videoStudio.motionMode') : task.seconds + 's' }} · {{ task.motion ? (task.billableDuration ? task.billableDuration + 's' : t('videoStudio.motionBySource')) : aspectLabel
          }}<template v-if="actualResolution || resultSettings">
            · {{ actualResolution || resultSettings }}</template
          ></span
        ><time :datetime="new Date(task.submittedAt).toISOString()">{{ timeLabel }}</time>
      </div>
      <p v-if="task.references" class="reference-task-note">{{ t(task.references.mode === 'frames' ? (task.provider === 'dreamina' ? 'videoStudio.dreaminaFrames' : isKling45(task.model) ? 'videoStudio.klingFrames' : 'videoStudio.referenceFrames') : isKling45(task.model) ? 'videoStudio.sheetMode' : 'videoStudio.referenceOmni') }} · {{ t('videoStudio.referenceTaskSummary', { images: task.references.images.length, media: task.references.media.length }) }}</p>
      <p v-if="task.billingNote" class="reference-task-note">{{ task.billingNote }}</p>
      <p v-if="task.draftExpiresAt" class="reference-task-note">
        {{ task.draftExpiresAt <= now ? t('videoStudio.draftExpired') : t('videoStudio.draftDeadline', { date: new Date(task.draftExpiresAt).toLocaleString() }) }}
      </p>
      <div class="card-actions">
        <button v-if="upgradePrice != null" type="button" class="action" data-testid="kling-upgrade" @click="quote = upgradePrice">
          {{ t('videoStudio.upgradeDraft') }} · {{ formatVideoUsdAmount(upgradePrice * task.seconds) }}
        </button>
        <button v-if="extension" type="button" class="action" @click="openExtension">
          <Icon name="film" size="xs" />{{ t('videoStudio.flowExtend') }}
        </button>
        <button
          v-if="task.status === 'done' && task.videoUrl"
          type="button"
          class="action primary"
          data-testid="video-extend-frame"
          :disabled="capturingMode !== null"
          @click="captureFrame('last')"
        >
          <Icon name="film" size="xs" />{{
            t(capturingMode === 'last' ? 'videoStudio.capturingFrame' : 'videoStudio.extendLastFrame')
          }}
        </button>
        <button
          v-else
          type="button"
          class="action"
          @click="emit('reuse', task)"
        >
          <Icon name="slidersHorizontal" size="xs" />{{ t('videoStudio.reuseParameters') }}
        </button>
        <a
          v-if="task.videoUrl"
          :href="task.videoUrl"
          :download="`video-${task.remoteId || task.taskId}.mp4`"
          class="action"
        ><Icon name="download" size="xs" />{{ t('imageStudio.download') }}</a>
        <div
          v-if="hasMoreActions"
          ref="moreWrap"
          class="card-more-wrap"
          @keydown.esc.stop="closeMore(true)"
        >
          <button
            ref="moreBtn"
            type="button"
            class="action card-more-trigger"
            data-testid="video-more-actions"
            aria-haspopup="menu"
            :aria-expanded="moreOpen"
            :aria-label="t('videoStudio.moreActions')"
            :title="t('videoStudio.moreActions')"
            @click.stop="moreOpen = !moreOpen"
          >
            <Icon name="more" size="sm" aria-hidden="true" />
          </button>
          <div v-show="moreOpen" class="card-more-menu" role="menu">
            <button
              v-if="task.status === 'done' && task.videoUrl"
              type="button"
              class="card-more-item"
              role="menuitem"
              data-testid="video-frame-to-image"
              :disabled="capturingMode !== null"
              @click="runMoreAction(() => captureFrame('current'))"
            >
              <Icon name="camera" size="xs" aria-hidden="true" />
              <span>{{ t(capturingMode === 'current' ? 'videoStudio.capturingFrame' : 'videoStudio.captureFrameToImage') }}</span>
            </button>
            <button
              v-if="task.status === 'done' && task.videoUrl"
              type="button"
              class="card-more-item"
              role="menuitem"
              @click="runMoreAction(() => emit('reuse', task))"
            >
              <Icon name="slidersHorizontal" size="xs" aria-hidden="true" />
              <span>{{ t('videoStudio.reuseParameters') }}</span>
            </button>
            <button
              v-if="task.prompt?.trim()"
              type="button"
              class="card-more-item"
              role="menuitem"
              data-testid="video-save-prompt"
              @click="runMoreAction(() => emit('savePrompt', task.prompt))"
            >
              <Icon name="bookmark" size="xs" aria-hidden="true" />
              <span>{{ t('canvas.saveAsPrompt') }}</span>
            </button>
            <button
              v-if="task.status === 'failed' || task.status === 'awaiting_approval'"
              type="button"
              class="card-more-item"
              role="menuitem"
              @click="runMoreAction(() => archiveVideoTask(task))"
            >
              <Icon name="inbox" size="xs" aria-hidden="true" />
              <span>{{ t('videoStudio.archive') }}</span>
            </button>
            <button
              v-if="task.status === 'done' || task.status === 'failed' || task.status === 'awaiting_approval'"
              type="button"
              class="card-more-item is-danger"
              role="menuitem"
              data-testid="video-delete-btn"
              @click="runMoreAction(() => emit('delete', task))"
            >
              <Icon name="trash" size="xs" aria-hidden="true" />
              <span>{{ t('common.delete') }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
    <ConfirmDialog v-if="quote != null" :show="true" :title="t('videoStudio.upgradeDraft')"
      :message="t('videoStudio.upgradeCost', { seconds: task.seconds, cost: formatVideoUsdAmount(quote * task.seconds) })"
      :confirm-text="t('videoStudio.upgradeDraft')" @cancel="quote = undefined" @confirm="confirmUpgrade" />
    <BaseDialog v-if="extension" :show="showExtension" :title="t('videoStudio.flowExtend')" @close="showExtension = false">
      <form class="space-y-4" @submit.prevent="submitExtension">
        <p class="text-sm">{{ task.model }} · {{ task.resolution }} · {{ aspectLabel }}</p>
        <label class="block text-sm">{{ t('videoStudio.flowNext') }}
          <textarea v-model="extensionPrompt" required class="input mt-2" rows="4" :maxlength="extension.caps.prompt_max" />
        </label>
        <label class="block text-sm">{{ t('videoStudio.flowSeconds') }}
          <select v-model.number="extensionSeconds" class="input mt-2">
            <option v-for="n in extension.caps.durations" :key="n" :value="n">{{ n }}s</option>
          </select>
        </label>
        <button class="btn btn-primary" type="submit" :disabled="!extensionPrompt.trim()">
          {{ t('videoStudio.flowExtend') }} · {{ formatVideoUsdAmount(extension.price * extensionSeconds) }}
        </button>
      </form>
    </BaseDialog>
  </article>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { isKling45, videoAspectRatio, videoCapabilities } from '@/composables/videoModelCapabilities'
import { klingUpgradePrice, upgradeKlingDraft, approveDreaminaVideo, extendFlow, flowExtensionOptions, formatVideoUsdAmount, retryTask, stopWaiting, archiveVideoTask, recordVideoMetadata, type VideoTask } from '@/composables/useVideoStudioEngine'
import { captureVideoElementFrame } from '@/composables/videoFrameCapture'

const props = defineProps<{ task: VideoTask; now: number; starred?: boolean }>()
const emit = defineEmits<{
  reuse: [task: VideoTask]
  extendFrame: [payload: { blob: Blob; task: VideoTask }]
  frameToImage: [payload: { blob: Blob; task: VideoTask }]
  frameCaptureError: []
  switchModelRetry: [task: VideoTask]
  toggleStar: [task: VideoTask]
  savePrompt: [prompt: string]
  delete: [task: VideoTask]
}>()
const { t } = useI18n()
const quote = ref<number>()
const upgradePrice = computed(() => props.task.draftId ? klingUpgradePrice(props.task, props.now) : undefined)
function confirmUpgrade() {
  const price = quote.value
  quote.value = undefined
  if (price != null) upgradeKlingDraft(props.task, price)
}
const extension = computed(() => props.task.provider === 'flow' ? flowExtensionOptions(props.task) : undefined)
const showExtension = ref(false)
const extensionPrompt = ref('')
const extensionSeconds = ref(8)
function openExtension() {
  extensionPrompt.value = ''
  extensionSeconds.value = extension.value?.caps.durations[0] ?? 8
  showExtension.value = true
}
function submitExtension() {
  if (showExtension.value && extendFlow(props.task, extensionPrompt.value, extensionSeconds.value)) showExtension.value = false
}
const videoEl = ref<HTMLVideoElement>()
const capturingMode = ref<'last' | 'current' | null>(null)
const hoverPreviewing = ref(false)
const referenceUrl = ref('')
const moreOpen = ref(false)
const moreWrap = ref<HTMLElement | null>(null)
const moreBtn = ref<HTMLButtonElement | null>(null)

const hasMoreActions = computed(() =>
  (props.task.status === 'done' && Boolean(props.task.videoUrl)) ||
  Boolean(props.task.prompt?.trim()) ||
  props.task.status === 'failed' ||
  props.task.status === 'awaiting_approval'
)

function closeMore(restoreFocus = false) {
  moreOpen.value = false
  if (restoreFocus) moreBtn.value?.focus()
}

function runMoreAction(fn: () => void) {
  moreOpen.value = false
  fn()
}

function onMoreOutsideClick(event: MouseEvent) {
  if (moreOpen.value && moreWrap.value && !moreWrap.value.contains(event.target as Node)) {
    moreOpen.value = false
  }
}

watch(moreOpen, (open) => {
  if (typeof document === 'undefined') return
  if (open) document.addEventListener('click', onMoreOutsideClick)
  else document.removeEventListener('click', onMoreOutsideClick)
})

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}
function onMediaEnter() {
  const el = videoEl.value
  if (!el || props.task.status !== 'done' || !props.task.videoUrl) return
  if (prefersReducedMotion() || !el.paused) return
  el.muted = true
  hoverPreviewing.value = true
  void el.play().catch(() => {
    hoverPreviewing.value = false
  })
}
function onMediaLeave() {
  const el = videoEl.value
  if (!hoverPreviewing.value || !el) return
  hoverPreviewing.value = false
  if (!el.paused) {
    try {
      el.pause()
    } catch {
      /* Ignore pause errors */
    }
  }
}
function onVideoPlay() {
  const el = videoEl.value
  if (hoverPreviewing.value && el && !el.muted) {
    hoverPreviewing.value = false
  }
}
function onVideoVolumeChange() {
  const el = videoEl.value
  if (hoverPreviewing.value && el && !el.muted) {
    hoverPreviewing.value = false
  }
}
async function captureFrame(mode: 'last' | 'current') {
  const el = videoEl.value
  if (!el || capturingMode.value !== null) return
  capturingMode.value = mode
  hoverPreviewing.value = false
  try {
    const blob = await captureVideoElementFrame(el, mode)
    if (mode === 'last') emit('extendFrame', { blob, task: props.task })
    else emit('frameToImage', { blob, task: props.task })
  } catch {
    emit('frameCaptureError')
  } finally {
    capturingMode.value = null
  }
}
watch(
  () => props.task.refImage,
  (file) => {
    if (referenceUrl.value) URL.revokeObjectURL(referenceUrl.value)
    referenceUrl.value = file ? URL.createObjectURL(file) : ''
  },
  { immediate: true }
)
onUnmounted(() => {
  if (referenceUrl.value) URL.revokeObjectURL(referenceUrl.value)
  if (typeof document !== 'undefined') document.removeEventListener('click', onMoreOutsideClick)
})
const aspectLabel = computed(() => {
  const ratio = videoAspectRatio(props.task.videoSize || 'auto', true)
  return ratio === 'auto' ? t('videoStudio.autoAspect') : ratio
})
const actualDuration = ref(props.task.actualDuration || props.task.seconds)
const actualResolution = ref(
  props.task.actualWidth && props.task.actualHeight ? `${props.task.actualWidth}×${props.task.actualHeight}` : ''
)
const playerAspect = computed(() =>
  props.task.actualWidth && props.task.actualHeight
    ? `${props.task.actualWidth} / ${props.task.actualHeight}`
    : props.task.videoSize && props.task.videoSize !== 'auto'
      ? props.task.videoSize.replace('x', ' / ')
      : '16 / 9'
)
function onMetadata(event: Event) {
  const video = event.target as HTMLVideoElement
  if (Number.isFinite(video.duration) && video.duration > 0) actualDuration.value = Math.round(video.duration * 10) / 10
  if (video.videoWidth && video.videoHeight) actualResolution.value = `${video.videoWidth}×${video.videoHeight}`
  recordVideoMetadata(props.task.taskId, actualDuration.value, video.videoWidth, video.videoHeight)
}
const resultSettings = computed(() => {
  const task = props.task
  if (!/^kling/i.test(task.model)) return task.resolution
  return [
    !videoCapabilities(task.model, task.mode).modes.length
      ? ''
      : t(task.klingSettings?.mode === 'pro' ? 'videoStudio.professionalMode' : 'videoStudio.standardMode'),
    task.klingSettings?.resolution
  ]
    .filter(Boolean)
    .join(' · ')
})
const timeLabel = computed(() =>
  new Date(props.task.submittedAt).toLocaleString([], {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
)
const statusLabel = computed(() => {
  if (props.task.status === 'awaiting_approval') return t('videoStudio.dreaminaAwaitingApproval')
  if (props.task.provider === 'dreamina' && props.task.status === 'pending' && !props.task.remoteId) return t('videoStudio.dreaminaFetchingQuote')
  return t(
    props.task.status === 'done'
      ? 'videoStudio.completed'
      : props.task.status === 'failed'
        ? 'videoStudio.needsAttention'
        : props.task.submissionRecovering
          ? 'videoStudio.checkingSubmission'
          : props.task.upstreamDone
            ? 'videoStudio.downloading'
            : props.task.status === 'processing'
              ? 'videoStudio.processing'
              : 'videoStudio.queued'
  )
})
function formatCardUsd(amount: number): string {
  if (!Number.isFinite(amount) || amount < 0) return ''
  if (amount === 0) return '$0.00'
  if (amount < 0.01) return `$${amount.toFixed(4)}`
  if (amount < 0.1) return `$${amount.toFixed(3)}`
  return `$${amount.toFixed(2)}`
}
const billedCostLabel = computed(() => {
  const task = props.task
  if (task.status !== 'done' && !task.upstreamDone) return ''
  if (task.provider === 'dreamina' && typeof task.dreaminaPriceEstimate === 'number') {
    const cost = formatCardUsd(task.dreaminaPriceEstimate)
    return cost ? t('videoStudio.billedCost', { cost }) : ''
  }
  if (typeof task.unitPrice === 'number' && Number.isFinite(task.unitPrice)) {
    const hasUnverifiedVideoRef = task.references?.media.some(item => item.name.startsWith('video_')) && !task.billableDuration
    if (hasUnverifiedVideoRef || (task.motion && !task.billableDuration)) return ''
    const duration = task.billableDuration ?? task.seconds
    const cost = formatCardUsd(task.unitPrice * duration)
    return cost ? t('videoStudio.billedCost', { cost }) : ''
  }
  return ''
})
const retryLabel = computed(() => {
  if (props.task.provider === 'dreamina' && (!props.task.remoteId || props.task.upstreamFailed)) return t('videoStudio.dreaminaGetQuote')
  return t(
    props.task.submissionUnconfirmed
      ? 'videoStudio.checkSubmission'
      : props.task.upstreamDone
        ? 'videoStudio.retryDownload'
        : props.task.remoteId && !props.task.upstreamFailed
          ? 'videoStudio.resumeTask'
          : 'videoStudio.regenerate'
  )
})
</script>

<style scoped>
.task-error { white-space: pre-line; }
.card-badges { display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }
.cost-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid var(--vs-border);
  background: var(--vs-surface);
  color: var(--vs-secondary);
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.reference-task-note { margin:8px 0 0; font-size:11px; line-height:1.6; color:var(--vs-secondary); overflow-wrap:anywhere; }
.generation-card {
  position: relative;
  min-width: 0;
  border: 1px solid var(--vs-border);
  border-radius: 14px;
  background: var(--vs-panel);
  box-shadow: var(--st-shadow-sm, 0 1px 2px rgba(16, 24, 40, 0.05));
  transition:
    border-color 0.2s,
    box-shadow 0.2s;
}
.generation-card:hover {
  border-color: var(--vs-border-strong, var(--vs-muted));
  box-shadow: var(--st-shadow, 0 10px 30px -22px rgba(16, 24, 40, 0.35));
}
.card-media {
  position: relative;
  overflow: hidden;
  border-radius: 13px 13px 0 0;
  background: var(--vs-surface);
  min-height: 170px;
}
.media-star-btn {
  position: absolute;
  top: 10px;
  right: 10px;
  display: inline-grid;
  width: 30px;
  height: 30px;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-radius: 999px;
  background: rgba(9, 10, 16, 0.56);
  color: rgba(255, 255, 255, 0.88);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease, transform 120ms ease;
}
.media-star-btn:hover {
  background: rgba(9, 10, 16, 0.78);
  color: #ffffff;
}
.media-star-btn.starred {
  border-color: rgba(251, 191, 36, 0.7);
  background: rgba(251, 191, 36, 0.92);
  color: #18181b;
}
video {
  display: block;
  width: 100%;
  max-height: 380px;
  min-height: 170px;
  object-fit: contain;
  background: #08090b;
}
.duration-badge {
  position: absolute;
  right: 10px;
  bottom: 10px;
  background: rgba(7, 10, 16, 0.72);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  border: 1px solid rgba(255, 255, 255, 0.16);
  color: #fff;
  font-size: 10px;
  font-weight: 600;
  border-radius: 999px;
  padding: 3px 8px;
  pointer-events: none;
}
.result-state {
  min-height: 220px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 24px;
  text-align: center;
  position: relative;
  overflow: hidden;
}
.result-state strong {
  font-size: 13px;
  font-weight: 500;
}
.result-state p {
  font-size: 11px;
  line-height: 1.7;
  color: var(--vs-secondary);
  overflow-wrap: anywhere;
}
.failed {
  background: var(--vs-error-bg);
}
.failed > svg {
  color: var(--vs-danger);
}
.failed-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.processing-frame {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0.14;
  filter: blur(3px);
}
.processing-info {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}
.render-orbit {
  position: relative;
  width: 46px;
  height: 46px;
  display: grid;
  place-items: center;
  color: var(--vs-accent-text);
  margin-bottom: 4px;
  border-radius: 50%;
  background: var(--st-pill-gradient, var(--vs-accent-soft));
  box-shadow: none;
}
.render-orbit::before {
  content: '';
  position: absolute;
  inset: -2px;
  border: 1.5px solid var(--vs-border);
  border-top-color: var(--st-accent, #6366f1);
  border-right-color: #818cf8;
  border-radius: 50%;
  animation: orbit 1.35s linear infinite;
}
.card-body {
  padding: 15px;
}
.card-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.model-name {
  font-size: 10.5px;
  font-weight: 600;
  padding: 4px 7px;
  background: var(--vs-surface);
  border-radius: 6px;
  overflow-wrap: anywhere;
}
.status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 10.5px;
  font-weight: 550;
  color: var(--vs-muted);
  flex-shrink: 0;
}
.status::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.status.done {
  color: var(--vs-success);
}
.status.failed {
  color: var(--vs-danger);
  background: none;
}
.card-prompt {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 12px;
  line-height: 1.8;
  margin: 12px 0;
  min-height: 43px;
}
.card-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
  font-size: 10.5px;
  color: var(--vs-muted);
  line-height: 1.7;
}
.card-actions {
  border-top: 1px solid var(--vs-border);
  margin-top: 11px;
  padding-top: 10px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 7px;
}
.card-more-wrap {
  position: relative;
  margin-left: auto;
}
.card-more-trigger {
  width: 30px;
  padding: 0;
}
.card-more-menu {
  position: absolute;
  right: 0;
  bottom: calc(100% + 6px);
  z-index: 25;
  display: flex;
  min-width: 154px;
  flex-direction: column;
  gap: 2px;
  padding: 5px;
  border: 1px solid var(--vs-border-strong, var(--vs-border));
  border-radius: 12px;
  background: var(--st-dock-bg, var(--vs-panel));
  box-shadow: var(--st-shadow-lg, 0 14px 34px -14px rgba(0, 0, 0, 0.45));
}
.card-more-item {
  display: flex;
  width: 100%;
  min-height: 32px;
  align-items: center;
  gap: 8px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--vs-text);
  font-size: 12px;
  font-weight: 550;
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
}
.card-more-item:hover:not(:disabled) {
  background: var(--vs-surface);
}
.card-more-item.is-danger {
  color: var(--vs-danger);
}
.card-more-item.is-danger:hover:not(:disabled) {
  background: var(--st-danger-soft, rgba(239, 68, 68, 0.12));
}
.card-more-item:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-height: 30px;
  border: 1px solid var(--vs-border);
  border-radius: 8px;
  font-size: 11.5px;
  font-weight: 550;
  padding: 0 10px;
  color: var(--vs-secondary);
  cursor: pointer;
}
.action:hover {
  color: var(--vs-text);
  border-color: var(--vs-border-strong, var(--vs-muted));
}
.action.primary {
  border-color: var(--vs-accent-border);
  background: var(--vs-accent-soft);
  color: var(--vs-accent-text);
}
.action.primary:hover {
  border-color: var(--vs-accent);
  color: var(--vs-accent-text);
}
.action.starred {
  border-color: rgba(245, 158, 11, 0.5);
  background: rgba(245, 158, 11, 0.14);
  color: #f59e0b;
}
.text-action {
  font-size: 11px;
  color: var(--vs-secondary);
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}
.text-action:hover {
  color: var(--vs-text);
}
button:focus-visible,
a:focus-visible {
  outline: 2px solid var(--vs-focus, #0d9488);
  outline-offset: 3px;
}
@keyframes orbit {
  to {
    transform: rotate(360deg);
  }
}
@media (prefers-reduced-motion: reduce) {
  .render-orbit::before {
    animation: none;
  }
}
</style>
