<template>
  <div
    v-if="entries.length > 0"
    class="client-ticker"
    :class="[`is-${variant}`, { 'is-scrolling': shouldScroll }]"
    role="region"
    :aria-label="t('announcements.title')"
    data-testid="topbar-announcement-ticker"
  >
    <button
      type="button"
      class="client-ticker-badge"
      :class="{ 'has-unread': unreadCount > 0 }"
      :aria-label="badgeAriaLabel"
      :title="badgeAriaLabel"
      data-testid="topbar-ticker-open-list"
      @click="emit('openAll')"
    >
      <Icon name="bell" size="xs" aria-hidden="true" />
      <span class="client-ticker-badge-text">{{ t('nav.announcements') }}</span>
      <span v-if="unreadCount > 0" class="client-ticker-unread" aria-hidden="true"></span>
    </button>

    <div ref="viewportEl" class="client-ticker-viewport">
      <div
        class="client-ticker-track"
        :class="{ 'is-marquee': shouldScroll }"
        :style="shouldScroll ? { '--ticker-duration': `${durationSec}s` } : undefined"
      >
        <div class="client-ticker-copy">
          <span ref="measureEl" class="client-ticker-items">
            <template v-for="(entry, idx) in entries" :key="entry.item.id">
              <span v-if="idx > 0" class="client-ticker-sep" aria-hidden="true">·</span>
              <button
                type="button"
                class="client-ticker-item"
                :aria-label="t('clientShell.tickerViewDetail', { title: entry.item.title })"
                :title="entry.fullText"
                @click="emit('select', entry.item)"
              >
                <strong v-if="entry.title" class="client-ticker-title">{{ entry.title }}</strong>
                <span v-if="entry.body" class="client-ticker-body">{{ entry.body }}</span>
              </button>
            </template>
          </span>
          <span v-if="shouldScroll" class="client-ticker-seam" aria-hidden="true"></span>
        </div>

        <div v-if="shouldScroll" class="client-ticker-copy client-ticker-clone" aria-hidden="true">
          <span class="client-ticker-items">
            <template v-for="(entry, idx) in entries" :key="`clone-${entry.item.id}`">
              <span v-if="idx > 0" class="client-ticker-sep" aria-hidden="true">·</span>
              <button
                type="button"
                tabindex="-1"
                class="client-ticker-item"
                @click="emit('select', entry.item)"
              >
                <strong v-if="entry.title" class="client-ticker-title">{{ entry.title }}</strong>
                <span v-if="entry.body" class="client-ticker-body">{{ entry.body }}</span>
              </button>
            </template>
          </span>
          <span class="client-ticker-seam" aria-hidden="true"></span>
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
export function stripAnnouncementMarkdown(raw: string): string {
  return (raw || '')
    .replace(/!\[[^\]]*]\([^)]*\)/g, '')
    .replace(/\[([^\]]*)]\([^)]*\)/g, '$1')
    .replace(/[#>*_`~|-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
}
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UserAnnouncement } from '@/types'

const SEAM_GAP_PX = 48
const PIXELS_PER_SECOND = 48

const props = withDefaults(
  defineProps<{
    announcements: UserAnnouncement[]
    variant?: 'topbar' | 'mobile'
    unreadCount?: number
  }>(),
  { variant: 'topbar', unreadCount: 0 }
)

const emit = defineEmits<{
  select: [announcement: UserAnnouncement]
  openAll: []
}>()

const { t } = useI18n()
const badgeAriaLabel = computed(() =>
  props.unreadCount > 0
    ? t('clientShell.tickerOpenList', { count: props.unreadCount })
    : t('announcements.viewAll')
)
const viewportEl = ref<HTMLElement | null>(null)
const measureEl = ref<HTMLElement | null>(null)
const shouldScroll = ref(false)
const durationSec = ref(14)

const entries = computed(() =>
  props.announcements
    .map((item) => {
      const title = (item.title || '').trim()
      const plain = stripAnnouncementMarkdown(item.content || '')
      const body = plain && plain !== title ? plain : ''
      const fullText = title && body ? `${title}：${body}` : title || body
      return { item, title, body, fullText }
    })
    .filter((entry) => Boolean(entry.fullText))
)

function measure() {
  const viewport = viewportEl.value
  const content = measureEl.value
  if (!viewport || !content) {
    shouldScroll.value = false
    return
  }
  const vw = viewport.clientWidth
  const cw = content.scrollWidth
  if (vw <= 0 || cw <= 0) {
    shouldScroll.value = false
    return
  }
  const overflows = cw > vw + 2
  shouldScroll.value = overflows
  if (overflows) {
    const travel = cw + SEAM_GAP_PX
    durationSec.value = Math.max(8, Math.round((travel / PIXELS_PER_SECOND) * 10) / 10)
  }
}

let ro: ResizeObserver | null = null
let rafId = 0

function scheduleMeasure() {
  if (typeof window === 'undefined') return
  if (rafId) window.cancelAnimationFrame(rafId)
  rafId = window.requestAnimationFrame(() => {
    rafId = 0
    measure()
  })
}

function bindObserver() {
  ro?.disconnect()
  ro = null
  if (typeof ResizeObserver === 'undefined') return
  if (!viewportEl.value && !measureEl.value) return
  ro = new ResizeObserver(scheduleMeasure)
  if (viewportEl.value) ro.observe(viewportEl.value)
  if (measureEl.value) ro.observe(measureEl.value)
}

watch(
  [viewportEl, measureEl],
  () => {
    bindObserver()
    void nextTick(scheduleMeasure)
  },
  { flush: 'post' }
)

watch(
  () => entries.value.map((e) => `${e.item.id}:${e.fullText}`).join('\n'),
  () => {
    void nextTick(() => {
      bindObserver()
      scheduleMeasure()
    })
  },
  { flush: 'post' }
)

onMounted(() => {
  void nextTick(() => {
    bindObserver()
    measure()
    if (typeof document !== 'undefined' && document.fonts?.ready) {
      void document.fonts.ready.then(scheduleMeasure)
    }
  })
})

onBeforeUnmount(() => {
  ro?.disconnect()
  ro = null
  if (rafId && typeof window !== 'undefined') window.cancelAnimationFrame(rafId)
})
</script>

<style scoped>
.client-ticker {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  color: var(--client-ink);
  font-size: 13px;
}

.client-ticker.is-topbar {
  flex: 1;
  max-width: 38rem;
  height: 36px;
  margin-inline: auto;
  padding: 0 12px 0 6px;
  border: 1px solid var(--client-line);
  border-radius: 999px;
  background: var(--client-elevated);
  transition: border-color 150ms ease, background-color 150ms ease;
}

.client-ticker.is-topbar:hover {
  border-color: var(--client-line-strong);
  background: var(--client-panel);
}

.client-ticker.is-mobile {
  display: none;
  width: 100%;
  height: 32px;
  padding: 0 12px;
  border-bottom: 1px solid var(--client-line);
  background: var(--client-accent-soft);
  font-size: 12px;
}

@media (max-width: 1023px) {
  .client-ticker.is-topbar {
    display: none;
  }
  .client-ticker.is-mobile {
    display: flex;
    position: sticky;
    top: var(--client-topbar-h, 54px);
    z-index: 39;
  }
}

.client-ticker-badge {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 8px;
  border: 0;
  border-radius: 999px;
  background: var(--client-accent-soft);
  color: var(--client-accent);
  font-size: 11.5px;
  font-weight: 680;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease;
}

.client-ticker-badge:hover {
  background: color-mix(in srgb, var(--client-accent) 18%, transparent);
}

.client-ticker-unread {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: #ef4444;
}

.client-ticker.is-mobile .client-ticker-badge {
  height: 22px;
  padding: 0 7px;
  background: var(--client-panel);
  font-size: 11px;
}

.client-ticker-viewport {
  position: relative;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.client-ticker.is-scrolling .client-ticker-viewport {
  -webkit-mask-image: linear-gradient(
    to right,
    transparent 0,
    #000 14px,
    #000 calc(100% - 14px),
    transparent 100%
  );
  mask-image: linear-gradient(
    to right,
    transparent 0,
    #000 14px,
    #000 calc(100% - 14px),
    transparent 100%
  );
}

.client-ticker-track {
  display: inline-flex;
  align-items: center;
  width: max-content;
  will-change: transform;
}

.client-ticker-track.is-marquee {
  animation: client-ticker-marquee var(--ticker-duration, 14s) linear infinite;
}

.client-ticker:hover .client-ticker-track.is-marquee,
.client-ticker:focus-within .client-ticker-track.is-marquee {
  animation-play-state: paused;
}

.client-ticker-copy {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
}

.client-ticker-items {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  white-space: nowrap;
}

.client-ticker-seam {
  display: inline-block;
  flex-shrink: 0;
  width: 48px;
}

.client-ticker-sep {
  color: var(--client-muted);
  opacity: 0.65;
  user-select: none;
}

.client-ticker-item {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  padding: 2px 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  white-space: nowrap;
  cursor: pointer;
}

.client-ticker-item:hover .client-ticker-title,
.client-ticker-item:hover .client-ticker-body {
  color: var(--client-accent);
}

.client-ticker-title {
  font-weight: 650;
  color: var(--client-ink);
  transition: color 140ms ease;
}

.client-ticker-body {
  color: var(--client-muted);
  transition: color 140ms ease;
}

@keyframes client-ticker-marquee {
  from {
    transform: translate3d(0, 0, 0);
  }
  to {
    transform: translate3d(-50%, 0, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .client-ticker-track.is-marquee {
    animation: none !important;
    transform: none !important;
  }
  .client-ticker-clone {
    display: none;
  }
  .client-ticker.is-scrolling .client-ticker-viewport {
    -webkit-mask-image: none;
    mask-image: none;
  }
}
</style>
