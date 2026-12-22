<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { quality, size } from '@/composables/useImageStudioEngine'

const { t } = useI18n()
const align16 = ref(true)
const widthInput = ref(1024)
const heightInput = ref(1024)
const RATIO_PRESETS = [
  { label: '1:1', w: 1, h: 1, base: 1024 }, { label: '3:2', w: 3, h: 2, base: 1216 },
  { label: '2:3', w: 2, h: 3, base: 1216 }, { label: '4:3', w: 4, h: 3, base: 1024 },
  { label: '3:4', w: 3, h: 4, base: 1024 }, { label: '16:9', w: 16, h: 9, base: 1280 },
  { label: '9:16', w: 9, h: 16, base: 1280 }, { label: '1:1(2k)', w: 1, h: 1, base: 2048 },
  { label: '21:9', w: 21, h: 9, base: 1680 }, { label: '9:21', w: 9, h: 21, base: 1680 }
] as const
const isAdvancedDefault = computed(() => quality.value === 'auto' && widthInput.value === 1024 && heightInput.value === 1024)
defineExpose({ isAdvancedDefault })
function snap(value: number) { return align16.value ? Math.max(256, Math.min(4096, Math.round(value / 16) * 16)) : Math.max(256, Math.min(4096, Math.round(value))) }
function applySize() { const w = snap(Number(widthInput.value) || 1024); const h = snap(Number(heightInput.value) || 1024); widthInput.value = w; heightInput.value = h; size.value = `${w}x${h}` }
function applyRatio(r: { w: number; h: number; base: number }) { const w = r.w >= r.h ? r.base : Math.round(r.base * r.w / r.h); const h = r.w >= r.h ? Math.round(r.base * r.h / r.w) : r.base; widthInput.value = snap(w); heightInput.value = snap(h); applySize() }
function ratioActive(r: { w: number; h: number }) { const [w, h] = size.value.split('x').map(Number); return Boolean(w && h) && Math.abs(w / h - r.w / r.h) < 0.02 }
watch(size, value => { const [w, h] = value.split('x').map(Number); if (w && h) { widthInput.value = w; heightInput.value = h } }, { immediate: true })
</script>

<template>
  <div><label class="mb-1 block text-xs font-medium text-gray-500">{{ t('imageStudio.quality') }}</label><div class="grid grid-cols-4 gap-1"><button v-for="q in ['auto', 'high', 'medium', 'low']" :key="q" type="button" class="rounded-md border px-1 py-1 text-xs" :class="quality === q ? 'border-primary-500 bg-primary-50 text-primary-600 dark:bg-primary-900/30' : 'border-gray-200 text-gray-500 dark:border-dark-600'" @click="quality = q as typeof quality">{{ q === 'auto' ? t('canvas.qualityAuto') : q === 'high' ? t('canvas.qualityHigh') : q === 'medium' ? t('canvas.qualityMedium') : t('canvas.qualityLow') }}</button></div></div>
  <div><div class="mb-1 flex items-center justify-between"><label class="text-xs font-medium text-gray-500">{{ t('videoStudio.videoSize') }}</label><label class="flex items-center gap-1 text-[11px] text-gray-500">{{ t('canvas.align16') }}<button type="button" class="relative h-4 w-7 rounded-full" :class="align16 ? 'bg-primary-500' : 'bg-gray-300 dark:bg-dark-600'" @click="align16 = !align16"><span class="absolute top-0.5 h-3 w-3 rounded-full bg-white" :class="align16 ? 'left-3.5' : 'left-0.5'"></span></button></label></div><div class="flex items-center gap-1.5"><input v-model.number="widthInput" type="number" min="256" max="4096" step="16" class="w-full rounded-lg border border-gray-300 bg-white px-2 py-1.5 text-sm dark:border-dark-600 dark:bg-dark-800" @change="applySize" /><span class="text-gray-400">×</span><input v-model.number="heightInput" type="number" min="256" max="4096" step="16" class="w-full rounded-lg border border-gray-300 bg-white px-2 py-1.5 text-sm dark:border-dark-600 dark:bg-dark-800" @change="applySize" /></div></div>
  <div><label class="mb-1 block text-xs font-medium text-gray-500">{{ t('canvas.aspectRatio') }}</label><div class="grid grid-cols-5 gap-1"><button v-for="r in RATIO_PRESETS" :key="r.label" type="button" class="flex flex-col items-center gap-0.5 rounded-md border px-1 py-1.5 text-[10px]" :class="ratioActive(r) ? 'border-primary-500 bg-primary-50 text-primary-600 dark:bg-primary-900/30' : 'border-gray-200 text-gray-500 dark:border-dark-600'" @click="applyRatio(r)"><span class="inline-block border border-current" :style="{ width: Math.min(20, 16 * r.w / Math.max(r.w, r.h)) + 'px', height: Math.min(20, 16 * r.h / Math.max(r.w, r.h)) + 'px' }"></span>{{ r.label }}</button></div></div>
</template>
