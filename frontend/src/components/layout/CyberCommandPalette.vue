<template>
  <Teleport to="body">
    <transition name="modal">
      <div
        v-if="open"
        class="fixed inset-0 z-[180] flex items-start justify-center bg-black/65 p-4 pt-[10vh] backdrop-blur-md"
        :class="{ 'client-command--proof': proofTheme }"
        @click.self="emit('close')"
      >
        <div
          ref="dialogRef"
          class="client-command-dialog w-full max-w-2xl overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-[0_24px_70px_-12px_rgba(0,0,0,0.6)] dark:border-dark-700 dark:bg-dark-900"
          role="dialog"
          aria-modal="true"
          :aria-label="t('common.search')"
          tabindex="-1"
          @keydown="onDialogKeydown"
        >
          <!-- Top Search Input -->
          <div class="client-command-input relative flex items-center gap-3 border-b border-slate-200/80 px-4 py-3.5 dark:border-dark-700">
            <Icon name="search" size="md" class="client-command-icon shrink-0 text-primary-500 dark:text-primary-300" aria-hidden="true" />
            <input
              ref="inputRef"
              v-model="query"
              type="text"
              role="combobox"
              aria-autocomplete="list"
              :aria-expanded="results.length > 0"
              :aria-controls="listId"
              :aria-activedescendant="activeOptionId"
              :aria-label="t('cyberOs.cmdk.placeholder')"
              class="min-w-0 flex-1 bg-transparent text-base text-slate-900 placeholder-slate-400 outline-none dark:text-white dark:placeholder-slate-400 sm:text-sm"
              :placeholder="t('cyberOs.cmdk.placeholder')"
              @keydown.down.prevent="moveActive(1)"
              @keydown.up.prevent="moveActive(-1)"
              @keydown.enter.prevent="handleEnter"
            />
            <button
              type="button"
              class="client-command-key client-command-close min-h-8 rounded-md border border-slate-200 px-2 font-mono text-[11px] text-slate-400 hover:text-slate-700 dark:border-dark-700 dark:hover:text-white"
              :aria-label="t('common.close')"
              @click="emit('close')"
            >
              <Icon name="x" size="sm" class="sm:hidden" aria-hidden="true" />
              <kbd class="hidden sm:inline" aria-hidden="true">Esc</kbd>
            </button>
          </div>

          <!-- Instant redeem: only for input that matches a system-generated code format -->
          <div
            v-if="isRedeemCode"
            class="client-command-redeem border-b border-slate-200/70 bg-primary-500/10 px-4 py-2.5 dark:border-dark-700"
          >
            <button
              type="button"
              :disabled="redeeming"
              class="client-command-icon flex min-h-8 w-full items-center justify-between gap-3 text-left text-xs font-semibold text-primary-700 dark:text-primary-200"
              @click="redeemFromPalette"
            >
              <span class="flex items-center gap-2">
                <Icon name="gift" size="sm" class="client-command-icon shrink-0 text-primary-500 dark:text-primary-300" aria-hidden="true" />
                <span>{{ redeeming ? t('cyberOs.cmdk.redeeming') : t('cyberOs.cmdk.redeemNow') }}:</span>
                <code class="client-command-key break-all rounded px-2 py-0.5 font-mono text-primary-800 dark:text-white">{{ query.trim() }}</code>
              </span>
              <span class="client-command-apply rounded bg-primary-500 px-2.5 py-1 text-[11px] text-white" aria-hidden="true">↵</span>
            </button>
          </div>

          <!-- Results: one listbox, arrow keys move the highlight, Enter runs it -->
          <div
            :id="listId"
            ref="listRef"
            role="listbox"
            :aria-label="t('cyberOs.cmdk.resultsLabel')"
            class="client-command-results max-h-[min(380px,65dvh)] space-y-3 overflow-y-auto p-2.5"
          >
            <div v-for="section in sections" :key="section.key" role="group" :aria-labelledby="`${listId}-${section.key}`">
              <div
                :id="`${listId}-${section.key}`"
                class="client-command-caption px-2.5 pb-1.5 text-xs font-semibold text-slate-500 dark:text-slate-400"
              >
                {{ section.title }}
              </div>
              <div class="space-y-1">
                <div
                  v-for="item in section.items"
                  :id="optionId(item.index)"
                  :key="item.id"
                  role="option"
                  :aria-selected="item.index === activeIndex"
                  class="client-command-option group flex min-h-10 cursor-pointer items-center justify-between gap-2 rounded-xl px-3 py-2 text-left text-sm"
                  :class="item.index === activeIndex
                    ? 'bg-primary-500/10 text-primary-700 dark:bg-primary-500/15 dark:text-white'
                    : 'text-slate-700 hover:bg-slate-100/80 dark:text-slate-200 dark:hover:bg-white/[0.04]'"
                  @mousemove="activeIndex = item.index"
                  @click="item.run()"
                >
                  <span class="flex min-w-0 items-center gap-2.5">
                    <Icon :name="item.icon" size="sm" class="client-command-icon shrink-0 text-primary-500 dark:text-primary-400" aria-hidden="true" />
                    <span class="min-w-0">
                      <span class="block truncate font-medium" :class="item.mono ? 'font-mono text-xs font-bold' : ''">{{ item.label }}</span>
                      <span v-if="item.detail" class="client-command-caption block truncate text-[11px] text-slate-500 dark:text-slate-400">{{ item.detail }}</span>
                    </span>
                  </span>
                  <span class="flex shrink-0 items-center gap-1.5">
                    <span class="client-command-caption text-[11px] text-slate-400 group-hover:text-primary-400">{{ item.hint }}</span>
                    <button
                      v-if="item.secondary"
                      type="button"
                      tabindex="-1"
                      class="client-command-key min-h-8 rounded-lg border border-slate-200 px-2 text-[11px] font-medium text-slate-600 hover:border-primary-400 hover:text-primary-600 dark:border-dark-700 dark:text-slate-300 dark:hover:text-primary-300"
                      @click.stop="item.secondary.run()"
                    >
                      {{ item.secondary.label }}
                    </button>
                  </span>
                </div>
              </div>
            </div>

            <div v-if="results.length === 0" class="client-command-caption py-8 text-center text-xs text-slate-400">
              {{ t('cyberOs.cmdk.noResults') }}
            </div>
          </div>
        </div>
      </div>
    </transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useRouter, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import { keysAPI, redeemAPI } from '@/api'
import { getModelPlaza } from '@/api/modelPlaza'
import { useAppStore, useAuthStore } from '@/stores'
import type { ApiKey } from '@/types'
import { useClientNav } from '@/composables/useClientNav'
import { maskApiKey } from '@/utils/maskApiKey'
import { looksLikeRedeemCode } from '@/utils/redeemCodeShape'
import { groupEffectiveRate } from '@/utils/modelPlazaRate'
import { formatMultiplier } from '@/utils/formatters'
import { useClipboard } from '@/composables/useClipboard'

const props = defineProps<{ open: boolean; proofTheme?: boolean }>()
const emit = defineEmits<{ close: []; toggleTheme: [] }>()

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const { hubs, matrixLinks, studioActions, customPages } = useClientNav()

const dialogRef = ref<HTMLElement | null>(null)
const inputRef = ref<HTMLInputElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const listId = useId()
const query = ref('')
const activeIndex = ref(0)
const redeeming = ref(false)
const loadedOnce = ref(false)
const cachedModels = ref<Array<{ name: string; groupName: string; rate: number }>>([])
const cachedKeys = ref<ApiKey[]>([])
let returnFocusTo: HTMLElement | null = null

interface PaletteItem {
  id: string
  index: number
  icon: IconName
  label: string
  detail?: string
  hint?: string
  mono?: boolean
  /** 仅用于搜索匹配、不显示的关键词（例如页面路径）。 */
  keywords?: string
  run: () => void
  secondary?: { label: string; run: () => void }
}

function go(to: RouteLocationRaw) {
  emit('close')
  void router.push(to)
}

const normalizedQuery = computed(() => query.value.trim().toLowerCase())
const isRedeemCode = computed(() => looksLikeRedeemCode(query.value))

const navEntries = computed(() => {
  const entries: Array<Omit<PaletteItem, 'index'>> = []
  for (const hub of hubs.value) {
    entries.push({ id: `hub-${hub.key}`, icon: hub.icon, label: hub.label, keywords: hub.path, run: () => go(hub.to) })
    if (hub.key === 'studio') {
      for (const action of studioActions?.value ?? []) {
        entries.push({
          id: action.key,
          icon: action.icon,
          label: action.label,
          keywords: action.path,
          run: () => go(action.to)
        })
      }
    }
    if (hub.key === 'plaza') {
      for (const link of matrixLinks.value) {
        if (link.path === hub.path) continue
        entries.push({ id: `matrix-${link.key}`, icon: link.icon, label: link.label, keywords: link.path, run: () => go(link.to) })
      }
    }
  }
  for (const page of customPages.value) {
    entries.push({ id: `custom-${page.id}`, icon: 'document', label: page.label, keywords: page.to, run: () => go(page.to) })
  }
  entries.push({
    id: 'theme',
    icon: 'sun',
    label: t('cyberOs.cmdk.toggleTheme'),
    run: () => {
      emit('toggleTheme')
      emit('close')
    }
  })
  return entries
})

const sections = computed(() => {
  const q = normalizedQuery.value
  let index = 0
  const withIndex = (items: Array<Omit<PaletteItem, 'index'>>): PaletteItem[] => items.map((item) => ({ ...item, index: index++ }))

  const actions = withIndex(
    q ? navEntries.value.filter((a) => a.label.toLowerCase().includes(q) || (a.keywords ?? '').toLowerCase().includes(q)) : navEntries.value
  )

  const models = withIndex(
    (q
      ? cachedModels.value.filter((m) => m.name.toLowerCase().includes(q) || m.groupName.toLowerCase().includes(q)).slice(0, 6)
      : cachedModels.value.slice(0, 4)
    ).map((m) => ({
      id: `model-${m.name}`,
      icon: 'cube' as IconName,
      label: m.name,
      mono: true,
      detail: `${m.groupName} · ${formatMultiplier(m.rate)}x`,
      run: () => jumpModelToStudio(m.name),
      secondary: { label: t('cyberOs.cmdk.copyModel'), run: () => void copyText(m.name) }
    }))
  )

  // 只按密钥名称搜索，不拿完整密钥做匹配，避免搜索框成为猜测密钥内容的入口。
  const keys = withIndex(
    (q ? cachedKeys.value.filter((k) => k.name.toLowerCase().includes(q)).slice(0, 4) : cachedKeys.value.slice(0, 3)).map((k) => ({
      id: `key-${k.id}`,
      icon: 'key' as IconName,
      label: k.name,
      detail: maskApiKey(k.key),
      hint: t('cyberOs.cmdk.copyKey'),
      run: () => void copyText(k.key)
    }))
  )

  return [
    { key: 'hubs', title: t('cyberOs.cmdk.sectionHubs'), items: actions },
    { key: 'models', title: t('cyberOs.cmdk.sectionModels'), items: models },
    { key: 'keys', title: t('cyberOs.cmdk.sectionKeys'), items: keys }
  ].filter((section) => section.items.length > 0)
})

const results = computed(() => sections.value.flatMap((section) => section.items))

function optionId(index: number) {
  return `${listId}-opt-${index}`
}

const activeOptionId = computed(() => (results.value[activeIndex.value] ? optionId(activeIndex.value) : undefined))

watch(query, () => {
  activeIndex.value = 0
})

watch(
  () => results.value.length,
  (count) => {
    if (activeIndex.value >= count) activeIndex.value = Math.max(0, count - 1)
  }
)

function moveActive(step: number) {
  const count = results.value.length
  if (count === 0) return
  activeIndex.value = (activeIndex.value + step + count) % count
  void nextTick(() => {
    const option = document.getElementById(optionId(activeIndex.value))
    if (option && listRef.value?.contains(option)) option.scrollIntoView?.({ block: 'nearest' })
  })
}

function handleEnter(event: KeyboardEvent) {
  if (event.isComposing) return
  // 输入完整匹配系统兑换码格式时优先兑换；否则执行当前高亮项。
  if (isRedeemCode.value) {
    void redeemFromPalette()
    return
  }
  results.value[activeIndex.value]?.run()
}

// 焦点限制在对话框内：Tab / Shift+Tab 在可聚焦元素之间循环，Esc 关闭。
function onDialogKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('close')
    return
  }
  if (event.key !== 'Tab' || !dialogRef.value) return
  const focusable = Array.from(
    dialogRef.value.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled):not([tabindex="-1"]), a[href]')
  )
  if (focusable.length === 0) {
    event.preventDefault()
    return
  }
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  const current = document.activeElement
  if (event.shiftKey && (current === first || !dialogRef.value.contains(current))) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && (current === last || !dialogRef.value.contains(current))) {
    event.preventDefault()
    first.focus()
  }
}

async function prefetch() {
  if (loadedOnce.value || !authStore.isAuthenticated) return
  loadedOnce.value = true
  const [plaza, keyRes] = await Promise.allSettled([getModelPlaza(), keysAPI.list(1, 10)])
  if (plaza.status === 'fulfilled' && plaza.value?.groups) {
    const map = new Map<string, { name: string; groupName: string; rate: number }>()
    for (const g of plaza.value.groups) {
      const rate = groupEffectiveRate(g)
      for (const m of g.models) {
        if (!map.has(m.name)) map.set(m.name, { name: m.name, groupName: g.name, rate })
      }
    }
    cachedModels.value = [...map.values()]
  }
  if (keyRes.status === 'fulfilled' && keyRes.value?.items) {
    cachedKeys.value = keyRes.value.items.filter((k) => k.status === 'active')
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      returnFocusTo = document.activeElement instanceof HTMLElement ? document.activeElement : null
      query.value = ''
      activeIndex.value = 0
      void nextTick(() => inputRef.value?.focus())
      void prefetch()
      return
    }
    // 关闭后把焦点还给打开前的元素（例如顶栏的搜索按钮）
    const target = returnFocusTo
    returnFocusTo = null
    if (target?.isConnected) void nextTick(() => target.focus())
  }
)

const { copyToClipboard } = useClipboard()
async function copyText(val: string) {
  await copyToClipboard(val, t('cyberOs.bento.copied'))
  emit('close')
}

function jumpModelToStudio(modelName: string) {
  // 创作台根据 model 参数自行判断该进入视频、生图还是对话分区
  go({ path: '/studio', query: { model: modelName } })
}

async function redeemFromPalette() {
  const code = query.value.trim()
  if (!code || redeeming.value || !looksLikeRedeemCode(code)) return
  redeeming.value = true
  try {
    const res = await redeemAPI.redeem(code)
    appStore.showSuccess(res.message || t('redeem.codeRedeemSuccess'))
    await authStore.refreshUser().catch(() => {})
    emit('close')
  } catch (err: any) {
    appStore.showError(err?.message || t('redeem.failedToRedeem'))
  } finally {
    redeeming.value = false
  }
}
</script>
