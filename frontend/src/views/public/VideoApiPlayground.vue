<template>
  <section class="space-y-3">
    <h2>{{ t('videoDocs.debug') }}</h2>
    <p>{{ t('videoDocs.private') }}</p>
    <label for="doc-key" class="input-label">{{ t('videoDocs.key') }}</label>
    <div class="grid grid-cols-[minmax(0,1fr)_auto] gap-2 sm:grid-cols-[minmax(0,1fr)_auto_auto]">
      <input id="doc-key" v-model.trim="key" :disabled="busy" class="input min-w-0" type="password" autocomplete="off" placeholder="sk-…" />
      <button class="btn btn-secondary col-span-2 row-start-2 sm:col-span-1 sm:row-start-auto" :disabled="busy || !key" @click="run('models')">
        <Icon name="refresh" size="sm" class="mr-2" />{{ t('videoDocs.load') }}
      </button>
      <button class="btn btn-ghost" :disabled="busy" :title="t('videoDocs.clear')" :aria-label="t('videoDocs.clear')" @click="key = ''">
        <Icon name="x" size="sm" />
      </button>
    </div>
    <template v-if="models.length">
      <label class="input-label" for="doc-model">{{ t('videoDocs.model') }}</label>
      <select id="doc-model" v-model="model" class="input" :disabled="busy || !!task">
        <option v-for="item in models" :key="item.id" :value="item.id">{{ item.id }} · {{ item.provider }}</option>
      </select>
      <details v-if="option">
        <summary class="cursor-pointer py-2">{{ t('videoDocs.catalogDetail') }}</summary>
        <ApiCodeBlock :code="JSON.stringify(option.capabilities, null, 2) || '{}'" />
      </details>
      <template v-if="!task">
        <label v-if="option?.capabilities?.i2v" class="block">
          <span class="input-label">{{ t('videoDocs.frame') }}</span>
          <input :key="model" type="file" class="input" accept="image/png,image/jpeg,image/webp" :disabled="busy" @change="chooseFrame" />
        </label>
        <label for="doc-body" class="input-label">{{ t('videoDocs.body') }}</label>
        <textarea id="doc-body" v-model="body" :disabled="busy" class="input min-h-52 font-mono text-xs" spellcheck="false" />
        <div class="flex flex-wrap gap-2">
          <button class="btn btn-primary" :disabled="busy || !key || !model || !body" @click="confirm = 'create'">
            <Icon name="play" size="sm" class="mr-2" />{{ t('videoDocs.submit') }}
          </button>
          <button class="btn btn-secondary" :disabled="busy" @click="loadExample">{{ t('videoDocs.useExample') }}</button>
        </div>
      </template>
    </template>
    <div class="border-t border-gray-200 pt-4 dark:border-dark-700">
      <label for="doc-id" class="input-label">{{ t('videoDocs.task') }}</label>
      <div class="flex flex-wrap gap-2">
        <input id="doc-id" v-model.trim="task" :disabled="busy" class="input min-w-0 flex-1 basis-44 font-mono" :placeholder="t('videoDocs.resume')" />
        <button class="btn btn-secondary" :disabled="!task || busy || !key" @click="run('status')">{{ t('videoDocs.status') }}</button>
        <button v-if="task" :disabled="busy" class="btn btn-ghost" @click="task = ''">{{ t('videoDocs.newTask') }}</button>
      </div>
    </div>
    <p v-if="error" role="alert" class="break-words text-red-700 dark:text-red-300">{{ error }}</p>
    <div v-if="result" aria-live="polite">
      <ApiCodeBlock :code="JSON.stringify(result, null, 2)" />
      <template v-if="result.status === 'awaiting_approval'">
        <p class="mb-2">{{ t('videoDocs.quote') }}</p>
        <button class="btn btn-primary" :disabled="busy || !validQuote" @click="confirm = 'approve'">{{ t('videoDocs.approve') }}</button>
      </template>
      <button v-if="result.status === 'completed'" :disabled="busy" class="btn btn-primary" @click="run('download')">
        <Icon name="download" size="sm" class="mr-2" />{{ t('videoDocs.download') }}
      </button>
    </div>
    <ConfirmDialog :show="!!confirm" :title="t(confirm === 'approve' ? 'videoDocs.approve' : 'videoDocs.submit')"
      :message="confirm === 'approve' ? t('videoDocs.confirmQuote', { credits: result?.max_credits }) : t('videoDocs.paid')"
      @cancel="confirm = null" @confirm="submitConfirmed" />
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import ApiCodeBlock from '@/components/common/ApiCodeBlock.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { videoPayload, type VideoProvider } from '@/utils/videoApiExamples'
import type { VideoCapabilitySet } from '@/composables/videoModelCapabilities'

interface CatalogModel { id: string; provider: VideoProvider; capabilities?: VideoCapabilitySet }
interface Receipt { id: string; status: string; max_credits?: number; price_estimate?: number }
type Command = 'create' | 'approve'
const props = defineProps<{ preferred: string }>()
const { t } = useI18n()
const key = ref('')
const task = ref('')
const model = ref('')
const body = ref('')
const frame = ref<File>()
const busy = ref(false)
const confirm = ref<Command | null>(null)
const error = ref('')
const models = ref<CatalogModel[]>([])
const result = ref<Receipt>()
const option = computed(() => models.value.find(m => m.id === model.value))
const validQuote = computed(() => result.value?.id === task.value && Number.isSafeInteger(result.value?.max_credits)
  && (result.value?.max_credits ?? -1) >= 0 && result.value?.price_estimate != null)
let controller: AbortController | undefined
onBeforeUnmount(() => controller?.abort())

watch(key, () => {
  models.value = []
  frame.value = undefined
  task.value = model.value = body.value = error.value = ''
  result.value = undefined
  confirm.value = null
})
watch(task, () => {
  result.value = undefined
  error.value = ''
  if (frame.value) {
    frame.value = undefined
    loadExample()
  }
}, { flush: 'sync' })
watch(model, () => { frame.value = undefined; loadExample() })
function chooseFrame(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  error.value = ''
  if (file && (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) ||
    file.size > (option.value?.capabilities?.i2v?.image_max_bytes || 10 * 1024 * 1024))) {
    error.value = t('videoDocs.badFrame')
    input.value = ''
  }
  frame.value = input.files?.[0]
  loadExample()
}
function loadExample() {
  const item = option.value
  if (item) body.value = JSON.stringify(videoPayload(item.provider, item.id, t('videoDocs.sample'), !!frame.value, item.capabilities), null, 2)
}

async function referenceFields(file: File, headers: Record<string, string>, signal: AbortSignal) {
  if (option.value?.provider === 'dreamina') {
    const response = await fetch('/dreamina/v1/assets', {
      method: 'POST', headers: { ...headers, 'Content-Type': file.type }, body: file,
      redirect: 'error', credentials: 'omit', signal
    })
    if (!response.ok) throw new Error('HTTP ' + response.status + ' ' + t('videoDocs.badFrame'))
    const asset = await response.json()
    if (!asset.id || asset.mediaType !== 'image') throw new Error(t('videoDocs.badFrame'))
    return { references: [{ id: asset.id, mediaType: asset.mediaType }] }
  }
  const url = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(new Error(t('videoDocs.badFrame')))
    reader.readAsDataURL(file)
  })
  return { image: { url } }
}
function submitConfirmed() {
  const action = confirm.value
  confirm.value = null
  if (action) void run(action)
}

async function run(action: Command | 'status' | 'download' | 'models') {
  if (busy.value || !key.value) return
  if (action === 'approve' && !validQuote.value) return
  busy.value = true
  error.value = ''
  controller = new AbortController()
  const timer = window.setTimeout(() => controller?.abort(), 240000)
  try {
    const headers: Record<string,string> = { Authorization: 'Bearer ' + key.value }
    let path = '/v1/videos'
    let data: string | undefined
    if (action === 'models') path = '/v1/video-models'
    else if (action === 'create') {
      let input
      try { input = JSON.parse(body.value) } catch { throw new Error(t('videoDocs.invalid')) }
      if (input?.model !== model.value || !input.prompt || task.value) throw new Error(t('videoDocs.invalid'))
      if (frame.value) Object.assign(input, await referenceFields(frame.value, headers, controller.signal))
      data = JSON.stringify(input)
      headers['Idempotency-Key'] = crypto.randomUUID()
    } else {
      if (!/^[a-zA-Z0-9_:-][a-zA-Z0-9_.:-]{0,199}$/.test(task.value)) throw new Error(t('videoDocs.invalid'))
      path += '/' + encodeURIComponent(task.value)
      if (action === 'approve') {
        path += '/approve'
        data = JSON.stringify({ approved_credit_ceiling: result.value?.max_credits })
      } else if (action === 'download') path += '/content'
    }
    if (data) headers['Content-Type'] = 'application/json'
    const response = await fetch(path, {
      method: data ? 'POST' : 'GET', headers, body: data, signal: controller.signal,
      redirect: 'error', credentials: 'omit', cache: 'no-store'
    })
    if (!response.ok) {
      const err = await response.json().catch(() => null)
      throw new Error('HTTP ' + response.status + ' ' + (err?.error?.message || err?.message || ''))
    }
    if (action === 'download') {
      const blob = await response.blob()
      if (!blob.size || !/^(video\/|application\/octet-stream)/i.test(blob.type)) throw new Error(t('videoDocs.network'))
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download = task.value + (blob.type.includes('webm') ? '.webm' : '.mp4')
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(link.href), 30000)
      return
    }
    const json = await response.json()
    if (action === 'models') {
      models.value = (json.data || []).filter((m: CatalogModel) => ['kling', 'dreamina', 'muse', 'flow'].includes(m.provider))
      model.value = models.value.find(m => m.id === props.preferred)?.id || models.value[0]?.id || ''
      if (!model.value) error.value = t('videoDocs.noModels')
    } else {
      if (!json.id || !json.status || (task.value && task.value !== json.id)) throw new Error(t('videoDocs.network'))
      task.value = json.id
      result.value = json
    }
  } catch (e) {
    error.value = e instanceof Error && !(e instanceof TypeError || e instanceof DOMException)
      ? e.message.split(key.value).join('***') : t('videoDocs.network')
  } finally {
    window.clearTimeout(timer)
    busy.value = false
  }
}
</script>
