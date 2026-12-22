<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useStudioSheet } from './useStudioSheet'
import ImageAdvancedFields from './ImageAdvancedFields.vue'

const { t } = useI18n()
const open = ref(false)
const showAdvanced = ref(localStorage.getItem('image_studio_advanced') === '1')
const { mobile, panel } = useStudioSheet(open, () => { open.value = false })
const fields = ref<InstanceType<typeof ImageAdvancedFields>>()
function toggleDesktop() { showAdvanced.value = !showAdvanced.value; localStorage.setItem('image_studio_advanced', showAdvanced.value ? '1' : '0') }
</script>

<template>
  <div v-if="!mobile" class="rounded-lg border border-gray-200 dark:border-dark-600">
    <button type="button" class="flex w-full items-center justify-between px-2 py-1.5 text-xs font-medium text-gray-500" @click="toggleDesktop"><span>{{ t('canvas.advancedParams') }}<span v-if="!fields?.isAdvancedDefault" class="ml-1 text-[10px] text-primary-500">●</span></span><span :class="showAdvanced ? 'rotate-180' : ''">▾</span></button>
    <div v-show="showAdvanced" class="space-y-3 px-2 pb-2"><ImageAdvancedFields ref="fields" /></div>
  </div>
  <template v-else>
    <button type="button" class="flex min-h-10 w-full items-center justify-between rounded-lg border border-gray-200 bg-white px-3 text-left text-xs font-medium text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300" :aria-expanded="open" @click="open = true"><span>{{ t('canvas.advancedParams') }}<span v-if="!fields?.isAdvancedDefault" class="ml-1 text-[10px] text-primary-500">●</span></span><span class="text-primary-600 dark:text-primary-400">{{ t('canvas.openAdvancedParams') }}</span></button>
    <dialog ref="panel" class="studio-sheet" role="dialog" aria-modal="true" :aria-label="t('canvas.advancedParams')" @cancel.prevent="open = false" @click.self="open = false"><div class="studio-sheet-title"><strong>{{ t('canvas.advancedParams') }}</strong><button type="button" class="studio-btn studio-btn--ghost studio-btn--sm" @click="open = false">{{ t('common.close') }}</button></div><div class="space-y-4 overflow-y-auto p-4"><ImageAdvancedFields ref="fields" /></div></dialog>
  </template>
</template>
