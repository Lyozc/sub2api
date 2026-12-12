<template>
  <div class="mt-3 flex items-end justify-between">
    <div class="text-[11px] uppercase tracking-widest text-gray-400">
      {{ windowLabel }}
    </div>
    <div class="flex items-baseline gap-0.5">
      <span
        class="text-3xl font-bold tabular-nums leading-none"
        :style="colorStyle"
      >
        {{ displayValue }}
      </span>
      <span
        class="text-base font-semibold leading-none"
        :style="colorStyle"
      >%</span>
    </div>
  </div>
  <div
    v-if="samplesLabel"
    class="mt-1 text-[11px] text-gray-400 text-right"
  >
    {{ samplesLabel }}
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { hslForPct } from '@/composables/useChannelMonitorFormat'

const props = defineProps<{
  windowLabel: string
  value: number | null
  samplesLabel?: string
}>()

const { t } = useI18n()

const displayValue = computed(() => {
  if (props.value === null || Number.isNaN(props.value)) return t('monitorCommon.latencyEmpty')
  return props.value.toFixed(2)
})

// 色相表示好坏（红→绿）；浅色主题下降低亮度，保证白底上的大号数字也看得清（对比度 ≥ 3）
const colorStyle = computed(() => {
  const colour = hslForPct(props.value)
  if (!colour) return { color: 'rgb(100 116 139)' }
  const isDark = typeof document !== 'undefined' && document.documentElement.classList.contains('dark')
  return { color: isDark ? colour : colour.replace(/(\d+(?:\.\d+)?)%\)$/, '32%)') }
})
</script>
