<template>
  <div class="card">
    <div class="flex items-center justify-between border-b border-slate-100 px-6 py-4 dark:border-cyan-500/15">
      <div class="flex items-center gap-2">
        <span class="h-2 w-2 rounded-full bg-primary-400"></span>
        <h2 class="text-base font-semibold text-slate-900 dark:text-white">{{ t('dashboard.recentUsage') }}</h2>
      </div>
      <span class="cyber-pill">{{ t('dashboard.last7Days') }}</span>
    </div>
    <div class="p-5">
      <div v-if="loading" class="flex items-center justify-center py-12">
        <LoadingSpinner size="lg" />
      </div>
      <div v-else-if="data.length === 0" class="py-8">
        <EmptyState :title="t('dashboard.noUsageRecords')" :description="t('dashboard.startUsingApi')" />
      </div>
      <div v-else class="space-y-2.5">
        <div v-for="log in data" :key="log.id" class="flex items-center justify-between rounded-xl border border-slate-200/75 bg-slate-50/70 p-3.5 transition-all hover:border-primary-400/40 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-primary-400/35 dark:hover:bg-dark-900">
          <div class="flex min-w-0 items-center gap-3.5">
            <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-primary-500/25 bg-primary-500/10 text-primary-600 dark:text-primary-400">
              <Icon name="beaker" size="md" />
            </div>
            <div class="min-w-0">
              <p class="truncate font-mono text-sm font-medium text-slate-900 dark:text-white">{{ log.model }}</p>
              <p class="text-xs text-slate-500 dark:text-dark-400">{{ formatDateTime(log.created_at) }}</p>
            </div>
          </div>
          <div class="shrink-0 text-right">
            <p class="font-mono text-sm font-semibold tabular-nums">
              <span class="text-emerald-600 dark:text-emerald-400" :title="t('dashboard.actual')">${{ formatCost(log.actual_cost) }}</span>
              <span class="font-normal text-slate-400 dark:text-dark-400" :title="t('dashboard.standard')"> / ${{ formatCost(log.total_cost) }}</span>
            </p>
            <p class="font-mono text-xs tabular-nums text-slate-500 dark:text-dark-400">{{ (log.input_tokens + log.output_tokens).toLocaleString() }} tokens</p>
          </div>
        </div>

        <router-link to="/usage" class="flex items-center justify-center gap-2 pt-2 text-sm font-medium text-primary-600 transition-colors hover:text-primary-500 dark:text-primary-400 dark:hover:text-primary-300">
          {{ t('dashboard.viewAllUsage') }}
          <Icon name="arrowRight" size="sm" />
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import type { UsageLog } from '@/types'

defineProps<{
  data: UsageLog[]
  loading: boolean
}>()
const { t } = useI18n()
const formatCost = (c: number) => c.toFixed(4)
</script>
