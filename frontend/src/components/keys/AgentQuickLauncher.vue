<template>
  <section class="cyber-hud-card mb-3.5 px-4 py-3">
    <!-- Compact 1-Line Default Bar (leaves API Keys table front & center!) -->
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div class="flex min-w-0 flex-wrap items-center gap-2">
        <div class="flex items-center gap-1.5">
          <Icon name="terminal" size="xs" class="text-primary-600 dark:text-cyan-300" aria-hidden="true" />
          <h2 class="text-xs font-extrabold text-slate-900 dark:text-white">
            {{ t('cyberOs.devHub.quickClientsTitle') }}
          </h2>
        </div>

        <!-- Compact Quick Pills visible in collapsed desktop mode when active keys exist -->
        <div v-if="!expanded" class="hidden flex-wrap items-center gap-1.5 md:flex">
          <button
            v-for="client in clientCards"
            :key="`pill-${client.id}`"
            type="button"
            :disabled="!hasActiveKey"
            class="inline-flex min-h-[28px] items-center gap-1.5 rounded-lg border border-slate-200/80 bg-slate-50 px-2.5 py-1 text-[11px] font-semibold text-slate-700 transition-colors hover:border-primary-400/50 hover:text-primary-700 disabled:cursor-not-allowed disabled:opacity-50 dark:border-slate-700/70 dark:bg-[#050b18] dark:text-slate-200 dark:hover:border-cyan-400/45 dark:hover:text-cyan-200"
            :title="hasActiveKey ? client.subtitle : t('cyberOs.bento.noKeyToCopy')"
            @click="triggerClientAction(client.id)"
          >
            <span class="font-mono text-[10px] font-bold opacity-75">{{ client.glyph }}</span>
            <span>{{ client.shortName }}</span>
          </button>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div v-if="activeKeys.length > 0" class="flex items-center gap-1.5">
          <label for="agent-launcher-key" class="text-[11px] font-semibold text-slate-500 dark:text-slate-400">{{ t('cyberOs.devHub.keyLabel') }}</label>
          <select
            id="agent-launcher-key"
            v-model="selectedKeyId"
            class="max-w-[190px] truncate rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 font-mono text-[11px] text-slate-700 outline-none focus:border-primary-400 dark:border-slate-700/70 dark:bg-[#040915] dark:text-cyan-200"
          >
            <option v-for="k in activeKeys" :key="k.id" :value="k.id">
              {{ k.name }} ({{ maskApiKey(k.key) }})
            </option>
          </select>
        </div>

        <button
          type="button"
          class="inline-flex min-h-[30px] items-center gap-1 rounded-lg border border-slate-200/80 bg-white/75 px-2.5 py-1 text-[11px] font-semibold text-slate-600 transition-colors hover:border-primary-400/45 hover:text-primary-700 dark:border-slate-700/70 dark:bg-slate-800/70 dark:text-slate-300 dark:hover:text-white"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          <span>{{ expanded ? t('cyberOs.devHub.collapseClients') : t('cyberOs.devHub.expandClients') }}</span>
          <Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="xs" aria-hidden="true" />
        </button>
      </div>
    </div>

    <!-- Expanded 5 Ecosystem Client Cards -->
    <div v-if="expanded" class="mt-3.5 border-t border-slate-200/70 pt-3.5 dark:border-slate-700/60">
      <p class="mb-3 text-xs text-slate-500 dark:text-slate-400">
        {{ t('cyberOs.devHub.quickClientsDesc') }}
      </p>
      <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-5">
        <button
          v-for="client in clientCards"
          :key="client.id"
          type="button"
          :disabled="!hasActiveKey"
          class="group flex flex-col justify-between rounded-2xl border border-slate-200/80 bg-slate-50/75 p-3.5 text-left transition-all hover:-translate-y-0.5 hover:border-primary-400/50 hover:bg-white disabled:cursor-not-allowed disabled:opacity-55 disabled:hover:translate-y-0 dark:border-slate-700/65 dark:bg-[#050b18]/90 dark:hover:border-cyan-400/45 dark:hover:bg-[#081126]"
          @click="triggerClientAction(client.id)"
        >
          <div>
            <div class="flex items-center justify-between gap-2">
              <span
                class="inline-flex h-8 w-8 items-center justify-center rounded-xl border text-xs font-extrabold"
                :class="client.badgeClass"
              >
                {{ client.glyph }}
              </span>
              <span class="rounded-md bg-primary-500/10 px-1.5 py-0.5 text-[10px] font-bold text-primary-600 opacity-80 group-hover:opacity-100 dark:text-primary-300">
                {{ client.actionLabel }}
              </span>
            </div>
            <div class="mt-2.5 text-xs font-extrabold text-slate-900 dark:text-white">
              {{ client.name }}
            </div>
            <div class="mt-0.5 line-clamp-1 font-mono text-[10.5px] text-slate-500 dark:text-slate-400">
              {{ client.subtitle }}
            </div>
          </div>
        </button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { ApiKey } from '@/types'
import { maskApiKey } from '@/utils/maskApiKey'

const props = defineProps<{
  apiKeys: ApiKey[]
  apiBaseUrl?: string
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const expanded = ref(false)
const activeKeys = computed(() => props.apiKeys.filter((k) => k.status === 'active'))
const hasActiveKey = computed(() => activeKeys.value.length > 0)
const selectedKeyId = ref<number | null>(null)

watch(
  activeKeys,
  (list) => {
    if (list.length > 0 && !list.some((k) => k.id === selectedKeyId.value)) {
      selectedKeyId.value = list[0].id
    }
  },
  { immediate: true }
)

const currentKeySecret = computed(() => {
  const found = activeKeys.value.find((k) => k.id === selectedKeyId.value)
  return found?.key || ''
})

const resolvedBaseUrl = computed(() => {
  const raw = props.apiBaseUrl?.trim()
  if (raw) return raw.replace(/\/+$/, '')
  return typeof window !== 'undefined' ? window.location.origin : 'https://api.example.com'
})

type ClientId = 'claude' | 'cursor' | 'cherry' | 'chatbox' | 'codex'

const clientCards = computed<
  Array<{
    id: ClientId
    glyph: string
    name: string
    shortName: string
    subtitle: string
    actionLabel: string
    badgeClass: string
  }>
>(() => [
  {
    id: 'claude',
    glyph: 'CC',
    name: 'Claude Code CLI',
    shortName: 'Claude Code',
    subtitle: 'ANTHROPIC_BASE_URL + TOKEN',
    actionLabel: t('common.copy'),
    badgeClass: 'border-amber-400/40 bg-amber-500/15 text-amber-600 dark:text-amber-300'
  },
  {
    id: 'cursor',
    glyph: 'CU',
    name: 'Cursor / Windsurf',
    shortName: 'Cursor',
    subtitle: `${resolvedBaseUrl.value}/v1`,
    actionLabel: t('common.copy'),
    badgeClass: 'border-cyan-400/40 bg-cyan-500/15 text-cyan-600 dark:text-cyan-300'
  },
  {
    id: 'cherry',
    glyph: 'CS',
    name: 'Cherry Studio',
    shortName: 'Cherry',
    subtitle: t('cyberOs.devHub.cherrySubtitle'),
    actionLabel: t('cyberOs.devHub.openDeepLink'),
    badgeClass: 'border-rose-400/40 bg-rose-500/15 text-rose-600 dark:text-rose-300'
  },
  {
    id: 'chatbox',
    glyph: 'CB',
    name: 'ChatBox / LobeChat',
    shortName: 'ChatBox',
    subtitle: t('cyberOs.devHub.chatboxSubtitle'),
    actionLabel: t('common.copy'),
    badgeClass: 'border-emerald-400/40 bg-emerald-500/15 text-emerald-600 dark:text-emerald-300'
  },
  {
    id: 'codex',
    glyph: 'CX',
    name: 'Codex / OpenAI CLI',
    shortName: 'Codex',
    subtitle: 'OPENAI_BASE_URL + API_KEY',
    actionLabel: t('common.copy'),
    badgeClass: 'border-purple-400/40 bg-purple-500/15 text-purple-600 dark:text-purple-300'
  }
])

function triggerClientAction(id: ClientId) {
  const secret = currentKeySecret.value
  if (!secret) return
  const base = resolvedBaseUrl.value
  if (id === 'claude') {
    copyToClipboard(`export ANTHROPIC_BASE_URL="${base}"\nexport ANTHROPIC_AUTH_TOKEN="${secret}"\nclaude`)
    return
  }
  if (id === 'cursor') {
    copyToClipboard(`Base URL: ${base}/v1\nAPI Key: ${secret}`)
    return
  }
  if (id === 'cherry') {
    try {
      const payload = {
        id: 'sub2api',
        baseUrl: `${base}/v1`,
        apiKey: secret
      }
      const b64 = btoa(unescape(encodeURIComponent(JSON.stringify(payload))))
      window.location.href = `cherrystudio://providers/api-keys?v=1&data=${encodeURIComponent(b64)}`
    } catch {
      copyToClipboard(`${base}/v1\n${secret}`)
    }
    return
  }
  if (id === 'chatbox') {
    copyToClipboard(JSON.stringify({ apiHost: base, apiPath: '/v1/chat/completions', apiKey: secret }, null, 2))
    return
  }
  copyToClipboard(`export OPENAI_BASE_URL="${base}/v1"\nexport OPENAI_API_KEY="${secret}"`)
}
</script>
