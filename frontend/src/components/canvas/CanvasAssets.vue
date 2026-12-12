<template>
  <div class="studio-panel flex h-full min-h-0 flex-col overflow-hidden">
    <div class="studio-panel-head">
      <div class="studio-panel-title">
        <span class="studio-title-mark" aria-hidden="true"><Icon name="grid" size="sm" /></span>
        <div class="min-w-0">
          <div class="flex items-center gap-2">
            <h2 class="studio-heading">{{ t('canvas.tabAssets') }}</h2>
            <span class="studio-count">{{ items.length }}</span>
          </div>
          <p class="studio-subheading">{{ t('canvas.assetsHint') }}</p>
        </div>
      </div>
      <div class="ml-auto flex min-w-0 flex-wrap items-center gap-2">
        <div class="studio-segment" role="group" :aria-label="t('canvas.assetsFilterLabel')">
          <button
            v-for="option in KIND_FILTERS"
            :key="option"
            type="button"
            class="studio-segment-item"
            :class="kind === option ? 'is-active' : ''"
            :aria-pressed="kind === option"
            @click="kind = option"
          >
            {{ t(`canvas.assetsFilter.${option}`) }}
            <span class="studio-chip-count">{{ counts[option] }}</span>
          </button>
        </div>
        <button
          type="button"
          class="studio-chip"
          :class="starredOnly ? 'is-active' : ''"
          :aria-pressed="starredOnly"
          data-testid="assets-starred-filter"
          @click="starredOnly = !starredOnly"
        >
          <Icon name="star" size="xs" aria-hidden="true" />
          <span>{{ t('canvas.assetsStarredOnly') }}</span>
          <span v-if="starredCount" class="studio-chip-count">{{ starredCount }}</span>
        </button>
        <label class="studio-field w-full min-w-[11rem] flex-1 basis-full sm:w-auto sm:max-w-[15rem] sm:flex-none sm:basis-[15rem]">
          <Icon name="search" size="xs" aria-hidden="true" />
          <input
            v-model="search"
            type="text"
            :placeholder="t('imageStudio.historySearch')"
            :aria-label="t('imageStudio.historySearch')"
          />
        </label>
        <button
          v-if="visibleItems.length"
          type="button"
          class="studio-btn studio-btn--ghost studio-btn--sm"
          data-testid="assets-bulk-toggle"
          :aria-pressed="bulkMode"
          @click="toggleBulkMode"
        >
          <Icon :name="bulkMode ? 'check' : 'slidersHorizontal'" size="xs" aria-hidden="true" />
          <span>{{ t(bulkMode ? 'canvas.assetsBulkExit' : 'canvas.assetsBulkManage') }}</span>
        </button>
        <button
          v-if="visibleItems.length && !bulkMode"
          type="button"
          class="studio-btn studio-btn--ghost studio-btn--sm"
          :disabled="packingZip"
          @click="downloadAllVisible"
        >
          <Icon name="download" size="xs" aria-hidden="true" />
          <span>{{ packingZip ? t('canvas.assetsBulkZipBusy') : t('canvas.assetsBatchDownload', { n: visibleItems.length }) }}</span>
        </button>
      </div>
    </div>

    <div v-if="bulkMode && visibleItems.length" class="asset-bulk-bar" data-testid="assets-bulk-bar">
      <span class="asset-bulk-count tabular-nums">{{ t('canvas.assetsBulkSelected', { n: selectedItems.length }) }}</span>
      <button type="button" class="studio-btn studio-btn--quiet studio-btn--sm" @click="toggleSelectAllVisible">
        {{ t(allVisibleSelected ? 'canvas.assetsBulkClear' : 'canvas.assetsBulkSelectAll') }}
      </button>
      <div class="ml-auto flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          class="studio-btn studio-btn--ghost studio-btn--sm"
          :disabled="!selectedItems.length"
          @click="bulkStarSelected"
        >
          <Icon name="star" size="xs" aria-hidden="true" />
          <span>{{ t('canvas.assetsBulkStar') }}</span>
        </button>
        <button
          type="button"
          class="studio-btn studio-btn--accent-soft studio-btn--sm"
          data-testid="assets-bulk-zip"
          :disabled="!selectedItems.length || packingZip"
          @click="bulkExportZip"
        >
          <Icon name="download" size="xs" aria-hidden="true" />
          <span>{{ packingZip ? t('canvas.assetsBulkZipBusy') : t('canvas.assetsBulkZip', { n: selectedItems.length }) }}</span>
        </button>
        <button
          type="button"
          class="studio-btn studio-btn--ghost studio-btn--sm asset-bulk-del"
          :disabled="!selectedItems.length"
          @click="bulkDeleteSelected"
        >
          <Icon name="trash" size="xs" aria-hidden="true" />
          <span>{{ t('canvas.assetsBulkDelete', { n: selectedItems.length }) }}</span>
        </button>
      </div>
    </div>

    <div class="studio-scroll flex-1 p-4">
      <!-- 旧版历史导入提示(组件自带下外边距,无内容时不渲染) -->
      <StudioLegacyHistory kind="image" @imported="loadImageHistory" />
      <StudioLegacyHistory kind="video" @imported="loadVideoHistory" />

      <template v-if="visibleItems.length">
        <div class="asset-grid">
          <figure
            v-for="item in visibleItems"
            :key="item.kind + item.id"
            class="asset-card group/asset"
            :class="{ 'is-selected': bulkMode && isSelected(item) }"
          >
            <div class="asset-media">
              <span class="asset-kind-badge">{{ t(item.kind === 'image' ? 'canvas.kindImage' : 'canvas.kindVideo') }}</span>
              <button
                v-if="bulkMode"
                type="button"
                class="asset-select-box"
                :class="{ 'is-checked': isSelected(item) }"
                :aria-pressed="isSelected(item)"
                :aria-label="item.prompt || item.download"
                @click="toggleSelect(item)"
              >
                <Icon v-if="isSelected(item)" name="check" size="xs" aria-hidden="true" />
              </button>
              <button
                v-if="item.kind === 'image'"
                type="button"
                class="asset-open"
                :aria-label="t('canvasChat.preview')"
                :title="t('canvasChat.preview')"
                @click="bulkMode ? toggleSelect(item) : (viewer = item.url)"
              >
                <img
                  :src="item.url"
                  loading="lazy"
                  decoding="async"
                  class="max-h-[22rem] min-h-[10rem] w-full select-none object-cover transition-transform duration-300 group-hover/asset:scale-[1.025]"
                  draggable="false"
                  alt=""
                />
              </button>
              <video
                v-else
                :src="item.url"
                controls
                playsinline
                preload="metadata"
                class="aspect-video w-full bg-black object-contain"
                @mouseenter="onAssetVideoEnter($event)"
                @mouseleave="onAssetVideoLeave($event)"
              ></video>
            </div>
            <figcaption class="asset-caption">
              <span class="asset-caption-prompt" :title="item.prompt || t('canvas.assetsNoPrompt')">{{ item.prompt || t('canvas.assetsNoPrompt') }}</span>
              <span class="asset-caption-meta">
                <span class="asset-kind">{{ t(item.kind === 'image' ? 'canvas.kindImage' : 'canvas.kindVideo') }}</span>
                <span v-if="item.model" class="asset-caption-model" :title="item.model">{{ item.model }}</span>
                <time :datetime="new Date(item.ts).toISOString()">{{ formatTime(item.ts) }}</time>
              </span>
              <div class="asset-actions">
                <button
                  v-if="item.prompt?.trim()"
                  type="button"
                  class="studio-btn studio-btn--accent-soft studio-btn--sm"
                  @click="fillPrompt(item.kind, item.prompt)"
                ><Icon name="edit" size="xs" aria-hidden="true" />{{ t('canvas.reusePrompt') }}</button>
                <button
                  v-if="item.prompt?.trim()"
                  type="button"
                  class="studio-icon-btn"
                  :title="t('canvas.saveAsPrompt')"
                  :aria-label="t('canvas.saveAsPrompt')"
                  @click="quickSavePrompt(item.prompt, t(item.kind === 'image' ? 'canvas.kindImage' : 'canvas.kindVideo'))"
                ><Icon name="bookmark" size="xs" aria-hidden="true" /></button>
                <button
                  type="button"
                  class="studio-icon-btn"
                  :class="item.starred ? 'is-starred' : ''"
                  :aria-pressed="item.starred"
                  :title="t(item.starred ? 'canvas.assetsUnstar' : 'canvas.assetsStar')"
                  :aria-label="t(item.starred ? 'canvas.assetsUnstar' : 'canvas.assetsStar')"
                  @click="item.toggleStar()"
                ><Icon name="star" size="xs" aria-hidden="true" /></button>
                <button
                  v-if="item.kind === 'image' && item.blob"
                  type="button"
                  class="studio-icon-btn"
                  :title="t('canvas.sendToVideoFrame')"
                  :aria-label="t('canvas.sendToVideoFrame')"
                  @click="sendImageToVideo(item.blob, item.prompt)"
                ><Icon name="play" size="xs" aria-hidden="true" /></button>
                <button
                  v-if="item.kind === 'image' && item.blob"
                  type="button"
                  class="studio-icon-btn"
                  :title="t('canvas.sendToImageRef')"
                  :aria-label="t('canvas.sendToImageRef')"
                  @click="sendImageAsDrawRef(item.blob, item.prompt)"
                ><Icon name="link" size="xs" aria-hidden="true" /></button>
                <a :href="item.url" :download="item.download" class="studio-icon-btn ml-auto" :title="t('imageStudio.download')" :aria-label="t('imageStudio.download')">
                  <Icon name="download" size="xs" aria-hidden="true" />
                </a>
                <button
                  type="button"
                  class="studio-icon-btn asset-delete"
                  :title="t('common.delete')"
                  :aria-label="t('common.delete')"
                  @click="confirmRemove(item)"
                ><Icon name="trash" size="xs" aria-hidden="true" /></button>
              </div>
            </figcaption>
          </figure>
        </div>
        <div v-if="remainingCount > 0" class="mt-4 flex justify-center">
          <button type="button" class="studio-btn studio-btn--ghost" @click="visibleLimit += PAGE_SIZE">
            {{ t('canvas.assetsLoadMore', { n: remainingCount }) }}
          </button>
        </div>
      </template>

      <div v-else class="studio-empty">
        <span class="studio-empty-mark" aria-hidden="true"><Icon name="inbox" size="lg" /></span>
        <h3 class="studio-empty-title">{{ t(emptyState.title) }}</h3>
        <p class="studio-empty-text">{{ t(emptyState.text) }}</p>
        <div class="studio-empty-actions">
          <button v-if="filtersActive" type="button" class="studio-btn studio-btn--primary" @click="clearFilters">
            <Icon name="x" size="xs" aria-hidden="true" />{{ t('canvas.assetsClearFilters') }}
          </button>
          <template v-else>
            <button type="button" class="studio-btn studio-btn--primary" @click="goTab('chat')">
              <Icon name="chat" size="xs" aria-hidden="true" />{{ t('canvas.tabChat') }}
            </button>
            <button type="button" class="studio-btn studio-btn--ghost" @click="goTab('video')">
              <Icon name="play" size="xs" aria-hidden="true" />{{ t('canvas.tabVideo') }}
            </button>
          </template>
        </div>
      </div>
    </div>

    <div
      v-if="viewer"
      ref="dialog"
      role="dialog"
      aria-modal="true"
      :aria-label="t('canvas.kindImage')"
      tabindex="-1"
      class="fixed inset-0 z-[220] flex items-center justify-center bg-black/85 p-6"
      @click="viewer = null"
    >
      <button
        type="button"
        :aria-label="t('common.close')"
        :title="t('common.close')"
        class="absolute right-4 top-4 grid h-9 w-9 place-items-center rounded-full bg-white/10 text-white hover:bg-white/20"
        @click="viewer = null"
      ><Icon name="x" size="sm" /></button>
      <img :src="viewer" class="max-h-[90vh] max-w-[92vw] rounded-xl object-contain" alt="" @click.stop />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useStudioImageAssets } from '@/composables/useStudioImageAssets'
import { imageFileExtension } from '@/composables/studioMedia'
import StudioLegacyHistory from './StudioLegacyHistory.vue'
import { loadHistory as loadImageHistory } from '@/composables/useImageStudioEngine'
import { activeTab, quickSavePrompt } from '@/composables/useInfiniteCanvas'
import { buildZipBlob, type ZipEntryInput } from '@/composables/studioZipExport'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import {
  history as videoHistory, historyVideoUrl, deleteHistory as deleteVideoHistory,
  loadHistory as loadVideoHistory, toggleHistoryStar as toggleVideoStar
} from '@/composables/useVideoStudioEngine'
import { useAppStore } from '@/stores/app'
import './studio-shell.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const { fillPrompt, sendImageToVideo, sendImageAsDrawRef } = useStudioPromptHandoff()
const { items: imageHistory, objectUrlFor: imageObjectUrl, removeBatch: removeImageAssetsBatch } = useStudioImageAssets()

const KIND_FILTERS = ['all', 'image', 'video'] as const
type KindFilter = typeof KIND_FILTERS[number]
const PAGE_SIZE = 36

const search = ref('')
const kind = ref<KindFilter>('all')
const starredOnly = ref(false)
const bulkMode = ref(false)
const selectedKeys = ref<string[]>([])
const packingZip = ref(false)
const visibleLimit = ref(PAGE_SIZE)
const viewer = ref<string | null>(null)
const dialog = ref<HTMLElement>()
useStudioDialog(dialog, () => { viewer.value = null }, computed(() => Boolean(viewer.value)))

watch([search, kind, starredOnly], () => { visibleLimit.value = PAGE_SIZE })

interface AssetEntry {
  kind: 'image' | 'video'
  id: string | number
  ts: number
  resolveUrl: () => string
  blob?: Blob
  prompt: string
  model: string
  download: string
  starred: boolean
  toggleStar: () => void
  remove: () => Promise<boolean>
}

interface AssetItem extends Omit<AssetEntry, 'resolveUrl'> {
  url: string
}

/** 搜索结果(含两种类型);仅对当前可见分页创建 ObjectURL,避免一次性全量生成 */
const matched = computed<AssetEntry[]>(() => {
  const kw = search.value.trim().toLowerCase()
  const hit = (item: { prompt: string; model: string }) =>
    !kw || `${item.prompt} ${item.model}`.toLowerCase().includes(kw)
  const out: AssetEntry[] = []
  for (const item of imageHistory.value) {
    if (!hit(item) || !item.images[0]?.blob) continue
    out.push({
      kind: 'image', id: item.id, ts: item.ts, resolveUrl: () => imageObjectUrl(item), blob: item.images[0].blob, prompt: item.prompt, model: item.model,
      download: `image-${item.ts}.${imageFileExtension(item.images[0].blob)}`,
      starred: Boolean(item.starred),
      toggleStar: () => void item.toggleStar(),
      remove: () => item.remove()
    })
  }
  for (const item of videoHistory.value) {
    if (!hit(item)) continue
    out.push({
      kind: 'video', id: item.id, ts: item.ts, resolveUrl: () => historyVideoUrl(item), blob: item.blob, prompt: item.prompt, model: item.model,
      download: `video-${item.ts}.mp4`,
      starred: Boolean(item.starred),
      toggleStar: () => void toggleVideoStar(item),
      remove: async () => {
        try {
          await deleteVideoHistory(item.id)
          return true
        } catch {
          return false
        }
      }
    })
  }
  return out.sort((a, b) => b.ts - a.ts)
})
const starredCount = computed(() => matched.value.filter(item => item.starred).length)
const counts = computed<Record<KindFilter, number>>(() => {
  const base = starredOnly.value ? matched.value.filter(item => item.starred) : matched.value
  return {
    all: base.length,
    image: base.filter(item => item.kind === 'image').length,
    video: base.filter(item => item.kind === 'video').length,
  }
})
const items = computed(() => {
  const base = starredOnly.value ? matched.value.filter(item => item.starred) : matched.value
  return kind.value === 'all' ? base : base.filter(item => item.kind === kind.value)
})
const visibleItems = computed<AssetItem[]>(() =>
  items.value.slice(0, visibleLimit.value).flatMap(entry => {
    const url = entry.resolveUrl()
    return url ? [{ ...entry, url }] : []
  })
)
const remainingCount = computed(() => Math.max(0, items.value.length - visibleLimit.value))
const filtersActive = computed(() => Boolean(search.value.trim()) || kind.value !== 'all' || starredOnly.value)
const emptyState = computed(() => {
  if (search.value.trim() || starredOnly.value) return { title: 'canvas.assetsNoMatch', text: 'canvas.assetsNoMatchHint' }
  if (kind.value !== 'all') return { title: 'canvas.assetsNoMatch', text: `canvas.assetsNoKind.${kind.value}` }
  return { title: 'canvas.assetsEmptyTitle', text: 'canvas.noAssets' }
})
function clearFilters() {
  search.value = ''
  kind.value = 'all'
  starredOnly.value = false
}
function itemKey(item: { kind: string; id: string | number }): string {
  return `${item.kind}:${item.id}`
}
function isSelected(item: AssetItem): boolean {
  return selectedKeys.value.includes(itemKey(item))
}
function toggleSelect(item: AssetItem) {
  const key = itemKey(item)
  selectedKeys.value = selectedKeys.value.includes(key)
    ? selectedKeys.value.filter(k => k !== key)
    : [...selectedKeys.value, key]
}
function toggleBulkMode() {
  bulkMode.value = !bulkMode.value
  if (!bulkMode.value) selectedKeys.value = []
}
const selectedItems = computed(() =>
  visibleItems.value.filter(item => selectedKeys.value.includes(itemKey(item)))
)
const allVisibleSelected = computed(
  () => visibleItems.value.length > 0 && selectedItems.value.length === visibleItems.value.length
)
function toggleSelectAllVisible() {
  selectedKeys.value = allVisibleSelected.value ? [] : visibleItems.value.map(itemKey)
}
async function exportItemsAsZip(list: AssetItem[], filename: string) {
  if (!list.length || packingZip.value) return
  if (list.length === 1) {
    const a = document.createElement('a')
    a.href = list[0].url
    a.download = list[0].download
    a.click()
    appStore.showSuccess(t('canvas.assetsBatchDownloading', { n: 1 }))
    return
  }
  packingZip.value = true
  try {
    const entries: ZipEntryInput[] = []
    for (const item of list) {
      let blob = item.blob
      if (!blob) {
        const resp = await fetch(item.url)
        blob = await resp.blob()
      }
      const bytes = new Uint8Array(await blob.arrayBuffer())
      entries.push({ name: item.download, data: bytes })
    }
    const zipBlob = buildZipBlob(entries)
    const zipUrl = URL.createObjectURL(zipBlob)
    const a = document.createElement('a')
    a.href = zipUrl
    a.download = filename
    a.click()
    window.setTimeout(() => URL.revokeObjectURL(zipUrl), 10_000)
    appStore.showSuccess(t('canvas.assetsBulkZipDone', { n: entries.length }))
  } catch {
    appStore.showError(t('common.error'))
  } finally {
    packingZip.value = false
  }
}
function downloadAllVisible() {
  const stamp = new Date().toISOString().slice(0, 10)
  void exportItemsAsZip(visibleItems.value, `studio-assets-${stamp}.zip`)
}
function bulkExportZip() {
  const stamp = new Date().toISOString().slice(0, 10)
  void exportItemsAsZip(selectedItems.value, `studio-selected-${stamp}.zip`)
}
function bulkStarSelected() {
  for (const item of selectedItems.value) {
    if (!item.starred) item.toggleStar()
  }
}
async function bulkDeleteSelected() {
  const list = [...selectedItems.value]
  if (!list.length) return
  if (!(await confirmStudio({ message: t('canvas.assetsBulkDeleteConfirm', { n: list.length }), danger: true }))) return

  const imageById = new Map(imageHistory.value.map(item => [item.id, item]))
  const imageTargets = list
    .filter(item => item.kind === 'image')
    .map(item => imageById.get(String(item.id)))
    .filter((item): item is NonNullable<typeof item> => Boolean(item))
  const videoTargets = list.filter(item => item.kind === 'video')

  const deletedKeys = new Set<string>()
  let failedCount = 0

  if (imageTargets.length) {
    const res = await removeImageAssetsBatch(imageTargets)
    for (const id of res.deletedIds) deletedKeys.add(`image:${id}`)
    failedCount += res.failedIds.length
  }

  for (const item of videoTargets) {
    const ok = await item.remove()
    if (ok) deletedKeys.add(itemKey(item))
    else failedCount++
  }

  selectedKeys.value = selectedKeys.value.filter(key => !deletedKeys.has(key))
  if (failedCount > 0) {
    appStore.showError(t('canvas.assetsBulkDeleteFailed', { deleted: deletedKeys.size, failed: failedCount }))
  } else if (deletedKeys.size > 0) {
    appStore.showSuccess(t('canvas.assetsBulkDeleted', { n: deletedKeys.size }))
  }
}
function onAssetVideoEnter(event: MouseEvent) {
  const video = event.currentTarget as HTMLVideoElement | null
  if (!video || !video.paused) return
  if (typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  video.muted = true
  video.dataset.hoverPreview = '1'
  void video.play().catch(() => { delete video.dataset.hoverPreview })
}
function onAssetVideoLeave(event: MouseEvent) {
  const video = event.currentTarget as HTMLVideoElement | null
  if (!video || video.dataset.hoverPreview !== '1') return
  delete video.dataset.hoverPreview
  if (!video.paused) {
    try { video.pause() } catch { /* ignore */ }
  }
}
async function confirmRemove(item: AssetItem) {
  if (!(await confirmStudio({ message: t('canvas.assetDeleteConfirm'), danger: true }))) return
  const ok = await item.remove()
  if (!ok) appStore.showError(t('canvasChat.saveFailed'))
}
function formatTime(ts: number) {
  return new Intl.DateTimeFormat(locale.value, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(ts)
}

function goTab(tab: 'chat' | 'video') {
  activeTab.value = tab
}

function refreshAssets() {
  void loadImageHistory()
  void loadVideoHistory()
}
onMounted(refreshAssets)
onActivated(refreshAssets)
</script>

<style scoped>
.asset-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
  align-content: start;
  align-items: start;
  gap: 12px;
}
.asset-card {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--st-border);
  border-radius: 16px;
  background: var(--st-panel);
  box-shadow: var(--st-shadow-sm);
  transition:
    transform 0.2s ease,
    border-color 0.2s ease,
    box-shadow 0.2s ease;
}
.asset-card:hover,
.asset-card:focus-within {
  transform: translateY(-2px);
  border-color: var(--st-accent-border);
  box-shadow: var(--st-shadow);
}
.asset-card.is-selected {
  border-color: var(--st-accent);
  box-shadow: 0 0 0 2px var(--st-accent-soft);
}
.asset-bulk-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  border-bottom: 1px solid var(--st-border);
  background: var(--st-panel-soft);
}
.asset-bulk-count {
  font-size: 12.5px;
  font-weight: 650;
  color: var(--st-text);
}
.asset-bulk-del:hover:enabled {
  color: var(--st-danger);
  border-color: var(--st-danger-border);
}
.asset-select-box {
  position: absolute;
  right: 10px;
  top: 10px;
  z-index: 3;
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: 7px;
  border: 2px solid rgba(255, 255, 255, 0.75);
  background: rgba(9, 13, 22, 0.56);
  color: #ffffff;
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}
.asset-select-box.is-checked {
  border-color: var(--st-accent);
  background: var(--st-accent);
  color: var(--st-accent-on);
}
.asset-media {
  position: relative;
  min-width: 0;
  overflow: hidden;
  background: var(--st-surface);
}
.asset-kind-badge {
  position: absolute;
  left: 10px;
  top: 10px;
  z-index: 2;
  pointer-events: none;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid rgba(255, 255, 255, 0.2);
  background: rgba(7, 10, 16, 0.62);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  color: #f8fafc;
  font-size: 10px;
  font-weight: 600;
}
.asset-open {
  display: block;
  width: 100%;
  padding: 0;
  border: 0;
  background: none;
  cursor: zoom-in;
}
.asset-open:focus-visible {
  outline: 2px solid var(--st-focus);
  outline-offset: -2px;
}
.asset-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding-top: 6px;
}
.asset-actions .asset-delete:hover {
  border-color: var(--st-danger-border);
  color: var(--st-danger);
}
.asset-actions .is-starred {
  border-color: rgba(245, 158, 11, 0.45);
  background: rgba(245, 158, 11, 0.16);
  color: #f59e0b;
}
.asset-caption {
  display: grid;
  gap: 4px;
  min-width: 0;
  padding: 10px 12px;
  border-top: 1px solid var(--st-border);
  color: var(--st-text-soft);
  font-size: 11px;
  line-height: 1.5;
}
.asset-caption-prompt {
  min-width: 0;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow-wrap: anywhere;
  color: var(--st-text);
  font-size: 13px;
}
.asset-caption-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--st-muted);
  font-size: 10px;
}
.asset-kind {
  flex-shrink: 0;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--st-surface);
  color: var(--st-text-soft);
}
.asset-caption-model {
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.asset-caption-meta time {
  flex-shrink: 0;
  margin-left: auto;
  font-variant-numeric: tabular-nums;
}
@media (pointer: coarse) {
  .asset-actions :is(a, button) {
    min-height: 44px;
    min-width: 44px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .asset-card {
    transition: none;
  }
}
</style>
