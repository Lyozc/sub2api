<template>
  <component :is="auth.isAuthenticated ? AppLayout : 'div'" :class="{ 'client-shell client-shell--proof min-h-dvh': !auth.isAuthenticated }">
    <header v-if="!auth.isAuthenticated" class="relative z-10 border-b border-slate-200 bg-white dark:border-dark-700 dark:bg-dark-900">
      <div class="mx-auto flex max-w-6xl items-center gap-3 px-4 py-3">
        <RouterLink to="/" class="flex min-w-0 flex-1 items-center gap-2 font-semibold">
          <img :src="logo" alt="" class="h-8 w-8 rounded-lg" />
          <span class="truncate">{{ app.siteName || 'Sub2API' }}</span>
        </RouterLink>
        <LocaleSwitcher />
        <RouterLink :to="{ path: '/login', query: { redirect: route.fullPath } }" class="btn btn-secondary">{{ t('home.login') }}</RouterLink>
      </div>
    </header>

    <div class="docs relative mx-auto max-w-6xl px-4 py-6 text-sm text-slate-800 dark:text-gray-100 sm:px-6">
      <div class="mb-5 flex flex-wrap items-center gap-3">
        <h1 class="mr-auto text-xl font-extrabold sm:text-2xl">{{ t('videoDocs.title') }}</h1>
        <button class="btn btn-secondary" :title="t('videoDocs.share')" :aria-label="t('videoDocs.share')" @click="copyToClipboard(shareLink)">
          <Icon name="link" size="sm" /><span class="ml-2 hidden sm:inline">{{ t('videoDocs.share') }}</span>
        </button>
        <RouterLink to="/keys?create=1" class="btn btn-primary"><Icon name="key" size="sm" class="mr-2" />{{ t('videoDocs.getKey') }}</RouterLink>
      </div>

      <nav class="mb-5 flex gap-1 border-b border-slate-200 pb-2 dark:border-dark-700" :aria-label="t('videoDocs.nav')">
        <RouterLink :to="agent ? route.fullPath : { path: '/docs', query: { agent: 'claude-code' } }"
          class="flex min-h-10 items-center gap-2 px-3 font-semibold" :class="agent ? 'tab-active' : 'tab-inactive'"
          :aria-current="agent ? 'page' : undefined">
          <Icon name="terminal" size="sm" />{{ t('videoDocs.agents') }}
        </RouterLink>
        <RouterLink :to="agent ? { path: '/docs', query: { provider } } : route.fullPath"
          class="flex min-h-10 items-center gap-2 px-3 font-semibold" :class="agent ? 'tab-inactive' : 'tab-active'"
          :aria-current="!agent ? 'page' : undefined">
          <Icon name="film" size="sm" />{{ t('videoDocs.video') }}
        </RouterLink>
      </nav>
      <AgentDocs v-if="agent" :agent="agent" :root="agentRoot(app.apiBaseUrl || '', host)" />
      <div v-else class="grid min-w-0 gap-5 lg:grid-cols-[12rem_minmax(0,1fr)] lg:gap-9">
        <nav class="flex min-w-0 gap-1 overflow-x-auto border-b border-gray-200 pb-2 dark:border-dark-700 lg:sticky lg:top-6 lg:flex-col lg:self-start lg:border-b-0" :aria-label="t('videoDocs.nav')">
          <button v-for="id in sections" :key="id" class="flex min-h-10 shrink-0 items-center gap-2 rounded-md px-3 text-left text-sm font-medium"
            :class="active === id ? 'bg-primary-100 text-primary-900 dark:bg-primary-900/50 dark:text-primary-200' : 'hover:bg-slate-100 dark:hover:bg-dark-800'"
            :aria-current="active === id ? 'location' : undefined" @click="jump(id)">
            <Icon :name="id === 'debug' ? 'terminal' : id === 'start' ? 'book' : id === 'download' ? 'download' : 'arrowRight'" size="xs" />
            {{ t('videoDocs.' + id) }}
          </button>
        </nav>
        <div class="min-w-0 max-w-4xl">
          <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div class="flex max-w-full flex-wrap gap-1" role="group" :aria-label="t('videoDocs.provider')">
              <button v-for="p in providers" :key="p" class="min-h-9 px-3 text-sm font-semibold" :class="provider === p ? 'tab-active' : 'tab-inactive'"
                :aria-pressed="provider === p" @click="choose(p)">{{ t('videoDocs.' + p) }}</button>
            </div>
            <button class="btn btn-secondary" @click="jump('debug')"><Icon name="terminal" size="sm" class="mr-2" />{{ t('videoDocs.debug') }}</button>
          </div>

          <section id="start">
            <h2>{{ t('videoDocs.start') }}</h2>
            <p>{{ t('videoDocs.' + provider + 'Note') }}</p>
            <p>{{ t('videoDocs.auth') }}</p>
            <ApiCodeBlock code="Authorization: Bearer $SUB2API_KEY" />
            <h3><b>GET</b> /v1/video-models</h3>
            <p>{{ t('videoDocs.catalog') }}</p>
            <ApiCodeBlock :code="catalog" />
          </section>
          <section id="submit">
            <h2>{{ t('videoDocs.submit') }}</h2>
            <h3><b class="post">POST</b> /v1/videos</h3>
            <p>{{ t('videoDocs.createInfo') }} {{ t('videoDocs.idHint') }}</p>
            <div class="my-3 flex flex-wrap items-center justify-between gap-3">
              <div role="group" :aria-label="t('videoDocs.source')" class="flex gap-1">
                <button v-for="kind in ['t2v', 'i2v']" :key="kind" class="min-h-9 px-2" :class="mode === kind ? 'tab-active' : 'tab-inactive'"
                  :aria-pressed="mode === kind" @click="mode = kind">{{ t('videoDocs.' + kind) }}</button>
              </div>
              <label class="flex items-center gap-2">{{ t('videoDocs.lang') }}
                <select v-model="language" class="api-language input w-auto py-1.5"><option v-for="lang in languages" :key="lang">{{ lang }}</option></select>
              </label>
            </div>
            <template v-if="mode === 'i2v'">
              <p>{{ t(provider === 'dreamina' ? 'videoDocs.asset' : 'videoDocs.imageInfo') }}</p>
              <ApiCodeBlock v-if="provider === 'dreamina'" :code="upload" />
            </template>
            <ApiCodeBlock :code="create" />
            <template v-if="provider === 'flow'">
              <h4>{{ t('videoDocs.flowExtend') }}</h4>
              <p>{{ t('videoDocs.flowExtendNote') }}</p>
              <ApiCodeBlock :code="videoSnippet(host, language, { model, prompt: t('videoDocs.sample'), duration: 8, resolution: '720p', aspect_ratio: '16:9', source_task_id: 'FLOW_TASK_ID' })" />
            </template>
            <h4>{{ t('videoDocs.exampleResult') }}</h4>
            <ApiCodeBlock :code="receipt" />
          </section>

          <section v-for="action in actions" :id="action" :key="action">
            <h2>{{ t('videoDocs.' + action) }}</h2>
            <h3><b :class="{ post: action === 'approve' }">{{ action === 'approve' ? 'POST' : 'GET' }}</b> {{ endpoints[action] }}</h3>
            <p>{{ t('videoDocs.' + notes[action]) }}</p>
            <ApiCodeBlock :code="videoFollowup(host, language, action)" />
          </section>
          <section v-if="provider !== 'flow'" id="native">
            <h2>{{ t('videoDocs.native') }}</h2>
            <p>{{ t('videoDocs.nativeNote') }}</p>
            <ApiCodeBlock :code="nativeEndpoints" />
            <template v-if="provider === 'kling'">
              <h3><b class="post">POST</b> /kling/v1/reference-media</h3>
              <p>{{ t('videoDocs.klingMedia') }}</p>
              <ApiCodeBlock :code="klingUpload" />
              <h3><b class="post">POST</b> /kling/v1/videos/motion-control</h3>
              <p>{{ t('videoDocs.klingMotion') }}</p>
              <ApiCodeBlock :code="klingMotion" />
              <p>{{ t('videoDocs.klingModes') }}</p>
            </template>
          </section>
          <section id="errors">
            <h2>{{ t('videoDocs.errors') }}</h2>
            <dl class="divide-y divide-gray-200 dark:divide-dark-700">
              <div v-for="(note, code) in errors" :key="code" class="grid gap-2 py-3 sm:grid-cols-[9rem_1fr]">
                <dt class="font-mono font-medium">{{ code }}</dt><dd>{{ t('videoDocs.' + note) }}</dd>
              </div>
            </dl>
          </section>
          <VideoApiPlayground id="debug" :preferred="model" />
        </div>
      </div>
    </div>
  </component>
</template>

<script setup lang="ts">
import '@/styles/client-proof.css'
import '@/styles/readability.css'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import ApiCodeBlock from '@/components/common/ApiCodeBlock.vue'
import AgentDocs from './AgentDocs.vue'
import { agents, agentRoot } from '@/utils/agentDocs'
import VideoApiPlayground from './VideoApiPlayground.vue'
import { useAppStore, useAuthStore } from '@/stores'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'
import { videoExamples, videoFollowup, videoPayload, videoSnippet, type VideoLanguage, type VideoProvider } from '@/utils/videoApiExamples'

const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const app = useAppStore()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const logo = computed(() => sanitizeUrl(app.siteLogo || '', { allowRelative: true, allowDataUrl: true }) || '/logo.svg')
const providers: VideoProvider[] = ['kling', 'dreamina', 'muse', 'flow']
const languages: VideoLanguage[] = ['curl', 'Python', 'JavaScript']
const language = ref<VideoLanguage>('curl')
const mode = ref('t2v')
const provider = computed(() => providers.find(p => p === route.query.provider) || 'kling')
const model = computed(() => typeof route.query.model === 'string' && /^[\w.-]{1,100}$/.test(route.query.model) ? route.query.model : videoExamples[provider.value])
const host = window.location.origin
const agent = computed(() => agents.find(item => item.id === route.query.agent))
const shareLink = computed(() => {
  const current = agent.value
  const query = current
    ? { agent: current.id, family: current.families.find(f => f === route.query.family) }
    : { provider: provider.value, model: model.value }
  return host + router.resolve({ path: '/docs', query }).href
})
const catalog = 'curl -fsS "' + host + '/v1/video-models" -H "Authorization: Bearer $SUB2API_KEY"'
const upload = 'curl -fsS "' + host + '/dreamina/v1/assets" -H "Authorization: Bearer $SUB2API_KEY" -H "Content-Type: image/png" --data-binary @frame.png'
const create = computed(() => videoSnippet(host, language.value, videoPayload(provider.value, model.value, t('videoDocs.sample'), mode.value === 'i2v')))
const receipt = computed(() => JSON.stringify(provider.value === 'dreamina'
  ? { id: 'dreamina:…', status: 'awaiting_approval', max_credits: 10, price_estimate: 0.1 }
  : { id: provider.value === 'flow' ? 'flow_…' : provider.value === 'muse' ? 'muse_…' : '…', status: provider.value === 'flow' ? 'processing' : 'queued' }, null, 2))
const endpoints = { approve: '/v1/videos/{id}/approve', status: '/v1/videos/{id}', download: '/v1/videos/{id}/content' }
const notes = { approve: 'quote', status: 'poll', download: 'content' }
const actions = computed(() => (['approve', 'status', 'download'] as const).filter(action => action !== 'approve' || provider.value === 'dreamina'))
const sections = computed(() => ['start', 'submit', ...actions.value, ...(provider.value === 'flow' ? [] : ['native']), 'errors', 'debug'])
const active = ref('start')
const errors = { '400 / 422': 'bad', '401 / 403 / 404': 'denied', '402 / 409': 'pay', '429 / 502 / 504': 'busy' }
const klingUpload = ['video/mp4 motion.mp4', 'audio/mpeg ambience.mp3'].map(example => {
  const [mime, file] = example.split(' ')
  return `curl --fail-with-body -sS "${host}/kling/v1/reference-media" -H "Authorization: Bearer $SUB2API_KEY" -H "Content-Type: ${mime}" --data-binary "@${file}"`
}).join('\n')
const klingMotion = JSON.stringify({ model_name: 'kling-v3', image_url: 'https://cdn.example.com/person.png', video_url: 'https://cdn.example.com/motion.mp4', character_orientation: 'video', resolution: '720p', keep_original_sound: false }, null, 2)
const nativeEndpoints = `Kling
GET  /kling/v1/models
POST /kling/v1/reference-media
POST /kling/v1/images/{generations|image2image|text2image}
GET  /kling/v1/images/{task_id}
POST /kling/v1/videos/{motion-control|draft-to-video}
GET  /kling/v1/videos/{task_id}
GET  /kling/v1/tasks?task_ids={id}
POST /kling/v1/{text-to-video|image-to-video|draft-to-video}/kling-4.5-preview
GET  /kling/v1/elements
POST /kling/v1/elements
POST /kling/v1/videos/text2video
POST /kling/v1/videos/image2video
GET  /kling/v1/videos/{text2video|image2video}/{task_id}

Dreamina
GET  /dreamina/v1/models?type=video
POST /dreamina/v1/assets
POST /dreamina/v1/videos
POST /dreamina/v1/videos/{id}/approve
GET  /dreamina/v1/videos/{id}
GET  /dreamina/v1/videos/{id}/content

Muse
GET  /v1/models
POST /v1/videos`

function choose(p: VideoProvider) {
  active.value = 'start'
  void router.replace({ path: '/docs', query: { provider: p } })
}
function jump(id: string) {
  active.value = id
  document.getElementById(id)?.scrollIntoView({ block: 'start' })
}
onMounted(() => { void app.fetchPublicSettings() })
</script>

<style scoped>
.docs :deep(section) { scroll-margin-top: 5rem; padding: 1.25rem 0; border-top: 1px solid var(--client-line, #94a3b844); }
.docs :deep(h2) { font-weight: 700; font-size: 1.125rem; margin-bottom: .75rem; }
.docs h3 { display: flex; align-items: center; gap: .6rem; font: 600 .875rem/1.4 ui-monospace, monospace; overflow-wrap: anywhere; margin: .9rem 0 .5rem; }
.docs h3 b { color: #047857; }
.docs h3 .post { color: #0369a1; }
.dark .docs h3 b { color: #6ee7b7; }
.dark .docs h3 .post { color: #7dd3fc; }
.docs :deep(p) { line-height: 1.8; margin-bottom: .4rem; }
.docs h4 { font-size: .8125rem; font-weight: 600; }
</style>
