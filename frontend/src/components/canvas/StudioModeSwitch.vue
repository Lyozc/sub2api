<template>
  <nav class="studio-modes" :aria-label="t('canvas.modeNav')" @keydown="onKeydown">
    <span
      class="studio-mode-thumb"
      :class="{ 'is-hidden': activeIndex < 0 }"
      :style="{ '--mode-index': Math.max(activeIndex, 0) }"
      aria-hidden="true"
    ></span>
    <button
      v-for="mode in studioModes"
      :key="mode.id"
      ref="buttons"
      type="button"
      class="studio-mode"
      :data-mode="mode.id"
      :aria-current="active === mode.id ? 'page' : undefined"
      :title="`${t(mode.title)} · ${t(mode.hint)}`"
      @click="emit('select', mode.id)"
    >
      <Icon :name="mode.icon" size="sm" aria-hidden="true" />
      <span>{{ t(mode.label) }}</span>
      <span
        v-if="indicatorOf(mode.id).running > 0"
        class="studio-mode-badge is-running"
        :data-testid="`mode-running-${mode.id}`"
        :title="t('canvas.modeRunningBadge', { n: indicatorOf(mode.id).running })"
        :aria-label="t('canvas.modeRunningBadge', { n: indicatorOf(mode.id).running })"
      >
        <i class="studio-mode-pulse" aria-hidden="true"></i>
        <span>{{ indicatorOf(mode.id).running }}</span>
      </span>
      <span
        v-else-if="indicatorOf(mode.id).done && active !== mode.id"
        class="studio-mode-dot is-done"
        :data-testid="`mode-done-${mode.id}`"
        :title="t('canvas.modeDoneBadge')"
        :aria-label="t('canvas.modeDoneBadge')"
      ></span>
    </button>
  </nav>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { studioModes, type StudioMode, type StudioTab } from './studioSections'

export interface StudioModeIndicator {
  running: number
  done?: boolean
}

const props = withDefaults(defineProps<{
  active: StudioTab
  indicators?: Partial<Record<StudioMode, StudioModeIndicator>>
}>(), {
  indicators: () => ({})
})
const emit = defineEmits<{ select: [mode: StudioMode] }>()
const { t } = useI18n()
const buttons = ref<HTMLButtonElement[]>([])

const activeIndex = computed(() => studioModes.findIndex(mode => mode.id === props.active))

function indicatorOf(id: StudioMode): StudioModeIndicator {
  return props.indicators?.[id] ?? { running: 0, done: false }
}

// 左右方向键在三种模式之间移动并直接切换，Home / End 跳到首尾。
function onKeydown(event: KeyboardEvent) {
  const keys = ['ArrowLeft', 'ArrowRight', 'Home', 'End']
  if (!keys.includes(event.key)) return
  const current = buttons.value.findIndex(button => button === document.activeElement)
  if (current < 0) return
  event.preventDefault()
  const last = studioModes.length - 1
  const next = event.key === 'Home' ? 0
    : event.key === 'End' ? last
      : event.key === 'ArrowLeft' ? (current === 0 ? last : current - 1)
        : (current === last ? 0 : current + 1)
  buttons.value[next]?.focus()
  emit('select', studioModes[next].id)
}
</script>

<style scoped>
/*
 * 创作模式分段控件：对话 / 生图 / 视频。
 * 外轨 14px = 滑块 10px + 4px 内边距（同心圆角）；滑块只做 transform 位移。
 */
.studio-modes {
  --mode-count: 3;
  --mode-gap: 3px;
  position: relative;
  display: grid;
  grid-template-columns: repeat(var(--mode-count), minmax(0, 1fr));
  align-items: center;
  width: min(100%, 400px);
  padding: var(--mode-gap);
  border: 1px solid var(--st-border);
  border-radius: 12px;
  background: var(--st-surface);
}

.studio-mode-thumb {
  position: absolute;
  top: var(--mode-gap);
  bottom: var(--mode-gap);
  left: var(--mode-gap);
  width: calc((100% - var(--mode-gap) * 2) / var(--mode-count));
  border-radius: 9px;
  background: var(--st-thumb, var(--st-panel-solid));
  box-shadow: 0 1px 2px rgb(0 0 0 / 10%), 0 0 0 0.5px var(--st-border);
  transform: translateX(calc(var(--mode-index) * 100%));
  transition: transform 220ms cubic-bezier(0.2, 0.8, 0.2, 1), opacity 160ms ease;
}
.studio-mode-thumb.is-hidden { opacity: 0; }

.studio-mode {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 0;
  min-height: 32px;
  padding: 0 12px;
  border-radius: 9px;
  color: var(--st-text-soft);
  font-size: 13.5px;
  font-weight: 600;
  letter-spacing: -0.01em;
  white-space: nowrap;
  transition: color 160ms ease;
}
.studio-mode:hover { color: var(--st-text); }
.studio-mode[aria-current='page'] {
  color: var(--st-text);
  font-weight: 680;
}
.studio-mode[aria-current='page'] :deep(svg) { color: var(--st-accent-text); }
.studio-mode:active { transform: scale(0.98); }
.studio-mode:focus-visible {
  outline: 2px solid var(--st-focus);
  outline-offset: 1px;
}

.studio-mode-badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 18px;
  padding: 0 6px;
  border-radius: 999px;
  border: 1px solid var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  font-size: 11px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.studio-mode-pulse {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--st-accent);
  animation: studio-mode-pulse 1.4s ease-in-out infinite;
}

.studio-mode-dot.is-done {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #22c55e;
  box-shadow: 0 0 0 2px color-mix(in srgb, #22c55e 22%, transparent);
}

@keyframes studio-mode-pulse {
  0%, 100% { opacity: 1; transform: scale(1); }
  50% { opacity: 0.35; transform: scale(0.82); }
}

@media (max-width: 639px) {
  .studio-modes { width: 100%; --mode-gap: 3px; border-radius: 12px; }
  .studio-mode-thumb { border-radius: 9px; }
  .studio-mode { min-height: 36px; padding: 0 6px; gap: 4px; font-size: 13px; border-radius: 9px; }
  .studio-mode-badge { padding: 0 4px; font-size: 10px; }
}

@media (prefers-reduced-motion: reduce) {
  .studio-mode-thumb { transition: none; }
  .studio-mode-pulse { animation: none; }
}
</style>
