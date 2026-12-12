<template>
  <div class="night-image-chat flex min-h-0 gap-0">
    <!-- 左侧历史栏(桌面,可折叠) -->
    <aside
      v-if="!collapsed"
      class="night-image-history studio-panel hidden w-[15.5rem] shrink-0 flex-col overflow-hidden p-3 lg:flex"
      :aria-label="t('canvasChat.history')"
    >
      <ChatDrawHistory
        v-bind="historyProps"
        :show-create="false"
        v-on="historyHandlers"
      />
    </aside>

    <!-- 移动端历史抽屉 -->
    <Teleport to="body">
      <Transition enter-from-class="opacity-0" leave-to-class="opacity-0" enter-active-class="transition-opacity duration-200" leave-active-class="transition-opacity duration-150">
        <div v-if="drawerOpen" class="fixed inset-0 z-[260] bg-slate-950/60 p-3 backdrop-blur-sm lg:hidden" @click.self="drawerOpen = false">
          <div class="studio-shell studio-panel flex h-full max-h-[calc(100dvh-1.5rem)] w-[min(22rem,88vw)] flex-col p-3 shadow-2xl" :data-studio-theme="studioTheme" role="dialog" aria-modal="true" :aria-label="t('canvasChat.history')">
            <ChatDrawHistory
              v-bind="historyProps"
              closable
              close-icon="x"
              :close-label="t('common.close')"
              @close="drawerOpen = false"
              v-on="drawerHandlers"
            />
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 主列 -->
    <main
      class="night-image-main studio-panel relative flex min-w-0 flex-1 flex-col overflow-hidden"
      :class="{ 'is-pollo-hero': isHeroEmpty }"
    >
      <!-- 顶栏(仅在已有轮次时显示会话上下文与清空操作) -->
      <header v-if="!isHeroEmpty" class="flex min-h-12 shrink-0 items-center justify-between gap-3 border-b px-4 py-2" :style="{ borderColor:'var(--st-border)' }">
        <div class="flex min-w-0 items-center gap-2">
          <div class="min-w-0">
            <div class="max-w-[min(32rem,56vw)] truncate text-sm font-bold text-[var(--st-text)]">{{ activeSession?.title || t('canvasChat.untitled') }}</div>
            <div class="mt-0.5 flex items-center gap-1.5 text-xs leading-4 text-[var(--st-muted)]">
              <span v-if="statusTone" class="studio-dot" :class="statusTone ==='ok' ?'studio-dot--ok' :''" aria-hidden="true"></span>{{ subtitle }}
            </div>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <button v-if="turns.length" type="button" class="studio-btn studio-btn--ghost studio-btn--sm" :aria-label="t('canvasChat.clear')" @click="onClear"><Icon name="trash" size="xs" aria-hidden="true" /><span class="hidden sm:inline">{{ t('canvasChat.clear') }}</span></button>
        </div>
      </header>
      <div v-if="initError" class="shrink-0 border-b border-[var(--st-warn-border)] bg-[var(--st-warn-soft)] px-4 py-1.5 text-[11px] text-[var(--st-warn)]">
        {{ initError }}
        <button type="button" class="ml-1 underline" @click="initChatDraw">{{ t('imageStudio.retry') }}</button>
      </div>

      <!-- 首页居中标题区(无轮次时显示) -->
      <StudioPolloHeroHeader
        v-if="isHeroEmpty"
        icon="sparkles"
        :title="t('canvas.pollo.imageHeroTitle')"
        :subtitle="t('canvas.pollo.imageHeroSubtitle')"
      />

      <!-- 消息流(加载中或已有轮次时显示) -->
      <div v-if="!isHeroEmpty" ref="scroller" class="relative min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-6 pt-4 sm:px-6" aria-live="polite" @scroll="onScroll">
        <div class="mx-auto flex w-full max-w-[52rem] flex-col gap-5">
          <div v-if="!loaded" class="flex justify-center py-16">
            <span class="inline-block h-6 w-6 animate-spin rounded-full border-2 border-[var(--st-border)] border-t-[var(--st-accent)]" :aria-label="t('canvasChat.loading')"></span>
          </div>
          <div v-else-if="hasOlder" class="flex justify-center">
            <button
              type="button"
              :disabled="loadingOlder"
              class="rounded-full border border-[var(--st-border)] bg-[var(--st-panel)] px-3.5 py-1 text-xs font-semibold text-[var(--st-muted)] transition-colors hover:border-[var(--st-border-strong)] hover:text-[var(--st-text)] disabled:opacity-50"
              @click="onLoadOlder"
            >{{ t('canvasChat.loadOlder', { shown: turns.length }) }}</button>
          </div>

          <template v-for="(turn, ti) in turns" :key="turn.id">
            <!-- 日期分隔 -->
            <div v-if="ti === 0 || dayKey(turns[ti - 1].ts) !== dayKey(turn.ts)" class="flex items-center gap-3 text-[11px] text-[var(--st-muted)]" role="separator">
              <span class="h-px flex-1 bg-[var(--st-border)]"></span>
              <span>{{ dayLabel(t, locale, turn.ts) }}</span>
              <span class="h-px flex-1 bg-[var(--st-border)]"></span>
            </div>

            <!-- 用户消息 -->
            <div class="group/u flex flex-col items-end">
              <div class="mb-1 flex min-h-7 flex-row-reverse items-center gap-1.5">
                <span class="night-user-avatar flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--st-accent)] text-[var(--st-accent-on)]" aria-hidden="true"><Icon name="user" size="xs" /></span>
                <div :class="msgActions">
                  <button type="button" :class="msgActBtn" :aria-label="t('canvasChat.copyPrompt')" :title="t('canvasChat.copyPrompt')" @click="copyPrompt(turn)"><Icon name="copy" size="xs" /></button>
                  <button type="button" :class="msgActBtn" :aria-label="t('canvasChat.fillPrompt')" :title="t('canvasChat.fillPrompt')" @click="composer?.setText(turn.prompt)"><Icon name="edit" size="xs" /></button>
                  <button type="button" :class="msgActBtn" data-testid="image-save-prompt" :aria-label="t('canvas.saveAsPrompt')" :title="t('canvas.saveAsPrompt')" @click="quickSavePrompt(turn.prompt, t('canvas.kindImage'))"><Icon name="bookmark" size="xs" /></button>
                </div>
                <span v-if="turn.origin" class="rounded-full bg-[var(--st-surface)] px-2 py-px text-[10px] text-[var(--st-muted)]">{{ turn.origin ==='redraw' ? t('canvasChat.redrawTag') : t('canvasChat.variantTag') }}</span>
              </div>
              <div class="night-user-bubble max-w-[min(100%,38rem)] rounded-[18px] rounded-tr-md bg-[var(--st-accent)] px-3.5 py-2.5 text-sm leading-[1.75] text-white shadow-none">
                <p class="m-0 whitespace-pre-wrap [overflow-wrap:anywhere]">{{ turn.prompt }}</p>
                <details v-if="turn.polished" class="mt-1.5 text-xs opacity-90">
                  <summary class="cursor-pointer select-none">✨ {{ t('canvasChat.polishedPrompt') }}</summary>
                  <div class="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">{{ turn.polished }}</div>
                </details>
              </div>
              <div v-if="turn.refs.length" class="ml-auto mt-2 flex max-w-[min(100%,20rem)] flex-wrap justify-end gap-2">
                <button
                  v-for="(r, i) in turn.refs"
                  :key="i"
                  type="button"
                  class="h-20 w-20 cursor-zoom-in overflow-hidden rounded-xl border border-[var(--st-border)] bg-[var(--st-panel)] shadow-sm transition hover:-translate-y-px hover:border-[var(--st-border-strong)] sm:h-[5.75rem] sm:w-[5.75rem]"
                  :aria-label="t('canvasChat.refN', { n: i + 1 })"
                  @click="previewSingle(blobUrl(r), t('canvasChat.refN', { n: i + 1 }))"
                ><img :src="blobUrl(r)" class="h-full w-full object-cover" :alt="t('canvasChat.refN', { n: i + 1 })" /></button>
              </div>
            </div>

            <!-- AI 回复 -->
            <div class="group/a flex flex-col items-start">
              <div class="mb-1 flex min-h-7 items-center gap-1.5">
                <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-text-soft)]" aria-hidden="true"><Icon name="sparkles" size="xs" /></span>
                <span v-if="turn.status ==='running'" class="text-[11px] text-[var(--st-muted)]">{{ t('canvasChat.generatingN', { done: doneCount(turn), total: turn.images.length }) }} · {{ t('imageStudio.elapsed', { n: elapsedOf(turn) }) }}</span>
                <span v-else-if="turn.status ==='cancelled'" class="text-[11px] text-[var(--st-warn)]">{{ t('canvasChat.stopped') }}</span>
                <span v-else-if="turn.ms" class="text-[11px] tabular-nums text-[var(--st-muted)]">{{ t('canvasChat.tookSeconds', { n: (turn.ms / 1000).toFixed(1) }) }}</span>
                <span v-if="turn.status !=='running' && turnBilledCost(turn)" class="rounded-full border border-[var(--st-border)] bg-[var(--st-surface)] px-2 py-0.5 text-[11px] font-medium tabular-nums text-[var(--st-text-soft)]">{{ t('canvasChat.billedCost', { cost: turnBilledCost(turn) }) }}</span>
                <div v-if="turn.status !=='running'" :class="msgActions">
                  <button
                    v-if="failedCount(turn) > 1"
                    type="button"
                    class="inline-flex h-7 items-center gap-1 rounded-full border border-[var(--st-danger-border)] bg-[var(--st-danger-soft)] px-2.5 text-[11px] font-semibold text-[var(--st-danger)] transition-colors hover:border-[var(--st-danger)] disabled:opacity-40"
                    data-testid="image-retry-failed-all"
                    :disabled="busy"
                    @click="retryFailedTurn(turn)"
                  ><Icon name="refresh" size="xs" aria-hidden="true" /><span>{{ t('canvasChat.retryAllFailed', { n: failedCount(turn) }) }}</span></button>
                  <button type="button" :class="msgActBtn" :disabled="busy" :aria-label="t('canvasChat.redraw')" :title="t('canvasChat.redraw')" @click="redrawTurn(turn)"><Icon name="refresh" size="xs" /></button>
                  <button type="button" :class="msgActBtn" :disabled="busy" :aria-label="t('canvasChat.variant')" :title="t('canvasChat.variant')" @click="variantOf(turn)"><Icon name="plus" size="xs" /></button>
                  <button type="button" :class="[msgActBtn,'hover:!border-[var(--st-danger-border)] hover:!text-[var(--st-danger)]']" :aria-label="t('canvasChat.deleteTurn')" :title="t('canvasChat.deleteTurn')" @click="deleteTurn(turn.id)"><Icon name="trash" size="xs" /></button>
                </div>
              </div>

              <div
                class="grid gap-2.5"
                :class="turn.images.length > 1 ?'w-[min(100%,36rem)] grid-cols-1 min-[480px]:grid-cols-2' :''"
                :style="turn.images.length > 1 ? undefined : { width: singleImageWidth(turn.ratio) }"
              >
                <figure v-for="(img, idx) in turn.images" :key="img.id" class="m-0 min-w-0">
                  <!-- 完成 -->
                  <div v-if="img.status ==='done' && img.blob" class="group/img relative overflow-hidden rounded-2xl border border-[var(--st-border)] bg-[var(--st-panel-soft)] shadow-[var(--st-shadow)] transition-all duration-200 hover:border-[var(--st-accent-border)]">
                    <button type="button" class="block w-full cursor-zoom-in overflow-hidden" :aria-label="t('canvasChat.preview')" @click="openGallery(turn, img)">
                      <img :src="blobUrl(img.blob)" class="block select-none object-contain transition-transform duration-300 group-hover/img:scale-[1.015]" :class="turn.images.length === 1 ? 'mx-auto h-auto max-h-[min(22rem,44vh)] w-full' : 'h-auto w-full'" :alt="turn.prompt.slice(0, 60)" loading="lazy" />
                    </button>
                    <span v-if="img.kind ==='variant'" class="absolute left-2.5 top-2.5 rounded-full border border-white/20 bg-indigo-500/80 px-2.5 py-0.5 text-[10px] font-semibold text-white backdrop-blur-md">{{ t('canvasChat.variantTag') }}</span>
                    <span v-if="img.starred" class="pointer-events-none absolute right-2.5 top-2.5 flex h-6 w-6 items-center justify-center rounded-full bg-amber-400/90 text-slate-950 shadow" aria-hidden="true"><Icon name="star" size="xs" /></span>
                    <!-- 悬浮操作 -->
                    <div class="absolute inset-x-0 bottom-0 flex items-end justify-end gap-1.5 bg-gradient-to-t from-slate-950/75 via-slate-950/25 to-transparent p-2.5 transition-opacity sm:pointer-events-none sm:opacity-0 sm:group-hover/img:pointer-events-auto sm:group-hover/img:opacity-100 sm:group-focus-within/img:pointer-events-auto sm:group-focus-within/img:opacity-100">
                      <button type="button" :class="[overlayBtn, img.starred ? '!bg-amber-400/90 !text-slate-950 !border-amber-200' : '']" :aria-pressed="Boolean(img.starred)" :aria-label="t(img.starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')" :title="t(img.starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')" @click="toggleChatImageStar(turn.id, img.id)"><Icon name="star" size="xs" /></button>
                      <button type="button" :class="overlayBtn" :aria-label="t('canvas.sendToVideoFrame')" :title="t('canvas.sendToVideoFrame')" @click="sendToVideo(turn, img)"><Icon name="play" size="xs" /></button>
                      <button type="button" :class="overlayBtn" :disabled="draftRefs.length >= MAX_REFS" :aria-label="t('canvasChat.useAsRef')" :title="t('canvasChat.useAsRef')" @click="addImageAsRef(img)"><Icon name="link" size="xs" /></button>
                      <button type="button" :class="overlayBtn" :disabled="busy" :aria-label="t('canvasChat.redraw')" :title="t('canvasChat.redraw')" @click="redrawTurn(turn)"><Icon name="refresh" size="xs" /></button>
                      <button type="button" :class="overlayBtn" data-testid="image-copy-btn" :aria-label="t('canvasChat.copyImage')" :title="t('canvasChat.copyImage')" @click="copyImageToClipboard(img.blob)"><Icon name="copy" size="xs" /></button>
                      <button type="button" :class="overlayBtn" :aria-label="t('imageStudio.download')" :title="t('imageStudio.download')" @click="downloadImage(turn, img)"><Icon name="download" size="xs" /></button>
                    </div>
                  </div>
                  <!-- 失败 -->
                  <div
                    v-else-if="img.status ==='failed'"
                    class="flex flex-col items-center justify-center gap-1.5 rounded-2xl border border-dashed border-[var(--st-danger-border)] bg-[var(--st-danger-soft)] p-3 text-center"
                    :style="{ aspectRatio: aspectOf(turn.ratio), minHeight:'8rem' }"
                  >
                    <Icon name="xCircle" size="md" class="text-[var(--st-danger)]" />
                    <span class="text-xs font-medium text-[var(--st-danger)]">{{ t('canvasChat.imageFailed') }}</span>
                    <span class="line-clamp-4 max-w-full select-text break-all text-[11px] text-[var(--st-danger)]/85">{{ img.error || t('imageStudio.generateFailed') }}</span>
                    <button type="button" :disabled="busy" class="mt-0.5 rounded-full border border-[var(--st-danger-border)] bg-[var(--st-panel)] px-3 py-0.5 text-[11px] text-[var(--st-danger)] hover:border-[var(--st-danger)] disabled:opacity-50" @click="retryImage(turn, img)">{{ t('imageStudio.retry') }}</button>
                  </div>
                  <!-- 生成中:极光骨架屏 -->
                  <div
                    v-else
                    class="chat-skeleton relative flex flex-col items-center justify-center gap-2.5 overflow-hidden rounded-2xl border border-[var(--st-accent-border)]/45"
                    :style="{ aspectRatio: aspectOf(turn.ratio), minHeight:'9rem' }"
                  >
                    <span class="chat-aurora-orb" aria-hidden="true"></span>
                    <span class="relative z-[1] text-[13px] font-medium text-[var(--st-text)]">{{ t('imageStudio.generating') }}</span>
                    <small class="relative z-[1] text-[11px] text-[var(--st-muted)]">{{ turn.images.length > 1 ? t('canvasChat.imageN', { n: idx + 1 }) : t('imageStudio.elapsed', { n: elapsedOf(turn) }) }}</small>
                  </div>
                  <!-- 参数小字 -->
                  <figcaption class="mt-1.5 truncate px-1 text-[11px] text-[var(--st-muted)]" :title="caption(turn, img)">{{ caption(turn, img) }}</figcaption>
                </figure>
              </div>
            </div>
          </template>

          <div v-if="polishing" class="flex items-center gap-2 text-xs text-[var(--st-muted)]">
            <span class="flex h-7 w-7 items-center justify-center rounded-full border border-[var(--st-border)] bg-[var(--st-panel)]"><span class="inline-block h-3 w-3 animate-spin rounded-full border-2 border-[var(--st-border-strong)] border-t-gray-600"></span></span>
            {{ t('canvas.aiPrompting') }}
          </div>
        </div>
      </div>

      <!-- 回到最新 -->
      <button
        v-if="!atBottom && turns.length"
        type="button"
        class="absolute left-1/2 z-30 flex h-10 w-10 -translate-x-1/2 items-center justify-center rounded-full border border-[var(--st-border)] bg-[var(--st-panel)]/95 text-[var(--st-text-soft)] shadow-lg backdrop-blur hover:text-[var(--st-text)]"
        :style="{ bottom: `${composerHeight + 12}px` }"
        :aria-label="t('canvasChat.scrollLatest')"
        :title="t('canvasChat.scrollLatest')"
        @click="scrollToBottom(true)"
      ><Icon name="arrowDown" size="sm" /></button>

      <!-- 输入区 -->
      <div ref="composerWrap" class="relative z-30 shrink-0 px-3 pb-2 pt-1 sm:px-4">
        <div v-if="!isHeroEmpty" class="pointer-events-none absolute inset-x-0 -top-6 h-6 bg-gradient-to-t from-[var(--st-bg)]/90 to-transparent" aria-hidden="true"></div>
        <ChatDrawComposer ref="composer" @preview="url => previewSingle(url, t('canvasChat.refPreview'))" />
      </div>

      <!-- Pollo 快捷胶囊与胶片灵感卡片(无轮次时显示在输入舱下方) -->
      <StudioPolloShowcase v-if="isHeroEmpty" kind="image" class="pb-4" @pick="applyExample" />
    </main>

    <ChatDrawLightbox v-model:index="lightIndex" :items="lightItems" @close="lightIndex = -1" @copy="onLightCopy" @download="onLightDownload" @to-video="onLightToVideo" @toggle-star="onLightToggleStar" />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import StudioPolloHeroHeader from './StudioPolloHeroHeader.vue'
import StudioPolloShowcase from './StudioPolloShowcase.vue'
import ChatDrawHistory from './chatdraw/ChatDrawHistory.vue'
import ChatDrawComposer from './chatdraw/ChatDrawComposer.vue'
import ChatDrawLightbox from './chatdraw/ChatDrawLightbox.vue'
import { aspectOf, dayKey, dayLabel, qualityLabelOf, singleImageWidth, type LightboxItem } from './chatdraw/format'
import { useAppStore } from '@/stores/app'
import {
  MAX_REFS,
  turns, draftText, draftRefs, polishEnabled, polishing, loaded, hasOlder, loadingOlder, busy, initError,
  sessions, activeSessionId, activeSession, sessionNotices, runningSessionIds, totalImages,
  initChatDraw, loadOlderTurns, newSession, selectSession, renameSession, deleteSession, clearAllSessions,
  addImageAsRef, redrawTurn, variantOf, retryImage, retryFailedTurn, deleteTurn, clearConversation, toggleChatImageStar,
  downloadImage, copyImageToClipboard, blobUrl, elapsedOf, formatUsdAmount, listChatAssetTurns, chatAssetRevision,
  type ChatImage, type ChatTurn
} from '@/composables/useChatDrawEngine'
import { initAIOptions } from '@/composables/useAIPrompt'
import { quickSavePrompt, studioTheme } from '@/composables/useInfiniteCanvas'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { studioPreferences } from '@/composables/useStudioPreferences'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { registerStudioTopbar } from '@/composables/useStudioTopbar'
import './studio-shell.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { sendImageToVideo } = useStudioPromptHandoff()

const msgActions = 'flex items-center gap-1 transition-opacity sm:pointer-events-none sm:opacity-0 sm:group-hover/u:pointer-events-auto sm:group-hover/u:opacity-100 sm:group-hover/a:pointer-events-auto sm:group-hover/a:opacity-100 sm:focus-within:pointer-events-auto sm:focus-within:opacity-100'
const msgActBtn = 'flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--st-border)] bg-[var(--st-panel)] text-[var(--st-muted)] transition-colors hover:border-[var(--st-border-strong)] hover:text-[var(--st-text)] disabled:cursor-not-allowed disabled:opacity-40'
const overlayBtn = 'flex h-8 w-8 items-center justify-center rounded-full border border-white/20 bg-slate-950/65 text-white backdrop-blur-md shadow transition-all hover:bg-slate-900/90 hover:scale-105 disabled:cursor-not-allowed disabled:opacity-50'

const composer = ref<InstanceType<typeof ChatDrawComposer> | null>(null)
const scroller = ref<HTMLElement | null>(null)
const composerWrap = ref<HTMLElement | null>(null)
const composerHeight = ref(160)
const atBottom = ref(true)
const drawerOpen = ref(false)

// ===== 历史栏 =====
const LS_COLLAPSED = 'pollo_image_rail_open'
const storedCollapsedPref = localStorage.getItem(LS_COLLAPSED)
const collapsed = ref(storedCollapsedPref === null ? !studioPreferences.autoOpenHistory : storedCollapsedPref !== '1')
function setCollapsed(v: boolean) {
  collapsed.value = v
  try { localStorage.setItem(LS_COLLAPSED, v ? '0' : '1') } catch { /* Ignore storage failures */ }
}
const isCompactRail = () => typeof window !== 'undefined' && window.matchMedia('(max-width: 1023px)').matches
function toggleImageHistory() {
  if (isCompactRail()) drawerOpen.value = !drawerOpen.value
  else setCollapsed(!collapsed.value)
}
const savedSessionCount = computed(() => sessions.value.filter(s => s.turnCount > 0).length)
const isHeroEmpty = computed(() => loaded.value && !turns.value.length && !polishing.value)
const sessionThumbs = ref<Record<string, string>>({})
const sessionPromptIndex = ref<Record<string, string>>({})
let previewLoadSeq = 0
async function refreshSessionPreviews() {
  const seq = ++previewLoadSeq
  const allTurns = await listChatAssetTurns().catch(() => [] as ChatTurn[])
  if (seq !== previewLoadSeq) return
  const nextThumbs: Record<string, string> = {}
  const nextPrompts: Record<string, string[]> = {}
  const sorted = [...allTurns].sort((a, b) => b.ts - a.ts)
  for (const turn of sorted) {
    if (!turn.sessionId) continue
    if (turn.prompt) {
      if (!nextPrompts[turn.sessionId]) nextPrompts[turn.sessionId] = []
      nextPrompts[turn.sessionId].push(turn.prompt)
    }
    if (!nextThumbs[turn.sessionId]) {
      const done = turn.images.find(img => img.status === 'done' && img.blob)
      if (done?.blob) nextThumbs[turn.sessionId] = blobUrl(done.blob)
    }
  }
  sessionThumbs.value = nextThumbs
  sessionPromptIndex.value = Object.fromEntries(
    Object.entries(nextPrompts).map(([sid, list]) => [sid, list.join(' ')])
  )
}
watch([chatAssetRevision, () => sessions.value.length], () => { void refreshSessionPreviews() })
const historyProps = computed(() => ({
  sessions: sessions.value,
  activeId: activeSessionId.value,
  running: runningSessionIds.value,
  notices: sessionNotices.value,
  totalImages: totalImages.value,
  thumbs: sessionThumbs.value,
  promptIndex: sessionPromptIndex.value
}))
async function onSelect(id: string) {
  await selectSession(id)
  scrollToBottom(true)
}
function onNewChat() {
  newSession()
  composer.value?.focus()
}
async function onDeleteSession(id: string) {
  const s = sessions.value.find(x => x.id === id)
  if (s?.turnCount && !(await confirmStudio({ message: t('canvasChat.deleteSessionConfirm', { title: s.title || t('canvasChat.untitled') }), danger: true }))) return
  await deleteSession(id)
  single.value = null
  lightIndex.value = -1
}
async function onClearAll() {
  if (!(await confirmStudio({ message: t('canvasChat.clearAllConfirm'), danger: true }))) return
  await clearAllSessions()
  single.value = null
  lightIndex.value = -1
}
const historyHandlers = {
  create: onNewChat,
  select: onSelect,
  rename: renameSession,
  delete: onDeleteSession,
  clear: onClearAll
}
// 抽屉内选择/新建后自动收起
const drawerHandlers = {
  ...historyHandlers,
  create: () => { drawerOpen.value = false; onNewChat() },
  select: (id: string) => { drawerOpen.value = false; void onSelect(id) },
  clear: async () => { await onClearAll(); drawerOpen.value = false }
}

// ===== 顶栏 =====
async function applyExample(prompt: string) {
  if (draftText.value.trim() && draftText.value !== prompt && !(await confirmStudio({ message: t('canvas.replaceDraftConfirm', { destination: t('canvas.tabChat') }) }))) return
  composer.value?.setText(prompt)
}
const subtitle = computed(() => {
  if (!loaded.value) return t('canvasChat.loading')
  if (polishing.value) return t('canvas.aiPrompting')
  const run = turns.value.find(x => x.status === 'running')
  if (run) return t('canvasChat.statusRunning', { n: elapsedOf(run) })
  return turns.value.length ? t('canvasChat.statusTurns', { n: activeSession.value?.turnCount ?? turns.value.length }) : t('canvasChat.statusReady')
})
/** 状态点:仅在真实加载完成后显示,生成中用中性色 */
const statusTone = computed<'ok' | 'busy' | ''>(() => {
  if (!loaded.value) return ''
  if (polishing.value || turns.value.some(x => x.status === 'running')) return 'busy'
  return 'ok'
})
async function onClear() {
  if (!(await confirmStudio({ message: t('canvasChat.clearConfirm'), danger: true }))) return
  await clearConversation()
  single.value = null
  lightIndex.value = -1
}
function sendToVideo(turn: ChatTurn, img: ChatImage) {
  if (!img.blob) return
  void sendImageToVideo(img.blob, turn.polished || turn.prompt)
}

// ===== 消息 =====
function doneCount(turn: ChatTurn): number {
  return turn.images.filter(i => i.status === 'done').length
}
function failedCount(turn: ChatTurn): number {
  return turn.images.filter(i => i.status === 'failed').length
}
function turnBilledCost(turn: ChatTurn): string {
  if (typeof turn.unitPrice !== 'number' || !Number.isFinite(turn.unitPrice)) return ''
  const completed = doneCount(turn)
  if (completed <= 0) return ''
  return formatUsdAmount(turn.unitPrice * completed)
}
/** 参数小字:模型 · 清晰度 · 尺寸(· 单张实付价格) */
function caption(turn: ChatTurn, img: ChatImage): string {
  const size = img.actualSize || (turn.size !== 'auto' ? turn.size : turn.ratio)
  const unit = img.status === 'done' && typeof turn.unitPrice === 'number' ? formatUsdAmount(turn.unitPrice) : ''
  return [turn.model, qualityLabelOf(t, turn.quality), size, unit].filter(Boolean).join(' · ')
}
async function copyPrompt(turn: ChatTurn) {
  try {
    await navigator.clipboard.writeText(turn.polished || turn.prompt)
    appStore.showSuccess(t('canvasChat.copied'))
  } catch {
    appStore.showError(t('canvasChat.copyFailed'))
  }
}

// ===== 灯箱 =====
interface GalleryEntry { turn: ChatTurn; img: ChatImage }
const lightIndex = ref(-1)
const single = ref<LightboxItem | null>(null)
const gallery = computed<GalleryEntry[]>(() =>
  turns.value.flatMap(turn => turn.images.filter(img => img.status === 'done' && img.blob).map(img => ({ turn, img })))
)
const lightItems = computed<LightboxItem[]>(() => single.value
  ? [single.value]
  : gallery.value.map(g => ({
      url: blobUrl(g.img.blob),
      caption: `${g.turn.prompt.slice(0, 80)} — ${caption(g.turn, g.img)}`,
      downloadable: true,
      beforeUrl: g.turn.refs[0] ? blobUrl(g.turn.refs[0]) : undefined,
      beforeLabel: g.turn.refs[0] ? t('canvasChat.compareBefore') : undefined,
      starred: Boolean(g.img.starred),
      starrable: true
    }))
)
function openGallery(turn: ChatTurn, img: ChatImage) {
  single.value = null
  lightIndex.value = gallery.value.findIndex(g => g.img.id === img.id && g.turn.id === turn.id)
}
function previewSingle(url: string, cap: string) {
  single.value = { url, caption: cap }
  lightIndex.value = 0
}
function onLightCopy(i: number) {
  const g = gallery.value[i]
  if (g && !single.value && g.img.blob) void copyImageToClipboard(g.img.blob)
}
function onLightDownload(i: number) {
  const g = gallery.value[i]
  if (g && !single.value) downloadImage(g.turn, g.img)
}
function onLightToVideo(i: number) {
  const g = gallery.value[i]
  if (!g || single.value || !g.img.blob) return
  lightIndex.value = -1
  void sendImageToVideo(g.img.blob, g.turn.polished || g.turn.prompt)
}
function onLightToggleStar(i: number) {
  const g = gallery.value[i]
  if (!g || single.value) return
  void toggleChatImageStar(g.turn.id, g.img.id)
}
watch(lightIndex, v => { if (v < 0) single.value = null })
// 会话切换时关闭灯箱,避免指向别的会话的图片
watch(activeSessionId, () => { lightIndex.value = -1 })

// ===== 滚动 =====
const STICK_PX = 160
function onScroll() {
  const el = scroller.value
  if (!el) return
  atBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight <= STICK_PX
}
async function onLoadOlder() {
  const el = scroller.value
  const prevHeight = el?.scrollHeight ?? 0
  const prevTop = el?.scrollTop ?? 0
  const ok = await loadOlderTurns()
  if (ok && el) {
    await nextTick()
    el.scrollTop = Math.max(0, el.scrollHeight - prevHeight + prevTop)
  }
}
function scrollToBottom(force = false) {
  if (!force && !atBottom.value) return
  void nextTick(() => {
    const el = scroller.value
    if (!el) return
    el.scrollTop = el.scrollHeight
    atBottom.value = true
  })
}
// 新轮次/新图完成/润色开始时,若用户停在底部则跟随
watch(
  () => [turns.value.length, turns.value.at(-1)?.images.map(i => i.status).join(',') ?? '', polishing.value],
  () => scrollToBottom()
)
// 自己发出的新一轮总是滚到底
watch(() => turns.value.length, (n, o) => { if (n > o) scrollToBottom(true) })
watch(activeSessionId, () => scrollToBottom(true))
watch(loaded, v => { if (v) scrollToBottom(true) })

let ro: ResizeObserver | null = null
let unregisterTopbar: (() => void) | undefined
onMounted(async () => {
  unregisterTopbar = registerStudioTopbar('chat', {
    historyOpen: () => (isCompactRail() ? drawerOpen.value : !collapsed.value),
    historyCount: () => savedSessionCount.value,
    toggleHistory: toggleImageHistory,
    newCreation: onNewChat
  })
  if (typeof ResizeObserver !== 'undefined') {
    ro = new ResizeObserver(() => { composerHeight.value = composerWrap.value?.offsetHeight ?? 160 })
    if (composerWrap.value) ro.observe(composerWrap.value)
  }
  await initChatDraw()
  if (polishEnabled.value) void initAIOptions()
  void refreshSessionPreviews()
  scrollToBottom(true)
})
onBeforeUnmount(() => { unregisterTopbar?.(); ro?.disconnect() })
</script>

<style>
/* Cyber Neon shimmer skeleton for generating image frames */
.chat-skeleton {
  background:
    linear-gradient(
      115deg,
      var(--st-panel-soft) 18%,
      rgba(167, 139, 250, 0.14) 38%,
      rgba(59, 130, 246, 0.22) 50%,
      rgba(168, 85, 247, 0.16) 62%,
      var(--st-panel-soft) 82%
    );
  background-size: 240% 100%;
  animation: chat-shimmer 2.1s ease-in-out infinite;
}
.chat-aurora-orb {
  position: relative;
  display: inline-block;
  width: 38px;
  height: 38px;
  border-radius: 9999px;
  background: var(--st-pill-gradient, rgba(167, 139, 250, 0.14));
  box-shadow: none;
}
.chat-aurora-orb::before {
  content: '';
  position: absolute;
  inset: -2px;
  border-radius: 9999px;
  border: 2px solid transparent;
  border-top-color: var(--st-accent, #a78bfa);
  border-right-color: #3b82f6;
  border-bottom-color: #a855f7;
  animation: chat-orb-spin 1.15s linear infinite;
}
@keyframes chat-shimmer {
  0% { background-position: 200% 0; }
  100% { background-position: -200% 0; }
}
@keyframes chat-orb-spin {
  to { transform: rotate(360deg); }
}
@media (prefers-reduced-motion: reduce) {
  .chat-skeleton,
  .chat-aurora-orb::before { animation: none; }
}
</style>
