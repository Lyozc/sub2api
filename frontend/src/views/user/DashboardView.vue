<template>
  <AppLayout>
    <div class="dashboard-ledger">
      <header class="dashboard-heading">
        <h1>{{ t('dashboard.title') }}</h1>
      </header>

      <div class="dashboard-opening" :class="{ 'is-simple': authStore.isSimpleMode }">
        <section v-if="!authStore.isSimpleMode" class="dashboard-panel dashboard-creations" aria-labelledby="dashboard-studio-title">
          <div class="dashboard-section-head">
            <h2 id="dashboard-studio-title">{{ t('dashboard.recentCreations') }}</h2>
            <router-link to="/studio" class="dashboard-text-link">{{ t('dashboard.launchStudio') }}</router-link>
          </div>
          <ul v-if="recentCreations.length" class="dashboard-creations-list">
            <li v-for="item in recentCreations" :key="item.id">
              <router-link :to="{ path: '/studio', query: { tab: item.tab } }" class="dashboard-creation-item">
                <span class="dashboard-creation-thumb" aria-hidden="true">
                  <img v-if="item.thumbUrl" :src="item.thumbUrl" alt="" loading="lazy" />
                  <video v-else-if="item.videoUrl" :src="item.videoUrl" muted playsinline preload="metadata" />
                  <Icon v-else :name="item.kind === 'video' ? 'play' : item.kind === 'image' ? 'sparkles' : 'chat'" size="sm" />
                </span>
                <span class="dashboard-creation-copy">
                  <strong>{{ item.title }}</strong>
                  <small>
                    <span class="dashboard-creation-kind">{{ creationKindLabel(item.kind) }}</span>
                    <template v-if="item.subtitle"> · {{ item.subtitle }}</template>
                    · {{ formatDateTime(new Date(item.ts).toISOString()) }}
                  </small>
                </span>
                <Icon name="arrowRight" size="xs" class="dashboard-creation-arrow" aria-hidden="true" />
              </router-link>
            </li>
          </ul>
          <div v-else class="dashboard-creations-empty" data-testid="dashboard-creations-empty">
            <p class="dashboard-creations-empty-title">{{ t('dashboard.noRecentCreations') }}</p>
            <p class="dashboard-muted">{{ t('dashboard.noRecentCreationsHint') }}</p>
            <router-link to="/studio" class="dashboard-button is-primary" data-testid="dashboard-open-studio">
              <span>{{ t('dashboard.startCreating') }}</span>
              <Icon name="arrowRight" size="xs" aria-hidden="true" />
            </router-link>
          </div>
        </section>

        <section class="dashboard-panel dashboard-balance" aria-labelledby="dashboard-balance-title">
          <div class="dashboard-section-head">
            <h2 id="dashboard-balance-title">{{ t('cyberOs.bento.availableUsd') }}</h2>
            <span v-if="user" class="dashboard-muted">{{ concurrencyText }}</span>
          </div>
          <p class="dashboard-amount tabular-nums">
            <template v-if="user"><span aria-hidden="true" class="dashboard-currency">$</span><span>{{ balanceAmount }}</span></template>
            <template v-else>—</template>
          </p>
          <p class="dashboard-muted dashboard-spend">
            <template v-if="stats">
              {{ t('cyberOs.bento.todayActual') }}
              <b class="tabular-nums">${{ formatCost(stats.today_actual_cost) }}</b>
              <template v-if="todaySaved > 0">
                <span>· {{ t('cyberOs.bento.savedLabel') }}</span>
                <b class="tabular-nums">${{ formatCost(todaySaved) }}</b>
              </template>
            </template>
            <span v-else-if="loading" role="status">{{ t('common.loading') }}</span>
            <span v-else>{{ t('dashboard.noDataAvailable') }}</span>
          </p>

          <div v-if="!authStore.isSimpleMode" class="dashboard-actions">
            <router-link
              v-if="paymentEnabled"
              :to="{ path: '/vault', query: { tab: 'recharge' } }"
              class="dashboard-button is-primary"
            >
              {{ t('cyberOs.bento.topUpNow') }}
            </router-link>
            <router-link v-else to="/vault" class="dashboard-button is-primary">
              <Icon name="creditCard" size="xs" aria-hidden="true" />
              {{ t('cyberOs.rail.wallet') }}
            </router-link>
            <button
              ref="redeemTrigger"
              type="button"
              class="dashboard-button"
              :aria-expanded="showInlineRedeem"
              aria-controls="dashboard-redeem"
              @click="toggleInlineRedeem"
            >
              <Icon name="gift" size="xs" aria-hidden="true" />
              {{ t('cyberOs.bento.quickRedeem') }}
            </button>
          </div>

          <form
            v-show="showInlineRedeem && !authStore.isSimpleMode"
            id="dashboard-redeem"
            class="dashboard-redeem"
            @submit.prevent="handleInlineRedeem"
          >
            <input
              ref="redeemInput"
              v-model="inlineRedeemCode"
              type="text"
              :aria-label="t('cyberOs.bento.quickRedeem')"
              :placeholder="t('cyberOs.bento.redeemPlaceholder')"
            />
            <button type="submit" class="dashboard-button is-primary" :disabled="!inlineRedeemCode.trim() || redeemingInline">
              {{ t(redeemingInline ? 'common.loading' : 'cyberOs.bento.redeemAction') }}
            </button>
          </form>

          <ul v-if="vaultPlatformBars.length" class="dashboard-platforms">
            <li v-for="bar in vaultPlatformBars" :key="bar.label">
              <span>{{ bar.label }}</span>
              <b class="tabular-nums">{{ bar.rightText }}</b>
              <span v-if="bar.percent !== null" class="dashboard-meter" aria-hidden="true">
                <span :style="{ width: `${bar.percent}%` }"></span>
              </span>
            </li>
          </ul>
        </section>
      </div>

      <div class="dashboard-activity">
        <section class="dashboard-panel dashboard-usage" aria-labelledby="dashboard-usage-title">
          <div class="dashboard-section-head">
            <h2 id="dashboard-usage-title">{{ t('cyberOs.bento.pulseTag') }}</h2>
            <div class="dashboard-actions">
              <div class="dashboard-range" role="group" :aria-label="t('dashboard.timeRange')">
                <button v-for="days in [7, 14, 30]" :key="days" type="button" :aria-pressed="rangeDays === days" @click="setRangeDays(days)">
                  {{ t('cyberOs.bento.rangeDays', { n: days }) }}
                </button>
              </div>
              <button type="button" class="dashboard-button is-icon" :aria-label="t('common.refresh')" @click="refreshAll">
                <Icon name="refresh" size="xs" aria-hidden="true" />
              </button>
            </div>
          </div>
          <p v-if="stats" class="dashboard-muted">
            {{ t('dashboard.usageSummary', { tokens: formatTokens(stats.total_tokens), cacheRate: cacheHitPercent }) }}
          </p>
          <dl v-if="stats" class="dashboard-metrics">
            <div><dt>{{ t('cyberOs.bento.liveRpm') }}</dt><dd>{{ formatTokens(stats.rpm || 0) }}</dd></div>
            <div><dt>{{ t('cyberOs.bento.liveTpm') }}</dt><dd>{{ formatTokens(stats.tpm || 0) }}</dd></div>
            <div><dt>{{ t('dashboard.avgResponse') }}</dt><dd>{{ formatDuration(stats.average_duration_ms || 0) }}</dd></div>
          </dl>
          <div class="dashboard-chart" :aria-busy="loadingCharts">
            <div v-if="loadingCharts && !trendData.length" class="dashboard-empty" role="status">
              <LoadingSpinner size="md" />
              <span class="sr-only">{{ t('common.loading') }}</span>
            </div>
            <div v-else-if="!trendData.length" class="dashboard-empty">
              <p>{{ t('cyberOs.bento.chartEmptyTitle') }}</p>
              <p class="dashboard-muted">{{ t('cyberOs.bento.chartEmptyDesc') }}</p>
            </div>
            <template v-else>
              <div class="dashboard-legend dashboard-muted">
                <span>{{ t('cyberOs.bento.legendTotal') }}</span>
                <span>{{ t('cyberOs.bento.legendCache') }}</span>
              </div>
              <div class="dashboard-plot-frame">
                <div class="dashboard-y-axis tabular-nums" aria-hidden="true">
                  <span v-for="tick in chartGeometry.ticks" :key="tick">{{ formatTokens(tick) }}</span>
                </div>
                <svg viewBox="0 0 680 210" class="dashboard-plot" preserveAspectRatio="none" role="img" :aria-label="t('dashboard.tokenUsageTrend')">
                  <g class="dashboard-plot-grid">
                    <line v-for="y in [5, 105, 205]" :key="y" x1="0" :y1="y" x2="680" :y2="y" />
                  </g>
                  <template v-if="chartGeometry.points.length > 1">
                    <path :d="chartGeometry.totalArea" class="dashboard-plot-area" />
                    <path :d="chartGeometry.totalLine" class="dashboard-plot-total" />
                    <path :d="chartGeometry.cacheLine" class="dashboard-plot-cache" />
                  </template>
                  <g v-for="point in chartGeometry.points" :key="point.label">
                    <circle :cx="point.x" :cy="point.y" r="3" class="dashboard-plot-dot">
                      <title>{{ point.label }} · {{ t('cyberOs.bento.requestTokens', { tokens: formatTokens(point.tokens) }) }}</title>
                    </circle>
                    <circle v-if="chartGeometry.points.length === 1" :cx="point.x" :cy="point.cy" r="2" class="dashboard-plot-cache" />
                  </g>
                </svg>
              </div>
              <div class="dashboard-dates dashboard-muted tabular-nums">
                <span v-for="point in chartGeometry.labels" :key="point.label" :style="{ left: `${point.x / 680 * 100}%` }">{{ /^\d{4}-\d{2}-\d{2}$/.test(point.label) ? point.label.slice(5) : point.label }}</span>
              </div>
            </template>
          </div>
          <ul v-if="topModelShares.length" class="dashboard-models">
            <li v-for="model in topModelShares" :key="model.model">
              <span :title="model.model">{{ model.model }}</span>
              <b class="tabular-nums">{{ model.percent }}%</b>
            </li>
          </ul>
        </section>

        <section class="dashboard-panel dashboard-recent" aria-labelledby="dashboard-recent-title">
          <div class="dashboard-section-head">
            <h2 id="dashboard-recent-title">{{ t('dashboard.recentUsage') }}</h2>
            <router-link to="/usage" class="dashboard-text-link">{{ t('dashboard.viewAllUsage') }}</router-link>
          </div>
          <div v-if="loadingUsage && !recentUsage.length" class="dashboard-empty" role="status">
            <LoadingSpinner size="md" />
            <span class="sr-only">{{ t('common.loading') }}</span>
          </div>
          <div v-else-if="!recentUsage.length" class="dashboard-empty">
            <p>{{ t('dashboard.noUsageRecords') }}</p>
            <p class="dashboard-muted">{{ t('dashboard.recentUsageHint') }}</p>
          </div>
          <ul v-else class="dashboard-calls" :aria-busy="loadingUsage">
            <li v-for="log in recentUsage" :key="log.id">
              <button type="button" @click="activeTraceLog = log">
                <span class="dashboard-call-main">
                  <strong>{{ log.model }}</strong>
                  <small>{{ formatDateTime(log.created_at) }} · {{ t('cyberOs.bento.requestTokens', { tokens: formatTokens((log.input_tokens || 0) + (log.output_tokens || 0)) }) }}</small>
                </span>
                <span class="dashboard-call-cost tabular-nums">
                  <strong>${{ formatCost(log.actual_cost) }}</strong>
                  <small v-if="log.duration_ms">{{ formatDuration(log.duration_ms) }}</small>
                </span>
                <Icon name="chevronRight" size="xs" aria-hidden="true" />
              </button>
            </li>
          </ul>
        </section>
      </div>

      <section v-if="showGettingStarted" class="dashboard-panel dashboard-start" aria-labelledby="dashboard-start-title">
        <div class="dashboard-section-head">
          <h2 id="dashboard-start-title">{{ t('cyberOs.start.title') }}</h2>
          <span class="dashboard-muted">{{ t('cyberOs.start.progress', { done: gettingStartedDone, total: gettingStartedSteps.length }) }}</span>
        </div>
        <ol class="dashboard-steps">
          <li v-for="(step, index) in gettingStartedSteps" :key="step.key">
            <span class="dashboard-step-index" aria-hidden="true">
              <Icon v-if="step.done" name="check" size="xs" />
              <template v-else>{{ index + 1 }}</template>
            </span>
            <div>
              <strong>{{ step.title }}</strong>
              <span v-if="step.done" class="sr-only">{{ t('cyberOs.start.done') }}</span>
              <p class="dashboard-muted">{{ step.desc }}</p>
              <router-link v-if="!step.done && step.to" :to="step.to" class="dashboard-text-link">{{ step.action }}</router-link>
              <button v-else-if="!step.done && step.onClick" type="button" class="dashboard-text-link" :disabled="step.disabled" @click="step.onClick">
                {{ step.action }}
              </button>
            </div>
          </li>
        </ol>
      </section>

      <section class="dashboard-panel dashboard-connect" aria-labelledby="dashboard-connect-title">
        <div class="dashboard-section-head">
          <h2 id="dashboard-connect-title">{{ t('cyberOs.bento.sandboxTag') }}</h2>
          <span v-if="measuredLatencyMs !== null" class="dashboard-muted tabular-nums">{{ t('cyberOs.bento.latencyLabel', { ms: measuredLatencyMs }) }}</span>
        </div>
        <div class="dashboard-connect-controls">
          <div class="dashboard-range" role="group" :aria-label="t('dashboard.clientTools')">
            <button v-for="tab in sandboxTabs" :key="tab.id" type="button" :aria-pressed="activeSandbox === tab.id" @click="activeSandbox = tab.id">
              {{ tab.label }}
            </button>
          </div>
          <select v-if="userKeys.length" v-model="selectedKeyId" :aria-label="t('cyberOs.devHub.keyLabel')">
            <option v-for="key in userKeys" :key="key.id" :value="key.id">{{ key.name }} ({{ maskApiKey(key.key) }})</option>
          </select>
          <router-link v-else-if="keysLoaded" :to="{ path: '/keys', query: { create: '1' } }" class="dashboard-text-link">
            {{ t('cyberOs.bento.noActiveKey') }}
          </router-link>
        </div>
        <div class="dashboard-snippet">
          <pre><code>{{ displaySnippet }}</code></pre>
          <div class="dashboard-actions">
            <button v-if="activeSandbox === 'cherry' && cherryDeepLink" type="button" class="dashboard-button" @click="openCherryDeepLink">
              {{ t('cyberOs.devHub.openDeepLink') }}
            </button>
            <button
              v-if="keysLoaded && !selectedKey"
              type="button"
              data-testid="quick-create-key-copy"
              class="dashboard-button is-primary"
              :disabled="creatingQuickKey"
              @click="createDefaultKeyAndCopy"
            >
              {{ t(creatingQuickKey ? 'common.loading' : 'cyberOs.bento.quickCreateAndCopy') }}
            </button>
            <button type="button" class="dashboard-button" :class="{ 'is-primary': selectedKey }" :disabled="!selectedKey" @click="copySnippet">
              <Icon :name="copiedSnippet ? 'check' : 'copy'" size="xs" aria-hidden="true" />
              {{ t(copiedSnippet ? 'cyberOs.bento.copied' : 'cyberOs.bento.copySnippet') }}
            </button>
          </div>
        </div>
      </section>
    </div>

    <!-- 调用详情抽屉 -->
    <Teleport to="body">
      <transition name="modal">
        <div
          v-if="activeTraceLog"
          class="client-overlay--proof fixed inset-0 z-[150] flex justify-end bg-black/50"
          @click.self="activeTraceLog = null"
        >
          <aside
            ref="traceDrawerRef"
            tabindex="-1"
            role="dialog"
            aria-modal="true"
            :aria-label="t('cyberOs.bento.drawerTitle')"
            class="dashboard-trace flex h-full w-full max-w-md flex-col justify-between p-5 sm:p-6"
          >
            <div class="space-y-5 overflow-y-auto">
              <div class="dashboard-trace-rule flex items-center justify-between border-b pb-4">
                <h2 class="text-base font-bold">
                  {{ t('cyberOs.bento.drawerTitle') }}
                </h2>
                <button
                  type="button"
                  class="dashboard-button is-icon"
                  :aria-label="t('common.close')"
                  @click="activeTraceLog = null"
                >
                  <Icon name="x" size="sm" aria-hidden="true" />
                </button>
              </div>

              <div>
                <div class="dashboard-muted">{{ t('cyberOs.bento.reqModel') }}</div>
                <div class="mt-1 break-words text-lg font-bold">{{ activeTraceLog.model }}</div>
                <div class="dashboard-muted mt-1 tabular-nums">#{{ activeTraceLog.id }} · {{ formatDateTime(activeTraceLog.created_at) }}</div>
              </div>

              <div class="dashboard-trace-fields grid grid-cols-2 gap-3 rounded-md border p-4 tabular-nums">
                <div>
                  <div class="dashboard-muted">{{ t('dashboard.input') }}</div>
                  <div class="mt-0.5 text-sm font-bold">{{ (activeTraceLog.input_tokens || 0).toLocaleString() }}</div>
                </div>
                <div>
                  <div class="dashboard-muted">{{ t('dashboard.output') }}</div>
                  <div class="mt-0.5 text-sm font-bold">{{ (activeTraceLog.output_tokens || 0).toLocaleString() }}</div>
                </div>
                <div>
                  <div class="dashboard-muted">{{ t('cyberOs.bento.reqCache') }}</div>
                  <div class="mt-0.5 text-sm font-bold">
                    {{ ((activeTraceLog.cache_read_tokens || 0) + (activeTraceLog.cache_creation_tokens || 0)).toLocaleString() }}
                  </div>
                </div>
                <div>
                  <div class="dashboard-muted">{{ t('cyberOs.bento.reqDuration') }}</div>
                  <div class="mt-0.5 text-sm font-bold">
                    {{ activeTraceLog.duration_ms ? formatDuration(activeTraceLog.duration_ms) : '-' }}
                  </div>
                </div>
              </div>

              <div class="dashboard-trace-fields rounded-md border p-4">
                <div class="dashboard-muted">{{ t('cyberOs.bento.reqCost') }}</div>
                <div class="mt-1 flex items-baseline gap-2 tabular-nums">
                  <span class="text-2xl font-bold">${{ formatCost(activeTraceLog.actual_cost) }}</span>
                  <span class="dashboard-muted line-through">${{ formatCost(activeTraceLog.total_cost) }}</span>
                </div>
              </div>
            </div>

            <div class="dashboard-trace-rule flex flex-wrap gap-3 border-t pt-4">
              <button type="button" class="dashboard-button flex-1" @click="activeTraceLog = null">
                {{ t('common.close') }}
              </button>
              <router-link to="/usage" class="dashboard-button is-primary flex-1" @click="activeTraceLog = null">
                {{ t('cyberOs.bento.viewFullLogs') }}
              </router-link>
            </div>
          </aside>
        </div>
      </transition>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { keysAPI, redeemAPI } from '@/api'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import { getMyPlatformQuotas } from '@/api/user'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import type { ApiKey, ModelStat, PlatformQuotaItem, TrendDataPoint, UsageLog } from '@/types'
import { formatCostFixed as formatCost, formatDateLocalInput, formatDateTime, formatTokensK as formatTokens } from '@/utils/format'
import { maskApiKey } from '@/utils/maskApiKey'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { useClipboard } from '@/composables/useClipboard'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { useRecentStudioCreations, type RecentStudioCreation } from '@/composables/useRecentStudioCreations'

const { recentCreations } = useRecentStudioCreations(4)

function creationKindLabel(kind: RecentStudioCreation['kind']): string {
  if (kind === 'image') return t('dashboard.kindImage')
  if (kind === 'video') return t('dashboard.kindVideo')
  return t('dashboard.kindChat')
}

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)
const balanceAmount = computed(() => Number(user.value?.balance ?? 0).toLocaleString(locale.value, {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2
}))
// 在线支付关闭时不显示充值入口（兑换码入口保留）。
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))

const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingUsage = ref(false)
const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[]>([])
const userKeys = ref<ApiKey[]>([])
const selectedKeyId = ref<number | null>(null)

const rangeDays = ref(7)
const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))

const showInlineRedeem = ref(false)
const inlineRedeemCode = ref('')
const redeemingInline = ref(false)
const redeemInput = ref<HTMLInputElement>()
const redeemTrigger = ref<HTMLButtonElement>()
const activeTraceLog = ref<UsageLog | null>(null)
// 调用详情抽屉：Esc 关闭、焦点留在抽屉内，关闭后回到被点击的那一行
const traceDrawerRef = ref<HTMLElement>()
useStudioDialog(traceDrawerRef, () => { activeTraceLog.value = null }, computed(() => activeTraceLog.value !== null))
// 浏览器到网关 /health 的往返耗时；未测到时为 null，界面不显示。
const measuredLatencyMs = ref<number | null>(null)

// 用户并发上限：0 或负数表示不限（与后端 AcquireUserSlot 语义一致）。
const concurrencyText = computed(() => {
  const limit = Number(user.value?.concurrency || 0)
  return limit > 0
    ? t('cyberOs.bento.concurrencyLimit', { count: limit })
    : t('cyberOs.bento.concurrencyUnlimited')
})

const todaySaved = computed(() => {
  const std = Number(stats.value?.today_cost || 0)
  const act = Number(stats.value?.today_actual_cost || 0)
  return Math.max(0, std - act)
})

const cacheHitPercent = computed(() => {
  const totalIn = Number(stats.value?.total_input_tokens || 0)
  const cacheRead = Number(stats.value?.total_cache_read_tokens || 0)
  const denom = totalIn + cacheRead
  if (denom <= 0) return '0.0'
  return ((cacheRead / denom) * 100).toFixed(1)
})

const vaultPlatformBars = computed(() => {
  const quotas = platformQuotas.value.filter((q) => q.daily_limit_usd != null && q.daily_limit_usd > 0)
  if (quotas.length > 0) {
    return quotas.slice(0, 3).map((q) => {
      const used = Number(q.daily_usage_usd || 0)
      const lim = Number(q.daily_limit_usd || 1)
      return {
        label: q.platform.toUpperCase(),
        rightText: `$${used.toFixed(1)}/$${lim.toFixed(0)}`,
        percent: Math.min(100, Math.max(0, (used / lim) * 100))
      }
    })
  }
  const byPlat = stats.value?.by_platform ?? []
  if (byPlat.length > 0) {
    return byPlat.slice(0, 3).map((p) => ({
      label: p.platform.toUpperCase(),
      rightText: `$${p.total_actual_cost.toFixed(2)}`,
      percent: null
    }))
  }
  return []
})

// ==================== Instant Gateway Sandbox ====================
type SandboxType = 'claude' | 'cursor' | 'cherry' | 'python' | 'curl'
const activeSandbox = ref<SandboxType>('claude')
const sandboxTabs: Array<{ id: SandboxType; label: string }> = [
  { id: 'claude', label: 'Claude Code' },
  { id: 'cursor', label: 'Cursor IDE' },
  { id: 'cherry', label: 'Cherry Studio' },
  { id: 'python', label: 'Python SDK' },
  { id: 'curl', label: 'cURL' }
]

const resolvedOrigin = computed(() => {
  const configured = appStore.cachedPublicSettings?.api_base_url?.trim()
  if (configured) return configured.replace(/\/v1\/?$/, '')
  return typeof window !== 'undefined' ? window.location.origin : 'https://api.sub2api.ai'
})

const KEY_PLACEHOLDER = 'sk-your-sub2api-key'

const selectedKey = computed(() => userKeys.value.find((k) => k.id === selectedKeyId.value) ?? null)

const cherryDeepLink = computed(() => {
  const found = selectedKey.value
  if (!found?.key) return ''
  const payload = {
    id: 'sub2api',
    baseUrl: `${resolvedOrigin.value}/v1`,
    apiKey: found.key
  }
  try {
    return `cherrystudio://providers/api-keys?v=1&data=${encodeURIComponent(btoa(JSON.stringify(payload)))}`
  } catch {
    return ''
  }
})

function buildSnippet(key: string): string {
  const host = resolvedOrigin.value
  switch (activeSandbox.value) {
    case 'claude':
      return `export ANTHROPIC_BASE_URL="${host}"\nexport ANTHROPIC_AUTH_TOKEN="${key}"`
    case 'cursor':
      return `OpenAI Base URL: ${host}/v1\nAPI Key:         ${key}`
    case 'cherry':
      return `API Host: ${host}\nAPI Key:  ${key}`
    case 'python':
      return `from openai import OpenAI\nclient = OpenAI(base_url="${host}/v1", api_key="${key}")`
    case 'curl':
    default:
      return `curl ${host}/v1/chat/completions -H "Authorization: Bearer ${key}" \\\n  -H "Content-Type: application/json" -d '{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"Hi"}]}'`
  }
}

// 页面上只显示打码后的密钥，避免截屏或共享屏幕时泄露；复制时才写入完整密钥。
const displaySnippet = computed(() => buildSnippet(selectedKey.value?.key ? maskApiKey(selectedKey.value.key) : KEY_PLACEHOLDER))
const copySnippetText = computed(() => buildSnippet(selectedKey.value?.key || KEY_PLACEHOLDER))

const copiedSnippet = ref(false)
const copiedOnce = ref(false)
const creatingQuickKey = ref(false)
const { copyToClipboard } = useClipboard()
async function copySnippet() {
  if (!selectedKey.value) return
  const ok = await copyToClipboard(copySnippetText.value, t('cyberOs.bento.copied'))
  if (!ok) return
  copiedOnce.value = true
  copiedSnippet.value = true
  setTimeout(() => { copiedSnippet.value = false }, 1600)
}

async function createDefaultKeyAndCopy() {
  if (creatingQuickKey.value) return
  creatingQuickKey.value = true
  try {
    const created = await keysAPI.create(t('cyberOs.bento.defaultKeyName'))
    userKeys.value = [created, ...userKeys.value]
    selectedKeyId.value = created.id
    await copySnippet()
  } catch (err: any) {
    appStore.showError(err?.message || t('common.error'))
  } finally {
    creatingQuickKey.value = false
  }
}

function openCherryDeepLink() {
  if (cherryDeepLink.value) window.location.href = cherryDeepLink.value
}

function formatDuration(ms: number) {
  if (!ms || ms <= 0) return '0ms'
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${Math.round(ms)}ms`
}

// ==================== SVG Pulse Geometry ====================
const chartGeometry = computed(() => {
  const list = trendData.value
  const W = 680
  const H = 205
  if (!list.length) {
    return {
      totalLine: `M0,${H} L${W},${H}`,
      totalArea: `M0,${H} L${W},${H} Z`,
      cacheLine: `M0,${H} L${W},${H}`,
      points: [] as Array<{ x: number; y: number; cy: number; label: string; tokens: number }>,
      labels: [] as Array<{ x: number; label: string }>,
      ticks: [] as number[]
    }
  }
  const peak = Math.max(...list.map(d => Math.max(d.total_tokens || 0, cacheTokensForDay(d))), 1)
  const unit = 10 ** Math.floor(Math.log10(Math.max(1, peak / 2)))
  const midpoint = Math.ceil(peak / (2 * unit)) * unit
  const maxVal = 2 * midpoint
  const pts = list.map((d, idx) => {
    const x = list.length === 1 ? W / 2 : Math.round((idx / (list.length - 1)) * W)
    const y = Math.round(H - ((d.total_tokens || 0) / maxVal) * (H - 5))
    const cy = Math.round(H - (cacheTokensForDay(d) / maxVal) * (H - 5))
    return { x, y, cy, label: d.date, tokens: d.total_tokens || 0 }
  })
  const totalLine = 'M' + pts.map(p => `${p.x},${p.y}`).join(' L')
  const cacheLine = 'M' + pts.map(p => `${p.x},${p.cy}`).join(' L')
  const step = Math.max(1, Math.ceil((pts.length - 1) / 4))
  const labels = pts.filter((_, idx) => idx % step === 0 || idx === pts.length - 1)
  return {
    ticks: [maxVal, midpoint, 0],
    totalLine,
    totalArea: `${totalLine} L${W},${H} L0,${H} Z`,
    cacheLine,
    points: pts,
    labels
  }
})

function cacheTokensForDay(day: TrendDataPoint) {
  return (day.cache_read_tokens || 0) + (day.cache_creation_tokens || 0)
}

const topModelShares = computed(() => {
  const list = modelStats.value
  const sum = list.reduce((acc, m) => acc + (m.total_tokens || 0), 0)
  if (!list.length || sum <= 0) return []
  return list.slice(0, 4).map((m) => ({
    model: m.model,
    percent: Math.round(((m.total_tokens || 0) / sum) * 100)
  }))
})

// ==================== Data Loaders ====================
async function toggleInlineRedeem() {
  showInlineRedeem.value = !showInlineRedeem.value
  if (showInlineRedeem.value) {
    await nextTick()
    redeemInput.value?.focus()
  }
}

async function handleInlineRedeem() {
  const code = inlineRedeemCode.value.trim()
  if (!code || redeemingInline.value) return
  redeemingInline.value = true
  try {
    const res = await redeemAPI.redeem(code)
    appStore.showSuccess(res.message || t('redeem.codeRedeemSuccess'))
    inlineRedeemCode.value = ''
    showInlineRedeem.value = false
    redeemTrigger.value?.focus()
    await authStore.refreshUser()
  } catch (err: any) {
    appStore.showError(err?.message || t('redeem.failedToRedeem'))
  } finally {
    redeemingInline.value = false
  }
}

async function measureGatewayLatency() {
  const t0 = performance.now()
  try {
    const res = await fetch('/health', { method: 'GET', cache: 'no-store' })
    measuredLatencyMs.value = res.ok ? Math.round(performance.now() - t0) : null
  } catch {
    measuredLatencyMs.value = null
  }
}

function setRangeDays(days: number) {
  rangeDays.value = days
  startDate.value = formatDateLocalInput(new Date(Date.now() - (days - 1) * 86400000))
  endDate.value = formatDateLocalInput(new Date())
  void loadCharts()
}

async function loadStats() {
  loading.value = true
  try {
    await authStore.refreshUser().catch(() => {})
    stats.value = await usageAPI.getDashboardStats()
  } catch (err) {
    console.error('Failed to load dashboard stats:', err)
  } finally {
    loading.value = false
  }
}

async function loadCharts() {
  loadingCharts.value = true
  try {
    const [tr, md] = await Promise.all([
      usageAPI.getDashboardTrend({ start_date: startDate.value, end_date: endDate.value, granularity: 'day' }),
      usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })
    ])
    trendData.value = tr.trend || []
    modelStats.value = md.models || []
  } catch (err) {
    console.error('Failed to load charts:', err)
  } finally {
    loadingCharts.value = false
  }
}

async function loadRecent() {
  loadingUsage.value = true
  try {
    const res = await usageAPI.getByDateRange(startDate.value, endDate.value)
    recentUsage.value = (res.items || []).slice(0, 5)
  } catch (err) {
    console.error('Failed to load recent usage:', err)
  } finally {
    loadingUsage.value = false
  }
}

async function loadKeysAndQuotas() {
  const [qRes, kRes] = await Promise.allSettled([
    getMyPlatformQuotas(),
    keysAPI.list(1, 20)
  ])
  if (qRes.status === 'fulfilled') {
    platformQuotas.value = qRes.value.platform_quotas ?? []
  }
  if (kRes.status === 'fulfilled' && kRes.value?.items) {
    const active = kRes.value.items.filter((k) => k.status === 'active')
    userKeys.value = active
    if (active.length > 0 && selectedKeyId.value == null) {
      selectedKeyId.value = active[0].id
    }
  }
  keysLoaded.value = true
}

// ==================== 新用户上手引导 ====================
const keysLoaded = ref(false)
const hasAnyUsage = computed(() => Number(stats.value?.total_requests || 0) > 0)
const gettingStartedSteps = computed(() => [
  {
    key: 'key',
    title: t('cyberOs.start.stepKey'),
    desc: t('cyberOs.start.stepKeyDesc'),
    done: userKeys.value.length > 0,
    action: t('cyberOs.start.stepKeyAction'),
    to: { path: '/keys', query: { create: '1' } },
    onClick: undefined as undefined | (() => void),
    disabled: false
  },
  {
    key: 'copy',
    title: t('cyberOs.start.stepCopy'),
    desc: t('cyberOs.start.stepCopyDesc'),
    done: copiedOnce.value || hasAnyUsage.value,
    action: t('cyberOs.bento.copySnippet'),
    to: undefined,
    onClick: () => void copySnippet(),
    disabled: userKeys.value.length === 0
  },
  {
    key: 'call',
    title: t('cyberOs.start.stepCall'),
    desc: t('cyberOs.start.stepCallDesc'),
    done: hasAnyUsage.value,
    action: t('cyberOs.start.stepCallAction'),
    to: authStore.isSimpleMode ? undefined : '/studio',
    onClick: undefined,
    disabled: false
  }
])
const gettingStartedDone = computed(() => gettingStartedSteps.value.filter((s) => s.done).length)
// 有密钥且已经产生过调用，就不再打扰老用户
const showGettingStarted = computed(() => keysLoaded.value && !!stats.value && !(userKeys.value.length > 0 && hasAnyUsage.value))

function refreshAll() {
  void loadStats()
  void loadCharts()
  void loadRecent()
  void loadKeysAndQuotas()
  void measureGatewayLatency()
}

onMounted(() => {
  refreshAll()
})
</script>

<style scoped>
.dashboard-ledger {
  display: grid;
  gap: 22px;
  color: var(--client-ink);
}
.dashboard-heading h1 {
  margin: 0;
  font-size: 1.75rem;
  font-weight: 720;
  letter-spacing: -0.028em;
  line-height: 1.25;
}
.dashboard-opening,
.dashboard-activity {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}
.dashboard-panel {
  min-width: 0;
  padding: 20px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-panel-radius);
  background: var(--client-panel);
  box-shadow: var(--client-card-shadow);
}
.dashboard-section-head {
  display: flex;
  min-height: 36px;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
}
.dashboard-section-head h2 {
  margin: 0;
  font-size: 1rem;
  font-weight: 680;
  letter-spacing: -0.012em;
  line-height: 1.35;
}
.dashboard-muted {
  color: var(--client-muted);
  font-size: 0.8125rem;
  line-height: 1.5;
}
.dashboard-amount {
  margin: 12px 0 8px;
  overflow-wrap: anywhere;
  font-size: 2.875rem;
  font-weight: 700;
  letter-spacing: -0.035em;
  line-height: 1.12;
}
.dashboard-spend {
  min-height: 1.5em;
}
.dashboard-spend b {
  margin-inline-start: 3px;
  color: var(--client-ink);
}
.dashboard-spend span + b { margin-inline-end: 2px; }
.dashboard-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.dashboard-balance > .dashboard-actions,
.dashboard-redeem {
  margin-top: 16px;
}
.dashboard-button,
.dashboard-redeem input,
.dashboard-connect-controls select {
  display: inline-flex;
  min-height: 38px;
  max-width: 100%;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-control-radius);
  padding: 6px 12px;
  background: var(--client-panel);
  color: var(--client-ink);
  font-size: 0.8125rem;
  line-height: 1.35;
  font-weight: 600;
  transition: background-color 150ms ease, border-color 150ms ease, transform 120ms ease, box-shadow 150ms ease;
}
.dashboard-button.is-primary {
  border-color: var(--client-cta, var(--client-accent));
  background: var(--client-cta, var(--client-accent));
  color: var(--client-on-cta, var(--client-on-accent));
  box-shadow: 0 1px 2px rgb(0 0 0 / 12%);
}
.dashboard-button.is-icon { width: 38px; padding: 0; }
.dashboard-button:not([disabled]):hover {
  border-color: var(--client-line-strong);
  background: var(--client-hover);
}
.dashboard-button.is-primary:not([disabled]):hover {
  border-color: var(--client-cta-hover, color-mix(in srgb, var(--client-accent) 88%, var(--client-ink)));
  background: var(--client-cta-hover, color-mix(in srgb, var(--client-accent) 88%, var(--client-ink)));
}
.dashboard-button:not([disabled]):active {
  transform: scale(0.98);
}
.dashboard-button:disabled,
.dashboard-text-link:disabled { opacity: 0.55; cursor: not-allowed; }
.dashboard-ledger :is(a, button):focus-visible {
  outline: 2px solid var(--client-accent);
  outline-offset: 2px;
}
.dashboard-ledger :is(input, select):focus-visible {
  outline: none;
  border-color: var(--client-accent);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--client-accent) 26%, transparent);
}
.dashboard-redeem {
  display: flex;
  align-items: stretch;
  gap: 8px;
}
.dashboard-redeem input {
  min-width: 0;
  flex: 1;
  background: var(--client-elevated);
  font-weight: 400;
}
.dashboard-redeem input::placeholder {
  color: var(--client-muted);
  opacity: 1;
}
.dashboard-platforms,
.dashboard-models {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 128px), 1fr));
  gap: 8px 12px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid var(--client-line);
}
.dashboard-platforms li,
.dashboard-models li {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 2px 8px;
  font-size: 0.75rem;
}
.dashboard-platforms li > span:first-child,
.dashboard-models li > span:first-child { overflow: hidden; text-overflow: ellipsis; }
.dashboard-meter {
  flex: 1 0 100%;
  overflow: hidden;
  height: 4px;
  border-radius: 999px;
  background: var(--client-line);
}
.dashboard-meter > span {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--client-accent);
}
.dashboard-creations {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.dashboard-creations-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.dashboard-creation-item {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 70px;
  padding: 10px 12px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
  color: var(--client-ink);
  transition: border-color 150ms ease, background-color 150ms ease, transform 150ms ease;
}
.dashboard-creation-item:hover {
  border-color: color-mix(in srgb, var(--client-accent) 45%, var(--client-line));
  background: var(--client-hover);
  transform: translateY(-1px);
}
.dashboard-creation-thumb {
  display: grid;
  width: 48px;
  height: 48px;
  flex-shrink: 0;
  place-items: center;
  overflow: hidden;
  border-radius: 10px;
  border: 1px solid var(--client-line);
  background: var(--client-panel);
  color: var(--client-accent);
}
.dashboard-creation-thumb :is(img, video) {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.dashboard-creation-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}
.dashboard-creation-copy strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.875rem;
  font-weight: 650;
  line-height: 1.35;
}
.dashboard-creation-copy small,
.dashboard-call-main small,
.dashboard-call-cost small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--client-muted);
  font-size: 0.75rem;
}
.dashboard-creation-kind {
  font-weight: 600;
  color: var(--client-ink);
}
.dashboard-creation-arrow {
  flex-shrink: 0;
  color: var(--client-muted);
  transition: transform 150ms ease, color 150ms ease;
}
.dashboard-creation-item:hover .dashboard-creation-arrow {
  color: var(--client-accent);
  transform: translateX(2px);
}
.dashboard-creation-item:hover strong,
.dashboard-calls button:hover strong { color: var(--client-accent); }
.dashboard-creations-empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 8px;
  padding: 16px;
  border: 1px dashed var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}
.dashboard-creations-empty-title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 650;
  color: var(--client-ink);
}
.dashboard-creations-empty > .dashboard-button {
  margin-top: 4px;
}
@media (max-width: 639px) {
  .dashboard-creations-list {
    grid-template-columns: minmax(0, 1fr);
  }
}

/* Signature Balance Pass: Apple Card / Cash inspired obsidian-ink pass */
.dashboard-balance {
  --client-panel: #17161f;
  --client-elevated: #23222e;
  --client-hover: #262533;
  --client-line: #323042;
  --client-line-strong: #45425a;
  --client-ink: #f5f5f7;
  --client-muted: #bdbcc8;
  --client-accent: #cbbdff;
  --client-accent-soft: #2b2442;
  --client-on-accent: #140d26;
  align-self: stretch;
  display: flex;
  flex-direction: column;
  background:
    radial-gradient(125% 95% at 0% 0%, rgb(139 92 246 / 16%), transparent 58%),
    linear-gradient(180deg, #1b1a24 0%, #14131b 100%);
  color: var(--client-ink);
  box-shadow: 0 8px 24px -12px rgb(15 12 30 / 35%), inset 0 1px 0 rgb(255 255 255 / 9%);
}
:global(.dark) .dashboard-balance {
  --client-panel: #191c2e;
  --client-elevated: #232740;
  --client-hover: #282c48;
  --client-line: #303554;
  --client-line-strong: #434972;
  --client-ink: #f0f1fa;
  --client-muted: #aeb4d4;
  --client-accent: #a5b4fc;
  --client-accent-soft: #252a54;
  --client-on-accent: #0f1126;
  --client-cta: #575be6;
  --client-cta-hover: #5f63eb;
  --client-on-cta: #ffffff;
  background:
    radial-gradient(125% 95% at 0% 0%, rgb(99 102 241 / 24%), transparent 60%),
    linear-gradient(180deg, #1d2138 0%, #151829 100%);
  box-shadow: 0 12px 30px -14px rgb(4 5 16 / 68%), inset 0 1px 0 rgb(210 218 255 / 10%);
}
.dashboard-balance .dashboard-button:not(.is-primary) {
  background: rgb(255 255 255 / 6%);
  border-color: rgb(255 255 255 / 14%);
}
.dashboard-balance .dashboard-button:not(.is-primary):hover:not([disabled]) {
  background: rgb(255 255 255 / 12%);
  border-color: rgb(255 255 255 / 24%);
}
.dashboard-balance .dashboard-section-head {
  min-height: 28px;
  justify-content: space-between;
}
.dashboard-balance .dashboard-section-head h2 { font-size: 0.875rem; font-weight: 620; }
.dashboard-balance .dashboard-spend { margin-bottom: auto; }
.dashboard-balance > .dashboard-actions { padding-top: 12px; }
.dashboard-currency {
  padding-inline-end: 0.12em;
  color: var(--client-muted);
  font-size: 0.6em;
  font-weight: 540;
}

/* Apple Segmented Control for range & client tool tabs */
.dashboard-range {
  display: inline-flex;
  max-width: 100%;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}
.dashboard-range button {
  min-height: 32px;
  padding: 4px 10px;
  border-radius: var(--client-segment-radius);
  color: var(--client-muted);
  font-size: 0.8125rem;
  font-weight: 600;
  transition: background-color 150ms ease, color 150ms ease, box-shadow 150ms ease;
}
.dashboard-range button:hover {
  color: var(--client-ink);
}
.dashboard-range button[aria-pressed='true'] {
  background: var(--client-thumb);
  color: var(--client-ink);
  box-shadow: var(--client-thumb-shadow);
}
.dashboard-chart { margin-top: 12px; }
.dashboard-metrics {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin: 15px 0 16px;
  padding-block: 12px;
  border-block: 1px solid var(--client-line);
  color: var(--client-muted);
  font-size: 0.75rem;
}
.dashboard-metrics > div { display: grid; align-content: start; gap: 3px; padding-inline-start: 14px; }
.dashboard-metrics > div:first-child { padding-inline-start: 0; }
.dashboard-metrics > div + div { border-inline-start: 1px solid var(--client-line); }
.dashboard-metrics dd { color: var(--client-ink); font-size: 1.125rem; font-variant-numeric: tabular-nums; font-weight: 660; }
.dashboard-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 16px;
}
.dashboard-legend span::before {
  display: inline-block;
  width: 16px;
  margin-inline-end: 6px;
  border-top: 2px solid var(--client-accent);
  vertical-align: middle;
  content: '';
}
.dashboard-legend span + span::before {
  border-top: 2px dashed var(--client-signal);
}
.dashboard-plot-frame {
  display: grid;
  grid-template-columns: 3.1rem minmax(0, 1fr);
  align-items: stretch;
  margin-top: 10px;
}
.dashboard-y-axis {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  color: var(--client-muted);
  font-size: 0.6875rem;
  font-weight: 500;
  line-height: 1;
}
.dashboard-plot {
  display: block;
  width: 100%;
  height: 156px;
  overflow: visible;
}
.dashboard-plot-grid { stroke: var(--client-line); }
.dashboard-plot-area { fill: var(--client-accent-soft); }
.dashboard-plot-total,
.dashboard-plot-cache,
.dashboard-plot-dot {
  fill: none;
  stroke-width: 2;
  vector-effect: non-scaling-stroke;
}
.dashboard-plot-total,
.dashboard-plot-dot { stroke: var(--client-accent); }
.dashboard-plot-cache { stroke: var(--client-signal); stroke-dasharray: 5 4; }
.dashboard-plot-dot { fill: var(--client-panel); }
.dashboard-dates {
  position: relative;
  height: 1.5em;
  margin: 4px 0 0 3.1rem;
  font-size: 0.75rem;
}
.dashboard-dates span { position: absolute; white-space: nowrap; transform: translateX(-50%); }
.dashboard-dates span:first-child:not(:only-child) { transform: none; }
.dashboard-dates span:last-child:not(:only-child) { transform: translateX(-100%); }
.dashboard-empty {
  display: grid;
  min-height: 128px;
  align-content: center;
  justify-items: center;
  gap: 4px;
  padding: 12px;
  color: var(--client-ink);
  text-align: center;
  font-size: 0.875rem;
}
.dashboard-calls { margin-top: 6px; }
.dashboard-calls button {
  display: grid;
  width: 100%;
  min-height: 58px;
  grid-template-columns: minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 8px;
  padding: 8px 6px;
  margin-inline: -6px;
  width: calc(100% + 12px);
  border-top: 1px solid var(--client-line);
  border-radius: 8px;
  color: var(--client-ink);
  text-align: start;
  transition: background-color 140ms ease;
}
.dashboard-calls li:first-child button { border-top-color: transparent; }
.dashboard-calls button:hover { background: var(--client-hover); }
.dashboard-call-main,
.dashboard-call-cost { display: grid; min-width: 0; gap: 2px; }
.dashboard-call-main > *,
.dashboard-call-cost > * { overflow-wrap: anywhere; }
.dashboard-call-main strong,
.dashboard-call-cost strong { font-size: 0.8125rem; }
.dashboard-call-cost { text-align: end; }
.dashboard-text-link {
  display: inline-flex;
  min-height: 34px;
  align-items: center;
  color: var(--client-accent);
  font-size: 0.8125rem;
  font-weight: 620;
  text-underline-offset: 0.22em;
}
.dashboard-text-link:not([disabled]):hover { text-decoration: underline; }
.dashboard-steps {
  display: grid;
  gap: 10px 16px;
  margin-top: 6px;
}
.dashboard-steps li {
  display: grid;
  grid-template-columns: 26px minmax(0, 1fr);
  gap: 10px;
  padding-top: 12px;
  border-top: 1px solid var(--client-line);
}
.dashboard-steps strong { font-size: 0.875rem; }
.dashboard-step-index {
  display: grid;
  width: 26px;
  height: 26px;
  place-items: center;
  border: 1px solid var(--client-line);
  border-radius: 7px;
  background: var(--client-elevated);
  color: var(--client-accent);
  font-size: 0.75rem;
  font-weight: 650;
}
.dashboard-connect-controls,
.dashboard-snippet {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 8px;
}
.dashboard-connect-controls select { width: min(100%, 240px); }
.dashboard-snippet {
  align-items: flex-end;
  margin-top: 12px;
  padding: 14px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}
.dashboard-snippet pre {
  flex: 1 1 300px;
  min-width: 0;
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--client-ink);
  font-size: 0.75rem;
  line-height: 1.6;
}
.dashboard-trace {
  border-inline-start: 1px solid var(--client-line);
  background: var(--client-glass-panel);
  color: var(--client-ink);
  box-shadow: var(--client-chrome-shadow);
  -webkit-backdrop-filter: blur(28px) saturate(1.45);
  backdrop-filter: blur(28px) saturate(1.45);
}
.dashboard-trace-rule,
.dashboard-trace-fields { border-color: var(--client-line); }
.dashboard-trace-fields {
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}
.dashboard-trace :is(a, button):focus-visible {
  outline: 2px solid var(--client-accent);
  outline-offset: 2px;
}
@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
  .dashboard-trace {
    -webkit-backdrop-filter: none;
    backdrop-filter: none;
    background: var(--client-panel);
  }
}
@media (min-width: 880px) {
  .dashboard-opening { grid-template-columns: minmax(0, 2.3fr) minmax(256px, 1fr); }
  .dashboard-opening.is-simple { grid-template-columns: minmax(0, 1fr); }
  .dashboard-opening.is-simple .dashboard-balance { display: block; }
  .dashboard-activity { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); }
  .dashboard-steps { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 639px) {
  .dashboard-ledger,
  .dashboard-opening,
  .dashboard-activity { gap: 12px; }
  .dashboard-panel { padding: 15px; }
  .dashboard-heading h1 { font-size: 1.4375rem; }
  .dashboard-amount { font-size: 2.25rem; }
  .dashboard-entries { gap: 8px; }
  .dashboard-entry { border-radius: 12px; }
  .dashboard-entry-art { height: auto; aspect-ratio: 1.42; }
  .dashboard-entry-copy { padding: 9px 10px 10px; gap: 2px; }
  .dashboard-entry-copy strong { padding-inline-end: 0; font-size: 0.875rem; }
  .dashboard-entry-hint,
  .dashboard-entry-arrow { display: none; }
  .dashboard-balance .dashboard-amount { margin-top: 6px; }
  .dashboard-balance > .dashboard-actions { margin-top: 10px; padding-top: 0; }
  .dashboard-metrics { margin-block: 10px; padding-block: 8px; }
  .dashboard-plot { height: 130px; }
}
</style>
