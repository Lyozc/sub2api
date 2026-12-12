<template>
  <component
    :is="authStore.isAuthenticated ? AppLayout : 'div'"
    :class="authStore.isAuthenticated ? '' : 'client-shell client-shell--proof min-h-[100dvh]'"
  >
    <div
      :class="authStore.isAuthenticated
        ? 'flex min-h-[calc(100dvh-8.5rem)] items-center justify-center px-4 py-12'
        : 'flex min-h-[100dvh] items-center justify-center px-4 py-12'"
    >
      <div class="cyber-hud-card notfound-panel w-full max-w-md p-8 text-center">
        <div class="mb-5 flex flex-col items-center gap-3">
          <div class="notfound-icon flex h-14 w-14 items-center justify-center rounded-2xl">
            <svg
              class="h-7 w-7"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              stroke-width="1.8"
              aria-hidden="true"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M12 9v3.75m-9.303 3.376c-.866 1.5.217 3.374 1.948 3.374h14.71c1.73 0 2.813-1.874 1.948-3.374L13.949 3.378c-.866-1.5-3.032-1.5-3.898 0L2.697 16.126zM12 15.75h.007v.008H12v-.008z"
              />
            </svg>
          </div>
          <span class="notfound-badge inline-flex items-center rounded-full px-3 py-1 text-xs font-semibold tabular-nums">
            {{ t('errors.status404') }}
          </span>
        </div>

        <div class="mb-7">
          <h1 class="mb-2 text-2xl font-bold tracking-tight">
            {{ t('errors.pageNotFound') }}
          </h1>
          <p class="notfound-muted text-sm leading-relaxed">
            {{ t('errors.pageNotFoundDesc') }}
          </p>
        </div>

        <div class="flex flex-col justify-center gap-2.5 sm:flex-row">
          <button type="button" class="btn btn-secondary flex-1" @click="goBack">
            <Icon name="arrowLeft" size="sm" aria-hidden="true" />
            <span>{{ t('common.back') }}</span>
          </button>
          <router-link :to="backHomePath" class="btn btn-primary flex-1">
            <Icon :name="backHomeIsStudio ? 'sparkles' : 'home'" size="sm" aria-hidden="true" />
            <span>{{ backHomeLabel }}</span>
          </router-link>
        </div>

        <p v-if="contactInfo" class="notfound-muted mt-6 text-xs">
          {{ t('common.contactSupport') }}：<span class="notfound-ink font-medium">{{ contactInfo }}</span>
        </p>
      </div>
    </div>
  </component>
</template>

<script setup lang="ts">
import '@/styles/readability.css'
import '@/styles/client-proof.css'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore, useAuthStore } from '@/stores'
import { resolveUserHomePath, USER_HOME_PATH } from '@/router/homePath'

const { t } = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const contactInfo = computed(() => appStore.cachedPublicSettings?.contact_info?.trim() || '')
const backHomePath = computed(() =>
  authStore.isAuthenticated ? resolveUserHomePath(authStore.isAdmin, !!authStore.isSimpleMode) : '/home'
)
const backHomeIsStudio = computed(() => backHomePath.value === USER_HOME_PATH)
const backHomeLabel = computed(() => {
  if (!authStore.isAuthenticated) return t('errors.goHome')
  return backHomeIsStudio.value ? t('errors.goToStudio') : t('errors.goToDashboard')
})

function goBack(): void {
  // 直接打开的 404 没有上一页时，回到首页而不是什么都不做
  if (window.history.length > 1) router.back()
  else void router.push(backHomePath.value)
}
</script>

<style scoped>
.notfound-panel {
  color: var(--client-ink);
}
.notfound-icon {
  background: var(--client-accent-soft);
  color: var(--client-accent);
}
.notfound-badge {
  border: 1px solid var(--client-line);
  background: var(--client-elevated);
  color: var(--client-muted);
}
.notfound-muted {
  color: var(--client-muted);
}
.notfound-ink {
  color: var(--client-ink);
}
</style>
