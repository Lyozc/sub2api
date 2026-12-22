<template>
  <div class="api-code-block relative my-3 min-w-0 rounded-lg border border-slate-200 bg-slate-50 dark:border-dark-700 dark:bg-dark-950">
    <button type="button" class="absolute right-1 top-1 grid h-9 w-9 place-items-center rounded-md text-slate-600 hover:bg-slate-200 dark:text-gray-300 dark:hover:bg-dark-700"
      :title="t('common.copy')" :aria-label="t('common.copy')" @click="copyToClipboard(code)">
      <Icon :name="copied ? 'check' : 'copy'" size="sm" />
    </button>
    <pre class="max-h-96 overflow-auto whitespace-pre-wrap break-all py-3 pl-4 pr-12 text-xs leading-5 text-slate-800 dark:text-slate-200"><code>{{ code }}</code></pre>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'

defineProps<{ code: string }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
</script>
