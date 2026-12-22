<template>
  <div class="client-shell client-shell--proof client-portal relative min-h-[100dvh]" :class="{ 'is-studio': isStudioRoute }">
    <header class="client-topbar">
      <router-link
        :to="homePath"
        class="client-workspace-brand"
        @click.capture="onNavigate($event, homePath === USER_HOME_PATH)"
        :aria-label="`${siteName} · ${homeLabel}`"
        :title="siteName"
      >
        <span class="client-logo" aria-hidden="true">
          <img :src="siteLogo || '/logo.svg'" alt="" />
        </span>
        <span class="client-brand-name">{{ siteName }}</span>
      </router-link>

      <!-- 顶部公告条：内容超出时平滑滚动，未超出时静态常显 -->
      <TopbarAnnouncementTicker
        v-if="user && tickerAnnouncements.length > 0"
        class="client-topbar-ticker"
        :announcements="tickerAnnouncements"
        :unread-count="announcementStore.unreadCount"
        variant="topbar"
        @select="openAnnouncementDetail"
        @open-all="openAnnouncementList"
      />

      <div class="client-tools">
        <LocaleSwitcher v-if="!user" class="client-locale" />

        <a
          v-if="docUrl && (authStore.isSimpleMode || docUrl !== '/docs')"
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="client-tool client-tool--text"
          :title="t('nav.docs')"
        >
          <Icon name="book" size="sm" aria-hidden="true" />
          <span>{{ t('nav.docs') }}</span>
        </a>

        <router-link
          v-else-if="mobileDocs"
          class="client-tool client-mobile-docs"
          :to="mobileDocs.to"
          :aria-label="mobileDocs.label"
          :title="mobileDocs.label"
          :aria-current="mobileDocs.active ? 'page' : undefined"
        >
          <Icon :name="mobileDocs.icon" size="sm" aria-hidden="true" />
        </router-link>

        <AnnouncementBell
          v-if="user"
          ref="bellRef"
          class="client-bell"
          :hide-trigger="tickerAnnouncements.length > 0"
        />

        <button
          type="button"
          class="client-tool client-theme-tool"
          :title="isDark ? t('nav.lightMode') : t('nav.darkMode')"
          :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
          @click="toggleTheme"
        >
          <Icon :name="isDark ? 'sun' : 'moon'" size="sm" aria-hidden="true" />
        </button>

        <SubscriptionProgressMini v-if="user && subscriptionEnabled" class="client-subscriptions" />

        <template v-if="user && !authStore.isSimpleMode">
          <span class="client-tools-divider" aria-hidden="true"></span>
          <router-link
            :to="walletLink.to"
            class="client-accent-link"
            :aria-label="`${walletLink.label} · ${t('common.availableBalance')} $${availableBalance.toFixed(2)}`"
          >
            <span>{{ walletLink.label }}</span>
            <span class="client-accent-balance">${{ availableBalance.toFixed(2) }}</span>
          </router-link>
        </template>

        <div v-if="user" ref="dropdownRef" class="relative" @keydown.esc.stop="closeProfileMenu">
          <button
            ref="profileTrigger"
            type="button"
            class="client-profile"
            :aria-label="`${t('nav.profile')} · ${displayName}`"
            :aria-expanded="dropdownOpen"
            :aria-controls="profileMenuId"
            @click="dropdownOpen = !dropdownOpen"
          >
            <span class="client-avatar" aria-hidden="true">
              <img v-if="avatarUrl" :src="avatarUrl" alt="" />
              <span v-else>{{ userInitials }}</span>
            </span>
            <span class="client-profile-name">{{ displayName }}</span>
            <Icon name="chevronDown" size="xs" class="client-profile-caret" aria-hidden="true" />
          </button>

          <transition name="dropdown">
            <div v-show="dropdownOpen" :id="profileMenuId" class="client-profile-menu dropdown right-0 mt-2 w-56">
              <div class="client-menu-divider border-b px-4 py-2.5">
                <div class="truncate text-sm font-semibold">{{ displayName }}</div>
                <div class="client-menu-secondary truncate text-xs">{{ user.email }}</div>
              </div>
              <div class="py-1">
                <router-link to="/profile" class="dropdown-item" @click="dropdownOpen = false">
                  <Icon name="user" size="sm" />
                  {{ t('nav.profile') }}
                </router-link>
                <router-link
                  v-if="mobileDocs && docUrl !== '/docs'"
                  :to="mobileDocs.to"
                  class="dropdown-item lg:hidden"
                  @click="dropdownOpen = false"
                >
                  <Icon :name="mobileDocs.icon" size="sm" />
                  {{ mobileDocs.label }}
                </router-link>
                <button
                  type="button"
                  class="dropdown-item w-full justify-between"
                  data-testid="profile-menu-cmdk"
                  @click="openQuickCommand"
                >
                  <span class="flex items-center gap-2">
                    <Icon name="search" size="sm" />
                    {{ t('clientShell.quickCommand') }}
                  </span>
                  <kbd class="client-menu-kbd">{{ shortcutHint }}</kbd>
                </button>
                <router-link
                  v-for="page in customPages"
                  :key="`menu-custom-${page.id}`"
                  :to="page.to"
                  class="dropdown-item"
                  @click="dropdownOpen = false"
                >
                  <span v-if="page.iconSvg" class="rail-svg-icon" aria-hidden="true" v-html="sanitizeSvg(page.iconSvg)"></span>
                  <Icon v-else name="document" size="sm" />
                  <span class="truncate">{{ page.label }}</span>
                </router-link>
                <button type="button" class="dropdown-item client-menu-theme w-full" @click="toggleTheme">
                  <Icon :name="isDark ? 'sun' : 'moon'" size="sm" />
                  {{ isDark ? t('nav.lightMode') : t('nav.darkMode') }}
                </button>
                <router-link v-if="isAdmin" to="/admin/dashboard" class="dropdown-item client-menu-admin" @click="dropdownOpen = false">
                  <Icon name="shield" size="sm" />
                  {{ t('cyberOs.rail.admin') }}
                </router-link>
              </div>
              <div class="client-menu-divider border-t px-3 py-2">
                <div class="client-menu-locale" role="group" :aria-label="t('clientShell.language')">
                  <Icon name="globe" size="xs" class="client-menu-secondary shrink-0" aria-hidden="true" />
                  <div class="client-menu-locale-pills">
                    <button
                      v-for="item in availableLocales"
                      :key="item.code"
                      type="button"
                      class="client-menu-locale-btn"
                      :class="{ 'is-active': item.code === locale }"
                      :aria-pressed="item.code === locale"
                      :disabled="switchingLocale"
                      @click="switchLocale(item.code)"
                    >
                      {{ item.name }}
                    </button>
                  </div>
                </div>
              </div>
              <div class="client-menu-divider border-t py-1">
                <button
                  type="button"
                  class="dropdown-item w-full text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
                  @click="handleLogout"
                >
                  <Icon name="x" size="sm" />
                  {{ t('nav.logout') }}
                </button>
              </div>
            </div>
          </transition>
        </div>
      </div>
    </header>

    <TopbarAnnouncementTicker
      v-if="user && tickerAnnouncements.length > 0"
      class="client-mobile-ticker"
      :announcements="tickerAnnouncements"
      :unread-count="announcementStore.unreadCount"
      variant="mobile"
      @select="openAnnouncementDetail"
      @open-all="openAnnouncementList"
    />

    <div class="client-frame">
      <aside class="client-rail">
        <nav class="client-rail-nav scrollbar-hide" :aria-label="t('nav.menu')">
          <router-link
            v-for="item in railHubs"
            :key="item.key"
            :to="item.to"
            @click.capture="onNavigate($event, item.key === 'studio')"
            :data-tour="item.key === 'keys' ? 'sidebar-my-keys' : undefined"
            class="client-nav-item"
            :title="item.label"
            :aria-label="item.label"
            :aria-current="item.active ? 'page' : undefined"
          >
            <Icon :name="item.icon" size="md" aria-hidden="true" />
            <span class="client-nav-label">{{ item.shortLabel }}</span>
          </router-link>
        </nav>
      </aside>

      <div class="client-workspace">
        <!-- 模型广场 / 渠道状态 / 可用渠道切换 -->
        <nav v-if="showMatrixTabs" :aria-label="matrixLinks[0]?.label || t('nav.modelPlaza')" class="client-matrix">
          <router-link
            v-for="link in matrixLinks"
            :key="link.key"
            :to="link.to"
            class="client-nav-item client-matrix-item"
            :aria-current="link.active ? 'page' : undefined"
          >
            <Icon :name="link.icon" size="xs" aria-hidden="true" />
            <span>{{ link.label }}</span>
          </router-link>
        </nav>

        <main class="client-main">
          <slot />
        </main>
      </div>
    </div>

    <nav class="client-dock" :aria-label="t('nav.menu')">
      <router-link
        v-for="item in dockHubs"
        :key="item.key"
        :to="item.to"
        class="client-nav-item"
        :aria-current="item.active ? 'page' : undefined"
        :aria-label="item.label"
        @click.capture="onNavigate($event, item.key === 'studio')"
      >
        <Icon :name="item.icon" size="sm" aria-hidden="true" />
        <span class="client-nav-label">{{ item.shortLabel }}</span>
      </router-link>
    </nav>

    <CyberCommandPalette :open="cmdkOpen" proof-theme @close="cmdkOpen = false" @toggle-theme="toggleTheme" />
  </div>
</template>

<script setup lang="ts">
import '@/styles/readability.css'
import '@/styles/client-proof.css'
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAnnouncementStore, useAppStore, useAuthStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import SubscriptionProgressMini from '@/components/common/SubscriptionProgressMini.vue'
import CyberCommandPalette from './CyberCommandPalette.vue'
import TopbarAnnouncementTicker from './TopbarAnnouncementTicker.vue'
import { sanitizeUrl } from '@/utils/url'
import { sanitizeSvg } from '@/utils/sanitize'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { setStudioTheme } from '@/composables/useInfiniteCanvas'
import { studioHomeRequest } from '@/composables/useStudioTopbar'
import { useClientNav } from '@/composables/useClientNav'
import { resolveUserHomePath, USER_HOME_PATH } from '@/router/homePath'
import { resolvePreferredDarkMode, subscribeSystemThemeChange } from '@/utils/themePreference'
import { availableLocales, setLocale } from '@/i18n'
import type { UserAnnouncement } from '@/types'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const announcementStore = useAnnouncementStore()

const user = computed(() => authStore.user)
const isAdmin = computed(() => authStore.isAdmin)
const isStudioRoute = computed(() => route.path === '/studio' || route.path.startsWith('/studio/'))
const siteName = computed(() => !appStore.siteName || appStore.siteName === 'Sub2API' ? 'Lyozc' : appStore.siteName)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const docUrl = computed(() => sanitizeUrl(appStore.docUrl) || '/docs')
const subscriptionEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const availableBalance = computed(() => Number(user.value?.balance || 0))
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const displayName = computed(() => user.value?.username || user.value?.email?.split('@')[0] || t('nav.profile'))
const userInitials = computed(() => displayName.value.slice(0, 2).toUpperCase())

// 在线支付开启时右上角直达充值，否则进钱包（兑换码、账单都在里面）。
const walletLink = computed<{ label: string; to: RouteLocationRaw }>(() => paymentEnabled.value
  ? { label: t('nav.recharge'), to: { path: '/vault', query: { tab: 'recharge' } } }
  : { label: t('cyberOs.rail.wallet'), to: '/vault' })

// 左上角站点名回到首页：普通用户是创作中心，简易模式是仪表盘。
// 对话 / 生图 / 视频的切换放在创作中心顶部，顶栏不再重复一组快捷入口。
const homePath = computed(() => resolveUserHomePath(false, authStore.isSimpleMode))
const homeLabel = computed(() => homePath.value === USER_HOME_PATH ? t('nav.creationStudio') : t('nav.dashboard'))

// 顶栏公告条：展示当前生效的系统公告（无论是否已读均持续显示，短文案静态常显，长文案自动滚动）。
const tickerAnnouncements = computed<UserAnnouncement[]>(() =>
  user.value ? announcementStore.announcements : []
)
const bellRef = ref<{ openDetail?: (announcement: UserAnnouncement) => void; openModal?: () => void } | null>(null)

function openAnnouncementDetail(announcement: UserAnnouncement) {
  if (bellRef.value?.openDetail) bellRef.value.openDetail(announcement)
  else bellRef.value?.openModal?.()
}

function openAnnouncementList() {
  bellRef.value?.openModal?.()
}

const isDark = ref(typeof document !== 'undefined' && document.documentElement.classList.contains('dark') ? true : resolvePreferredDarkMode())
const shortcutHint = computed(() =>
  typeof navigator !== 'undefined' && /mac|iphone|ipad|ipod/i.test(navigator.platform || navigator.userAgent) ? '⌘K' : 'Ctrl K'
)
const switchingLocale = ref(false)

async function switchLocale(code: string) {
  if (switchingLocale.value || code === locale.value) return
  switchingLocale.value = true
  try {
    await setLocale(code)
    dropdownOpen.value = false
    window.location.reload()
  } finally {
    switchingLocale.value = false
  }
}

function openQuickCommand() {
  dropdownOpen.value = false
  cmdkOpen.value = true
}
let stopSystemTheme: (() => void) | null = null
const cmdkOpen = ref(false)
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const profileTrigger = ref<HTMLButtonElement | null>(null)
const profileMenuId = useId()

function closeProfileMenu() {
  if (!dropdownOpen.value) return
  dropdownOpen.value = false
  profileTrigger.value?.focus()
}

function toggleTheme() {
  isDark.value = !isDark.value
  const mode = isDark.value ? 'dark' : 'light'
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', mode)
  setStudioTheme(mode)
}

// Desktop and mobile share the same destinations and active state.
const { railHubs, dockHubs, matrixLinks, customPages } = useClientNav()
const mobileDocs = computed(() => railHubs.value.find(item => item.key === 'apiDocs'))

function onNavigate(event: MouseEvent, studio: boolean) {
  if (event.button || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  // Vue Router skips duplicate navigations when a conversation already lives at /studio.
  if (studio && isStudioRoute.value) studioHomeRequest.value++
}
const showMatrixTabs = computed(
  () => !isStudioRoute.value && matrixLinks.value.length > 1 && matrixLinks.value.some((link) => link.active)
)

async function handleLogout() {
  dropdownOpen.value = false
  try {
    await authStore.logout()
  } catch {
    // ignore
  }
  await router.push('/home')
}

function onKeydown(e: KeyboardEvent) {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    cmdkOpen.value = !cmdkOpen.value
  }
}

function onClickOutside(e: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(e.target as Node)) {
    dropdownOpen.value = false
  }
}

let prefetchedClientHubs = false

function scheduleClientHubPrefetch() {
  if (prefetchedClientHubs || typeof window === 'undefined' || import.meta.env.MODE === 'test') return
  const conn = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection
  if (conn?.saveData) return
  prefetchedClientHubs = true

  const tasks: Array<() => Promise<unknown>> = [
    () => import('@/views/user/DashboardView.vue'),
    () => import('@/views/user/KeysView.vue'),
    () => import('@/views/user/UsageView.vue'),
    () => import('@/views/ModelPlazaView.vue')
  ]
  if (!authStore.isSimpleMode) {
    tasks.push(
      () => import('@/views/user/CreditVaultView.vue'),
      () => import('@/views/user/InfiniteCanvasView.vue')
    )
  }

  const runNext = (idx: number) => {
    if (idx >= tasks.length) return
    const schedule =
      typeof window.requestIdleCallback === 'function'
        ? (cb: () => void) => window.requestIdleCallback(cb, { timeout: 2500 })
        : (cb: () => void) => window.setTimeout(cb, 260)
    schedule(() => {
      tasks[idx]()
        .catch(() => {})
        .finally(() => runNext(idx + 1))
    })
  }

  window.setTimeout(() => runNext(0), 900)
}

onMounted(() => {
  isDark.value = document.documentElement.classList.contains('dark')
  stopSystemTheme = subscribeSystemThemeChange((systemDark) => {
    isDark.value = systemDark
    document.documentElement.classList.toggle('dark', systemDark)
  })
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', onClickOutside)
  scheduleClientHubPrefetch()
})

onBeforeUnmount(() => {
  stopSystemTheme?.()
  stopSystemTheme = null
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', onClickOutside)
})
</script>

<style scoped>
.rail-svg-icon {
  display: inline-flex;
  color: currentColor;
}

.rail-svg-icon :deep(svg) {
  display: block;
  width: 16px;
  height: 16px;
}

</style>
