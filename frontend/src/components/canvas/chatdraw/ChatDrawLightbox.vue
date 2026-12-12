<template>
  <Teleport to="body">
    <div
      v-if="item"
      class="fixed inset-0 z-[300] flex flex-col bg-black/90 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      :aria-label="t('canvasChat.preview')"
      @click.self="emit('close')"
    >
      <div class="flex shrink-0 items-center gap-2 px-4 py-3 text-white">
        <span class="min-w-0 flex-1 truncate text-xs text-white/70">
          <span v-if="items.length > 1" class="mr-2 tabular-nums">{{ index + 1 }} / {{ items.length }}</span>{{ item.caption }}
        </span>
        <button
          v-if="compareBeforeUrl"
          type="button"
          class="inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-xs font-semibold transition-colors"
          :class="compareActive ? 'bg-violet-500 text-white' : 'bg-white/10 text-white hover:bg-white/25'"
          data-testid="lightbox-compare-toggle"
          :aria-pressed="compareActive"
          :title="t('canvasChat.compareToggle')"
          @click="compareActive = !compareActive"
        >
          <Icon name="split" size="xs" aria-hidden="true" />
          <span class="hidden sm:inline">{{ t('canvasChat.compareToggle') }}</span>
        </button>
        <button
          v-if="item.starrable"
          type="button"
          :class="[btnCls, item.starred ? '!bg-amber-400/25 !text-amber-300' : '']"
          data-testid="lightbox-star-toggle"
          :aria-pressed="Boolean(item.starred)"
          :aria-label="t(item.starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')"
          :title="t(item.starred ? 'canvasChat.unstarImage' : 'canvasChat.starImage')"
          @click="emit('toggleStar', index)"
        ><Icon name="star" size="sm" /></button>
        <button
          v-if="item.downloadable"
          type="button"
          class="inline-flex h-9 items-center gap-1.5 rounded-full bg-white/10 px-3 text-xs font-semibold text-white transition-colors hover:bg-white/25"
          :aria-label="t('canvas.sendToVideoFrame')"
          :title="t('canvas.sendToVideoFrame')"
          @click="emit('toVideo', index)"
        >
          <Icon name="play" size="xs" aria-hidden="true" />
          <span class="hidden sm:inline">{{ t('canvas.sendToVideoFrame') }}</span>
        </button>
        <button v-if="item.downloadable" type="button" :class="btnCls" data-testid="lightbox-copy-btn" :aria-label="t('canvasChat.copyImage')" :title="t('canvasChat.copyImage')" @click="emit('copy', index)"><Icon name="copy" size="sm" /></button>
        <button v-if="item.downloadable" type="button" :class="btnCls" :aria-label="t('imageStudio.download')" :title="t('imageStudio.download')" @click="emit('download', index)"><Icon name="download" size="sm" /></button>
        <button ref="closeBtn" type="button" :class="btnCls" :aria-label="t('common.close')" :title="t('common.close')" @click="emit('close')"><Icon name="x" size="sm" /></button>
      </div>

      <div class="relative flex min-h-0 flex-1 items-center justify-center px-4 pb-6" @click.self="emit('close')">
        <button v-if="items.length > 1" type="button" :class="[btnCls, 'absolute left-3 top-1/2 z-20 -translate-y-1/2']" :aria-label="t('canvasChat.prevImage')" @click="step(-1)"><Icon name="chevronLeft" size="md" /></button>

        <!-- 前后卷帘对比视图 -->
        <div
          v-if="compareActive && compareBeforeUrl"
          class="relative inline-grid max-h-full max-w-full place-items-center overflow-hidden rounded-xl shadow-2xl"
          data-testid="lightbox-compare-stage"
        >
          <img :src="item.url" class="block max-h-[82dvh] max-w-[88vw] select-none object-contain" :alt="item.caption" />
          <div
            class="pointer-events-none absolute inset-0 overflow-hidden"
            :style="{ clipPath: `inset(0 ${100 - splitPercent}% 0 0)` }"
          >
            <img :src="compareBeforeUrl" class="h-full w-full select-none object-contain bg-black/40" :alt="compareBeforeLabel" />
          </div>
          <div
            class="pointer-events-none absolute inset-y-0 z-10 w-0.5 bg-white shadow-[0_0_12px_rgba(0,0,0,0.85)]"
            :style="{ left: `${splitPercent}%` }"
          >
            <span class="absolute left-1/2 top-1/2 flex h-9 w-9 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border-2 border-white bg-black/70 text-white shadow-lg">
              <Icon name="swap" size="xs" aria-hidden="true" />
            </span>
          </div>
          <span class="pointer-events-none absolute left-3 top-3 z-10 rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-semibold text-white backdrop-blur">{{ compareBeforeLabel }}</span>
          <span class="pointer-events-none absolute right-3 top-3 z-10 rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-semibold text-white backdrop-blur">{{ t('canvasChat.compareAfter') }}</span>
          <input
            v-model.number="splitPercent"
            type="range"
            min="0"
            max="100"
            step="1"
            :aria-label="t('canvasChat.compareSlider')"
            class="absolute inset-0 z-10 h-full w-full cursor-ew-resize opacity-0"
          />
        </div>

        <img v-else :src="item.url" class="max-h-full max-w-full select-none rounded-lg object-contain shadow-2xl" :alt="item.caption" />

        <button v-if="items.length > 1" type="button" :class="[btnCls, 'absolute right-3 top-1/2 z-20 -translate-y-1/2']" :aria-label="t('canvasChat.nextImage')" @click="step(1)"><Icon name="chevronRight" size="md" /></button>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { LightboxItem } from './format'

const props = defineProps<{ items: LightboxItem[]; index: number }>()
const emit = defineEmits<{ close: []; 'update:index': [i: number]; copy: [i: number]; download: [i: number]; toVideo: [i: number]; toggleStar: [i: number] }>()
const { t } = useI18n()

const closeBtn = ref<HTMLButtonElement | null>(null)
const compareActive = ref(false)
const splitPercent = ref(50)
const btnCls = 'flex h-9 w-9 items-center justify-center rounded-full bg-white/10 text-white transition-colors hover:bg-white/25'
const item = computed(() => (props.index >= 0 ? props.items[props.index] : undefined))

const compareBeforeUrl = computed(() => {
  if (!item.value) return ''
  if (item.value.beforeUrl) return item.value.beforeUrl
  if (props.items.length > 1) {
    const prevIdx = (props.index - 1 + props.items.length) % props.items.length
    return props.items[prevIdx]?.url || ''
  }
  return ''
})
const compareBeforeLabel = computed(() => {
  if (item.value?.beforeUrl) return item.value.beforeLabel || t('canvasChat.compareBefore')
  return t('canvasChat.comparePrev')
})

function step(d: number) {
  const n = props.items.length
  if (n > 1) emit('update:index', (props.index + d + n) % n)
}
function onKey(e: KeyboardEvent) {
  if (!item.value) return
  if (e.key === 'Escape') emit('close')
  else if (e.key === 'ArrowLeft' && !compareActive.value) step(-1)
  else if (e.key === 'ArrowRight' && !compareActive.value) step(1)
}
watch(item, (v, old) => {
  if (v && !old) {
    compareActive.value = false
    splitPercent.value = 50
    window.addEventListener('keydown', onKey)
    void nextTick(() => closeBtn.value?.focus())
  } else if (!v && old) {
    compareActive.value = false
    window.removeEventListener('keydown', onKey)
  }
})
watch(compareBeforeUrl, (url) => { if (!url) compareActive.value = false })
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>
