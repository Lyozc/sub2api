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
            <div class="mt-0.5 flex items-center gap-1.5 text-xs leading-4 text-[var(--st-muted)]" :class="{ 'max-sm:hidden': statusTone === 'ok' }">
              <span v-if="statusTone" class="studio-dot" :class="statusTone ==='ok' ?'studio-dot--ok' :''" aria-hidden="true"></span>{{ subtitle }}
            </div>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-1.5">
          <div
            v-if="turns.length"
            class="inline-flex items-center rounded-lg border border-[var(--st-border)] bg-[var(--st-surface)] p-0.5"
            role="group"
            :aria-label="t('canvasChat.viewMode')"
          >
            <button
              v-for="mode in VIEW_MODES"
              :key="mode"
              type="button"
              :data-testid="`image-view-${mode}`"
              :aria-pressed="viewMode === mode"
              class="inline-flex h-[34px] items-center gap-1.5 rounded-md px-2.5 text-xs font-semibold transition-colors sm:px-3"
              :class="viewMode === mode ? 'bg-[var(--st-panel)] text-[var(--st-text)] shadow-sm' : 'text-[var(--st-muted)] hover:text-[var(--st-text)]'"
              @click="setViewMode(mode)"
            >
              <Icon :name="mode === 'stream' ? 'menu' : 'grid'" size="xs" aria-hidden="true" />
              <span>{{ t(mode === 'stream' ? 'canvasChat.viewStream' : 'canvasChat.viewGallery') }}</span>
            </button>
          </div>
          <button v-if="viewMode === 'gallery'" type="button" class="studio-icon-btn" :aria-expanded="!composerCollapsed" :aria-label="toggleLabel" :title="toggleLabel" @click="composerCollapsed = !composerCollapsed">
            <Icon :name="composerCollapsed ? 'chevronUp' : 'chevronDown'" size="sm" aria-hidden="true" />
          </button>
          <StudioActionMenu v-if="turns.length">
            <button type="button" class="danger" @click="onClear"><Icon name="trash" size="sm" />{{ t('canvasChat.clear') }}</button>
          </StudioActionMenu>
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

      <!-- 结果区(加载中或已有轮次时显示):生成流 / 画廊 -->
      <div v-if="!isHeroEmpty" ref="scroller" class="relative min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-6 pt-4 sm:px-6" aria-live="polite" @scroll="onScroll">
        <div ref="results" class="mx-auto flex w-full max-w-[72rem] flex-col gap-4">
          <div v-if="!loaded" class="flex justify-center py-16">
            <span class="inline-block h-6 w-6 animate-spin rounded-full border-2 border-[var(--st-border)] border-t-[var(--st-accent)]" :aria-label="t('canvasChat.loading')"></span>
          </div>

          <!-- 生成流:每一轮一整块,上方提示词与参数,下方横向排列结果 -->
          <template v-else-if="viewMode === 'stream'">
            <div v-if="hasOlder" class="flex justify-center">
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

              <article class="night-turn rounded-2xl border border-[var(--st-border)] bg-[var(--st-panel)] p-3 sm:p-4" data-testid="image-turn">
                <div class="flex flex-col gap-2.5 sm:flex-row sm:items-start sm:gap-4">
                  <div class="min-w-0 flex-1">
                    <p class="m-0 line-clamp-3 whitespace-pre-wrap text-sm leading-6 text-[var(--st-text)] [overflow-wrap:anywhere]" :title="turn.prompt">{{ turn.prompt }}</p>
                    <details v-if="turn.polished" class="mt-1 text-xs text-[var(--st-text-soft)]">
                      <summary class="cursor-pointer select-none">✨ {{ t('canvasChat.polishedPrompt') }}</summary>
                      <div class="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">{{ turn.polished }}</div>
                    </details>
                    <div class="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-[11px] text-[var(--st-muted)]">
                      <span v-if="turn.origin" class="rounded-full bg-[var(--st-surface)] px-2 py-px text-[10px] font-medium text-[var(--st-text-soft)]">{{ turn.origin === 'redraw' ? t('canvasChat.redrawTag') : t('canvasChat.variantTag') }}</span>
                      <span class="tabular-nums">{{ turnMeta(turn) }}</span>
                      <span v-if="turn.status === 'running'" class="tabular-nums text-[var(--st-text-soft)]">{{ t('canvasChat.generatingN', { done: doneCount(turn), total: turn.images.length }) }} · {{ t('imageStudio.elapsed', { n: elapsedOf(turn) }) }}</span>
                      <span v-else-if="turn.status === 'cancelled'" class="text-[var(--st-warn)]">{{ t('canvasChat.stopped') }}</span>
                      <span v-else-if="turn.ms" class="tabular-nums">{{ t('canvasChat.tookSeconds', { n: (turn.ms / 1000).toFixed(1) }) }}</span>
                      <span v-if="turn.status !== 'running' && turnEstimatedCost(turn)" class="rounded-full border border-[var(--st-border)] bg-[var(--st-surface)] px-2 py-0.5 font-medium tabular-nums text-[var(--st-text-soft)]">{{ t('canvasChat.estimatedCostInline', { cost: turnEstimatedCost(turn) }) }}</span>
                      <span v-if="turn.refs.length" class="inline-flex items-center gap-1">
                        <span>{{ t('canvasChat.withRefs', { n: turn.refs.length }) }}</span>
                        <button
                          v-for="(r, i) in turn.refs"
                          :key="i"
                          type="button"
                          class="h-7 w-7 cursor-zoom-in overflow-hidden rounded-md border border-[var(--st-border)] bg-[var(--st-panel-soft)] transition hover:border-[var(--st-border-strong)]"
                          :aria-label="t('canvasChat.refN', { n: i + 1 })"
                          @click="previewSingle(blobUrl(r), t('canvasChat.refN', { n: i + 1 }))"
                        ><img :src="blobUrl(r)" class="h-full w-full object-cover" :alt="t('canvasChat.refN', { n: i + 1 })" /></button>
                      </span>
                    </div>
                  </div>
                  <div class="flex shrink-0 flex-wrap items-center gap-1">
                    <button type="button" :class="msgActBtn" :aria-label="t('canvasChat.fillPrompt')" :title="t('canvasChat.fillPrompt')" @click="composer?.setText(turn.prompt)"><Icon name="edit" size="xs" /></button>
                    <template v-if="turn.status !== 'running'">
                      <button
                        v-if="failedCount(turn) > 1"
                        type="button"
                        class="inline-flex h-7 items-center gap-1 rounded-full border border-[var(--st-danger-border)] bg-[var(--st-danger-soft)] px-2.5 text-[11px] font-semibold text-[var(--st-danger)] transition-colors hover:border-[var(--st-danger)] disabled:opacity-40"
                        data-testid="image-retry-failed-all"
                        :disabled="busy"
                        @click="requestRetry(turn)"
                      ><Icon name="refresh" size="xs" aria-hidden="true" /><span>{{ t('canvasChat.retryAllFailed', { n: failedCount(turn) }) }}</span></button>
                      <button type="button" class="studio-btn studio-btn--ghost min-h-9" :disabled="busy" @click="redrawTurn(turn)"><Icon name="refresh" size="xs" />{{ t('canvasChat.redraw') }}</button>
                    </template>
                    <StudioActionMenu>
                      <button type="button" @click="copyPrompt(turn)"><Icon name="copy" size="sm" />{{ t('canvasChat.copyPrompt') }}</button>
                      <button type="button" data-testid="image-save-prompt" @click="quickSavePrompt(turn.prompt, t('canvas.kindImage'))"><Icon name="bookmark" size="sm" />{{ t('canvas.saveAsPrompt') }}</button>
                      <template v-if="turn.status !== 'running'">
                        <button type="button" :disabled="busy" @click="variantOf(turn)"><Icon name="plus" size="sm" />{{ t('canvasChat.variant') }}</button>
                        <button type="button" class="danger" @click="confirmDeleteTurn(turn.id)"><Icon name="trash" size="sm" />{{ t('canvasChat.deleteTurn') }}</button>
                      </template>
                    </StudioActionMenu>
                  </div>
                </div>

                <div
                  class="mt-3 grid gap-2.5"
                  :class="streamGridClass(turn.images.length)"
                  :style="{ width: turn.images.length > 1 ? streamGridWidth(turn.ratio, turn.images.length) : streamSingleWidth(turn.ratio) }"
                >
                  <figure v-for="(img, idx) in turn.images" :key="img.id" class="m-0 min-w-0">
                    <!-- 完成 -->
                    <div v-if="img.status === 'done' && img.blob" class="group/img relative overflow-hidden rounded-xl border border-[var(--st-border)] bg-[var(--st-panel-soft)] transition-colors duration-200 hover:border-[var(--st-accent-border)]">
                      <button type="button" class="image-thumbnail block w-full cursor-zoom-in overflow-hidden" :aria-pressed="touchSelection ? selectedId === img.id : undefined" :aria-label="thumbnailLabel(img, turn)" :title="caption(turn, img)" @click="selectOrPreview(turn, img)">
                        <img :src="blobUrl(img.blob)" class="block h-auto w-full select-none object-contain transition-transform duration-300 group-hover/img:scale-[1.015]" :class="turn.images.length === 1 ? 'max-h-[min(30rem,60vh)]' : ''" :alt="turn.prompt.slice(0, 60)" loading="lazy" />
                      </button>
                      <span v-if="img.kind === 'variant'" class="pointer-events-none absolute left-2.5 top-2.5 rounded-full border border-white/20 bg-indigo-500/80 px-2.5 py-0.5 text-[10px] font-semibold text-white backdrop-blur-md">{{ t('canvasChat.variantTag') }}</span>
                      <span v-if="img.starred" class="pointer-events-none absolute right-2.5 top-2.5 flex h-6 w-6 items-center justify-center rounded-full bg-amber-400/90 text-slate-950 shadow" aria-hidden="true"><Icon name="star" size="xs" /></span>
                      <ChatDrawImageActions
                        v-if="!touchSelection"
                        :starred="Boolean(img.starred)"
                        :refs-full="draftRefs.length >= MAX_REFS"
                        @continue="continueFrom(img)"
                        @star="toggleChatImageStar(turn.id, img.id)"
                        @video="sendToVideo(turn, img)"
                        @copy="copyImageToClipboard(img.blob)"
                        @download="downloadImage(turn, img)"
                      />
                    </div>
                    <!-- 失败 -->
                    <div
                      v-else-if="img.status === 'failed'"
                      class="flex flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-[var(--st-danger-border)] bg-[var(--st-danger-soft)] p-3 text-center"
                      :style="{ aspectRatio: aspectOf(turn.ratio), minHeight: '8rem' }"
                    >
                      <Icon name="xCircle" size="md" class="text-[var(--st-danger)]" />
                      <span class="text-xs font-medium text-[var(--st-danger)]">{{ t(imageDeliveryUnknown(img) ? 'canvasChat.deliveryUnknown' : 'canvasChat.imageFailed') }}</span>
                      <span class="line-clamp-4 max-w-full select-text break-words text-xs text-[var(--st-danger)]">{{ imageFailureMessage(img) }}</span>
                      <button v-if="img.receiptId && imageDeliveryUnknown(img)" type="button" :disabled="busy" class="min-h-9 rounded-full bg-[var(--st-panel)] px-3 text-xs font-medium text-[var(--st-text)] disabled:opacity-50" @click="recoverOriginalImage(turn, img)">{{ t('imageStudio.recoverOriginal') }}</button>
                      <button type="button" :disabled="busy" class="mt-0.5 min-h-9 rounded-full border border-[var(--st-danger-border)] bg-[var(--st-panel)] px-3 text-xs text-[var(--st-danger)] hover:border-[var(--st-danger)] disabled:opacity-50" @click="requestRetry(turn, img)">{{ t(imageDeliveryUnknown(img) ? 'imageStudio.generateAgain' : 'imageStudio.retry') }}</button>
                    </div>
                    <!-- 生成中:极光骨架屏 -->
                    <div
                      v-else
                      class="chat-skeleton relative flex flex-col items-center justify-center gap-2.5 overflow-hidden rounded-xl border border-[var(--st-accent-border)]/45"
                      :style="{ aspectRatio: aspectOf(turn.ratio), minHeight: '8rem' }"
                    >
                      <span class="chat-aurora-orb" aria-hidden="true"></span>
                      <span class="relative z-[1] text-[13px] font-medium text-[var(--st-text)]">{{ t('imageStudio.generating') }}</span>
                      <small class="relative z-[1] text-[11px] text-[var(--st-muted)]">{{ turn.images.length > 1 ? t('canvasChat.imageN', { n: idx + 1 }) : t('imageStudio.elapsed', { n: elapsedOf(turn) }) }}</small>
                    </div>
                    <figcaption v-if="img.status === 'done' && img.actualSize && img.actualSize !== turn.size" class="mt-1.5 text-xs tabular-nums text-[var(--st-muted)]">
                      {{ t('canvasChat.actualImageSize', { size: img.actualSize.replace('x', ' × ') }) }}
                    </figcaption>
                  </figure>
                </div>
              </article>
            </template>
          </template>

          <!-- 画廊:平铺当前会话已完成的图片,最新在前 -->
          <template v-else>
            <div v-if="!galleryNewestFirst.length" class="py-16 text-center text-sm text-[var(--st-muted)]">{{ t('canvasChat.galleryEmpty') }}</div>
            <div v-else class="columns-2 gap-3 sm:columns-3 xl:columns-4" data-testid="image-gallery">
              <figure
                v-for="g in galleryNewestFirst"
                :key="`${g.turn.id}:${g.img.id}`"
                class="group/img relative m-0 mb-3 break-inside-avoid overflow-hidden rounded-xl border border-[var(--st-border)] bg-[var(--st-panel-soft)] transition-colors duration-200 hover:border-[var(--st-accent-border)]"
              >
                <button type="button" class="image-thumbnail block w-full cursor-zoom-in overflow-hidden" :aria-pressed="touchSelection ? selectedId === g.img.id : undefined" :aria-label="thumbnailLabel(g.img, g.turn)" :title="`${g.turn.prompt.slice(0, 80)} — ${caption(g.turn, g.img)}`" @click="selectOrPreview(g.turn, g.img)">
                  <img :src="blobUrl(g.img.blob)" class="block h-auto w-full select-none object-contain transition-transform duration-300 group-hover/img:scale-[1.015]" :alt="g.turn.prompt.slice(0, 60)" loading="lazy" />
                </button>
                <span v-if="g.img.starred" class="pointer-events-none absolute right-2.5 top-2.5 flex h-6 w-6 items-center justify-center rounded-full bg-amber-400/90 text-slate-950 shadow" aria-hidden="true"><Icon name="star" size="xs" /></span>
                <ChatDrawImageActions
                  v-if="!touchSelection"
                  :starred="Boolean(g.img.starred)"
                  :refs-full="draftRefs.length >= MAX_REFS"
                  @continue="continueFrom(g.img)"
                  @star="toggleChatImageStar(g.turn.id, g.img.id)"
                  @video="sendToVideo(g.turn, g.img)"
                  @copy="g.img.blob && copyImageToClipboard(g.img.blob)"
                  @download="downloadImage(g.turn, g.img)"
                />
              </figure>
            </div>
            <div v-if="hasOlder" class="flex justify-center">
              <button
                type="button"
                :disabled="loadingOlder"
                class="rounded-full border border-[var(--st-border)] bg-[var(--st-panel)] px-3.5 py-1 text-xs font-semibold text-[var(--st-muted)] transition-colors hover:border-[var(--st-border-strong)] hover:text-[var(--st-text)] disabled:opacity-50"
                @click="onLoadOlder"
              >{{ t('canvasChat.loadOlder', { shown: turns.length }) }}</button>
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
        v-if="viewMode === 'stream' && !atBottom && turns.length"
        type="button"
        class="absolute left-1/2 z-30 flex h-10 w-10 -translate-x-1/2 items-center justify-center rounded-full border border-[var(--st-border)] bg-[var(--st-panel)]/95 text-[var(--st-text-soft)] shadow-lg backdrop-blur hover:text-[var(--st-text)]"
        :style="{ bottom: `${composerHeight + 12}px` }"
        :aria-label="t('canvasChat.scrollLatest')"
        :title="t('canvasChat.scrollLatest')"
        @click="scrollToBottom(true)"
      ><Icon name="arrowDown" size="sm" /></button>

      <!-- 输入区 -->
      <div ref="composerWrap" class="cloud-image-input relative z-30 shrink-0 px-3 pb-2 pt-1 sm:px-4">
        <div v-if="selectedImage" class="image-selection-bar" data-testid="selected-image-actions" @keydown.esc="selectedId = ''">
          <button type="button" class="studio-icon-btn" :aria-label="t('canvasChat.preview')" @click="openGallery(selectedImage.turn, selectedImage.img)">
            <img :src="blobUrl(selectedImage.img.blob)" alt="" class="h-full w-full rounded-md object-cover">
          </button>
          <button type="button" class="studio-btn studio-btn--accent-soft" :disabled="draftRefs.length >= MAX_REFS" @click="continueFrom(selectedImage.img)"><Icon name="edit" size="sm" />{{ t('canvasChat.continueEdit') }}</button>
          <button type="button" class="studio-btn studio-btn--quiet" :aria-label="t('canvas.sendToVideoFrame')" @click="sendToVideo(selectedImage.turn, selectedImage.img)"><Icon name="play" size="sm" /><span>{{ t('canvas.sendToVideoFrame') }}</span></button>
          <button type="button" class="studio-icon-btn" :aria-label="t(selectedImage.img.starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')" :aria-pressed="Boolean(selectedImage.img.starred)" @click="toggleChatImageStar(selectedImage.turn.id, selectedImage.img.id)"><Icon name="star" size="sm" /></button>
          <button type="button" class="studio-icon-btn" :aria-label="t('imageStudio.download')" @click="downloadImage(selectedImage.turn, selectedImage.img)"><Icon name="download" size="sm" /></button>
          <button type="button" class="studio-icon-btn" :aria-label="t('common.close')" @click="selectedId = ''"><Icon name="x" size="sm" /></button>
        </div>
        <ChatDrawComposer v-show="!composerCollapsed" ref="composer" @preview="url => previewSingle(url, t('canvasChat.refPreview'))">
          <StudioCloudTabs v-if="isHeroEmpty" />
        </ChatDrawComposer>
      </div>

      <!-- Pollo 快捷胶囊与胶片灵感卡片(无轮次时显示在输入舱下方) -->
      <StudioPolloShowcase v-if="isHeroEmpty" kind="image" class="pb-4" @pick="applyExample">
        <StudioCloudGallery v-if="cloud?.enabled.value && activeTab === 'chat'" mode="chat" />
      </StudioPolloShowcase>
    </main>

    <ChatDrawLightbox v-model:index="lightIndex" :items="lightItems" @close="lightIndex = -1" @copy="onLightCopy" @download="onLightDownload" @to-video="onLightToVideo" @toggle-star="onLightToggleStar" />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onActivated, onBeforeUnmount, onMounted, ref, toRaw, watch } from 'vue'
import { useMediaQuery, useResizeObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import StudioPolloHeroHeader from './StudioPolloHeroHeader.vue'
import StudioCloudTabs from './StudioCloudTabs.vue'
import StudioCloudGallery from './StudioCloudGallery.vue'
import { useCloud, useCloudStart } from './studioCloud'
import StudioPolloShowcase from './StudioPolloShowcase.vue'
import ChatDrawHistory from './chatdraw/ChatDrawHistory.vue'
import ChatDrawComposer from './chatdraw/ChatDrawComposer.vue'
import ChatDrawLightbox from './chatdraw/ChatDrawLightbox.vue'
import ChatDrawImageActions from './chatdraw/ChatDrawImageActions.vue'
import StudioActionMenu from './StudioActionMenu.vue'
import { aspectOf, dayKey, dayLabel, qualityLabelOf, streamGridClass, streamGridWidth, streamSingleWidth, type LightboxItem } from './chatdraw/format'
import { useAppStore } from '@/stores/app'
import {
  MAX_REFS,
  turns, draftText, draftRefs, polishEnabled, polishing, loaded, hasOlder, loadingOlder, busy, initError,
  sessions, activeSessionId, activeSession, sessionNotices, runningSessionIds, totalImages,
  initChatDraw, loadOlderTurns, newSession, selectSession, renameSession, deleteSession, clearAllSessions,
  addDraftRefs, redrawTurn, variantOf, retryImage, retryFailedTurn, deleteTurn, clearConversation, toggleChatImageStar,
  imageDeliveryUnknown, imageFailureMessage, recoverOriginalImage,
  downloadImage, copyImageToClipboard, blobUrl, elapsedOf, formatUsdAmount, listChatAssetTurns, chatAssetRevision,
  type ChatImage, type ChatTurn
} from '@/composables/useChatDrawEngine'
import { initAIOptions } from '@/composables/useAIPrompt'
import { activeTab, quickSavePrompt, studioTheme } from '@/composables/useInfiniteCanvas'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { studioPreferences } from '@/composables/useStudioPreferences'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { registerStudioTopbar } from '@/composables/useStudioTopbar'
import './studio-shell.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { sendImageToVideo } = useStudioPromptHandoff()

const msgActBtn = 'flex h-9 w-9 items-center justify-center rounded-lg border border-[var(--st-border)] text-[var(--st-muted)] hover:text-[var(--st-text)]'
const composerCollapsed = ref(false)
const toggleLabel = computed(() => t(composerCollapsed.value ? 'canvasChat.showComposer' : 'canvasChat.hideComposer'))
const touchSelection = useMediaQuery('(max-width: 767px), (hover: none)')
const selectedId = ref('')

// ===== 结果视图:生成流 / 画廊 =====
const VIEW_MODES = ['stream', 'gallery'] as const
type ViewMode = typeof VIEW_MODES[number]
const LS_VIEW_MODE = 'pollo_image_view_mode'
const viewMode = ref<ViewMode>(localStorage.getItem(LS_VIEW_MODE) === 'gallery' ? 'gallery' : 'stream')
function setViewMode(mode: ViewMode) {
  viewMode.value = mode
  try { localStorage.setItem(LS_VIEW_MODE, mode) } catch { /* Ignore storage failures */ }
}

const composer = ref<InstanceType<typeof ChatDrawComposer> | null>(null)
const scroller = ref<HTMLElement | null>(null)
const results = ref<HTMLElement | null>(null)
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
const cloud = useCloud()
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
async function confirmDeleteTurn(id: string) {
  if (await confirmStudio({ message: t('canvasChat.deleteTurnConfirm'), danger: true })) await deleteTurn(id)
}
function sendToVideo(turn: ChatTurn, img: ChatImage) {
  if (!img.blob) return
  void sendImageToVideo(img.blob, turn.polished || turn.prompt)
}
/** 基于此图继续改:把图片加入参考图并聚焦输入框,下一轮按参考图修改 */
async function continueFrom(img: ChatImage) {
  if (!img.blob || draftRefs.value.length >= MAX_REFS) return
  const added = await addDraftRefs([toRaw(img.blob)])
  if (!added) return
  composerCollapsed.value = false
  selectedId.value = ''
  await nextTick()
  appStore.showSuccess(t('canvasChat.continueEditReady'))
  composer.value?.focus()
}

// ===== 消息 =====
function doneCount(turn: ChatTurn): number {
  return turn.images.filter(i => i.status === 'done').length
}
function failedCount(turn: ChatTurn): number {
  return turn.images.filter(i => i.status === 'failed').length
}
async function requestRetry(turn: ChatTurn, img?: ChatImage) {
  if ((img ? imageDeliveryUnknown(img) : turn.images.some(imageDeliveryUnknown)) &&
    !(await confirmStudio({ message: t('canvasChat.confirmRetryDelivery'), confirmText: t('imageStudio.retry') }))) return
  if (!turns.value.includes(turn) || busy.value) return
  if (img) await retryImage(turn, img)
  else await retryFailedTurn(turn)
}
function turnEstimatedCost(turn: ChatTurn): string {
  if (typeof turn.unitPrice !== 'number' || !Number.isFinite(turn.unitPrice)) return ''
  const completed = doneCount(turn)
  if (completed <= 0) return ''
  return formatUsdAmount(turn.unitPrice * completed)
}
/** 参数小字:模型 · 清晰度 · 尺寸(· 单张预估价格) */
function caption(turn: ChatTurn, img: ChatImage): string {
  const size = img.actualSize || (turn.size !== 'auto' ? turn.size : turn.ratio)
  const unit = img.status === 'done' && typeof turn.unitPrice === 'number' ? t('canvasChat.estimatedCostInline', { cost: formatUsdAmount(turn.unitPrice) }) : ''
  return [turn.model, qualityLabelOf(t, turn.quality), size, unit].filter(Boolean).join(' · ')
}
/** 每轮参数行:模型 · 清晰度 · 尺寸 · 张数 */
function turnMeta(turn: ChatTurn): string {
  const size = turn.size !== 'auto' ? turn.size : turn.ratio
  return [turn.model, qualityLabelOf(t, turn.quality), size, t('canvasChat.countN', { n: turn.images.length })].filter(Boolean).join(' · ')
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
const galleryNewestFirst = computed(() => [...gallery.value].reverse())
const selectedImage = computed(() => touchSelection.value && selectedId.value
  ? gallery.value.find(g => g.img.id === selectedId.value)
  : undefined)
function thumbnailLabel(img: ChatImage, turn: ChatTurn) {
  const action = touchSelection.value && selectedId.value !== img.id ? 'canvasChat.selectImage' : 'canvasChat.preview'
  return `${t(action)} · ${turn.prompt.slice(0, 40)}`
}
function selectOrPreview(turn: ChatTurn, img: ChatImage) {
  if (touchSelection.value && selectedId.value !== img.id) selectedId.value = img.id
  else openGallery(turn, img)
}
watch([viewMode, activeSessionId, touchSelection, () => turns.value.length], () => {
  selectedId.value = ''
  composerCollapsed.value = false
})
watch([draftText, () => draftRefs.value.length], () => { composerCollapsed.value = false })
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
const STICK_PX = 64
function onScroll() {
  const el = scroller.value
  if (!el || viewMode.value !== 'stream' || !el.clientHeight) return
  atBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight <= STICK_PX
}
async function onLoadOlder() {
  if (viewMode.value === 'gallery') {
    await loadOlderTurns()
    return
  }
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
  if (viewMode.value !== 'stream') return
  if (!force && !atBottom.value) return
  void nextTick(() => {
    const el = scroller.value
    if (!el || !el.clientHeight || (!force && !atBottom.value)) return
    el.scrollTop = el.scrollHeight
    atBottom.value = true
  })
}
// KeepAlive restores the tab before lazy images have necessarily settled.
onActivated(() => scrollToBottom(true))
useResizeObserver([results, scroller], () => {
  if (!loadingOlder.value) scrollToBottom()
})

// 切换视图:生成流回到最新,画廊从最新(顶部)开始
watch(viewMode, mode => {
  if (mode === 'stream') {
    scrollToBottom(true)
    return
  }
  void nextTick(() => { if (scroller.value) scroller.value.scrollTop = 0 })
})
// 在画廊里发起新一轮生成时切回生成流,便于查看进度
watch(
  () => [activeSessionId.value, turns.value.at(-1)?.id] as const,
  ([sid, lastId], [prevSid, prevLastId]) => {
    if (sid !== prevSid || !lastId || lastId === prevLastId) return
    if (viewMode.value === 'gallery' && turns.value.at(-1)?.status === 'running') setViewMode('stream')
  }
)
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
useCloudStart('chat', loaded, () => {
  if (turns.value.length && !busy.value && !polishing.value && !draftText.value &&
    !draftRefs.value.length && !initError.value) newSession()
})
onBeforeUnmount(() => { unregisterTopbar?.(); ro?.disconnect() })
</script>

<style>
.image-thumbnail[aria-pressed="true"]::after {
  content: "";
  position: absolute;
  inset: 0;
  border: 3px solid var(--st-accent);
  border-radius: 11px;
  box-shadow: inset 0 0 0 1px white;
  pointer-events: none;
}
.image-selection-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 3px;
  max-width: 540px;
  margin: 0 auto 6px;
  padding: 4px;
  background: var(--st-panel-solid);
  border-block: 1px solid var(--st-border);
}
.image-selection-bar .studio-icon-btn { flex: none; width: 36px; height: 36px; padding: 0; }
.image-selection-bar [aria-pressed="true"] { color: var(--st-warn); background: var(--st-warn-soft); }
.image-selection-bar .studio-btn { min-width: 36px; min-height: 36px; padding: 0 7px; font-size: 12px; }
@media (max-width: 400px) {
  .image-selection-bar .studio-btn--quiet span { display: none; }
}
@media (max-width: 360px) {
  .image-selection-bar .studio-btn--accent-soft svg { display: none; }
}
/* Cyber Neon shimmer skeleton for generating image frames */
.chat-skeleton {
  background:
    linear-gradient(
      115deg,
      var(--st-panel-soft) 18%,
      rgba(129, 140, 248, 0.16) 38%,
      rgba(99, 102, 241, 0.24) 50%,
      rgba(129, 140, 248, 0.16) 62%,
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
  background: var(--st-pill-gradient, rgba(99, 102, 241, 0.16));
  box-shadow: none;
}
.chat-aurora-orb::before {
  content: '';
  position: absolute;
  inset: -2px;
  border-radius: 9999px;
  border: 2px solid transparent;
  border-top-color: var(--st-accent, #6366f1);
  border-right-color: #818cf8;
  border-bottom-color: #38bdf8;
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
