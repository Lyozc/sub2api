<template>
  <Teleport to="body">
    <transition name="fade">
      <div
        v-if="entry"
        class="client-shell client-overlay--proof fixed inset-0 z-50 flex justify-end bg-black/50"
        @click.self="emit('close')"
      >
        <aside
          ref="drawerRef"
          tabindex="-1"
          class="plaza-inspector flex h-full w-full max-w-[460px] flex-col border-l"
          role="dialog"
          aria-modal="true"
          :aria-label="t('cyberOs.matrix.inspectorTitle') + ' · ' + entry.name"
        >
          <!-- Drawer Top Header -->
          <div class="plaza-inspector-rule flex items-start justify-between gap-3 border-b px-5 py-4">
            <div class="min-w-0">
              <div class="mb-1 flex flex-wrap items-center gap-1.5">
                <span class="text-xs font-semibold text-slate-500 dark:text-slate-400">{{ t('cyberOs.matrix.inspectorTitle') }}</span>
                <span class="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-bold uppercase text-slate-600 dark:bg-white/[0.06] dark:text-slate-300">
                  {{ platformLabel(entry.platform) }}
                </span>
              </div>
              <h3 class="break-words text-base font-bold">
                {{ entry.name }}
              </h3>
            </div>
            <button
              type="button"
              class="btn btn-ghost grid size-9 shrink-0 place-items-center p-0"
              :aria-label="t('common.close')"
              @click="emit('close')"
            >
              <Icon name="x" size="sm" />
            </button>
          </div>

          <!-- Drawer Body -->
          <div class="flex-1 space-y-5 overflow-y-auto p-5">
            <!-- Section 1: Available Routing Groups & Multipliers -->
            <section>
              <div class="mb-2 flex items-center justify-between">
                <h4 class="text-xs font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                  {{ t('cyberOs.matrix.availableGroups') }} ({{ entry.groups.length }})
                </h4>
              </div>
              <div class="space-y-2">
                <button
                  v-for="(g, idx) in entry.groups"
                  :key="g.groupId"
                  type="button"
                  class="plaza-inspector-group flex w-full items-center justify-between gap-2 rounded-md border p-3 text-left"
                  :aria-pressed="selectedGroupIdx === idx"
                  @click="selectedGroupIdx = idx"
                >
                  <div class="min-w-0">
                    <div class="flex items-center gap-1.5">
                      <span class="truncate text-xs font-bold text-slate-900 dark:text-white">{{ g.groupName }}</span>
                      <span
                        v-if="g.isExclusive"
                        class="rounded bg-amber-500/15 px-1.5 py-0.5 text-[11px] font-bold text-amber-600 dark:text-amber-300"
                      >
                        {{ t('modelPlaza.badges.exclusive') }}
                      </span>
                    </div>
                    <div class="mt-0.5 text-[11px] text-slate-500 dark:text-slate-400">
                      {{ g.subscriptionType === 'subscription' ? t('modelPlaza.badges.subscription') : t('cyberOs.matrix.payAsYouGo') }}
                    </div>
                  </div>
                  <div class="shrink-0 text-right">
                    <span class="rounded-lg bg-emerald-500/15 px-2 py-1 font-mono text-xs font-extrabold text-emerald-600 dark:text-emerald-300">
                      {{ g.rate }}x
                    </span>
                  </div>
                </button>
              </div>
            </section>

            <!-- Section 2: Interactive Token / Request Cost Estimator -->
            <section class="plaza-inspector-group rounded-lg border p-4">
              <div class="mb-3 flex items-center justify-between">
                <span class="text-xs font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                  {{ t('cyberOs.matrix.costEstimator') }}
                </span>
                <span class="font-mono text-xs font-semibold text-primary-600 dark:text-primary-300">
                  @ {{ activeGroup?.rate ?? entry.bestRate }}x
                </span>
              </div>

              <div v-if="entry.isPerRequest" class="space-y-3">
                <div>
                  <div class="mb-1 flex justify-between text-xs text-slate-600 dark:text-slate-300">
                    <span>{{ t('cyberOs.matrix.requestCount') }}</span>
                    <strong class="font-mono">{{ reqCount }}</strong>
                  </div>
                  <input v-model.number="reqCount" type="range" min="1" max="100" step="1" class="w-full" :aria-label="t('cyberOs.matrix.requestCount')" />
                </div>
              </div>

              <div v-else class="space-y-3">
                <div>
                  <div class="mb-1 flex justify-between text-xs text-slate-600 dark:text-slate-300">
                    <span>{{ t('cyberOs.matrix.inputTokens') }}</span>
                    <strong class="font-mono">{{ (inputTokensK).toLocaleString() }}K</strong>
                  </div>
                  <input v-model.number="inputTokensK" type="range" min="1" max="500" step="1" class="w-full" :aria-label="t('cyberOs.matrix.inputTokens')" />
                </div>
                <div>
                  <div class="mb-1 flex justify-between text-xs text-slate-600 dark:text-slate-300">
                    <span>{{ t('cyberOs.matrix.outputTokens') }}</span>
                    <strong class="font-mono">{{ (outputTokensK).toLocaleString() }}K</strong>
                  </div>
                  <input v-model.number="outputTokensK" type="range" min="1" max="100" step="1" class="w-full" :aria-label="t('cyberOs.matrix.outputTokens')" />
                </div>
              </div>

              <div class="mt-4 flex items-end justify-between border-t border-slate-200/80 pt-3 dark:border-dark-700">
                <div>
                  <div class="text-[11px] text-slate-500 dark:text-slate-400">{{ t('cyberOs.matrix.estimatedCost') }}</div>
                  <div v-if="estimatedOfficialCost !== null" class="mt-0.5 font-mono text-[11px] text-slate-400 line-through">
                    {{ t('cyberOs.matrix.officialPriceValue', { price: '$' + estimatedOfficialCost }) }}
                  </div>
                </div>
                <div class="font-mono text-2xl font-extrabold text-emerald-600 dark:text-emerald-300">
                  {{ estimatedPaidCost !== null ? `$${estimatedPaidCost}` : entry.paidSummary }}
                </div>
              </div>
            </section>

            <!-- Section 3: Protocol-Aware Ready-to-Run Code Snippet + Bound Key Selector -->
            <section class="space-y-2.5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h4 class="text-xs font-bold text-slate-500 dark:text-slate-400">
                  {{ t('cyberOs.matrix.snippetTitle') }}
                </h4>
                <RouterLink
                  v-if="entry.category === 'video' && videoProvider(entry.platform, entry.name)"
                  :to="{ path: '/docs', query: { provider: videoProvider(entry.platform, entry.name), model: entry.name } }"
                  class="ml-auto inline-flex min-h-[34px] items-center gap-1 text-xs font-semibold text-primary-700 dark:text-primary-300"
                >
                  <Icon name="book" size="xs" />{{ t('videoDocs.nav') }}
                </RouterLink>
                <button
                  type="button"
                  class="inline-flex min-h-[34px] items-center gap-1 rounded-lg bg-primary-500/10 px-2.5 py-1 text-xs font-semibold text-primary-700 transition-colors hover:bg-primary-500/20 dark:text-primary-300"
                  @click="copyToClipboard(rawSnippet)"
                >
                  <Icon name="copy" size="xs" />
                  <span>{{ t('common.copy') }}</span>
                </button>
              </div>

              <!-- Protocol Switcher Pills + Active API Key Selector -->
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div class="plaza-inspector-tabs inline-flex flex-wrap items-center gap-0.5 border p-[3px]">
                  <button
                    v-for="tab in snippetTabs"
                    :key="tab.id"
                    type="button"
                    class="min-h-[30px] px-2.5 py-1 text-[11px] font-semibold transition-all"
                    :class="activeSnippetTab === tab.id ? 'tab-active' : 'tab-inactive'"
                    :aria-pressed="activeSnippetTab === tab.id"
                    @click="activeSnippetTab = tab.id"
                  >
                    {{ tab.label }}
                  </button>
                </div>

                <select
                  v-if="userKeys.length > 0"
                  v-model="selectedKeySelection"
                  :aria-label="t('cyberOs.devHub.keyLabel')"
                  class="max-w-[190px] truncate rounded-lg border border-slate-200/90 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 outline-none dark:border-slate-700/80 dark:bg-dark-900 dark:text-violet-200"
                >
                  <option v-for="k in userKeys" :key="k.id" :value="String(k.id)">
                    {{ k.name }} ({{ maskApiKey(k.key) }})
                  </option>
                  <option value="placeholder">{{ t('cyberOs.matrix.placeholderKeyOption') }}</option>
                </select>
              </div>

              <pre class="overflow-x-auto rounded-xl border border-slate-200 bg-slate-900 p-3 font-mono text-[11.5px] leading-relaxed text-indigo-200 dark:border-dark-700 dark:bg-dark-950"><code>{{ displaySnippet }}</code></pre>
            </section>
          </div>

          <!-- Drawer Footer Actions -->
          <div class="plaza-inspector-rule flex flex-col gap-2 border-t p-4">
            <router-link
              v-if="!authStore.isSimpleMode"
              :to="studioTargetRoute"
              class="btn btn-primary w-full justify-center py-2.5 text-sm"
              @click="emit('close')"
            >
              <Icon name="sparkles" size="sm" />
              <span>{{ t('cyberOs.matrix.tryInStudio') }}</span>
            </router-link>
            <button
              type="button"
              class="btn btn-secondary w-full justify-center py-2 text-xs"
              @click="copyToClipboard(entry.name)"
            >
              <Icon name="copy" size="sm" />
              <span>{{ t('cyberOs.matrix.copyModelId') }}</span>
            </button>
          </div>
        </aside>
      </div>
    </transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { keysAPI } from '@/api'
import type { ApiKey } from '@/types'
import { useClipboard } from '@/composables/useClipboard'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { useAppStore, useAuthStore } from '@/stores'
import { maskApiKey } from '@/utils/maskApiKey'
import { isMediaGroup } from '@/utils/keyGroupProviders'
import { platformLabel } from '@/utils/platformColors'
import { imageTaskSnippet, videoPayload, videoProvider, videoSnippet } from '@/utils/videoApiExamples'

export interface MatrixModelGroupOption {
  groupId: number
  groupName: string
  subscriptionType: string
  isExclusive: boolean
  rate: number
  inputPrice: number | null
  outputPrice: number | null
  requestPrice: number | null
}

export interface MatrixModelEntry {
  key: string
  name: string
  platform: string
  category: 'reasoning' | 'video' | 'image' | 'general'
  bestRate: number
  isPerRequest: boolean
  paidSummary: string
  paidInput?: string | null
  paidOutput?: string | null
  officialSummary: string | null
  officialInput?: string | null
  officialOutput?: string | null
  officialInputPrice: number | null
  officialOutputPrice: number | null
  groups: MatrixModelGroupOption[]
}

const props = defineProps<{
  entry: MatrixModelEntry | null
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

// Esc 关闭、Tab 只在抽屉内循环、关闭后焦点回到原来点的模型卡片
const drawerRef = ref<HTMLElement>()
const drawerOpen = computed(() => !!props.entry)
useStudioDialog(drawerRef, () => emit('close'), drawerOpen)

const selectedGroupIdx = ref(0)
const inputTokensK = ref(32)
const outputTokensK = ref(8)
const reqCount = ref(5)

const activeGroup = computed(() => props.entry?.groups[selectedGroupIdx.value] ?? props.entry?.groups[0] ?? null)

const baseUrl = computed(() => {
  const configured = appStore.cachedPublicSettings?.api_base_url?.trim()
  if (configured) return configured.replace(/\/+$/, '')
  return typeof window !== 'undefined' ? window.location.origin : 'https://api.example.com'
})

function formatUsdSmart(v: number): string {
  if (v === 0) return '0.00'
  if (v < 0.01) return v.toFixed(4)
  return v.toFixed(3)
}

const estimatedPaidCost = computed<string | null>(() => {
  const e = props.entry
  const g = activeGroup.value
  if (!e || !g) return null
  if (e.isPerRequest) {
    if (g.requestPrice == null) return null
    return formatUsdSmart(g.requestPrice * g.rate * reqCount.value)
  }
  if (g.inputPrice == null && g.outputPrice == null) return null
  const inCost = (g.inputPrice ?? 0) * (inputTokensK.value * 1000) * g.rate
  const outCost = (g.outputPrice ?? 0) * (outputTokensK.value * 1000) * g.rate
  return formatUsdSmart(inCost + outCost)
})

const estimatedOfficialCost = computed<string | null>(() => {
  const e = props.entry
  if (!e || e.isPerRequest) return null
  if (e.officialInputPrice == null && e.officialOutputPrice == null) return null
  const inCost = (e.officialInputPrice ?? 0) * (inputTokensK.value * 1000)
  const outCost = (e.officialOutputPrice ?? 0) * (outputTokensK.value * 1000)
  return formatUsdSmart(inCost + outCost)
})

type SnippetTabId = 'anthropic' | 'gemini' | 'openai' | 'media' | 'python' | 'claude_code'

const loadedKeys = ref<ApiKey[]>([])
const mediaPlatform = computed(() => {
  const category = props.entry?.category
  return category === 'image' || category === 'video' ? `media_${category}` : null
})
const userKeys = computed(() => loadedKeys.value.filter(key => {
  const platform = key.group?.platform
  if (isMediaGroup(platform)) return platform === mediaPlatform.value
  return !mediaPlatform.value || key.group_id === activeGroup.value?.groupId
}))
const keysLoadedOnce = ref(false)
const selectedKeySelection = ref<string>('placeholder')
const activeSnippetTab = ref<SnippetTabId>('openai')

async function ensureUserKeysLoaded() {
  if (keysLoadedOnce.value || !authStore.isAuthenticated) return
  keysLoadedOnce.value = true
  try {
    const res = await keysAPI.list(1, 100, { status: 'active' })
    loadedKeys.value = (res.items || []).filter((k) => k.status === 'active')
    syncBestKeyForGroup()
  } catch {
    loadedKeys.value = []
  }
}

function syncBestKeyForGroup() {
  if (!userKeys.value.length) {
    selectedKeySelection.value = 'placeholder'
    return
  }
  const gid = activeGroup.value?.groupId
  const exact = gid != null ? userKeys.value.find((k) => k.group_id === gid) : undefined
  const unbound = userKeys.value.find((k) => k.group_id == null)
  const shared = mediaPlatform.value ? userKeys.value.find(k => k.group?.platform === mediaPlatform.value) : undefined
  const chosen = shared || exact || unbound || userKeys.value[0]
  selectedKeySelection.value = chosen ? String(chosen.id) : 'placeholder'
}

const snippetTabs = computed<Array<{ id: SnippetTabId; label: string }>>(() => {
  const e = props.entry
  if (!e) return [{ id: 'openai', label: t('cyberOs.matrix.tabOpenai') }]
  if (e.category === 'video' || e.category === 'image') {
    return [
      { id: 'media', label: t('cyberOs.matrix.tabMedia') },
      { id: 'python', label: t('cyberOs.matrix.tabPython') }
    ]
  }
  const p = e.platform.toLowerCase()
  if (p.includes('anthropic') || p.includes('claude')) {
    return [
      { id: 'anthropic', label: t('cyberOs.matrix.tabAnthropic') },
      { id: 'openai', label: t('cyberOs.matrix.tabOpenai') },
      { id: 'python', label: t('cyberOs.matrix.tabPython') },
      { id: 'claude_code', label: t('cyberOs.matrix.tabClaudeCode') }
    ]
  }
  if (p.includes('gemini')) {
    return [
      { id: 'gemini', label: t('cyberOs.matrix.tabGemini') },
      { id: 'openai', label: t('cyberOs.matrix.tabOpenai') },
      { id: 'python', label: t('cyberOs.matrix.tabPython') }
    ]
  }
  return [
    { id: 'openai', label: t('cyberOs.matrix.tabOpenai') },
    { id: 'python', label: t('cyberOs.matrix.tabPython') }
  ]
})

watch(
  () => props.entry?.key,
  (val) => {
    selectedGroupIdx.value = 0
    if (val) {
      activeSnippetTab.value = snippetTabs.value[0]?.id ?? 'openai'
      void ensureUserKeysLoaded()
      syncBestKeyForGroup()
    }
  },
  { immediate: true }
)

watch(selectedGroupIdx, () => {
  syncBestKeyForGroup()
})

const selectedKeyObj = computed<ApiKey | null>(() => {
  if (selectedKeySelection.value === 'placeholder') return null
  const id = Number(selectedKeySelection.value)
  return userKeys.value.find((k) => k.id === id) ?? null
})

const studioTargetRoute = computed(() => {
  const model = props.entry?.name || ''
  const gid = activeGroup.value?.groupId
  return {
    path: '/studio',
    query: {
      model,
      ...(gid ? { group: String(gid) } : {})
    }
  }
})

function buildModelSnippet(apiKey: string): string {
  const e = props.entry
  const model = e?.name || 'claude-sonnet-4-5'
  const host = baseUrl.value
  if (e?.category === 'image' && (['kling', 'dreamina'].includes(e.platform) || /^(kling-image|kolors|seedream)/i.test(model))) {
    return imageTaskSnippet(host, activeSnippetTab.value === 'python' ? 'Python' : 'curl', model, t('videoDocs.sample'), apiKey)
  }
  const provider = e?.category === 'video' && videoProvider(e.platform, model)
  if (provider) {
    return videoSnippet(host, activeSnippetTab.value === 'python' ? 'Python' : 'curl',
      videoPayload(provider, model, t('videoDocs.sample')), apiKey)
  }

  switch (activeSnippetTab.value) {
    case 'anthropic':
      return `curl ${host}/v1/messages \\
  -H "x-api-key: ${apiKey}" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "content-type: application/json" \\
  -d '{
    "model": "${model}",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "Hello!"}]
  }'`
    case 'gemini':
      return `curl "${host}/v1beta/models/${model}:generateContent" \\
  -H "x-goog-api-key: ${apiKey}" \\
  -H "Content-Type: application/json" \\
  -d '{
    "contents": [{"parts": [{"text": "Hello!"}]}]
  }'`
    case 'media':
      if (e?.category === 'video') {
        return `curl ${host}/v1/videos \\
  -H "Authorization: Bearer ${apiKey}" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "${model}",
    "prompt": "Cinematic sunrise over misty mountains, smooth drone shot",
    "duration": 5,
    "resolution": "720p"
  }'`
      }
      return `curl ${host}/v1/images/generations \\
  -H "Authorization: Bearer ${apiKey}" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "${model}",
    "prompt": "Editorial studio portrait, soft volumetric rim light",
    "size": "1024x1024"
  }'`
    case 'python':
      if (e?.category === 'image') {
        return `from openai import OpenAI

client = OpenAI(base_url="${host}/v1", api_key="${apiKey}")
img = client.images.generate(
    model="${model}",
    prompt="Editorial studio portrait, soft volumetric rim light",
    size="1024x1024",
)
print(img.data[0].url)`
      }
      if (e?.category === 'video') {
        return `import requests

resp = requests.post(
    "${host}/v1/videos",
    headers={"Authorization": "Bearer ${apiKey}"},
    json={"model": "${model}", "prompt": "Cinematic sunrise over misty mountains", "duration": 5, "resolution": "720p"},
)
print(resp.json())`
      }
      if (e?.platform.toLowerCase().includes('anthropic') || e?.platform.toLowerCase().includes('claude')) {
        return `from anthropic import Anthropic

client = Anthropic(base_url="${host}", api_key="${apiKey}")
msg = client.messages.create(
    model="${model}",
    max_tokens=1024,
    messages=[{"role": "user", "content": "Hello!"}],
)
print(msg.content[0].text)`
      }
      return `from openai import OpenAI

client = OpenAI(base_url="${host}/v1", api_key="${apiKey}")
resp = client.chat.completions.create(
    model="${model}",
    messages=[{"role": "user", "content": "Hello!"}],
)
print(resp.choices[0].message.content)`
    case 'claude_code':
      return `export ANTHROPIC_BASE_URL="${host}"
export ANTHROPIC_AUTH_TOKEN="${apiKey}"
claude --model ${model}`
    case 'openai':
    default:
      return `curl ${host}/v1/chat/completions \\
  -H "Authorization: Bearer ${apiKey}" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "${model}",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'`
  }
}

const displaySnippet = computed(() =>
  buildModelSnippet(selectedKeyObj.value ? maskApiKey(selectedKeyObj.value.key) : '$SUB2API_KEY')
)
const rawSnippet = computed(() =>
  buildModelSnippet(selectedKeyObj.value ? selectedKeyObj.value.key : '$SUB2API_KEY')
)
</script>

<style scoped>
.plaza-inspector {
  border-color: var(--client-line);
  background: var(--client-glass-panel);
  color: var(--client-ink);
  box-shadow: var(--client-chrome-shadow);
  -webkit-backdrop-filter: blur(28px) saturate(1.45);
  backdrop-filter: blur(28px) saturate(1.45);
}
.plaza-inspector-rule,
.plaza-inspector-group,
.plaza-inspector-tabs { border-color: var(--client-line); }
.plaza-inspector-group { border-radius: var(--client-control-radius); background: var(--client-elevated); }
.plaza-inspector-tabs { border-radius: var(--client-control-radius); background: var(--client-elevated); }
.plaza-inspector-tabs > button { border-radius: var(--client-segment-radius); }
.plaza-inspector-group[aria-pressed='true'] { background: var(--client-accent-soft); border-color: var(--client-accent); }
.plaza-inspector input[type='range'] { min-height: 32px; accent-color: var(--client-accent); }
.plaza-inspector :is(a, button, select, input):focus-visible { outline: 2px solid var(--client-accent); outline-offset: 2px; }
.plaza-inspector .btn-primary { background: var(--client-cta, var(--client-accent)); color: var(--client-on-cta, var(--client-on-accent)); box-shadow: none; }
.plaza-inspector .btn-primary:hover { background: var(--client-cta-hover, color-mix(in srgb, var(--client-accent) 90%, var(--client-ink))); }
.plaza-inspector .btn-secondary { border-color: var(--client-line); background: var(--client-panel); color: var(--client-ink); }
@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
  .plaza-inspector {
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
    background: var(--client-panel);
  }
}
</style>
