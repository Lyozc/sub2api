<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="vseq-backdrop studio-theme-root"
      :class="studioTheme === 'dark' ? 'dark' : ''"
      role="presentation"
      @click.self="emit('close')"
    >
      <div
        ref="dialogEl"
        class="vseq-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="t('videoStudio.sequenceTitle')"
        tabindex="-1"
        data-testid="video-sequence-dialog"
      >
        <header class="vseq-head">
          <div class="vseq-title-group">
            <h2>
              <Icon name="film" size="sm" aria-hidden="true" />
              <span>{{ t('videoStudio.sequenceTitle') }}</span>
            </h2>
            <p>{{ t('videoStudio.sequenceSubtitle') }}</p>
          </div>
          <button
            type="button"
            class="vseq-close"
            :aria-label="t('common.close')"
            :title="t('common.close')"
            @click="emit('close')"
          >
            <Icon name="x" size="sm" />
          </button>
        </header>

        <div class="vseq-body">
          <section class="vseq-stage">
            <template v-if="currentClip">
              <div class="vseq-stage-bar">
                <span class="vseq-clip-badge tabular-nums">
                  {{ t('videoStudio.sequenceClipLabel', { current: activeIndex + 1, total: activeClips.length }) }}
                </span>
                <span class="vseq-clip-model">{{ currentClip.task.model }}</span>
                <div class="vseq-stage-nav">
                  <button
                    type="button"
                    class="vseq-nav-btn"
                    :disabled="activeIndex <= 0"
                    :aria-label="t('videoStudio.sequencePrevClip')"
                    :title="t('videoStudio.sequencePrevClip')"
                    @click="activeIndex = Math.max(0, activeIndex - 1)"
                  >
                    <Icon name="chevronLeft" size="xs" />
                  </button>
                  <button
                    type="button"
                    class="vseq-nav-btn"
                    :disabled="activeIndex >= activeClips.length - 1"
                    :aria-label="t('videoStudio.sequenceNextClip')"
                    :title="t('videoStudio.sequenceNextClip')"
                    @click="activeIndex = Math.min(activeClips.length - 1, activeIndex + 1)"
                  >
                    <Icon name="chevronRight" size="xs" />
                  </button>
                </div>
              </div>

              <div class="vseq-player-wrap">
                <video
                  :key="currentClip.task.taskId"
                  ref="playerEl"
                  :src="currentClip.task.videoUrl"
                  :aria-label="currentClip.task.prompt"
                  controls
                  autoplay
                  playsinline
                  @ended="onClipEnded"
                ></video>
              </div>
              <p class="vseq-stage-prompt">{{ currentClip.task.prompt }}</p>
            </template>
            <div v-else class="vseq-empty" role="status">
              <Icon name="film" size="lg" aria-hidden="true" />
              <p>{{ t('videoStudio.sequenceEmpty') }}</p>
            </div>
          </section>

          <aside class="vseq-list-col" :aria-label="t('videoStudio.sequenceTitle')">
            <ul class="vseq-list">
              <li
                v-for="(item, idx) in clips"
                :key="item.task.taskId"
                class="vseq-item"
                :class="{
                  active: currentClip?.task.taskId === item.task.taskId,
                  excluded: !item.included
                }"
              >
                <input
                  type="checkbox"
                  class="vseq-check"
                  :checked="item.included"
                  :aria-label="item.task.prompt"
                  @change="toggleIncluded(idx)"
                />
                <button
                  type="button"
                  class="vseq-item-main"
                  @click="selectClip(item.task.taskId)"
                >
                  <span class="vseq-index tabular-nums">{{ idx + 1 }}</span>
                  <span class="vseq-item-copy">
                    <strong>{{ item.task.prompt }}</strong>
                    <small class="tabular-nums">
                      {{ item.task.model }} · {{ clipDuration(item.task) }}s
                    </small>
                  </span>
                </button>
                <div class="vseq-order-btns">
                  <button
                    type="button"
                    class="vseq-order-btn"
                    :disabled="idx === 0"
                    :aria-label="t('videoStudio.sequenceMoveUp')"
                    :title="t('videoStudio.sequenceMoveUp')"
                    @click="moveClip(idx, -1)"
                  >
                    <Icon name="chevronUp" size="xs" />
                  </button>
                  <button
                    type="button"
                    class="vseq-order-btn"
                    :disabled="idx === clips.length - 1"
                    :aria-label="t('videoStudio.sequenceMoveDown')"
                    :title="t('videoStudio.sequenceMoveDown')"
                    @click="moveClip(idx, 1)"
                  >
                    <Icon name="chevronDown" size="xs" />
                  </button>
                </div>
              </li>
            </ul>
          </aside>
        </div>

        <footer class="vseq-foot">
          <span class="vseq-summary tabular-nums">
            {{ t('videoStudio.sequenceTotalDuration', { seconds: totalSeconds }) }}
          </span>
          <div class="vseq-foot-actions">
            <button
              type="button"
              class="vseq-btn primary"
              data-testid="video-sequence-download-all"
              :disabled="!activeClips.length"
              @click="downloadSelected"
            >
              <Icon name="download" size="xs" aria-hidden="true" />
              <span>{{ t('videoStudio.sequenceDownloadAll', { n: activeClips.length }) }}</span>
            </button>
            <button type="button" class="vseq-btn" @click="emit('close')">
              {{ t('common.close') }}
            </button>
          </div>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { useStudioDialog } from '@/composables/useStudioDialog'
import type { VideoTask } from '@/composables/useVideoStudioEngine'

interface SequenceClip {
  task: VideoTask
  included: boolean
}

const props = defineProps<{ open: boolean; tasks: VideoTask[] }>()
const emit = defineEmits<{ close: [] }>()

const { t } = useI18n()
const appStore = useAppStore()
const dialogEl = ref<HTMLElement>()
const playerEl = ref<HTMLVideoElement>()
const clips = ref<SequenceClip[]>([])
const activeIndex = ref(0)

useStudioDialog(dialogEl, () => emit('close'), toRef(props, 'open'))

function clipDuration(task: VideoTask): number {
  return Math.round((task.actualDuration || task.seconds || 0) * 10) / 10
}

function syncClips() {
  const ordered = [...props.tasks]
    .filter((task) => task.status === 'done' && Boolean(task.videoUrl))
    .sort((a, b) => a.submittedAt - b.submittedAt || a.taskId - b.taskId)
  clips.value = ordered.map((task) => ({ task, included: true }))
  activeIndex.value = 0
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) syncClips()
  },
  { immediate: true }
)

const activeClips = computed(() => clips.value.filter((item) => item.included && item.task.videoUrl))

watch(activeClips, (list) => {
  if (!list.length) {
    activeIndex.value = 0
  } else if (activeIndex.value >= list.length) {
    activeIndex.value = list.length - 1
  }
})

const currentClip = computed(() => activeClips.value[activeIndex.value] || null)

const totalSeconds = computed(() =>
  Math.round(activeClips.value.reduce((sum, item) => sum + clipDuration(item.task), 0) * 10) / 10
)

function toggleIncluded(idx: number) {
  const item = clips.value[idx]
  if (!item) return
  item.included = !item.included
}

function selectClip(taskId: number) {
  const idxInClips = clips.value.findIndex((item) => item.task.taskId === taskId)
  if (idxInClips >= 0 && !clips.value[idxInClips].included) {
    clips.value[idxInClips].included = true
  }
  const idx = activeClips.value.findIndex((item) => item.task.taskId === taskId)
  if (idx >= 0) activeIndex.value = idx
}

function moveClip(idx: number, delta: -1 | 1) {
  const next = idx + delta
  if (next < 0 || next >= clips.value.length) return
  const currentId = currentClip.value?.task.taskId
  const arr = [...clips.value]
  ;[arr[idx], arr[next]] = [arr[next], arr[idx]]
  clips.value = arr
  if (currentId !== undefined) {
    const newActive = activeClips.value.findIndex((item) => item.task.taskId === currentId)
    if (newActive >= 0) activeIndex.value = newActive
  }
}

function onClipEnded() {
  if (activeIndex.value < activeClips.value.length - 1) {
    activeIndex.value += 1
  }
}

function downloadSelected() {
  const list = activeClips.value
  if (!list.length) return
  list.forEach((item, index) => {
    if (!item.task.videoUrl) return
    const url = item.task.videoUrl
    const shotNum = String(index + 1).padStart(2, '0')
    const filename = `shot-${shotNum}-${item.task.remoteId || item.task.taskId}.mp4`
    window.setTimeout(() => {
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      link.rel = 'noopener'
      document.body.appendChild(link)
      link.click()
      document.body.removeChild(link)
    }, index * 220)
  })
  appStore.showSuccess(t('videoStudio.sequenceDownloadStarted', { n: list.length }))
}
</script>

<style scoped>
.vseq-backdrop {
  position: fixed;
  inset: 0;
  z-index: 950;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(6, 9, 16, 0.72);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  --vseq-bg: #ffffff;
  --vseq-surface: #f3f5f8;
  --vseq-border: #e2e8f0;
  --vseq-text: #0f172a;
  --vseq-soft: #475569;
  --vseq-muted: #64748b;
  --vseq-accent: #7c3aed;
  --vseq-accent-soft: rgba(124, 58, 237, 0.12);
  --vseq-accent-border: rgba(124, 58, 237, 0.4);
  --vseq-accent-text: #5b21b6;
}
.vseq-backdrop.dark {
  --vseq-bg: #121722;
  --vseq-surface: #1a2232;
  --vseq-border: #2a3548;
  --vseq-text: #f1f5f9;
  --vseq-soft: #cbd5e1;
  --vseq-muted: #94a3b8;
  --vseq-accent: #a78bfa;
  --vseq-accent-soft: rgba(167, 139, 250, 0.16);
  --vseq-accent-border: rgba(167, 139, 250, 0.45);
  --vseq-accent-text: #ddd6fe;
}
.vseq-dialog {
  width: min(980px, 100%);
  max-height: min(86vh, 760px);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: 18px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-bg);
  color: var(--vseq-text);
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.42);
}
.vseq-dialog:focus {
  outline: none;
}
.vseq-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--vseq-border);
}
.vseq-title-group h2 {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 16px;
  font-weight: 650;
}
.vseq-title-group p {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--vseq-muted);
}
.vseq-close {
  flex-shrink: 0;
  width: 32px;
  height: 32px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-surface);
  color: var(--vseq-soft);
  cursor: pointer;
}
.vseq-close:hover {
  color: var(--vseq-text);
}
.vseq-body {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(250px, 1fr);
}
.vseq-stage {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px;
  min-width: 0;
  min-height: 0;
}
.vseq-stage-bar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.vseq-clip-badge {
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: 999px;
  background: var(--vseq-accent-soft);
  border: 1px solid var(--vseq-accent-border);
  color: var(--vseq-accent-text);
  font-size: 12px;
  font-weight: 600;
}
.vseq-clip-model {
  font-size: 12px;
  color: var(--vseq-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.vseq-stage-nav {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.vseq-nav-btn {
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-surface);
  color: var(--vseq-soft);
  cursor: pointer;
}
.vseq-nav-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.vseq-player-wrap {
  flex: 1;
  min-height: 220px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 12px;
  overflow: hidden;
  background: #07090d;
}
.vseq-player-wrap video {
  display: block;
  width: 100%;
  max-height: 390px;
  object-fit: contain;
}
.vseq-stage-prompt {
  margin: 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--vseq-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.vseq-empty {
  flex: 1;
  min-height: 240px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--vseq-muted);
  font-size: 13px;
}
.vseq-list-col {
  border-left: 1px solid var(--vseq-border);
  min-height: 0;
  overflow-y: auto;
  padding: 12px;
}
.vseq-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.vseq-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  border-radius: 11px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-surface);
  transition: border-color 0.15s ease, opacity 0.15s ease;
}
.vseq-item.active {
  border-color: var(--vseq-accent-border);
  background: var(--vseq-accent-soft);
}
.vseq-item.excluded {
  opacity: 0.55;
}
.vseq-check {
  flex-shrink: 0;
  width: 16px;
  height: 16px;
  accent-color: var(--vseq-accent);
  cursor: pointer;
}
.vseq-item-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  text-align: left;
  background: transparent;
  border: 0;
  padding: 0;
  color: inherit;
  cursor: pointer;
}
.vseq-index {
  flex-shrink: 0;
  width: 22px;
  height: 22px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  background: var(--vseq-bg);
  border: 1px solid var(--vseq-border);
  font-size: 11px;
  font-weight: 650;
  color: var(--vseq-soft);
}
.vseq-item-copy {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 2px;
}
.vseq-item-copy strong {
  font-size: 12px;
  font-weight: 550;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.vseq-item-copy small {
  font-size: 11px;
  color: var(--vseq-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.vseq-order-btns {
  display: flex;
  flex-direction: column;
  gap: 3px;
  flex-shrink: 0;
}
.vseq-order-btn {
  width: 24px;
  height: 22px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-bg);
  color: var(--vseq-soft);
  cursor: pointer;
}
.vseq-order-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}
.vseq-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 18px;
  border-top: 1px solid var(--vseq-border);
  background: var(--vseq-surface);
}
.vseq-summary {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--vseq-soft);
}
.vseq-foot-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.vseq-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 34px;
  padding: 0 13px;
  border-radius: 9px;
  border: 1px solid var(--vseq-border);
  background: var(--vseq-bg);
  color: var(--vseq-text);
  font-size: 12.5px;
  font-weight: 550;
  cursor: pointer;
}
.vseq-btn.primary {
  border-color: var(--vseq-accent-border);
  background: var(--vseq-accent-soft);
  color: var(--vseq-accent-text);
}
.vseq-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.vseq-dialog button:focus-visible,
.vseq-dialog input:focus-visible {
  outline: 2px solid var(--vseq-accent);
  outline-offset: 2px;
}
@media (max-width: 760px) {
  .vseq-body {
    grid-template-columns: 1fr;
    overflow-y: auto;
  }
  .vseq-list-col {
    border-left: 0;
    border-top: 1px solid var(--vseq-border);
    max-height: 230px;
  }
}
</style>
