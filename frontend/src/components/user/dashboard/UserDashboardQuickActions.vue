<template>
  <div class="card overflow-hidden">
    <div class="flex items-center justify-between border-b border-slate-100 px-5 py-4 dark:border-cyan-500/15">
      <div class="flex items-center gap-2">
        <span class="h-2 w-2 rounded-full bg-accent-400 shadow-[0_0_8px_#a855f7]"></span>
        <h2 class="text-base font-semibold text-slate-900 dark:text-white">{{ t('dashboard.quickActions') }}</h2>
      </div>
    </div>
    <div class="space-y-2.5 p-4">
      <!-- Featured: Creation Studio -->
      <button
        v-if="!authStore.isSimpleMode"
        @click="router.push('/studio')"
        class="group relative flex w-full items-center gap-3.5 overflow-hidden rounded-xl border border-primary-400/35 bg-gradient-to-r from-primary-500/15 via-blue-500/10 to-accent-500/15 p-3.5 text-left transition-all duration-200 hover:-translate-y-0.5 hover:border-primary-400/60 hover:shadow-[0_8px_24px_-8px_rgba(6,182,212,0.35)]"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-primary-500 via-blue-600 to-accent-600 text-white shadow-sm shadow-primary-500/30 transition-transform group-hover:scale-105">
          <Icon name="sparkles" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-1.5">
            <p class="text-sm font-semibold text-slate-900 dark:text-white">{{ t('dashboard.launchStudio') }}</p>
            <span class="rounded bg-primary-500/20 px-1.5 py-0.5 font-mono text-[10px] font-bold text-primary-600 dark:text-primary-300">AI</span>
          </div>
          <p class="truncate text-xs text-slate-500 dark:text-dark-300">{{ t('dashboard.launchStudioDesc') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-primary-500 transition-transform group-hover:translate-x-0.5 dark:text-primary-300" />
      </button>

      <!-- Create API Key -->
      <button
        @click="router.push('/keys')"
        class="group flex w-full items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 text-left transition-all duration-200 hover:border-primary-400/45 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-primary-400/40 dark:hover:bg-dark-900"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl border border-primary-500/25 bg-primary-500/10 text-primary-600 transition-transform group-hover:scale-105 dark:text-primary-400">
          <Icon name="key" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-slate-900 dark:text-white">{{ t('dashboard.createApiKey') }}</p>
          <p class="truncate text-xs text-slate-500 dark:text-dark-400">{{ t('dashboard.generateNewKey') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-slate-400 transition-colors group-hover:text-primary-500 dark:text-dark-500" />
      </button>

      <!-- Model Plaza -->
      <button
        v-if="!authStore.isSimpleMode && modelPlazaEnabled"
        @click="router.push({ path: '/model-plaza', query: { embedded: '1' } })"
        class="group flex w-full items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 text-left transition-all duration-200 hover:border-accent-400/45 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-accent-400/40 dark:hover:bg-dark-900"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl border border-accent-500/25 bg-accent-500/10 text-accent-600 transition-transform group-hover:scale-105 dark:text-accent-400">
          <Icon name="grid" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-slate-900 dark:text-white">{{ t('dashboard.explorePlaza') }}</p>
          <p class="truncate text-xs text-slate-500 dark:text-dark-400">{{ t('dashboard.explorePlazaDesc') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-slate-400 transition-colors group-hover:text-accent-500 dark:text-dark-500" />
      </button>

      <!-- View Usage -->
      <button
        @click="router.push('/usage')"
        class="group flex w-full items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 text-left transition-all duration-200 hover:border-emerald-400/45 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-emerald-400/40 dark:hover:bg-dark-900"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl border border-emerald-500/25 bg-emerald-500/10 text-emerald-600 transition-transform group-hover:scale-105 dark:text-emerald-400">
          <Icon name="chart" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-slate-900 dark:text-white">{{ t('dashboard.viewUsage') }}</p>
          <p class="truncate text-xs text-slate-500 dark:text-dark-400">{{ t('dashboard.checkDetailedLogs') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-slate-400 transition-colors group-hover:text-emerald-500 dark:text-dark-500" />
      </button>

      <!-- Batch Image Assistant -->
      <button
        v-if="canUseBatchImage"
        @click="router.push('/batch-image')"
        class="group flex w-full items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 text-left transition-all duration-200 hover:border-sky-400/45 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-sky-400/40 dark:hover:bg-dark-900"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl border border-sky-500/25 bg-sky-500/10 text-sky-600 transition-transform group-hover:scale-105 dark:text-sky-400">
          <Icon name="sparkles" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-slate-900 dark:text-white">{{ t('dashboard.batchImageAgent') }}</p>
          <p class="truncate text-xs text-slate-500 dark:text-dark-400">{{ t('dashboard.batchImageAgentDesc') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-slate-400 transition-colors group-hover:text-sky-500 dark:text-dark-500" />
      </button>

      <!-- Redeem Code -->
      <button
        @click="router.push('/redeem')"
        class="group flex w-full items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5 text-left transition-all duration-200 hover:border-amber-400/45 hover:bg-white dark:border-cyan-500/15 dark:bg-dark-900/60 dark:hover:border-amber-400/40 dark:hover:bg-dark-900"
      >
        <div class="flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-xl border border-amber-500/25 bg-amber-500/10 text-amber-600 transition-transform group-hover:scale-105 dark:text-amber-400">
          <Icon name="gift" size="md" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm font-medium text-slate-900 dark:text-white">{{ t('dashboard.redeemCode') }}</p>
          <p class="truncate text-xs text-slate-500 dark:text-dark-400">{{ t('dashboard.addBalanceWithCode') }}</p>
        </div>
        <Icon name="chevronRight" size="md" class="text-slate-400 transition-colors group-hover:text-amber-500 dark:text-dark-500" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const router = useRouter()
const { t } = useI18n()
const authStore = useAuthStore()
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

onMounted(() => {
  void refreshBatchImageAccess()
})
</script>
