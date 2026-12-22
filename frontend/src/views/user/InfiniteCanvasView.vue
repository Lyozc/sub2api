<template>
  <component
    :is="standalone ? 'div' : AppLayout"
    :class="standalone ? 'studio-page' : ''"
    :data-studio-theme="standalone ? studioTheme : undefined"
  >
    <div
      class="studio-shell studio-frame studio-night relative flex flex-col overflow-hidden"
      :class="standalone ? 'studio-night--standalone' : 'studio-night--embedded'"
      :data-studio-theme="studioTheme"
      :style="cloudBackground"
    >
      <header class="studio-topbar studio-modebar shrink-0" :class="{ 'has-brand': standalone }">
        <div class="studio-modebar-lead">
          <div v-if="standalone" class="studio-brand">
            <span class="studio-brand-mark" aria-hidden="true"><Icon name="sparkles" size="sm" /></span>
            <strong class="studio-brand-title">{{ t('canvas.studioTitle') }}</strong>
          </div>
          <template v-if="activeCoreMode">
            <button
              type="button"
              class="pollo-mode-pill studio-topbar-history"
              :class="{ 'is-active': activeTopbarHistoryOpen }"
              data-testid="studio-topbar-history"
              :aria-pressed="activeTopbarHistoryOpen"
              :aria-label="t('canvas.pollo.historyBtn')"
              :title="`${t('canvas.pollo.historyBtn')} (Alt+H)`"
              @click="onTopbarToggleHistory"
            >
              <Icon name="menu" size="xs" aria-hidden="true" />
              <span class="studio-topbar-history-label">{{ t('canvas.pollo.historyBtn') }}</span>
              <span v-if="activeTopbarHistoryCount > 0" class="studio-topbar-count">{{ activeTopbarHistoryCount }}</span>
            </button>
            <button
              type="button"
              class="studio-btn studio-btn--ghost studio-btn--sm studio-topbar-new"
              data-testid="studio-topbar-new"
              :disabled="activeTopbarNewDisabled"
              :aria-label="newButtonLabel"
              :title="`${newButtonLabel} (Alt+N)`"
              @click="onTopbarNewCreation"
            >
              <Icon name="plus" size="xs" aria-hidden="true" />
              <span class="studio-topbar-new-label">{{ newButtonLabel }}</span>
            </button>
          </template>
          <span
            v-if="presetModelId"
            class="studio-preset-model"
            :title="presetModelId"
          >
            <Icon name="cube" size="xs" aria-hidden="true" />
            <span>{{ presetModelId }}</span>
          </span>
        </div>

        <StudioCloudControls />
        <!-- 对话 / 生图 / 视频：创作中心最主要的切换，放在正中间 -->
        <StudioModeSwitch
          class="studio-modebar-center"
          :active="activeTab"
          :indicators="modeIndicators"
          @select="activeTab = $event"
        />

        <div class="studio-topbar-right">
          <StudioSectionNav
            :active="activeTab"
            :batch-allowed="canUseBatchImage"
            :channel-health="channelHealth"
            @select="activeTab = $event"
          />
          <span class="studio-modebar-divider" aria-hidden="true"></span>
          <button
            v-if="standalone"
            type="button"
            class="studio-icon-btn studio-theme-toggle"
            :aria-label="t(studioIsDark ? 'nav.lightMode' : 'nav.darkMode')"
            :title="t(studioIsDark ? 'nav.lightMode' : 'nav.darkMode')"
            @click="toggleStudioTheme"
          ><Icon :name="studioIsDark ? 'sun' : 'moon'" size="sm" /></button>

          <button
            v-if="!standalone"
            type="button"
            class="studio-icon-btn studio-open-standalone"
            :aria-label="t('imageStudio.openStandalone')"
            :title="t('imageStudio.openStandaloneTip')"
            @click="openStandalone"
          ><Icon name="externalLink" size="sm" aria-hidden="true" /></button>
        </div>
      </header>

      <!-- 内容区 -->
      <div :key="sessionRevision" class="studio-body relative z-[1] min-h-0 flex-1">
        <KeepAlive>
          <component
            :is="activeComponent"
            :embedded="activeTab === 'batch' ? true : undefined"
            :class="activeTab === 'config' ? undefined : 'h-full'"
          />
        </KeepAlive>
      </div>
      <StudioConfirmDialog />
      <StudioTemplateFillDialog />
    </div>
  </component>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, watch, ref, onMounted, onUnmounted, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import StudioSectionNav from '@/components/canvas/StudioSectionNav.vue'
import StudioModeSwitch, { type StudioModeIndicator } from '@/components/canvas/StudioModeSwitch.vue'
import StudioConfirmDialog from '@/components/canvas/StudioConfirmDialog.vue'
import StudioTemplateFillDialog from '@/components/canvas/StudioTemplateFillDialog.vue'
import { studioSections, type StudioMode, type StudioTab } from '@/components/canvas/studioSections'
import { activeTab, requestStudioModel, setStudioTheme, studioTheme, toggleStudioThemeMode } from '@/composables/useInfiniteCanvas'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { consumePendingStudioPrompt, readPendingStudioPrompt, useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { chatComparingMessageIds, chatKeys, chatReady, chatRunningIds, initStudioChat, newChat } from '@/composables/useStudioChat'
import { newSession, runningSessionIds, sessionNotices } from '@/composables/useChatDrawEngine'
import { initError as imageInitError, models as imageModels } from '@/composables/useImageStudioEngine'
import { initError as videoInitError, models as videoModels, tasks as videoTasks } from '@/composables/useVideoStudioEngine'
import { initVideoConversations, newVideoConversation } from '@/composables/useVideoStudioConversations'
import { notifyStudioCompletion, studioPreferences } from '@/composables/useStudioPreferences'
import { clearStudioModeDone, markStudioModeDone, studioModeDoneFlags, studioHomeRequest, studioTopbarBindings } from '@/composables/useStudioTopbar'
import { useAuthStore } from '@/stores/auth'
import '@/components/canvas/studio-shell.css'
import '@/components/canvas/studio-night.css'
import '@/components/canvas/studio-cloud.css'
import { castFiles } from '@/components/home/welcomeCast'
import StudioCloudControls from '@/components/canvas/StudioCloudControls.vue'
import { provideCloud } from '@/components/canvas/studioCloud'

const tabComponents: Record<StudioTab, Component> = {
  conversation: defineAsyncComponent(() => import('@/components/canvas/CanvasConversation.vue')),
  chat: defineAsyncComponent(() => import('@/components/canvas/CanvasChatDraw.vue')),
  video: defineAsyncComponent(() => import('@/components/canvas/CanvasVideoStudio.vue')),
  batch: defineAsyncComponent(() => import('@/views/user/BatchImageGuideView.vue')),
  prompts: defineAsyncComponent(() => import('@/components/canvas/CanvasPromptLibrary.vue')),
  assets: defineAsyncComponent(() => import('@/components/canvas/CanvasAssets.vue')),
  config: defineAsyncComponent(() => import('@/components/canvas/CanvasConfig.vue')),
}
const activeComponent = computed(() => tabComponents[activeTab.value] || tabComponents.conversation)
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const { fillPrompt } = useStudioPromptHandoff()

const standalone = computed(() => route.query.standalone === '1')
const { canUseBatchImage, batchImageAccessLoaded, refreshBatchImageAccess } = useBatchImageAccess()
const studioIsDark = computed(() => studioTheme.value === 'dark')
const cloudBackground = computed(() => {
  const image = castFiles[studioIsDark.value ? './cast/sky0.webp' : './cast/sky1.webp']
  return image ? { '--cloud-sky': 'url("' + image + '")' } : {}
})
const presetModelId = computed(() => (typeof route.query.model === 'string' ? route.query.model.trim() : ''))
const activeCoreMode = computed<StudioMode | null>(() =>
  activeTab.value === 'conversation' || activeTab.value === 'chat' || activeTab.value === 'video' ? activeTab.value : null
)
const activeTopbarBinding = computed(() => (activeCoreMode.value ? studioTopbarBindings[activeCoreMode.value] : undefined))
const activeTopbarHistoryOpen = computed(() => activeTopbarBinding.value?.historyOpen() ?? false)
const activeTopbarHistoryCount = computed(() => activeTopbarBinding.value?.historyCount?.() ?? 0)
const activeTopbarNewDisabled = computed(() => activeTopbarBinding.value?.newDisabled?.() ?? false)
const newButtonLabel = computed(() => {
  if (activeCoreMode.value === 'chat') return t('canvasChat.newChat')
  if (activeCoreMode.value === 'video') return t('videoStudio.newCreation')
  return t('studioChat.newChat')
})
function onTopbarToggleHistory() {
  activeTopbarBinding.value?.toggleHistory()
}
function onTopbarNewCreation() {
  if (activeTopbarBinding.value) {
    activeTopbarBinding.value.newCreation()
    return
  }
  if (activeCoreMode.value) {
    void triggerFreshCreation(activeCoreMode.value)
  }
}

const chatRunningCount = computed(() => chatRunningIds.value.length)
const imageRunningCount = computed(() => runningSessionIds.value.size)
const videoRunningCount = computed(() =>
  videoTasks.value.filter(task => !task.archived && (task.status === 'pending' || task.status === 'processing')).length
)
const hasAnyInFlightGeneration = computed(
  () => chatRunningCount.value > 0 || chatComparingMessageIds.value.size > 0 || imageRunningCount.value > 0 || videoRunningCount.value > 0
)
function onBeforeUnload(event: BeforeUnloadEvent) {
  if (!hasAnyInFlightGeneration.value) return
  event.preventDefault()
  event.returnValue = ''
}
const hasUnseenImageDone = computed(() =>
  activeTab.value !== 'chat' && Object.values(sessionNotices.value).some(notice => notice === 'done')
)
const modeIndicators = computed<Partial<Record<StudioMode, StudioModeIndicator>>>(() => ({
  conversation: { running: chatRunningCount.value, done: studioModeDoneFlags.conversation },
  chat: { running: imageRunningCount.value, done: studioModeDoneFlags.chat || hasUnseenImageDone.value },
  video: { running: videoRunningCount.value, done: studioModeDoneFlags.video }
}))

const cloud = provideCloud(standalone, modeIndicators,
  !Object.keys(route.query).length && !readPendingStudioPrompt() ? studioPreferences.defaultMode : null)

watch(studioHomeRequest, () => {
  if (cloud.enabled.value) cloud.showStart(studioPreferences.defaultMode)
})

let balanceRefreshTimer: ReturnType<typeof setTimeout> | null = null
let lastBalanceRefreshAt = 0

function scheduleBalanceRefresh() {
  if (!authStore.isAuthenticated || balanceRefreshTimer !== null) return
  const elapsed = Date.now() - lastBalanceRefreshAt
  const wait = elapsed >= 3000 ? 400 : 3000 - elapsed
  balanceRefreshTimer = setTimeout(() => {
    balanceRefreshTimer = null
    lastBalanceRefreshAt = Date.now()
    void authStore.refreshUser().catch(() => {})
  }, wait)
}

watch(chatRunningCount, (next, prev) => {
  if (typeof prev === 'number' && next < prev) {
    markStudioModeDone('conversation', activeTab.value)
    scheduleBalanceRefresh()
  }
})
watch(imageRunningCount, (next, prev) => {
  if (typeof prev === 'number' && next < prev) {
    markStudioModeDone('chat', activeTab.value)
    notifyStudioCompletion(t('canvas.notifyImageTitle'), t('canvas.notifyImageBody'))
    scheduleBalanceRefresh()
  }
})
watch(videoRunningCount, (next, prev) => {
  if (typeof prev === 'number' && next < prev) {
    markStudioModeDone('video', activeTab.value)
    notifyStudioCompletion(t('canvas.notifyVideoTitle'), t('canvas.notifyVideoBody'))
    scheduleBalanceRefresh()
  }
})

const channelHealth = computed<'loading' | 'ok' | 'warn'>(() => {
  if (imageInitError.value || videoInitError.value) return 'warn'
  if (chatReady.value && !chatKeys.value.length) return 'warn'
  if (chatReady.value || imageModels.value.length || videoModels.value.length) return 'ok'
  return 'loading'
})

function onStudioShortcuts(event: KeyboardEvent) {
  if (!event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  const key = event.key.toLowerCase()
  if (key === '1') {
    event.preventDefault()
    activeTab.value = 'conversation'
  } else if (key === '2') {
    event.preventDefault()
    activeTab.value = 'chat'
  } else if (key === '3') {
    event.preventDefault()
    activeTab.value = 'video'
  } else if (key === '4') {
    event.preventDefault()
    activeTab.value = 'prompts'
  } else if (key === '5') {
    event.preventDefault()
    activeTab.value = 'assets'
  } else if (key === 'h' && activeCoreMode.value) {
    event.preventDefault()
    onTopbarToggleHistory()
  } else if (key === 'n' && activeCoreMode.value && !activeTopbarNewDisabled.value) {
    event.preventDefault()
    onTopbarNewCreation()
  }
}

function inferTabForModel(modelId: string): StudioTab {
  const m = modelId.toLowerCase()
  if (/(omni-1\.2-flash|veo|kling|sora|hailuo|wan|seedance|vidu|luma|runway|pika|video)/.test(m)) return 'video'
  if (/(imagen|flux|midjourney|mj|ideogram|recraft|dall-e|gpt-image|image|draw)/.test(m)) return 'chat'
  return 'conversation'
}

function syncStandaloneRootTheme() {
  if (standalone.value) {
    document.documentElement.classList.toggle('dark', studioTheme.value === 'dark')
  }
}

function syncEmbeddedRootTheme() {
  if (!standalone.value) {
    setStudioTheme(document.documentElement.classList.contains('dark') ? 'dark' : 'light')
  }
}

function toggleStudioTheme() {
  const next = toggleStudioThemeMode()
  document.documentElement.classList.toggle('dark', next === 'dark')
  try {
    localStorage.setItem('theme', next)
  } catch { /* ignore */ }
}

function onThemeStorage(event: StorageEvent) {
  if (event.key === 'studio_theme' && (event.newValue === 'dark' || event.newValue === 'light')) {
    setStudioTheme(event.newValue)
    syncStandaloneRootTheme()
  }
}

let themeObserver: MutationObserver | null = null

onMounted(() => {
  syncStandaloneRootTheme()
  syncEmbeddedRootTheme()
  window.addEventListener('storage', onThemeStorage)
  window.addEventListener('keydown', onStudioShortcuts)
  window.addEventListener('beforeunload', onBeforeUnload)
  if (!standalone.value && typeof MutationObserver !== 'undefined') {
    themeObserver = new MutationObserver(() => {
      syncEmbeddedRootTheme()
    })
    themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  }
})
onUnmounted(() => {
  window.removeEventListener('storage', onThemeStorage)
  window.removeEventListener('keydown', onStudioShortcuts)
  window.removeEventListener('beforeunload', onBeforeUnload)
  themeObserver?.disconnect()
  themeObserver = null
  if (balanceRefreshTimer !== null) {
    clearTimeout(balanceRefreshTimer)
    balanceRefreshTimer = null
  }
})

const sessionRevision = ref(0)
let sessionTimer: ReturnType<typeof setTimeout> | undefined
function reloadSession() {
  clearTimeout(sessionTimer)
  sessionTimer = setTimeout(() => { sessionRevision.value++ }, 0)
}
onMounted(() => window.addEventListener('studio-session-ended', reloadSession))
onUnmounted(() => { clearTimeout(sessionTimer); window.removeEventListener('studio-session-ended', reloadSession) })

function openStandalone() {
  window.open(`${window.location.origin}/studio?standalone=1&tab=${activeTab.value}`, 'lyozc-canvas', 'width=1560,height=960')
}

watch(() => [route.query.tab, route.query.model, route.query.group] as const, ([value, model, group]) => {
  if (typeof model === 'string' && model.trim()) {
    const parsedGroup = typeof group === 'string' && group.trim() ? Number(group) : null
    requestStudioModel(model.trim(), parsedGroup && Number.isFinite(parsedGroup) ? parsedGroup : null)
  }
  const tab = studioSections.find(tab => tab.id === value)
  if (tab) {
    activeTab.value = tab.id
    return
  }
  if (typeof model === 'string' && model.trim()) {
    activeTab.value = inferTabForModel(model.trim())
    return
  }
  activeTab.value = studioPreferences.defaultMode || 'conversation'
  if (value && !tab) {
    void router.replace({ query: { ...route.query, tab: activeTab.value } })
  }
}, { immediate: true })

watch(activeTab, v => {
  clearStudioModeDone(v)
  if (route.query.tab === v) return
  void router.replace({ query: { ...route.query, tab: v } })
})

function stripOneShotNewParam() {
  if (route.query.new === undefined) return
  const nextQuery = { ...route.query }
  delete nextQuery.new
  void router.replace({ query: nextQuery })
}

async function triggerFreshCreation(tab: StudioTab) {
  if (tab === 'chat') {
    newSession()
    return
  }
  if (tab === 'video') {
    await initVideoConversations().catch(() => undefined)
    newVideoConversation()
    return
  }
  await initStudioChat().catch(() => undefined)
  newChat()
}

watch(() => route.query.new, (newFlag) => {
  if (newFlag !== '1') return
  const targetTab = studioSections.find(item => item.id === route.query.tab)?.id || activeTab.value
  stripOneShotNewParam()
  void triggerFreshCreation(targetTab)
}, { immediate: true })

onMounted(() => {
  const pending = consumePendingStudioPrompt()
  if (pending) {
    void fillPrompt(pending.kind, pending.text)
  }
})

// 没有批量生图权限时不能停留在批量工坊（例如直接打开 ?tab=batch 或权限被收回）。
onMounted(() => { void refreshBatchImageAccess() })
watch([activeTab, canUseBatchImage, batchImageAccessLoaded] as const, ([tab, allowed, loaded]) => {
  if (tab === 'batch' && loaded && !allowed) activeTab.value = 'conversation'
}, { immediate: true })
</script>
