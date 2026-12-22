<template>
  <div class="client-shell client-overlay--proof public-proof flex min-h-[100dvh] flex-col">
    <header class="proof-header">
      <nav class="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <router-link to="/home" class="proof-nav-control">
          <Icon name="arrowLeft" size="sm" aria-hidden="true" />
          {{ t('cyberOs.portal.backToHome') }}
        </router-link>

        <div class="flex items-center gap-1">
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="proof-nav-control" :aria-label="t('nav.modelPlaza')">
            <Icon name="grid" size="sm" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <LocaleSwitcher />
          <button
            type="button"
            class="proof-nav-control"
            :title="isDark ? t('nav.lightMode') : t('nav.darkMode')"
            :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="sm" aria-hidden="true" />
          </button>
        </div>
      </nav>
    </header>

    <main class="proof-login-main">
      <div class="proof-login-surface">
        <div v-if="settingsLoaded" class="proof-login-brand">
          <div class="proof-brand-card">
            <router-link to="/home" class="proof-brand-logo" :aria-label="siteName">
              <img :src="siteLogo || '/logo.svg'" alt="" class="h-8 w-8 rounded object-contain" />
            </router-link>
            <div class="min-w-0">
              <h1>{{ siteName }}</h1>
              <p v-if="siteSubtitle" class="whitespace-pre-line [overflow-wrap:anywhere]">{{ siteSubtitle }}</p>
            </div>
          </div>
        </div>
        <div class="proof-login-content">
          <div class="proof-auth-form">
            <slot />
          </div>
          <div class="proof-auth-footer mt-4 text-center text-sm">
            <slot name="footer" />
          </div>
        </div>
      </div>
    </main>

    <footer class="proof-footer px-4 py-4 text-center text-xs [overflow-wrap:anywhere]">
      &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
    </footer>
  </div>
</template>

<script setup lang="ts">
import '@/styles/readability.css'
import '@/styles/client-proof.css'
import '@/styles/public-proof.css'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import { useAppStore } from '@/stores'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { sanitizeUrl } from '@/utils/url'
import { resolveSiteSubtitle } from '@/utils/siteSubtitle'
import { resolvePreferredDarkMode, subscribeSystemThemeChange } from '@/utils/themePreference'

const appStore = useAppStore()
const { t } = useI18n()

const isDark = ref(resolvePreferredDarkMode())
let stopSystemTheme: (() => void) | null = null
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  try {
    localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
  } catch { /* ignore */ }
}

const siteName = computed(() => appStore.siteName || 'Lyozc')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => resolveSiteSubtitle(appStore.cachedPublicSettings?.site_subtitle, t('cyberOs.portal.heroTag')))
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)
const showModelPlazaEntry = computed(
  () => isFeatureFlagEnabled(FeatureFlags.modelPlaza) && appStore.cachedPublicSettings?.model_plaza_require_auth !== true
)

const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  const preferred = resolvePreferredDarkMode()
  isDark.value = preferred
  document.documentElement.classList.toggle('dark', preferred)
  stopSystemTheme = subscribeSystemThemeChange((systemDark) => {
    isDark.value = systemDark
    document.documentElement.classList.toggle('dark', systemDark)
  })
  appStore.fetchPublicSettings()
})

onBeforeUnmount(() => {
  stopSystemTheme?.()
  stopSystemTheme = null
})
</script>
