<template>
  <!-- Admin Operational Back-Office Shell -->
  <div v-if="isAdminRoute" class="min-h-screen bg-[#f3f7fc] dark:bg-dark-950">
    <div class="pointer-events-none fixed inset-0 bg-mesh-gradient"></div>
    <div class="cyber-grid-pattern pointer-events-none fixed inset-0 opacity-50 dark:opacity-90"></div>
    <AppSidebar />
    <div
      class="relative min-h-screen transition-all duration-300"
      :class="sidebarHidden ? 'lg:ml-0' : sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64'"
    >
      <AppHeader />
      <main class="p-4 md:p-6 lg:p-7">
        <slot />
      </main>
    </div>
  </div>

  <!-- Sub2API 2.0 Client Spatial Workstation Shell (68px Floating Rail + Dual-Mode OmniBar) -->
  <CyberClientShell v-else>
    <slot />
  </CyberClientShell>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, defineAsyncComponent, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import CyberClientShell from './CyberClientShell.vue'

// 管理后台外壳组件按需异步加载，避免普通客户端页面首屏拉取上千行后台侧栏与图标
const AppSidebar = defineAsyncComponent(() => import('./AppSidebar.vue'))
const AppHeader = defineAsyncComponent(() => import('./AppHeader.vue'))

const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const sidebarHidden = computed(() => appStore.sidebarHidden)
const isAdmin = computed(() => authStore.user?.role === 'admin')
const isAdminRoute = computed(() => route.path.startsWith('/admin'))

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
