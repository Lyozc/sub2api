<template>
  <div class="space-y-4">
    <!-- Matrix Top Header (Unboxed, clean hierarchy; no duplicate radar tab when embedded in shell with matrixLinks) -->
    <section class="flex flex-col gap-3 px-0.5 pt-0.5 sm:flex-row sm:items-center sm:justify-between">
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <h1 class="text-xl font-extrabold tracking-tight sm:text-2xl">
            {{ t('modelPlaza.title') }}
          </h1>
          <span class="model-plaza-count rounded-md border px-2 py-0.5 text-xs tabular-nums">
            {{ t('cyberOs.matrix.summary', { models: allModelCards.length, groups: (response?.groups ?? []).length }) }}
          </span>
        </div>
        <p class="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
          {{ t('modelPlaza.description') }}
        </p>
      </div>

      <!-- View Switcher Capsule (Cards vs Pricing Table; Channel Status only when standalone) -->
      <div class="model-plaza-segmented inline-flex flex-wrap items-center gap-0.5 self-start border sm:self-center">
        <button
          type="button"
          class="inline-flex min-h-[34px] items-center gap-1.5 px-3 py-1.5 text-xs font-semibold transition-all"
          :class="viewMode === 'cards' ? 'tab-active' : 'tab-inactive'"
          :aria-pressed="viewMode === 'cards'"
          @click="viewMode = 'cards'"
        >
          <Icon name="sparkles" size="xs" />
          <span>{{ t('cyberOs.matrix.viewCards') }}</span>
        </button>
        <button
          type="button"
          class="inline-flex min-h-[34px] items-center gap-1.5 px-3 py-1.5 text-xs font-semibold transition-all"
          :class="viewMode === 'groups' ? 'tab-active' : 'tab-inactive'"
          :aria-pressed="viewMode === 'groups'"
          @click="viewMode = 'groups'"
        >
          <Icon name="grid" size="xs" />
          <span>{{ t('cyberOs.matrix.viewGroups') }}</span>
        </button>
        <button
          v-if="!embedded && canShowRadar"
          type="button"
          class="inline-flex min-h-[34px] items-center gap-1.5 px-3 py-1.5 text-xs font-semibold transition-all"
          :class="viewMode === 'radar' ? 'tab-active' : 'tab-inactive'"
          :aria-pressed="viewMode === 'radar'"
          @click="viewMode = 'radar'"
        >
          <Icon name="chart" size="xs" />
          <span>{{ t('cyberOs.matrix.viewRadar') }}</span>
        </button>
      </div>
    </section>

    <!-- Embedded Standalone Radar -->
    <template v-if="!embedded && viewMode === 'radar' && canShowRadar">
      <ChannelStatusView embedded />
    </template>

    <template v-else>
      <!-- Admin Markdown Notice -->
      <div
        v-if="descriptionHtml"
        class="plaza-description card px-5 py-4 text-sm"
        v-html="descriptionHtml"
      ></div>

      <!-- Anonymous Hint -->
      <p
        v-if="!isAuthenticated"
        class="model-plaza-muted flex items-center gap-1.5 text-xs"
      >
        <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
        {{ t('modelPlaza.anonymousHint') }}
      </p>

      <!-- Loading / Error -->
      <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
        <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
      </div>
      <div
        v-else-if="error"
        class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
      >
        {{ t('modelPlaza.loadFailed') }}
      </div>

      <!-- Mode 1: Star-Map Model Cards + Slide-Over Inspector -->
      <template v-else-if="viewMode === 'cards'">
        <div class="cyber-hud-card space-y-3 p-4">
          <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
            <!-- Category Filter Pills -->
            <div class="model-plaza-selection flex flex-wrap items-center gap-1.5">
              <button
                v-for="cat in categoryTabs"
                :key="cat.id"
                type="button"
                class="min-h-[34px] rounded-xl border px-3 py-1.5 text-xs font-bold transition-all"
                :aria-pressed="selectedCategory === cat.id"
                @click="selectedCategory = cat.id"
              >
                {{ cat.label }}
              </button>
            </div>

            <!-- Instant Search Input -->
            <div class="relative w-full md:w-72">
              <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
              <input
                v-model="searchQuery"
                type="search"
                class="input model-plaza-search min-h-[36px] py-1.5 pl-9 pr-3 text-xs"
                :aria-label="t('cyberOs.matrix.searchPlaceholder')"
                :placeholder="t('cyberOs.matrix.searchPlaceholder')"
              />
            </div>
          </div>

          <!-- Platform Sub-Pills -->
          <div v-if="platforms.length > 1" class="model-plaza-selection model-plaza-rule flex flex-wrap items-center gap-1.5 border-t pt-2.5">
            <button
              type="button"
              class="min-h-[32px] rounded-lg px-3 py-1 text-xs font-semibold transition-colors"
              :aria-pressed="selectedPlatform === 'all'"
              @click="selectedPlatform = 'all'"
            >
              {{ t('common.all') }}
            </button>
            <button
              v-for="p in platforms"
              :key="p"
              type="button"
              class="min-h-[32px] rounded-lg px-3 py-1 text-xs font-semibold transition-colors"
              :aria-pressed="selectedPlatform === p"
              @click="selectedPlatform = p"
            >
              {{ platformLabel(p) }}
            </button>
          </div>
        </div>

        <!-- Star-Map Cards Grid -->
        <div v-if="filteredModelCards.length > 0" class="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
          <article
            v-for="card in filteredModelCards"
            :key="card.key"
            class="model-plaza-tile cyber-hud-card relative flex flex-col justify-between p-4 text-left"
          >
            <div>
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="rounded-md bg-slate-100 px-1.5 py-0.5 text-[11px] font-semibold text-slate-600 dark:bg-white/[0.06] dark:text-slate-300">
                      {{ platformLabel(card.platform) }}
                    </span>
                    <span
                      class="rounded-md px-1.5 py-0.5 text-[11px] font-semibold"
                      :class="categoryBadgeClass(card.category)"
                    >
                      {{ categoryBadgeLabel(card.category) }}
                    </span>
                    <span class="text-[11px] text-slate-400 dark:text-slate-500">
                      {{ t('cyberOs.matrix.groupCount', { n: card.groups.length }, card.groups.length) }}
                    </span>
                  </div>
                  <h2 class="mt-2 break-words text-sm font-bold">
                    <button type="button" class="model-plaza-details text-left" aria-haspopup="dialog" @click="activeInspector = card">
                      {{ card.name }}
                    </button>
                  </h2>
                </div>
                <span
                  class="shrink-0 rounded-lg px-2 py-0.5 font-mono text-xs font-extrabold"
                  :class="card.bestRate <= 0.65
                    ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                    : 'bg-primary-500/15 text-primary-700 dark:text-primary-300'"
                >
                  {{ card.bestRate }}x
                </span>
              </div>

              <!-- Price Comparison Box with explicit Input / Output semantics -->
              <div class="model-plaza-prices mt-3 flex flex-wrap items-baseline justify-between gap-2 rounded-lg border px-3 py-2.5 tabular-nums">
                <div class="min-w-0">
                  <div class="text-[11px] font-medium text-slate-500 dark:text-slate-400">
                    {{ card.isPerRequest ? t('modelPlaza.table.paidPrice') : `${t('modelPlaza.table.paidPrice')} / 1M` }}
                  </div>
                  <div
                    v-if="!card.isPerRequest && (card.paidInput || card.paidOutput)"
                    class="model-plaza-price mt-0.5 flex flex-wrap items-baseline gap-x-2 text-xs font-bold"
                  >
                    <span v-if="card.paidInput">
                      <span class="mr-0.5 font-sans text-[11px] font-medium text-slate-500 dark:text-slate-400">{{ t('cyberOs.matrix.inputShort') }}</span>{{ card.paidInput }}
                    </span>
                    <span v-if="card.paidOutput">
                      <span class="mr-0.5 font-sans text-[11px] font-medium text-slate-500 dark:text-slate-400">{{ t('cyberOs.matrix.outputShort') }}</span>{{ card.paidOutput }}
                    </span>
                  </div>
                  <div v-else class="model-plaza-price mt-0.5 text-xs font-bold">
                    {{ card.paidSummary }}
                  </div>
                </div>
                <div v-if="card.officialSummary" class="model-plaza-muted min-w-0 text-right">
                  <div class="text-[11px]">{{ t('cyberOs.matrix.officialPrice') }}</div>
                  <div
                    v-if="card.officialInput || card.officialOutput"
                    class="mt-0.5 text-[11px]"
                  >
                    {{ t('cyberOs.matrix.inputShort') }} {{ card.officialInput || '-' }} / {{ t('cyberOs.matrix.outputShort') }} {{ card.officialOutput || '-' }}
                  </div>
                  <div v-else class="mt-0.5 text-[11px]">
                    {{ card.officialSummary }}
                  </div>
                </div>
              </div>
            </div>

            <!-- Uniform Card Footer Bar: SLA / Inspect hint on left + 1-click Copy ID button on right -->
            <div class="model-plaza-rule mt-3 flex items-center justify-between gap-2 border-t pt-2.5 text-xs">
              <div v-if="availabilityFor(card) !== null" class="flex items-center gap-1.5">
                <span class="h-1.5 w-1.5 rounded-full bg-emerald-400" aria-hidden="true"></span>
                <span class="text-slate-500 dark:text-slate-400">{{ t('cyberOs.matrix.availability7d') }}</span>
                <strong class="font-mono font-bold tabular-nums text-slate-700 dark:text-slate-200">
                  {{ formatAvailability(availabilityFor(card)!) }}
                </strong>
              </div>
              <span v-else class="text-slate-400 dark:text-slate-400">
                {{ t('cyberOs.matrix.inspectHint') }}
              </span>

              <button
                type="button"
                class="model-plaza-copy btn btn-secondary relative z-[1] min-h-9 px-2.5 text-xs"
                :aria-label="t('modelPlaza.table.copyModelId', { model: card.name })"
                :title="t('modelPlaza.table.copyModelId', { model: card.name })"
                @click.stop="copyToClipboard(card.name)"
              >
                <Icon name="copy" size="xs" aria-hidden="true" />
                <span>{{ t('common.copy') }}</span>
              </button>
            </div>
          </article>
        </div>

        <div
          v-else
          class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
        >
          <p>{{ filtersActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}</p>
          <button
            v-if="filtersActive"
            type="button"
            class="btn btn-secondary mt-4 min-h-[36px] px-4 py-1.5 text-xs"
            @click="resetFilters"
          >
            {{ t('cyberOs.matrix.clearFilters') }}
          </button>
        </div>
      </template>

      <!-- Mode 2: Full Group Pricing Comparison Table -->
      <template v-else>
        <div class="cyber-hud-card p-5">
          <PlazaFilterBar
            :platforms="platforms"
            :groups="groupOptions"
            :rates="rates"
            :platform="selectedPlatform"
            :group-id="selectedGroupId"
            :rate="selectedRate"
            :search="searchQuery"
            @update:platform="selectedPlatform = $event"
            @update:group-id="selectedGroupId = $event"
            @update:rate="selectedRate = $event"
            @update:search="searchQuery = $event"
          />
        </div>

        <div v-if="filteredGroups.length > 0" class="space-y-5">
          <PlazaGroupSection v-for="g in filteredGroups" :key="g.id" :group="g" />
        </div>
        <div
          v-else
          class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
        >
          <p>{{ filtersActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}</p>
          <button
            v-if="filtersActive"
            type="button"
            class="btn btn-secondary mt-4 min-h-[36px] px-4 py-1.5 text-xs"
            @click="resetFilters"
          >
            {{ t('cyberOs.matrix.clearFilters') }}
          </button>
        </div>
      </template>
    </template>

    <!-- Right Slide-Over Model Inspector Drawer -->
    <ModelInspectorDrawer :entry="activeInspector" @close="activeInspector = null" />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaGroupSection from './PlazaGroupSection.vue'
import ModelInspectorDrawer, { type MatrixModelEntry } from './ModelInspectorDrawer.vue'
import type { ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { formatScaled } from '@/utils/pricing'
import { platformLabel } from '@/utils/platformColors'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO } from '@/constants/channel'
import { FeatureFlags, isChannelMonitorV1Mode, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { groupEffectiveRate as effectiveRate, modelEffectiveRate } from '@/utils/modelPlazaRate'
import channelMonitorUserAPI from '@/api/channelMonitor'

const ChannelStatusView = defineAsyncComponent(() => import('@/views/user/ChannelStatusView.vue'))

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  embedded?: boolean
}>()

const route = useRoute()
const { t } = useI18n()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()
const isAuthenticated = computed(() => authStore.isAuthenticated)
const canShowRadar = computed(() => isAuthenticated.value && isFeatureFlagEnabled(FeatureFlags.channelMonitor))

type MatrixViewMode = 'cards' | 'groups' | 'radar'
type CategoryFilter = 'all' | 'reasoning' | 'video' | 'image' | 'discount'

const viewMode = ref<MatrixViewMode>(
  route.query.view === 'groups' ? 'groups' : route.query.view === 'radar' ? 'radar' : 'cards'
)
const selectedCategory = ref<CategoryFilter>('all')
const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const searchQuery = ref('')
const activeInspector = ref<MatrixModelEntry | null>(null)

const categoryTabs = computed<Array<{ id: CategoryFilter; label: string }>>(() => [
  { id: 'all', label: t('cyberOs.matrix.catAll') },
  { id: 'reasoning', label: t('cyberOs.matrix.catReasoning') },
  { id: 'video', label: t('cyberOs.matrix.catVideo') },
  { id: 'image', label: t('cyberOs.matrix.catImage') },
  { id: 'discount', label: t('cyberOs.matrix.catDiscount') }
])

const searchActive = computed(() => searchQuery.value.trim() !== '')
// 任何筛选条件生效时，空结果页给一个「清除筛选」按钮
const filtersActive = computed(
  () =>
    searchActive.value ||
    selectedCategory.value !== 'all' ||
    selectedPlatform.value !== 'all' ||
    selectedGroupId.value !== 'all' ||
    selectedRate.value !== 'all'
)
function resetFilters() {
  searchQuery.value = ''
  selectedCategory.value = 'all'
  selectedPlatform.value = 'all'
  selectedGroupId.value = 'all'
  selectedRate.value = 'all'
}

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

function classifyModelCategory(m: PlazaModel): 'reasoning' | 'video' | 'image' | 'general' {
  const mode = m.pricing?.billing_mode
  const id = m.name.toLowerCase()
  if (mode === BILLING_MODE_VIDEO || /(omni-1\.2-flash|veo|kling|sora|hailuo|wan|seedance|vidu|luma|runway|pika|video)/.test(id)) {
    return 'video'
  }
  if (mode === BILLING_MODE_IMAGE || /(imagen|flux|midjourney|ideogram|recraft|dall-e|gpt-image|image|draw)/.test(id)) {
    return 'image'
  }
  if (/(claude-(?:opus|sonnet|fable|mythos)|(?:^|\/)o[134](?:$|-)|gpt-[56]|deepseek-(?:r1|v4)|gemini-(?:2\.5-pro|3)|(?:kimi-)?k[23](?:\.|-|$)|glm-5|thinking|reasoner|qwq)/.test(id)) {
    return 'reasoning'
  }
  return 'general'
}

function categoryBadgeClass(cat: MatrixModelEntry['category']): string {
  switch (cat) {
    case 'video':
      return 'bg-purple-500/15 text-purple-700 dark:text-purple-300'
    case 'image':
      return 'bg-amber-500/15 text-amber-800 dark:text-amber-300'
    case 'reasoning':
      return 'bg-sky-500/15 text-sky-700 dark:text-sky-300'
    default:
      return 'bg-slate-200/70 text-slate-600 dark:bg-slate-700/60 dark:text-slate-300'
  }
}

function categoryBadgeLabel(cat: MatrixModelEntry['category']): string {
  switch (cat) {
    case 'video':
      return t('cyberOs.matrix.catVideo')
    case 'image':
      return t('cyberOs.matrix.catImage')
    case 'reasoning':
      return t('cyberOs.matrix.catReasoning')
    default:
      return t('cyberOs.matrix.catGeneral')
  }
}

// 7 日可用率来自渠道监控（V1）的主模型；同名模型被多个监控覆盖时取最低值，宁可保守。
// 没有监控覆盖、监控关闭或接口失败时不显示，绝不使用估算值。
const monitorAvailability = ref<Map<string, number>>(new Map())

async function loadMonitorAvailability() {
  if (!canShowRadar.value || !isChannelMonitorV1Mode()) return
  try {
    const { items } = await channelMonitorUserAPI.list()
    const map = new Map<string, number>()
    for (const item of items ?? []) {
      const name = item.primary_model?.trim().toLowerCase()
      const value = Number(item.availability_7d)
      // 后端在没有任何检测历史时返回 0；有历史（最近状态或时间线）才算真实数据。
      const hasHistory = Boolean(item.primary_status) || (item.timeline?.length ?? 0) > 0
      if (!name || !hasHistory || !Number.isFinite(value)) continue
      const prev = map.get(name)
      map.set(name, prev === undefined ? value : Math.min(prev, value))
    }
    monitorAvailability.value = map
  } catch {
    monitorAvailability.value = new Map()
  }
}

function availabilityFor(card: MatrixModelEntry): number | null {
  return monitorAvailability.value.get(card.name.toLowerCase()) ?? null
}

// availability_7d 为 0–100 的百分比（后端 OperationalChecks * 100 / TotalChecks）。
function formatAvailability(percent: number): string {
  return `${Math.min(100, Math.max(0, percent)).toFixed(1)}%`
}

onMounted(() => {
  void loadMonitorAvailability()
})

const PER_MILLION = 1_000_000

const allModelCards = computed<MatrixModelEntry[]>(() => {
  const groups = props.response?.groups ?? []
  const map = new Map<string, MatrixModelEntry>()

  for (const g of groups) {
    for (const m of g.models) {
      const key = `${m.platform || g.platform}:${m.name}`
      const rate = modelEffectiveRate(g, m)
      const mode = m.pricing?.billing_mode ?? BILLING_MODE_TOKEN
      const isPerRequest = mode !== BILLING_MODE_TOKEN
      const inputPrice = m.pricing?.input_price ?? m.official_pricing?.input_price ?? null
      const outputPrice = m.pricing?.output_price ?? m.official_pricing?.output_price ?? null
      const requestPrice = m.pricing?.per_request_price ?? m.pricing?.image_output_price ?? null

      const opt = {
        groupId: g.id,
        groupName: g.name,
        subscriptionType: g.subscription_type,
        isExclusive: g.is_exclusive,
        rate,
        inputPrice,
        outputPrice,
        requestPrice
      }

      const existing = map.get(key)
      if (!existing) {
        map.set(key, {
          key,
          name: m.name,
          platform: m.platform || g.platform,
          category: classifyModelCategory(m),
          bestRate: rate,
          isPerRequest,
          paidSummary: '-',
          paidInput: null,
          paidOutput: null,
          officialSummary: null,
          officialInput: null,
          officialOutput: null,
          officialInputPrice: m.official_pricing?.input_price ?? null,
          officialOutputPrice: m.official_pricing?.output_price ?? null,
          groups: [opt]
        })
      } else {
        existing.groups.push(opt)
        if (rate < existing.bestRate) {
          existing.bestRate = rate
        }
        if (existing.officialInputPrice == null && m.official_pricing?.input_price != null) {
          existing.officialInputPrice = m.official_pricing.input_price
        }
        if (existing.officialOutputPrice == null && m.official_pricing?.output_price != null) {
          existing.officialOutputPrice = m.official_pricing.output_price
        }
      }
    }
  }

  const list = Array.from(map.values())
  for (const card of list) {
    card.groups.sort((a, b) => a.rate - b.rate || a.groupName.localeCompare(b.groupName))
    const best = card.groups[0]
    if (best) {
      if (card.isPerRequest) {
        card.paidSummary = best.requestPrice != null ? `${formatScaled(best.requestPrice * best.rate, 1, 2)} / req` : `${best.rate}x`
      } else if (best.inputPrice != null || best.outputPrice != null) {
        const inStr = best.inputPrice != null ? formatScaled(best.inputPrice * best.rate, PER_MILLION, 2) : null
        const outStr = best.outputPrice != null ? formatScaled(best.outputPrice * best.rate, PER_MILLION, 2) : null
        card.paidInput = inStr
        card.paidOutput = outStr
        card.paidSummary = `${inStr ?? '-'} · ${outStr ?? '-'}`
      } else {
        card.paidSummary = `${best.rate}x`
      }
    }
    if (!card.isPerRequest && (card.officialInputPrice != null || card.officialOutputPrice != null)) {
      const oIn = card.officialInputPrice != null ? formatScaled(card.officialInputPrice, PER_MILLION, 2) : null
      const oOut = card.officialOutputPrice != null ? formatScaled(card.officialOutputPrice, PER_MILLION, 2) : null
      card.officialInput = oIn
      card.officialOutput = oOut
      card.officialSummary = `${oIn ?? '-'} · ${oOut ?? '-'}`
    }
  }

  return list.sort((a, b) => a.bestRate - b.bestRate || a.name.localeCompare(b.name))
})

const filteredModelCards = computed<MatrixModelEntry[]>(() => {
  let list = allModelCards.value
  if (selectedPlatform.value !== 'all') {
    list = list.filter((c) => c.platform === selectedPlatform.value)
  }
  if (selectedCategory.value === 'discount') {
    list = list.filter((c) => c.bestRate <= 0.6)
  } else if (selectedCategory.value !== 'all') {
    list = list.filter((c) => c.category === selectedCategory.value)
  }
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter((c) => c.name.toLowerCase().includes(q) || c.platform.toLowerCase().includes(q))
  }
  return list
})

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).map((g) => g.platform).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    rate: effectiveRate(g)
  }))
)

const rates = computed(() =>
  [...new Set((props.response?.groups ?? []).map(effectiveRate))].sort((a, b) => a - b)
)

watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedPlatform.value !== 'all') {
    groups = groups.filter((g) => g.platform === selectedPlatform.value)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => m.name.toLowerCase().includes(q)) }))
      .filter((g) => g.models.length > 0)
  }
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})
</script>

<style scoped>
.model-plaza-count,
.model-plaza-segmented,
.model-plaza-selection,
.model-plaza-rule,
.model-plaza-prices,
.model-plaza-search {
  border-color: var(--client-line);
}
.model-plaza-count,
.model-plaza-prices,
.model-plaza-search { background: var(--client-elevated); }
.model-plaza-segmented {
  padding: 3px;
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}
.model-plaza-segmented > button {
  border-radius: var(--client-segment-radius);
}
.model-plaza-count,
.model-plaza-muted,
.model-plaza-selection > button { color: var(--client-muted); }
.model-plaza-selection > button { border-radius: var(--client-control-radius); }
.model-plaza-selection > button[aria-pressed='true'] {
  border-color: color-mix(in srgb, var(--client-accent) 28%, var(--client-line));
  background: var(--client-accent-soft);
  color: var(--client-accent);
  box-shadow: none;
}
.model-plaza-selection > button[aria-pressed='false']:hover { background: var(--client-hover); color: var(--client-ink); }
.model-plaza-price { color: var(--client-accent); }
.model-plaza-details { min-width: 32px; min-height: 32px; }
.model-plaza-details::after { position: absolute; inset: 0; border-radius: var(--client-panel-radius); content: ''; }
.model-plaza-details:focus-visible::after { outline: 2px solid var(--client-accent); outline-offset: 1px; }
.model-plaza-tile:has(.model-plaza-details:hover) .model-plaza-details { color: var(--client-accent); }
.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
