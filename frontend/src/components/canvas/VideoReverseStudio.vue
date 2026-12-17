<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import {
  aiKeyId, aiKeys, aiModel, aiModels, aiOptionsLoading, createStudioDefaultKey,
  creatingStudioKey, initAIOptions, listChatModelsForKey
} from '@/composables/useAIPrompt'
import { useClipboard } from '@/composables/useClipboard'
import { quickSavePrompt } from '@/composables/useInfiniteCanvas'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { sessionOwnerKey } from '@/composables/studioSession'
import { models, model, modelGroupId, type VideoModelOption } from '@/composables/useVideoStudioEngine'
import { videoCapabilities } from '@/composables/videoModelCapabilities'
import { analyzeFrames, sampleTimes, sampleVideo, type ReverseResult } from '@/composables/videoReverse'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ applyVideo: [option: VideoModelOption] }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const { fillPrompt } = useStudioPromptHandoff()
const app = useAppStore()
const keyId = ref<number | null>(null)
const modelName = ref('')
const choices = ref<string[]>([])
const loading = ref(false)
const key = computed(() => aiKeys.value.find(k => k.id === keyId.value))
watch([aiKeys, aiOptionsLoading], () => {
  if (!aiOptionsLoading.value && !key.value) keyId.value = aiKeyId.value ?? aiKeys.value[0]?.id ?? null
}, { immediate: true })

watch(key, async (selected, _, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  choices.value = []
  modelName.value = ''
  loading.value = Boolean(selected)
  if (!selected) return
  const options = selected.id === aiKeyId.value && aiModels.value.length
    ? aiModels.value
    : await listChatModelsForKey(selected.key).catch(() => [])
  if (stale) return
  choices.value = options
  modelName.value = options.includes(aiModel.value) ? aiModel.value : options[0] || ''
  loading.value = false
}, { immediate: true })

const picker = ref<HTMLInputElement>()
const player = ref<HTMLVideoElement>()
const url = ref('')
const filename = ref('')
const duration = ref(0)
const limit = ref(8)
const times = computed(() => duration.value ? sampleTimes(duration.value, limit.value) : [])
const stage = ref<'sampling' | 'analyzing' | ''>('')
const progress = ref(0)
const error = ref('')
const result = ref<ReverseResult>()
const index = ref(0)
const shot = computed(() => result.value?.shots[index.value])
const promptKind = ref<'videoPrompt' | 'imagePrompt'>('videoPrompt')
const text = computed(() => shot.value?.[promptKind.value].trim() || '')
const dirty = ref(false)
const ready = computed(() => duration.value && key.value && modelName.value && !loading.value && !aiOptionsLoading.value)
let controller: AbortController | undefined

function cancel() {
  controller?.abort()
  controller = undefined
  stage.value = ''
}

function clearVideo() {
  cancel()
  player.value?.pause()
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
  duration.value = 0
  result.value = undefined
  dirty.value = false
  error.value = ''
}

async function replaceVideo(file?: File) {
  if (file && (!file.size || (file.type && !file.type.startsWith('video/')))) {
    app.showError(t('videoStudio.reverse.unreadable'))
    return
  }
  if (dirty.value && !await confirmStudio({ message: t('videoStudio.reverse.discard') })) return
  clearVideo()
  if (!file) return
  filename.value = file.name
  url.value = URL.createObjectURL(file)
}

function pick(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) void replaceVideo(file)
}

function metadata(event: Event) {
  if (event.target !== player.value) return
  const video = player.value
  if (!video || video.error || !video.videoWidth || !Number.isFinite(video.duration) || video.duration <= 0) {
    cancel()
    duration.value = 0
    error.value = t('videoStudio.reverse.unreadable')
    return
  }
  duration.value = video.duration
}

async function analyze() {
  if (!ready.value || stage.value || !key.value) return
  if (dirty.value && !await confirmStudio({ message: t('videoStudio.reverse.discard') })) return
  const owner = sessionOwnerKey()
  const request = new AbortController()
  controller = request
  const current = () => controller === request && owner === sessionOwnerKey()
  const id = key.value.id
  const selected = modelName.value
  const timer = window.setTimeout(() => request.abort(), 150000)
  error.value = ''
  progress.value = 0
  stage.value = 'sampling'
  try {
    const frames = await sampleVideo(url.value, times.value, request.signal, n => { progress.value = n })
    if (!current()) return
    stage.value = 'analyzing'
    const response = await analyzeFrames(frames, duration.value, locale.value, id, selected, request.signal)
    if (!current()) return
    index.value = 0
    result.value = response
    dirty.value = false
    selectShot(0)
  } catch (e) {
    if (!current()) return
    if (request.signal.aborted) error.value = t('videoStudio.reverse.timeout')
    else if (stage.value === 'sampling') error.value = t('videoStudio.reverse.unreadable')
    else if (e instanceof SyntaxError || (e instanceof Error && /^(invalid-|reply-too-long)/.test(e.message))) {
      error.value = t('videoStudio.reverse.invalid')
    } else {
      error.value = t('videoStudio.reverse.failed') + (e instanceof Error ? ' ' + e.message.slice(0, 240) : '')
    }
  } finally {
    window.clearTimeout(timer)
    if (controller === request) cancel()
  }
}

function selectShot(i: number) {
  index.value = i
  if (player.value && shot.value) {
    player.value.pause()
    player.value.currentTime = shot.value.start
  }
}

const targets = computed(() => {
  const available = models.value.filter(o => !o.capabilities || o.capabilities.t2v)
  const preferred = available.find(o => o.id === model.value && o.group_id === modelGroupId.value)
  const ordered = preferred ? [preferred, ...available.filter(o => o !== preferred)] : available
  const kling = ordered.find(o => o.platform === 'kling' || /^kling/i.test(o.id))
  const dreamina = ordered.find(o => o.provider === 'dreamina')
  const options = []
  if (kling) options.push({ label: t('videoStudio.reverse.kling'), option: kling })
  if (dreamina) options.push({ label: t('videoStudio.reverse.dreamina'), option: dreamina })
  if (!options.length && ordered.length) options.push({ label: t('videoStudio.modeText2Video'), option: ordered[0] })
  return options
})

async function applyVideo(option: VideoModelOption) {
  const max = videoCapabilities(option.id, 't2v', option.capabilities).prompt_max
  if (text.value.length > max) return app.showError(t('videoStudio.promptTooLong', { max }))
  if (await fillPrompt('video', text.value)) emit('applyVideo', option)
}

async function save() {
  try {
    await quickSavePrompt(text.value, t(promptKind.value === 'videoPrompt' ? 'canvas.kindVideo' : 'canvas.kindImage'))
  } catch {
    app.showError(t('videoStudio.reverse.saveFailed'))
  }
}

onDeactivated(() => {
  player.value?.pause()
  cancel()
})
onBeforeUnmount(clearVideo)
</script>

<template>
  <section class="reverse" :aria-label="t('videoStudio.reverse.title')">
    <div class="workspace" :class="{ split: result }">
      <div class="source">
        <input ref="picker" type="file" hidden accept="video/*" @change="pick" />
        <button v-if="!url" class="drop" type="button" @click="picker?.click()"
          @dragover.prevent @drop.prevent="$event.dataTransfer?.files[0] && replaceVideo($event.dataTransfer.files[0])">
          <Icon name="upload" size="lg" aria-hidden="true" />
          <strong>{{ t('videoStudio.reverse.pick') }}</strong>
          <span>{{ t('videoStudio.reverse.formats') }}</span>
        </button>
        <template v-else>
          <video :key="url" ref="player" :src="url" controls playsinline preload="auto" :aria-label="filename"
            @loadedmetadata="metadata" @error="metadata" />
          <div class="row">
            <span class="filename" :title="filename">{{ filename }}</span>
            <button class="studio-btn studio-btn--ghost" type="button" @click="picker?.click()">{{ t('videoStudio.reverse.change') }}</button>
            <button class="studio-btn studio-btn--quiet" type="button" :title="t('videoStudio.reverse.remove')"
              :aria-label="t('videoStudio.reverse.remove')" @click="replaceVideo()"><Icon name="trash" size="sm" /></button>
          </div>
        </template>

        <fieldset :disabled="!!stage || aiOptionsLoading" class="settings">
          <label>{{ t('videoStudio.reverse.key') }}
            <select v-model="keyId">
              <option v-for="item in aiKeys" :key="item.id" :value="item.id">{{ item.name }}</option>
            </select>
          </label>
          <label>{{ t('videoStudio.reverse.model') }}
            <select v-model="modelName" :disabled="loading || !choices.length">
              <option v-for="name in choices" :key="name" :value="name">{{ name }}</option>
            </select>
          </label>
          <label>{{ t('videoStudio.reverse.limit') }}
            <select v-model="limit">
              <option v-for="n in [4, 8, 12]" :key="n" :value="n">{{ n }}</option>
            </select>
          </label>
        </fieldset>
        <div v-if="!aiOptionsLoading && !loading && !choices.length" class="row">
          <span>{{ aiKeys.length ? t('videoStudio.reverse.noModels') : t('canvas.aiNoKeys') }}</span>
          <button v-if="!aiKeys.length" class="studio-btn studio-btn--ghost" :disabled="creatingStudioKey" @click="createStudioDefaultKey">
            {{ t('studioChat.quickCreateKey') }}
          </button>
          <button type="button" class="studio-btn studio-btn--ghost" @click="initAIOptions(true)">{{ t('common.retry') }}</button>
        </div>
        <p>{{ t('videoStudio.reverse.billing', { n: times.length || limit }) }}</p>
        <div v-if="stage" class="row" role="status">
          <strong>{{ stage === 'sampling' ? t('videoStudio.reverse.sampling', { n: progress, total: times.length }) : t('videoStudio.reverse.analyzing') }}</strong>
          <button type="button" class="studio-btn studio-btn--ghost" @click="cancel">{{ t('common.cancel') }}</button>
        </div>
        <button v-else type="button" class="studio-btn studio-btn--primary analyze" :disabled="!ready" @click="analyze">
          <Icon name="sparkles" size="sm" />{{ t(result ? 'videoStudio.reverse.again' : 'videoStudio.reverse.analyze') }}
        </button>
        <p v-if="error" class="failure" role="alert">{{ error }}</p>
      </div>

      <div v-if="result && shot" class="output">
        <h2>{{ t('videoStudio.reverse.summary') }}</h2>
        <p>{{ result.summary }}</p>
        <h2>{{ t('videoStudio.reverse.style') }}</h2>
        <p>{{ result.style }}</p>
        <h2>{{ t('videoStudio.reverse.shots', { n: result.shots.length }) }}</h2>
        <div class="timeline">
          <button v-for="(item, i) in result.shots" :key="i" type="button" class="studio-btn"
            :class="i === index ? 'studio-btn--accent-soft' : 'studio-btn--ghost'" :aria-pressed="i === index" @click="selectShot(i)">
            {{ item.start.toFixed(2) }} – {{ item.end.toFixed(2) }} s
          </button>
        </div>
        <p>{{ shot.description }}</p>
        <p><strong>{{ t('videoStudio.reverse.camera') }}</strong> {{ shot.camera }}</p>
        <div class="row">
          <button v-for="kind in ['videoPrompt', 'imagePrompt'] as const" :key="kind" type="button" class="kind"
            :aria-pressed="kind === promptKind" @click="promptKind = kind">{{ t('videoStudio.reverse.' + kind) }}</button>
          <div class="tools">
            <button type="button" class="studio-btn studio-btn--quiet" :disabled="!text" :aria-label="t('canvas.copy')"
              :title="t('canvas.copy')" @click="copyToClipboard(text)"><Icon name="copy" size="sm" /></button>
            <button type="button" class="studio-btn studio-btn--quiet" :disabled="!text" :aria-label="t('videoStudio.reverse.save')"
              :title="t('videoStudio.reverse.save')" @click="save"><Icon name="bookmark" size="sm" /></button>
          </div>
        </div>
        <textarea v-model="shot[promptKind]" :aria-label="t('videoStudio.reverse.' + promptKind)" rows="5" maxlength="4000"
          :disabled="!!stage" @input="dirty = true" />
        <div v-if="promptKind === 'videoPrompt'" class="row">
          <button v-for="target in targets" :key="target.label" type="button" class="studio-btn studio-btn--ghost"
            :title="target.option.group_name + ' · ' + target.option.id" :disabled="!text || !!stage" @click="applyVideo(target.option)">
            <Icon name="film" size="sm" />{{ target.label }}
          </button>
          <p v-if="!targets.length">{{ t('videoStudio.reverse.noVideo') }}</p>
        </div>
        <button v-else class="studio-btn studio-btn--ghost" :disabled="!text || !!stage" type="button" @click="fillPrompt('image', text)">
          {{ t('videoStudio.reverse.image') }}
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.reverse {
  container-type: inline-size;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  background: var(--st-panel-soft);
  color: var(--st-text);
  font-size: 13px;
  line-height: 1.6;
}
.workspace { max-width: 690px; margin: auto; padding: 32px 24px; }
.workspace.split { max-width: 1200px; display: grid; gap: 32px; grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr); }
.source, .output { display: flex; flex-direction: column; gap: 12px; min-width: 0; align-self: start; }
.split .source { position: sticky; top: 16px; }
.drop, video { width: 100%; aspect-ratio: 16/9; max-height: 40vh; border-radius: 8px; background: #000; }
.drop {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: center;
  justify-content: center;
  min-height: 150px;
  background: var(--st-panel);
  border: 1px dashed var(--st-border-strong);
  color: var(--st-text-soft);
}
.drop strong, h2 { font-size: 15px; font-weight: 600; color: var(--st-text); }
.drop:hover, .drop svg, .kind[aria-pressed="true"] { color: var(--st-accent); border-color: var(--st-accent); }
.settings { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr) auto; gap: 10px; min-width: 0; }
label { display: grid; gap: 4px; min-width: 0; }
p, label, .filename { color: var(--st-text-soft); overflow-wrap: anywhere; }
select, textarea {
  width: 100%;
  min-width: 0;
  padding: 8px;
  background: var(--st-panel);
  color: var(--st-text);
  border: 1px solid var(--st-border-strong);
  border-radius: 8px;
}
textarea { resize: vertical; min-height: 110px; }
.reverse :is(button, textarea, select):focus-visible { outline: 2px solid var(--st-accent); outline-offset: 2px; }
.row, .timeline, .tools { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.filename { flex: 1; min-width: 0; text-overflow: ellipsis; overflow: hidden; white-space: nowrap; }
.studio-btn { min-height: 36px; }
.studio-btn--quiet { padding: 0; width: 36px; }
.analyze { min-height: 42px; }
.tools { margin-left: auto; gap: 2px; }
.kind { min-height: 36px; border-bottom: 2px solid transparent; font-weight: 600; }
.timeline { font-variant-numeric: tabular-nums; }
.failure { color: var(--st-danger, #dc2626); }
@container (max-width: 800px) {
  .workspace, .workspace.split { padding: 16px; grid-template-columns: minmax(0, 1fr); gap: 24px; }
  .split .source { position: static; }
}
@container (max-width: 520px) {
  .settings { grid-template-columns: minmax(0, 1fr) auto; }
  label:nth-child(2) { grid-area: 2 / 1 / auto / -1; }
  select, textarea { font-size: 16px; }
}
</style>
