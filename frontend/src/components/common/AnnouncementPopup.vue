<template>
  <Teleport to="body">
    <Transition name="popup-fade">
      <div
        v-if="displayedAnnouncement"
        class="client-overlay--proof popup-backdrop fixed inset-0 z-[120] flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
      >
        <div
          class="popup-dialog w-full max-w-[640px] overflow-hidden"
          role="dialog"
          aria-modal="true"
          :aria-label="displayedAnnouncement.title"
          @click.stop
        >
          <header class="popup-head">
            <div class="mb-2 flex flex-wrap items-center gap-2">
              <span class="popup-icon-badge" aria-hidden="true">
                <Icon name="bell" size="xs" />
              </span>
              <span class="popup-pill">
                {{ t('announcements.unread') }}
              </span>
              <span class="popup-meta flex items-center gap-1 text-xs">
                <Icon name="clock" size="xs" aria-hidden="true" />
                <time>{{ formatRelativeWithDateTime(displayedAnnouncement.created_at) }}</time>
              </span>
            </div>

            <h2 class="popup-title">
              {{ displayedAnnouncement.title }}
            </h2>
          </header>

          <div class="popup-scroll popup-body max-h-[54vh] overflow-y-auto">
            <div
              class="markdown-body prose prose-sm max-w-none dark:prose-invert"
              v-html="renderedContent"
            ></div>
          </div>

          <footer class="popup-foot">
            <button
              type="button"
              data-testid="announcement-popup-dismiss"
              class="popup-btn-primary"
              @click="handleDismiss"
            >
              <Icon :name="preview ? 'x' : 'check'" size="xs" aria-hidden="true" />
              <span>{{ preview ? t('common.close') : t('announcements.markRead') }}</span>
            </button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatRelativeWithDateTime } from '@/utils/format'
import type { Announcement, UserAnnouncement } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import '@/styles/announcement-markdown.css'

type PreviewAnnouncement = Pick<Announcement | UserAnnouncement, 'title' | 'content' | 'created_at'>

const props = withDefaults(defineProps<{
  announcement?: PreviewAnnouncement | null
  preview?: boolean
}>(), {
  announcement: null,
  preview: false,
})

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const announcementStore = useAnnouncementStore()
const displayedAnnouncement = computed(() => (
  props.preview ? props.announcement : announcementStore.currentPopup
))

marked.setOptions({
  breaks: true,
  gfm: true,
})

const renderedContent = computed(() => {
  const content = displayedAnnouncement.value?.content
  if (!content) return ''
  const html = marked.parse(content) as string
  return DOMPurify.sanitize(html)
})

function handleDismiss() {
  if (props.preview) {
    emit('close')
    return
  }
  announcementStore.dismissPopup()
}

// Manage body overflow — only set, never unset (bell component handles restore)
watch(
  displayedAnnouncement,
  (popup) => {
    if (popup) {
      document.body.style.overflow = 'hidden'
    } else if (props.preview) {
      document.body.style.overflow = ''
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (props.preview) {
    document.body.style.overflow = ''
  }
})
</script>

<style scoped>
.popup-backdrop {
  background: rgb(9 9 14 / 54%);
  -webkit-backdrop-filter: blur(8px);
  backdrop-filter: blur(8px);
}

.popup-dialog {
  border: 1px solid var(--client-line, #e2e2e8);
  border-radius: 18px;
  background: var(--client-panel, #ffffff);
  color: var(--client-ink, #1d1d1f);
  box-shadow: var(--client-chrome-shadow, 0 20px 48px -18px rgb(0 0 0 / 34%));
}

.dark .popup-dialog {
  border-color: var(--client-line, #292d44);
  background: var(--client-panel, #181a28);
  color: var(--client-ink, #f0f1fa);
}

.popup-head {
  padding: 20px 24px 16px;
  border-bottom: 1px solid var(--client-line, #e2e2e8);
  background: var(--client-elevated, #f5f5f7);
}

.dark .popup-head {
  border-color: var(--client-line, #292d44);
  background: var(--client-elevated, #212437);
}

.popup-icon-badge {
  display: inline-grid;
  width: 24px;
  height: 24px;
  place-items: center;
  border-radius: 7px;
  background: var(--client-accent-soft, #f2edff);
  color: var(--client-accent, #6d28d9);
}

.popup-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--client-accent, #6d28d9);
  color: var(--client-on-accent, #ffffff);
  font-size: 11px;
  font-weight: 650;
  line-height: 1.3;
}

.popup-meta {
  color: var(--client-muted, #56565c);
}

.dark .popup-meta {
  color: var(--client-muted, #a3a9c8);
}

.popup-title {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--client-ink, #1d1d1f);
  overflow-wrap: anywhere;
}

.dark .popup-title {
  color: var(--client-ink, #f0f1fa);
}

.popup-body {
  padding: 20px 24px 24px;
}

.popup-foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding: 14px 24px;
  border-top: 1px solid var(--client-line, #e2e2e8);
  background: var(--client-elevated, #f5f5f7);
}

.dark .popup-foot {
  border-color: var(--client-line, #292d44);
  background: var(--client-elevated, #212437);
}

.popup-btn-primary {
  display: inline-flex;
  min-height: 36px;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 0 18px;
  border: 1px solid var(--client-cta, var(--client-accent, #6d28d9));
  border-radius: 10px;
  background: var(--client-cta, var(--client-accent, #6d28d9));
  color: var(--client-on-cta, var(--client-on-accent, #ffffff));
  font-size: 13px;
  font-weight: 650;
  transition: background-color 140ms ease;
}

.popup-btn-primary:hover {
  background: var(--client-cta-hover, color-mix(in srgb, var(--client-accent, #6d28d9) 88%, var(--client-ink, #000)));
}

.popup-fade-enter-active {
  transition: opacity 180ms ease;
}
.popup-fade-leave-active {
  transition: opacity 140ms ease;
}
.popup-fade-enter-from,
.popup-fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .popup-fade-enter-active,
  .popup-fade-leave-active {
    transition: none;
  }
}

.popup-scroll::-webkit-scrollbar {
  width: 6px;
}
.popup-scroll::-webkit-scrollbar-track {
  background: transparent;
}
.popup-scroll::-webkit-scrollbar-thumb {
  background: var(--client-line-strong, #cbd5e1);
  border-radius: 999px;
}
</style>
