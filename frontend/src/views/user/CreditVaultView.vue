<template>
  <AppLayout>
    <div class="wallet-page space-y-5 pb-6">
      <header class="flex flex-wrap items-center justify-between gap-x-8 gap-y-3">
        <h1 class="text-xl font-extrabold tracking-tight sm:text-2xl">
          {{ t('cyberOs.rail.wallet') }}
        </h1>

        <div class="wallet-tabs flex flex-wrap items-center gap-1" role="group" :aria-label="t('cyberOs.rail.wallet')">
          <button
            v-for="tab in availableTabs"
            :key="tab.id"
            type="button"
            class="wallet-tab inline-flex min-h-9 items-center gap-1.5 px-3 text-sm font-semibold"
            :class="activeTab === tab.id ? 'tab-active' : 'tab-inactive'"
            :aria-pressed="activeTab === tab.id"
            @click="switchTab(tab.id)"
          >
            <Icon :name="tab.icon" size="xs" aria-hidden="true" />
            {{ tab.label }}
          </button>
        </div>
      </header>

      <div class="wallet-grid">
        <div class="wallet-side min-w-0 space-y-4">
          <div class="cyber-hud-card wallet-paper">
            <section class="px-4 py-5 sm:px-5">
              <h2 class="text-sm font-semibold">{{ t('cyberOs.bento.availableUsd') }}</h2>
              <p class="wallet-balance mt-2 break-all text-4xl font-bold tabular-nums">
                ${{ availableBalance.toFixed(2) }}
              </p>

              <div class="wallet-account mt-4 flex flex-wrap justify-between gap-x-4 gap-y-1 pt-3 text-xs tabular-nums">
                <span v-if="user?.email || user?.username" class="min-w-0 break-all">{{ user.email || user.username }}</span>
                <span>{{ concurrencyText }}</span>
                <span v-if="user?.id">{{ t('payment.orders.userId') }} {{ user.id }}</span>
              </div>
            </section>

            <section class="wallet-redeem px-4 py-4 sm:px-5">
              <h2 class="flex items-center gap-2 text-sm font-semibold">
                <Icon name="gift" size="sm" aria-hidden="true" />
                {{ t('cyberOs.vault.instantRedeemTitle') }}
              </h2>
              <form class="mt-3 flex items-stretch gap-2" :aria-busy="redeeming" @submit.prevent="submitInlineRedeem">
                <input
                  v-model="redeemCode"
                  type="text"
                  class="input wallet-code min-w-0 flex-1 font-mono text-sm uppercase"
                  :aria-label="t('cyberOs.vault.instantRedeemTitle')"
                  :placeholder="t('cyberOs.bento.quickRedeemPlaceholder')"
                  :disabled="redeeming"
                  aria-describedby="wallet-inline-redeem-hint"
                  autocapitalize="off"
                  autocomplete="off"
                  spellcheck="false"
                />
                <button
                  type="submit"
                  class="btn btn-primary wallet-submit shrink-0 px-3 text-sm"
                  :disabled="redeeming || !redeemCode.trim()"
                >
                  <Icon v-if="redeeming" name="refresh" size="xs" class="animate-spin" aria-hidden="true" />
                  {{ t('cyberOs.bento.quickRedeemBtn') }}
                </button>
              </form>
              <p id="wallet-inline-redeem-hint" class="wallet-muted mt-2 text-xs">
                {{ t('cyberOs.vault.instantRedeemHint') }}
              </p>
            </section>
          </div>

          <div v-if="subscriptionEnabled || (affiliateEnabled && affiliateDetail)" class="cyber-hud-card wallet-paper wallet-links">
            <button
              v-if="subscriptionEnabled"
              type="button"
              class="wallet-row flex w-full items-center justify-between gap-3 px-4 py-3 text-left sm:px-5"
              @click="switchTab('subscriptions')"
            >
              <div class="min-w-0">
                <span class="flex items-center gap-2 text-sm font-semibold">
                  <Icon name="badge" size="sm" aria-hidden="true" />
                  {{ t('nav.mySubscriptions') }}
                </span>
                <p class="wallet-muted mt-1 break-words text-xs">
                  {{ activeSubs.length > 0
                    ? t('cyberOs.vault.activeSubSummary', { count: activeSubs.length, name: activeSubs[0]?.group?.name || t('nav.mySubscriptions') })
                    : t('userSubscriptions.noActiveSubscriptions') }}
                </p>
              </div>
              <Icon name="chevronRight" size="sm" class="shrink-0" aria-hidden="true" />
            </button>

            <section v-if="affiliateEnabled && affiliateDetail" class="wallet-affiliate px-4 py-3 sm:px-5">
              <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
                <h2 class="text-sm font-semibold">{{ t('cyberOs.vault.withdrawableRebate') }}</h2>
                <p class="text-base font-semibold tabular-nums">${{ Number(affiliateDetail.aff_quota || 0).toFixed(2) }}</p>
              </div>
              <div class="mt-2 flex items-center justify-between gap-2">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm min-h-9 gap-2 text-xs"
                  :disabled="!affiliateDetail.aff_code"
                  @click="copyInviteLink"
                >
                  <Icon name="link" size="xs" aria-hidden="true" />
                  {{ t('affiliate.copyLink') }}
                </button>
                <button
                  type="button"
                  class="btn btn-ghost btn-sm min-h-9 min-w-9"
                  :aria-label="t('cyberOs.vault.tabAffiliate')"
                  :title="t('cyberOs.vault.tabAffiliate')"
                  @click="switchTab('affiliate')"
                >
                  <Icon name="arrowRight" size="xs" aria-hidden="true" />
                </button>
              </div>
            </section>
          </div>
        </div>

        <div class="min-w-0 space-y-4">
          <PaymentView v-if="activeTab === 'recharge' && paymentEnabled" embedded />
          <SubscriptionsView v-else-if="activeTab === 'subscriptions' && subscriptionEnabled" embedded />

          <section v-else-if="activeTab === 'ledger'" class="space-y-4">
            <div
              v-if="paymentEnabled"
              class="wallet-tabs inline-flex max-w-full flex-wrap items-center gap-1"
              role="group"
              :aria-label="t('cyberOs.vault.tabLedger')"
            >
              <button
                type="button"
                class="wallet-tab min-h-9 px-3 text-sm font-semibold"
                :class="ledgerSubTab === 'orders' ? 'tab-active' : 'tab-inactive'"
                :aria-pressed="ledgerSubTab === 'orders'"
                @click="ledgerSubTab = 'orders'"
              >
                {{ t('nav.myOrders') }}
              </button>
              <button
                type="button"
                class="wallet-tab min-h-9 px-3 text-sm font-semibold"
                :class="ledgerSubTab === 'redeem' ? 'tab-active' : 'tab-inactive'"
                :aria-pressed="ledgerSubTab === 'redeem'"
                @click="ledgerSubTab = 'redeem'"
              >
                {{ t('nav.redeem') }}
              </button>
            </div>

            <UserOrdersView v-if="paymentEnabled && ledgerSubTab === 'orders'" embedded />
            <RedeemView v-else embedded />
          </section>

          <AffiliateView v-else-if="activeTab === 'affiliate' && affiliateEnabled" embedded />
        </div>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import { useAppStore, useAuthStore, useSubscriptionStore } from '@/stores'
import { redeemAPI } from '@/api'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useClipboard } from '@/composables/useClipboard'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const PaymentView = defineAsyncComponent(() => import('./PaymentView.vue'))
const SubscriptionsView = defineAsyncComponent(() => import('./SubscriptionsView.vue'))
const UserOrdersView = defineAsyncComponent(() => import('./UserOrdersView.vue'))
const RedeemView = defineAsyncComponent(() => import('./RedeemView.vue'))
const AffiliateView = defineAsyncComponent(() => import('./AffiliateView.vue'))

type VaultTab = 'recharge' | 'subscriptions' | 'ledger' | 'affiliate'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const { copyToClipboard } = useClipboard()

const user = computed(() => authStore.user)
const availableBalance = computed(() => Number(user.value?.balance || 0))
// 0 或负数表示不限并发（与后端 AcquireUserSlot 语义一致）。
const concurrencyText = computed(() => {
  const limit = Number(user.value?.concurrency || 0)
  return limit > 0
    ? t('cyberOs.bento.concurrencyLimit', { count: limit })
    : t('cyberOs.bento.concurrencyUnlimited')
})
const activeSubs = computed(() => subscriptionStore.activeSubscriptions || [])

const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const subscriptionEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))
const affiliateEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.affiliate))

const availableTabs = computed<Array<{ id: VaultTab; label: string; icon: IconName }>>(() => {
  const list: Array<{ id: VaultTab; label: string; icon: IconName }> = []
  if (paymentEnabled.value) {
    list.push({ id: 'recharge', label: t('cyberOs.vault.tabRecharge'), icon: 'bolt' })
  }
  if (subscriptionEnabled.value) {
    list.push({ id: 'subscriptions', label: t('cyberOs.vault.tabSubscriptions'), icon: 'badge' })
  }
  list.push({ id: 'ledger', label: t('cyberOs.vault.tabLedger'), icon: 'document' })
  if (affiliateEnabled.value) {
    list.push({ id: 'affiliate', label: t('cyberOs.vault.tabAffiliate'), icon: 'users' })
  }
  return list
})

const activeTab = ref<VaultTab>('recharge')
const ledgerSubTab = ref<'orders' | 'redeem'>('orders')

function syncTabFromQuery() {
  const q = typeof route.query.tab === 'string' ? route.query.tab : ''
  const validIds = availableTabs.value.map((item) => item.id)
  if (q && validIds.includes(q as VaultTab)) {
    activeTab.value = q as VaultTab
    return
  }
  activeTab.value = validIds[0] || 'ledger'
}

watch(
  () => [route.query.tab, availableTabs.value.length] as const,
  () => {
    syncTabFromQuery()
  },
  { immediate: true }
)

function switchTab(tab: VaultTab) {
  activeTab.value = tab
  void router.replace({ query: { ...route.query, tab } })
}

const redeemCode = ref('')
const redeeming = ref(false)

async function submitInlineRedeem() {
  const code = redeemCode.value.trim()
  if (!code || redeeming.value) return
  redeeming.value = true
  try {
    const res = await redeemAPI.redeem(code)
    appStore.showSuccess(res.message || t('redeem.redeemSuccess'))
    redeemCode.value = ''
    await authStore.refreshUser()
    await subscriptionStore.fetchActiveSubscriptions(true)
  } catch (err: unknown) {
    const msg = (err as { response?: { data?: { detail?: string } }; message?: string })?.response?.data?.detail || (err as { message?: string })?.message || t('redeem.redeemFailed')
    appStore.showError(msg)
  } finally {
    redeeming.value = false
  }
}

const affiliateDetail = ref<UserAffiliateDetail | null>(null)

function copyInviteLink() {
  if (!affiliateDetail.value?.aff_code) return
  const link = `${window.location.origin}/register?aff=${encodeURIComponent(affiliateDetail.value.aff_code)}`
  copyToClipboard(link, t('affiliate.linkCopied'))
}

onMounted(async () => {
  if (subscriptionEnabled.value) {
    subscriptionStore.fetchActiveSubscriptions().catch(() => {})
  }
  if (affiliateEnabled.value) {
    try {
      affiliateDetail.value = await userAPI.getAffiliateDetail()
    } catch {
      // silent in mini card
    }
  }
})
</script>

<style scoped>
.wallet-page {
  color: var(--client-ink);
}

.wallet-grid {
  display: grid;
  gap: 1rem;
  align-items: start;
}

.wallet-tabs {
  width: fit-content;
  padding: 3px;
  border: 1px solid var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
}

.wallet-tab,
.wallet-tab.tab-active,
.wallet-tab.tab-inactive {
  border: 0;
  border-radius: var(--client-segment-radius);
}

.wallet-tab.tab-inactive {
  background: transparent;
  color: var(--client-muted);
}

.wallet-tab.tab-active {
  background: var(--client-thumb);
  color: var(--client-ink);
  box-shadow: var(--client-thumb-shadow);
}

.wallet-tab.tab-inactive:hover {
  background: transparent;
  color: var(--client-ink);
}

.wallet-row {
  transition: background-color 150ms ease;
}

.wallet-row:hover {
  background: var(--client-hover);
  color: var(--client-ink);
}

.wallet-paper {
  border: 1px solid var(--client-line);
  border-radius: var(--client-panel-radius);
  background: var(--client-panel);
  box-shadow: var(--client-card-shadow);
}

.wallet-balance {
  letter-spacing: -0.035em;
}

.wallet-account,
.wallet-muted {
  color: var(--client-muted);
}

.wallet-account,
.wallet-redeem,
.wallet-row + .wallet-affiliate {
  border-block-start: 1px solid var(--client-line);
}

.wallet-redeem h2 svg {
  color: var(--client-accent);
}

.wallet-code,
.wallet-submit {
  min-height: 2.5rem;
}

.wallet-code {
  border-color: var(--client-line);
  border-radius: var(--client-control-radius);
  background: var(--client-elevated);
  color: var(--client-ink);
}

.wallet-code::placeholder {
  color: var(--client-muted);
  text-transform: none;
}

.wallet-links {
  overflow: hidden;
}

.wallet-row:focus-visible {
  outline-offset: -2px;
}

@media (min-width: 1024px) {
  .wallet-grid {
    grid-template-columns: minmax(19.5rem, 1fr) minmax(0, 2fr);
  }

  .wallet-side {
    position: sticky;
    top: 5rem;
  }
}
</style>
