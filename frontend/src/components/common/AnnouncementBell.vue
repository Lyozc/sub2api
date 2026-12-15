<template>
  <div>
    <!-- 铃铛按钮（顶栏已有公告条时可隐藏以避免重复） -->
    <button
      v-if="!hideTrigger"
      type="button"
      @click="openModal"
      class="relative flex h-9 w-9 items-center justify-center rounded-lg text-gray-600 transition-colors hover:bg-gray-100 dark:text-gray-400 dark:hover:bg-dark-800"
      :class="{ 'text-primary-600 dark:text-primary-400': unreadCount > 0 }"
      :aria-label="t('announcements.title')"
      :title="t('announcements.title')"
    >
      <Icon name="bell" size="md" aria-hidden="true" />
      <span
        v-if="unreadCount > 0"
        class="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-red-500 ring-2 ring-white dark:ring-dark-900"
        aria-hidden="true"
      ></span>
    </button>

    <!-- 公告列表 Modal -->
    <Teleport to="body">
      <Transition name="modal-fade">
        <div
          v-if="isModalOpen"
          class="client-overlay--proof announcement-backdrop fixed inset-0 z-[100] flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
          @click="closeModal"
        >
          <div
            class="announcement-dialog w-full max-w-[580px] overflow-hidden"
            role="dialog"
            aria-modal="true"
            :aria-label="t('announcements.title')"
            @click.stop
          >
            <header class="announcement-head">
              <div class="flex min-w-0 items-center gap-3">
                <span class="announcement-icon-badge" aria-hidden="true">
                  <Icon name="bell" size="sm" />
                </span>
                <div class="min-w-0">
                  <h2 class="announcement-title">{{ t('announcements.title') }}</h2>
                  <p v-if="unreadCount > 0" class="announcement-sub">
                    <span class="announcement-accent-text tabular-nums">{{ unreadCount }}</span>
                    {{ t('announcements.unread') }}
                  </p>
                </div>
              </div>
              <div class="flex shrink-0 items-center gap-2">
                <button
                  v-if="unreadCount > 0"
                  type="button"
                  :disabled="loading"
                  class="announcement-btn announcement-btn--primary"
                  @click="markAllAsRead"
                >
                  {{ t('announcements.markAllRead') }}
                </button>
                <button
                  type="button"
                  class="announcement-close"
                  :aria-label="t('common.close')"
                  :title="t('common.close')"
                  @click="closeModal"
                >
                  <Icon name="x" size="sm" aria-hidden="true" />
                </button>
              </div>
            </header>

            <div class="announcement-scroll max-h-[65vh] overflow-y-auto">
              <div v-if="loading" class="flex items-center justify-center py-14" role="status">
                <span class="announcement-spinner" aria-hidden="true"></span>
              </div>

              <div v-else-if="announcements.length > 0" class="announcement-list">
                <button
                  v-for="item in announcements"
                  :key="item.id"
                  type="button"
                  class="group relative announcement-row"
                  :class="{ 'is-unread': !item.read_at }"
                  @click="openDetail(item)"
                >
                  <span class="announcement-row-dot" :class="{ 'is-unread': !item.read_at }" aria-hidden="true"></span>
                  <span class="min-w-0 flex-1 text-left">
                    <span class="block truncate text-sm font-semibold announcement-row-title">
                      {{ item.title }}
                    </span>
                    <span class="mt-1 flex items-center gap-2 text-xs announcement-muted">
                      <time>{{ formatRelativeTime(item.created_at) }}</time>
                      <span v-if="!item.read_at" class="announcement-pill">
                        {{ t('announcements.unread') }}
                      </span>
                    </span>
                  </span>
                  <Icon
                    name="chevronRight"
                    size="sm"
                    class="announcement-muted shrink-0 transition-transform group-hover:translate-x-0.5"
                    aria-hidden="true"
                  />
                </button>
              </div>

              <div v-else class="flex flex-col items-center justify-center px-6 py-14 text-center">
                <span class="announcement-empty-icon mb-3" aria-hidden="true">
                  <Icon name="inbox" size="lg" />
                </span>
                <p class="text-sm font-semibold announcement-row-title">{{ t('announcements.empty') }}</p>
                <p class="mt-1 text-xs announcement-muted">{{ t('announcements.emptyDescription') }}</p>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 公告详情 Modal -->
    <Teleport to="body">
      <Transition name="modal-fade">
        <div
          v-if="detailModalOpen && selectedAnnouncement"
          class="client-overlay--proof announcement-backdrop fixed inset-0 z-[110] flex items-start justify-center overflow-y-auto p-4 pt-[6vh]"
          @click="closeDetail"
        >
          <div
            class="announcement-dialog w-full max-w-[720px] overflow-hidden"
            role="dialog"
            aria-modal="true"
            :aria-label="selectedAnnouncement.title"
            @click.stop
          >
            <header class="announcement-head announcement-head--detail">
              <div class="min-w-0 flex-1">
                <div class="mb-2 flex flex-wrap items-center gap-2">
                  <span class="announcement-pill">
                    {{ t('announcements.title') }}
                  </span>
                  <span v-if="!selectedAnnouncement.read_at" class="announcement-pill is-accent">
                    {{ t('announcements.unread') }}
                  </span>
                  <span class="flex items-center gap-1 text-xs announcement-muted">
                    <Icon name="clock" size="xs" aria-hidden="true" />
                    <time>{{ formatRelativeWithDateTime(selectedAnnouncement.created_at) }}</time>
                  </span>
                </div>
                <h2 class="announcement-detail-title">
                  {{ selectedAnnouncement.title }}
                </h2>
              </div>

              <button
                type="button"
                class="announcement-close shrink-0"
                :aria-label="t('common.close')"
                :title="t('common.close')"
                @click="closeDetail"
              >
                <Icon name="x" size="sm" aria-hidden="true" />
              </button>
            </header>

            <div class="announcement-scroll announcement-detail-body max-h-[60vh] overflow-y-auto">
              <div
                class="markdown-body prose prose-sm max-w-none dark:prose-invert"
                v-html="renderMarkdown(selectedAnnouncement.content)"
              ></div>
            </div>

            <footer class="announcement-foot">
              <div class="flex flex-wrap items-center gap-2">
                <button
                  v-if="announcements.length > 0"
                  type="button"
                  class="announcement-btn announcement-btn--ghost"
                  data-testid="announcement-back-to-list"
                  @click="backToList"
                >
                  <Icon name="bell" size="xs" aria-hidden="true" />
                  <span>{{ t('announcements.backToList') }}</span>
                </button>
                <div v-if="announcements.length > 1" class="flex items-center gap-1">
                  <button
                    type="button"
                    class="announcement-nav-btn"
                    :disabled="selectedIndex <= 0"
                    :aria-label="t('announcements.prevAnnouncement')"
                    :title="t('announcements.prevAnnouncement')"
                    data-testid="announcement-prev"
                    @click="stepDetail(-1)"
                  >
                    <Icon name="chevronLeft" size="xs" aria-hidden="true" />
                  </button>
                  <span class="px-1 text-xs tabular-nums announcement-muted">
                    {{ selectedIndex + 1 }} / {{ announcements.length }}
                  </span>
                  <button
                    type="button"
                    class="announcement-nav-btn"
                    :disabled="selectedIndex < 0 || selectedIndex >= announcements.length - 1"
                    :aria-label="t('announcements.nextAnnouncement')"
                    :title="t('announcements.nextAnnouncement')"
                    data-testid="announcement-next"
                    @click="stepDetail(1)"
                  >
                    <Icon name="chevronRight" size="xs" aria-hidden="true" />
                  </button>
                </div>
              </div>

              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="announcement-btn"
                  @click="closeDetail"
                >
                  {{ t('common.close') }}
                </button>
                <button
                  v-if="!selectedAnnouncement.read_at"
                  type="button"
                  class="announcement-btn announcement-btn--primary"
                  @click="markAsReadAndClose(selectedAnnouncement.id)"
                >
                  {{ t('announcements.markRead') }}
                </button>
              </div>
            </footer>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { useAppStore } from '@/stores/app'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatRelativeTime, formatRelativeWithDateTime } from '@/utils/format'
import type { UserAnnouncement } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import '@/styles/announcement-markdown.css'

withDefaults(
  defineProps<{
    hideTrigger?: boolean
  }>(),
  { hideTrigger: false }
)

const { t } = useI18n()
const appStore = useAppStore()
const announcementStore = useAnnouncementStore()

marked.setOptions({
  breaks: true,
  gfm: true,
})

const { announcements, loading } = storeToRefs(announcementStore)
const unreadCount = computed(() => announcementStore.unreadCount)

const isModalOpen = ref(false)
const detailModalOpen = ref(false)
const selectedAnnouncement = ref<UserAnnouncement | null>(null)

const selectedIndex = computed(() => {
  if (!selectedAnnouncement.value) return -1
  return announcements.value.findIndex((item) => item.id === selectedAnnouncement.value?.id)
})

function renderMarkdown(content: string): string {
  if (!content) return ''
  const html = marked.parse(content) as string
  return DOMPurify.sanitize(html)
}

function openModal() {
  isModalOpen.value = true
}

function closeModal() {
  isModalOpen.value = false
}

function openDetail(announcement: UserAnnouncement) {
  selectedAnnouncement.value = announcement
  detailModalOpen.value = true
  if (!announcement.read_at) {
    markAsRead(announcement.id)
  }
}

function stepDetail(delta: number) {
  const next = announcements.value[selectedIndex.value + delta]
  if (next) openDetail(next)
}

function backToList() {
  closeDetail()
  isModalOpen.value = true
}

function closeDetail() {
  detailModalOpen.value = false
  selectedAnnouncement.value = null
}

async function markAsRead(id: number) {
  try {
    const marked = await announcementStore.markAsRead(id)
    if (!marked) appStore.showError(t('common.unknownError'))
    return marked
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
    return false
  }
}

async function markAsReadAndClose(id: number) {
  if (!await markAsRead(id)) return
  appStore.showSuccess(t('announcements.markedAsRead'))
  closeDetail()
}

async function markAllAsRead() {
  try {
    await announcementStore.markAllAsRead()
    appStore.showSuccess(t('announcements.allMarkedAsRead'))
  } catch (err: any) {
    appStore.showError(err?.message || t('common.unknownError'))
  }
}

function handleEscape(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    if (detailModalOpen.value) {
      closeDetail()
    } else if (isModalOpen.value) {
      closeModal()
    }
  }
}

onMounted(() => {
  document.addEventListener('keydown', handleEscape)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', handleEscape)
  document.body.style.overflow = ''
})

watch(
  [isModalOpen, detailModalOpen, () => announcementStore.currentPopup],
  ([modal, detail, popup]) => {
    document.body.style.overflow = (modal || detail || popup) ? 'hidden' : ''
  }
)

defineExpose({ openDetail, openModal })
</script>

<style scoped>
.announcement-backdrop {
  background: rgb(9 9 14 / 52%);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}

.announcement-dialog {
  border: 1px solid var(--client-line, #e2e2e8);
  border-radius: 18px;
  background: var(--client-panel, #ffffff);
  color: var(--client-ink, #1d1d1f);
  box-shadow: var(--client-chrome-shadow, 0 20px 48px -18px rgb(0 0 0 / 32%));
}

.dark .announcement-dialog {
  border-color: var(--client-line, #292d44);
  background: var(--client-panel, #181a28);
  color: var(--client-ink, #f0f1fa);
}

.announcement-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 20px;
  border-bottom: 1px solid var(--client-line, #e2e2e8);
  background: var(--client-elevated, #f5f5f7);
}

.announcement-head--detail {
  align-items: flex-start;
  padding: 20px 24px 16px;
}

.dark .announcement-head {
  border-color: var(--client-line, #292d44);
  background: var(--client-elevated, #212437);
}

.announcement-icon-badge {
  display: grid;
  width: 34px;
  height: 34px;
  flex-shrink: 0;
  place-items: center;
  border-radius: 10px;
  background: var(--client-accent-soft, #f2edff);
  color: var(--client-accent, #6d28d9);
}

.announcement-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  line-height: 1.3;
  color: var(--client-ink, #1d1d1f);
}

.announcement-detail-title {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--client-ink, #1d1d1f);
  overflow-wrap: anywhere;
}

.dark .announcement-title,
.dark .announcement-detail-title,
.dark .announcement-row-title {
  color: var(--client-ink, #f5f5f7);
}

.announcement-sub,
.announcement-muted {
  color: var(--client-muted, #56565c);
  font-size: 12px;
}

.dark .announcement-sub,
.dark .announcement-muted {
  color: var(--client-muted, #a1a1aa);
}

.announcement-accent-text {
  color: var(--client-accent, #6d28d9);
  font-weight: 650;
}

.announcement-close {
  display: inline-grid;
  width: 34px;
  height: 34px;
  place-items: center;
  border: 1px solid transparent;
  border-radius: 9px;
  color: var(--client-muted, #56565c);
  transition: background-color 140ms ease, color 140ms ease;
}

.announcement-close:hover {
  background: var(--client-hover, #ebebf0);
  color: var(--client-ink, #1d1d1f);
}

.announcement-list {
  display: flex;
  flex-direction: column;
}

.announcement-row {
  display: flex;
  width: 100%;
  min-height: 64px;
  align-items: center;
  gap: 12px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--client-line, #e2e2e8);
  background: transparent;
  transition: background-color 140ms ease;
  cursor: pointer;
}

.announcement-row:last-child {
  border-bottom: 0;
}

.announcement-row:hover {
  background: var(--client-hover, #ebebf0);
}

.announcement-row.is-unread {
  background: color-mix(in srgb, var(--client-accent-soft, #f2edff) 55%, transparent);
}

.announcement-row.is-unread:hover {
  background: var(--client-accent-soft, #f2edff);
}

.announcement-row-dot {
  width: 8px;
  height: 8px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--client-line-strong, #cfcfd8);
}

.announcement-row-dot.is-unread {
  background: var(--client-accent, #6d28d9);
}

.announcement-row-title {
  color: var(--client-ink, #1d1d1f);
}

.announcement-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--client-accent-soft, #f2edff);
  color: var(--client-accent, #6d28d9);
  font-size: 11px;
  font-weight: 650;
  line-height: 1.3;
}

.announcement-pill.is-accent {
  background: var(--client-accent, #6d28d9);
  color: var(--client-on-accent, #ffffff);
}

.announcement-empty-icon {
  display: grid;
  width: 52px;
  height: 52px;
  place-items: center;
  border-radius: 14px;
  background: var(--client-elevated, #efeff4);
  color: var(--client-muted, #56565c);
}

.announcement-detail-body {
  padding: 20px 24px 24px;
}

.announcement-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 20px;
  border-top: 1px solid var(--client-line, #e2e2e8);
  background: var(--client-elevated, #f5f5f7);
}

.dark .announcement-foot {
  border-color: var(--client-line, #292d44);
  background: var(--client-elevated, #212437);
}

.announcement-btn {
  display: inline-flex;
  min-height: 34px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 0 13px;
  border: 1px solid var(--client-line, #e2e2e8);
  border-radius: 10px;
  background: var(--client-panel, #ffffff);
  color: var(--client-ink, #1d1d1f);
  font-size: 12.5px;
  font-weight: 600;
  transition: background-color 140ms ease, border-color 140ms ease, opacity 140ms ease;
}

.announcement-btn:hover:not(:disabled) {
  background: var(--client-hover, #ebebf0);
  border-color: var(--client-line-strong, #cfcfd8);
}

.announcement-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.announcement-btn--primary {
  border-color: var(--client-cta, var(--client-accent, #6d28d9));
  background: var(--client-cta, var(--client-accent, #6d28d9));
  color: var(--client-on-cta, var(--client-on-accent, #ffffff));
}

.announcement-btn--primary:hover:not(:disabled) {
  background: var(--client-cta-hover, color-mix(in srgb, var(--client-accent, #6d28d9) 88%, var(--client-ink, #000)));
  border-color: var(--client-cta-hover, var(--client-accent, #6d28d9));
}

.announcement-btn--ghost {
  border-color: transparent;
  background: transparent;
  color: var(--client-muted, #56565c);
  padding: 0 10px;
}

.announcement-btn--ghost:hover:not(:disabled) {
  background: var(--client-hover, #ebebf0);
  color: var(--client-ink, #1d1d1f);
  border-color: transparent;
}

.announcement-nav-btn {
  display: inline-grid;
  width: 30px;
  height: 30px;
  place-items: center;
  border: 1px solid var(--client-line, #e2e2e8);
  border-radius: 8px;
  background: var(--client-panel, #ffffff);
  color: var(--client-ink, #1d1d1f);
  transition: background-color 140ms ease, opacity 140ms ease;
}

.announcement-nav-btn:hover:not(:disabled) {
  background: var(--client-hover, #ebebf0);
}

.announcement-nav-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.announcement-spinner {
  width: 28px;
  height: 28px;
  border: 2.5px solid var(--client-line, #e2e2e8);
  border-top-color: var(--client-accent, #6d28d9);
  border-radius: 50%;
  animation: announcement-spin 0.75s linear infinite;
}

@keyframes announcement-spin {
  to { transform: rotate(360deg); }
}

.modal-fade-enter-active {
  transition: opacity 180ms ease;
}
.modal-fade-leave-active {
  transition: opacity 140ms ease;
}
.modal-fade-enter-from,
.modal-fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .modal-fade-enter-active,
  .modal-fade-leave-active,
  .announcement-spinner {
    transition: none;
    animation: none;
  }
}

.announcement-scroll::-webkit-scrollbar {
  width: 6px;
}
.announcement-scroll::-webkit-scrollbar-track {
  background: transparent;
}
.announcement-scroll::-webkit-scrollbar-thumb {
  background: var(--client-line-strong, #cbd5e1);
  border-radius: 999px;
}
</style>
