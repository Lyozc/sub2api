<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <div
    v-else
    class="client-shell client-overlay--proof public-proof flex min-h-[100dvh] flex-col"
    :data-testid="compactHomeEnabled ? 'compact-home' : undefined"
  >
    <header class="proof-header">
      <nav class="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <div class="flex min-w-0 flex-1 items-center gap-3 font-semibold">
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 shrink-0 rounded-md object-contain" />
          <span class="truncate">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full flex-wrap items-center justify-end gap-1">
          <LocaleSwitcher />
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer" class="proof-nav-control" :aria-label="t('home.viewDocs')" :title="t('home.viewDocs')">
            <Icon name="book" size="sm" aria-hidden="true" />
          </a>
          <router-link v-if="showModelPlazaEntry" to="/model-plaza" class="proof-nav-control" :aria-label="t('nav.modelPlaza')" :title="t('nav.modelPlaza')">
            <Icon name="grid" size="sm" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            type="button"
            class="proof-nav-control"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            :aria-label="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon :name="isDark ? 'sun' : 'moon'" size="sm" aria-hidden="true" />
          </button>
          <router-link v-if="isAuthenticated || compactHomeEnabled" :to="isAuthenticated ? homePath : '/login'" class="btn btn-secondary min-h-10 px-3 text-sm">
            {{ isAuthenticated ? homeNavLabel : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main v-if="compactHomeEnabled" class="mx-auto flex w-full max-w-6xl flex-1 flex-col justify-center px-4 py-16 sm:px-6">
      <h1 class="proof-home-title">{{ siteName }}</h1>
      <p class="proof-muted mt-4 max-w-lg whitespace-pre-wrap text-base [overflow-wrap:anywhere]">{{ siteSubtitle }}</p>
      <router-link :to="isAuthenticated ? homePath : '/login'" class="btn btn-primary mt-7 self-start">
        {{ isAuthenticated ? homeEnterLabel : t('home.login') }}
        <Icon name="arrowRight" size="sm" aria-hidden="true" />
      </router-link>
    </main>

    <main v-else class="proof-home-main mx-auto w-full max-w-7xl flex-1 px-4 py-5 sm:px-6 lg:py-8">
      <div class="proof-home-grid">
        <figure class="proof-home-figure">
          <div class="proof-home-preview relative overflow-hidden">
            <HeroVideoBackground ref="heroBackground" v-model:active-index="activeThemeIndex" :themes="HOME_HERO_THEMES" />
            <div class="proof-scene-title">
              <h1 class="proof-home-title">{{ siteName }}</h1>
              <p v-if="siteSubtitle" class="proof-scene-subtitle">{{ siteSubtitle }}</p>
            </div>
          </div>
          <div v-if="!isAuthenticated" class="proof-studio-try" data-testid="home-trial-composer">
            <div class="proof-trial-head">
              <span class="proof-trial-label">{{ t('home.trial.label') }}</span>
              <div class="proof-trial-modes" role="group" :aria-label="t('home.trial.modeGroup')">
                <button
                  v-for="option in trialModes"
                  :key="option.kind"
                  type="button"
                  class="proof-trial-mode"
                  :data-testid="`home-trial-mode-${option.kind}`"
                  :aria-pressed="trialMode === option.kind"
                  @click="trialMode = option.kind"
                >
                  {{ t(option.labelKey) }}
                </button>
              </div>
            </div>
            <form class="proof-trial-form" @submit.prevent="handleTrialSubmit">
              <input
                ref="trialInputEl"
                v-model="trialPrompt"
                type="text"
                maxlength="4000"
                data-testid="home-trial-input"
                :aria-label="t('home.trial.label')"
                :placeholder="trialPlaceholder"
                class="proof-trial-input"
              />
              <button type="submit" data-testid="home-trial-submit" class="proof-trial-submit">
                <span>{{ t('home.trial.submit') }}</span>
                <Icon name="arrowRight" size="xs" aria-hidden="true" />
              </button>
            </form>
            <button type="button" class="proof-trial-sample" @click="applyTrialSample">
              <Icon name="sparkles" size="xs" aria-hidden="true" />
              <span>{{ currentTrialSample }}</span>
            </button>
          </div>
          <figcaption class="proof-scene-tools">
            <div v-if="HOME_HERO_THEMES.length > 1" class="flex flex-wrap items-center gap-1" role="group" :aria-label="t('home.hero.themeLabel')">
              <button
                v-for="(theme, index) in HOME_HERO_THEMES"
                :key="theme.key"
                type="button"
                class="proof-theme-option"
                :disabled="heroBackground?.isThemeFailed(index)"
                :aria-pressed="index === activeThemeIndex"
                @click="heroBackground?.selectTheme(index)"
              >
                {{ t(theme.labelKey) }}
              </button>
            </div>
            <dl v-if="heroStats.length" class="proof-scene-stats">
              <div v-for="stat in heroStats" :key="stat.label" class="flex items-baseline gap-1.5">
                <dt>{{ stat.label }}</dt>
                <dd class="font-semibold">{{ stat.value }}</dd>
              </div>
            </dl>
          </figcaption>
        </figure>
        <section id="home-auth-card" class="proof-home-access min-w-0">
          <h2 class="mb-4 text-xl font-semibold tracking-tight">
            {{ isAuthenticated ? t('cyberOs.portal.signedIn') : t(homeAuthMode === 'login' ? 'auth.signIn' : 'auth.createAccount') }}
          </h2>
          <div v-if="!isAuthenticated">
            <p v-if="pendingTrialNotice" role="status" data-testid="home-trial-saved" class="proof-trial-notice mb-4">
              {{ pendingTrialNotice }}
            </p>
            <div v-if="registrationEnabled" class="proof-auth-tabs mb-5 grid grid-cols-2 gap-1" role="group" :aria-label="t('cyberOs.portal.terminalTitle')">
              <button type="button" :aria-pressed="homeAuthMode === 'login'" @click="homeAuthMode = 'login'">{{ t('auth.signIn') }}</button>
              <button type="button" :aria-pressed="homeAuthMode === 'register'" @click="homeAuthMode = 'register'">{{ t('auth.signUp') }}</button>
            </div>
            <!-- Login Form -->
            <form
              v-if="homeAuthMode === 'login'"
              class="space-y-3 text-left"
              @submit.prevent="handleHomeLogin"
            >
              <div>
                <label for="home-login-email" class="proof-field-label">{{ t('auth.emailLabel') }}</label>
                <input
                  id="home-login-email"
                  v-model="loginEmail"
                  type="email"
                  autocomplete="email"
                  :placeholder="t('auth.emailPlaceholder')"
                  class="proof-field w-full px-3 text-sm"
                />
              </div>
              <div>
                <label for="home-login-password" class="proof-field-label">{{ t('auth.passwordLabel') }}</label>
                <div class="relative">
                  <input
                    id="home-login-password"
                    v-model="loginPassword"
                    :type="showLoginPassword ? 'text' : 'password'"
                    autocomplete="current-password"
                    :placeholder="t('auth.passwordPlaceholder')"
                    class="proof-field w-full pl-3 pr-11 text-sm"
                  />
                  <button
                    type="button"
                    class="proof-field-toggle absolute inset-y-0 right-0 flex items-center px-3"
                    :aria-label="showLoginPassword ? t('auth.hidePassword') : t('auth.showPassword')"
                    :aria-pressed="showLoginPassword"
                    @click="showLoginPassword = !showLoginPassword"
                  >
                    <Icon :name="showLoginPassword ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" />
                  </button>
                </div>
              </div>
              <p v-if="loginError" role="alert" class="text-sm text-red-700 dark:text-red-300">{{ loginError }}</p>
              <div v-if="captchaWidgetReady" class="proof-verification p-3">
                <CaptchaChallenge
                  ref="loginCaptchaRef"
                  :turnstile-enabled="turnstileEnabled"
                  :turnstile-site-key="turnstileSiteKey"
                  :tencent-enabled="tencentCaptchaEnabled"
                  :tencent-app-id="tencentCaptchaAppId"
                  :tencent-region="tencentCaptchaRegion"
                  :aliyun-enabled="aliyunCaptchaEnabled"
                  :aliyun-scene-id="aliyunCaptchaSceneId"
                  :aliyun-prefix="aliyunCaptchaPrefix"
                  :aliyun-region="aliyunCaptchaRegion"
                  @verify="onCaptchaVerify"
                  @expire="onCaptchaExpire"
                  @error="onCaptchaError"
                />
              </div>
              <button
                type="submit"
                :disabled="loginLoading || turnstilePending"
                class="btn btn-primary w-full"
              >
                {{ loginLoading ? t('auth.signingIn') : t('auth.signIn') }}
              </button>
            </form>

            <!-- Register Form -->
            <form
              v-if="homeAuthMode === 'register'"
              class="space-y-3 text-left"
              @submit.prevent="handleHomeRegister"
            >
              <div>
                <label for="home-register-email" class="proof-field-label">{{ t('auth.emailLabel') }}</label>
                <input
                  id="home-register-email"
                  v-model="registerEmail"
                  type="email"
                  autocomplete="email"
                  :placeholder="t('auth.emailPlaceholder')"
                  class="proof-field w-full px-3 text-sm"
                />
              </div>
              <div>
                <label for="home-register-password" class="proof-field-label">{{ t('auth.passwordLabel') }}</label>
                <div class="relative">
                  <input
                    id="home-register-password"
                    v-model="registerPassword"
                    :type="showRegisterPassword ? 'text' : 'password'"
                    autocomplete="new-password"
                    :placeholder="t('auth.createPasswordPlaceholder')"
                    class="proof-field w-full pl-3 pr-11 text-sm"
                  />
                  <button
                    type="button"
                    class="proof-field-toggle absolute inset-y-0 right-0 flex items-center px-3"
                    :aria-label="showRegisterPassword ? t('auth.hidePassword') : t('auth.showPassword')"
                    :aria-pressed="showRegisterPassword"
                    @click="showRegisterPassword = !showRegisterPassword"
                  >
                    <Icon :name="showRegisterPassword ? 'eyeOff' : 'eye'" size="sm" aria-hidden="true" />
                  </button>
                </div>
              </div>
              <div v-if="emailVerifyEnabled" class="flex gap-2">
                <input
                  v-model="registerVerifyCode"
                  type="text"
                  inputmode="numeric"
                  maxlength="6"
                  :aria-label="t('auth.verificationCode')"
                  autocomplete="one-time-code"
                  :placeholder="t('auth.verificationCodeHint')"
                  class="proof-field min-w-0 flex-1 px-3 text-sm"
                />
                <button
                  type="button"
                  :disabled="verifyCodeSending || verifyCodeCountdown > 0 || !registerEmail.trim()"
                  class="btn btn-secondary shrink-0 px-3 text-xs"
                  @click="handleSendVerifyCode"
                >
                  {{ verifyCodeSending
                    ? t('auth.sendingCode')
                    : verifyCodeCountdown > 0
                      ? t('auth.resendCountdown', { countdown: verifyCodeCountdown })
                      : t('auth.sendCode') }}
                </button>
              </div>
              <input
                v-if="invitationCodeEnabled"
                v-model="registerInviteCode"
                type="text"
                :aria-label="t('auth.invitationCodeLabel')"
                :placeholder="t('auth.invitationCodePlaceholder')"
                class="proof-field w-full px-3 text-sm"
              />
              <p v-if="registerError" role="alert" class="text-sm text-red-700 dark:text-red-300">{{ registerError }}</p>
              <div v-if="captchaWidgetReady" class="proof-verification p-3">
                <CaptchaChallenge
                  ref="registerCaptchaRef"
                  :turnstile-enabled="turnstileEnabled"
                  :turnstile-site-key="turnstileSiteKey"
                  :tencent-enabled="tencentCaptchaEnabled"
                  :tencent-app-id="tencentCaptchaAppId"
                  :tencent-region="tencentCaptchaRegion"
                  :aliyun-enabled="aliyunCaptchaEnabled"
                  :aliyun-scene-id="aliyunCaptchaSceneId"
                  :aliyun-prefix="aliyunCaptchaPrefix"
                  :aliyun-region="aliyunCaptchaRegion"
                  @verify="onCaptchaVerify"
                  @expire="onCaptchaExpire"
                  @error="onCaptchaError"
                />
              </div>
              <button
                type="submit"
                :disabled="registerLoading || turnstilePending"
                class="btn btn-primary w-full"
              >
                {{ registerLoading ? t('auth.processing') : t('auth.createAccount') }}
              </button>
            </form>
          </div>
          <div v-else class="grid gap-3">
            <p class="proof-muted break-all text-sm">{{ authStore.user?.email || siteName }}</p>
            <router-link :to="homePath" class="btn btn-primary">
              {{ homeEnterLabel }} <Icon name="arrowRight" size="sm" aria-hidden="true" />
            </router-link>
            <router-link v-if="homeIsStudio" to="/dashboard" class="btn btn-secondary">
              <Icon name="grid" size="sm" aria-hidden="true" /> {{ t('nav.dashboard') }}
            </router-link>
          </div>
        </section>

      </div>

      <div v-if="showcaseModelPills.length" class="mt-5 flex flex-wrap items-center gap-x-4 gap-y-2">
        <span v-for="pill in showcaseModelPills" :key="pill.name" class="flex min-w-0 items-center gap-2 text-xs">
          <span class="[overflow-wrap:anywhere]">{{ pill.name }}</span>
          <strong class="proof-muted tabular-nums">{{ pill.badge }}</strong>
        </span>
      </div>

      <p class="proof-home-description">{{ t('home.hero.description') }}</p>
      <div class="proof-home-features">
        <section v-for="feature in homeFeatures" :key="feature.title" class="proof-feature">
          <h2 class="flex items-center gap-2 text-base font-semibold">
            <Icon :name="feature.icon" size="sm" aria-hidden="true" /> {{ t(feature.title) }}
          </h2>
          <p class="proof-muted mt-2 text-sm leading-relaxed">{{ t(feature.description) }}</p>
        </section>
      </div>
    </main>

    <footer class="proof-footer px-4 py-4 text-center text-xs [overflow-wrap:anywhere]">
      &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
    </footer>
  </div>
</template>

<script setup lang="ts">
import '@/styles/client-proof.css'
import '@/styles/public-proof.css'
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import HeroVideoBackground from '@/components/home/HeroVideoBackground.vue'
import { HOME_HERO_THEMES } from '@/config/homeThemes'
import { resolveSiteSubtitle } from '@/utils/siteSubtitle'
import { modelPlazaAPI } from '@/api/modelPlaza'
import { authAPI, isTotp2FARequired } from '@/api'
import CaptchaChallenge from '@/components/CaptchaChallenge.vue'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { cheapestPlazaModels } from '@/utils/modelPlazaRate'
import { formatMultiplier } from '@/utils/formatters'
import { resolveUserHomePath, USER_HOME_PATH } from '@/router/homePath'
import { readPendingStudioPrompt, savePendingStudioPrompt, type StudioPromptKind } from '@/composables/useStudioPromptHandoff'
import { resolvePreferredDarkMode, subscribeSystemThemeChange } from '@/utils/themePreference'

const { t } = useI18n()
const router = useRouter()

const authStore = useAuthStore()
// 首页模型标签只展示模型广场接口返回的真实最低倍率；接口关闭或失败时整行隐藏。
const showcaseModelPills = ref<Array<{ name: string; badge: string }>>([])
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Lyozc')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => resolveSiteSubtitle(appStore.cachedPublicSettings?.site_subtitle, t('cyberOs.portal.heroTag')))
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// Video hero
const heroBackground = ref<InstanceType<typeof HeroVideoBackground> | null>(null)
const activeThemeIndex = ref(0)
const modelCount = ref<number | null>(null)
const platformCount = ref<number | null>(null)

const homeFeatures = [
  { icon: 'play', title: 'cyberOs.portal.showcaseVideoTitle', description: 'cyberOs.portal.showcaseVideoDesc' },
  { icon: 'sparkles', title: 'cyberOs.portal.showcaseImageTitle', description: 'cyberOs.portal.showcaseImageDesc' },
  { icon: 'terminal', title: 'cyberOs.portal.showcaseGatewayTitle', description: 'cyberOs.portal.showcaseGatewayDesc' }
] as const

const trialModes: ReadonlyArray<{ kind: StudioPromptKind; labelKey: string }> = [
  { kind: 'chat', labelKey: 'home.trial.modeChat' },
  { kind: 'image', labelKey: 'home.trial.modeImage' },
  { kind: 'video', labelKey: 'home.trial.modeVideo' }
]
const initialPendingTrial = readPendingStudioPrompt()
const trialMode = ref<StudioPromptKind>(initialPendingTrial?.kind || 'chat')
const trialPrompt = ref(initialPendingTrial?.text || '')
const trialInputEl = ref<HTMLInputElement | null>(null)
const pendingTrialSavedMode = ref<StudioPromptKind | null>(initialPendingTrial?.kind ?? null)

const trialPlaceholder = computed(() => {
  if (trialMode.value === 'image') return t('home.trial.placeholderImage')
  if (trialMode.value === 'video') return t('home.trial.placeholderVideo')
  return t('home.trial.placeholderChat')
})

const currentTrialSample = computed(() => {
  if (trialMode.value === 'image') return t('home.trial.sampleImage')
  if (trialMode.value === 'video') return t('home.trial.sampleVideo')
  return t('home.trial.sampleChat')
})

const pendingTrialNotice = computed(() => {
  if (!pendingTrialSavedMode.value) return ''
  const modeLabel = t(
    pendingTrialSavedMode.value === 'image'
      ? 'home.trial.modeImage'
      : pendingTrialSavedMode.value === 'video'
        ? 'home.trial.modeVideo'
        : 'home.trial.modeChat'
  )
  return t('home.trial.savedNotice', { mode: modeLabel })
})

function applyTrialSample() {
  trialPrompt.value = currentTrialSample.value
  trialInputEl.value?.focus()
}

function handleTrialSubmit() {
  if (!trialPrompt.value.trim()) {
    trialPrompt.value = currentTrialSample.value
  }
  if (savePendingStudioPrompt(trialMode.value, trialPrompt.value)) {
    pendingTrialSavedMode.value = trialMode.value
  }
  const targetId = homeAuthMode.value === 'register' ? 'home-register-email' : 'home-login-email'
  const field = document.getElementById(targetId) as HTMLInputElement | null
  if (field) {
    field.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
    field.focus()
  }
}

function resolvePostAuthDestination() {
  if (trialPrompt.value.trim()) {
    savePendingStudioPrompt(trialMode.value, trialPrompt.value)
  }
  const pending = readPendingStudioPrompt()
  if (homeIsStudio.value && pending) {
    const tab = pending.kind === 'image' ? 'chat' : pending.kind === 'video' ? 'video' : 'conversation'
    return { path: USER_HOME_PATH, query: { tab } }
  }
  return homePath.value
}

const heroStats = computed(() => {
  const stats: Array<{ value: number; label: string }> = []
  if (modelCount.value !== null) stats.push({ value: modelCount.value, label: t('home.hero.stats.models') })
  if (platformCount.value !== null) stats.push({ value: platformCount.value, label: t('home.hero.stats.platforms') })
  return stats
})

async function loadModelCount() {
  if (!modelPlazaEnabled.value) return
  try {
    const data = await modelPlazaAPI.getModelPlaza()
    const names = new Set<string>()
    const platforms = new Set<string>()
    for (const group of data.groups) {
      if (group.platform) platforms.add(group.platform)
      for (const model of group.models) names.add(model.name)
    }
    if (names.size > 0) modelCount.value = names.size
    if (platforms.size > 0) platformCount.value = platforms.size
    showcaseModelPills.value = cheapestPlazaModels(data.groups, 4).map((item) => ({
      name: item.name,
      badge: `${formatMultiplier(item.rate)}x`
    }))
  } catch {
    // Model plaza may be disabled or require auth; stats card falls back to the configured value
  }
}

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)

// 主页内嵌登录(视频背景可见;需要验证码/2FA 时跳转完整登录页)
const loginEmail = ref('')
const loginPassword = ref('')
const loginLoading = ref(false)
const loginError = ref('')
const showLoginPassword = ref(false)
const showRegisterPassword = ref(false)

// 主页内嵌注册(与登录同卡片切换;开启邮箱验证时增加验证码步骤)
const homeAuthMode = ref<'login' | 'register'>('login')
const registerEmail = ref('')
const registerPassword = ref('')
const registerInviteCode = ref('')
const registerLoading = ref(false)
const registerError = ref('')
const registrationEnabled = computed(() => appStore.cachedPublicSettings?.registration_enabled !== false)
const invitationCodeEnabled = computed(() => appStore.cachedPublicSettings?.invitation_code_enabled === true)
const emailVerifyEnabled = computed(() => appStore.cachedPublicSettings?.email_verify_enabled === true)
// 图形验证码：直接内嵌在主页登录/注册表单中（Turnstile/腾讯天御/阿里云三选一），
// 提交前通过组件 verifyAction 取 proof 随请求上送，不再引导跳转完整注册页。
const turnstileEnabled = computed(() => appStore.cachedPublicSettings?.turnstile_enabled === true)
const turnstileSiteKey = computed(() => appStore.cachedPublicSettings?.turnstile_site_key || '')
const tencentCaptchaEnabled = computed(() => appStore.cachedPublicSettings?.tencent_captcha_enabled === true)
const tencentCaptchaAppId = computed(() => appStore.cachedPublicSettings?.tencent_captcha_app_id || '')
const tencentCaptchaRegion = computed(() => appStore.cachedPublicSettings?.tencent_captcha_region || 'cn')
const aliyunCaptchaEnabled = computed(() => appStore.cachedPublicSettings?.aliyun_captcha_enabled === true)
const aliyunCaptchaSceneId = computed(() => appStore.cachedPublicSettings?.aliyun_captcha_scene_id || '')
const aliyunCaptchaPrefix = computed(() => appStore.cachedPublicSettings?.aliyun_captcha_prefix || '')
const aliyunCaptchaRegion = computed(() => appStore.cachedPublicSettings?.aliyun_captcha_region || 'cn')
// Turnstile 需要 site key、腾讯需要 app id、阿里云需 scene+prefix 才能真正渲染；
// 缺失时不显示组件（与完整登录/注册页一致，避免出现永远过不了的空壳验证码）。
const actionCaptchaEnabled = computed(
  () =>
    (tencentCaptchaEnabled.value && Boolean(tencentCaptchaAppId.value)) ||
    (aliyunCaptchaEnabled.value && Boolean(aliyunCaptchaSceneId.value) && Boolean(aliyunCaptchaPrefix.value)),
)
const captchaWidgetReady = computed(
  () => (turnstileEnabled.value && Boolean(turnstileSiteKey.value)) || actionCaptchaEnabled.value,
)
// 纯 Turnstile 模式：页面内组件验证完成前禁用提交（token 由 @verify 事件写入）
const turnstilePending = computed(
  () => turnstileEnabled.value && !actionCaptchaEnabled.value && !captchaToken.value,
)
const loginCaptchaRef = ref<InstanceType<typeof CaptchaChallenge> | null>(null)
const registerCaptchaRef = ref<InstanceType<typeof CaptchaChallenge> | null>(null)
const captchaToken = ref('')
const captchaRandstr = ref('')

function onCaptchaVerify(token: string, randstr = ''): void {
  captchaToken.value = token
  captchaRandstr.value = randstr
}
function onCaptchaExpire(): void {
  captchaToken.value = ''
  captchaRandstr.value = ''
}
function onCaptchaError(): void {
  captchaToken.value = ''
  captchaRandstr.value = ''
}
async function acquireCaptchaProof(
  widget: InstanceType<typeof CaptchaChallenge> | null,
  onError: (message: string) => void,
): Promise<boolean> {
  if (!captchaWidgetReady.value) return true
  // 腾讯/阿里云为动作触发式弹窗，提交时经 verifyAction 取 proof；
  // Turnstile 为页面内组件，token 由 @verify 事件写入 captchaToken，
  // 此处只校验非空（与完整登录页 validateForm 的做法一致）。
  if (actionCaptchaEnabled.value) {
    const proof = await widget?.verifyAction()
    if (!proof) {
      onError(t('auth.turnstileFailed'))
      return false
    }
    captchaToken.value = proof.token
    captchaRandstr.value = proof.randstr || ''
    return true
  }
  if (!captchaToken.value) {
    onError(t('auth.turnstileFailed'))
    return false
  }
  return true
}
function resetCaptchaProof(widget: InstanceType<typeof CaptchaChallenge> | null): void {
  widget?.reset()
  captchaToken.value = ''
  captchaRandstr.value = ''
}
// 切换登录/注册页签时销毁对应组件但不触发 expire，清掉残留 token
// 避免被另一个表单误用（token 一次性，串用只会校验失败）。
watch(homeAuthMode, () => {
  captchaToken.value = ''
  captchaRandstr.value = ''
})
function captchaPayload() {
  return {
    turnstile_token: turnstileEnabled.value || aliyunCaptchaEnabled.value ? captchaToken.value : undefined,
    tencent_captcha_ticket: tencentCaptchaEnabled.value ? captchaToken.value : undefined,
    tencent_captcha_randstr: tencentCaptchaEnabled.value ? captchaRandstr.value : undefined,
  }
}

// 邮箱验证码
const registerVerifyCode = ref('')
const verifyCodeSending = ref(false)
const verifyCodeCountdown = ref(0)
let verifyCodeTimer: ReturnType<typeof setInterval> | null = null

async function handleSendVerifyCode() {
  registerError.value = ''
  if (!registerEmail.value.trim()) {
    registerError.value = t('auth.emailRequired')
    return
  }
  verifyCodeSending.value = true
  try {
    // 发送邮箱验证码同样要过人机验证（后端 SendVerifyCode 无条件校验）
    if (!(await acquireCaptchaProof(registerCaptchaRef.value, (m) => (registerError.value = m)))) {
      return
    }
    const resp = await authAPI.sendVerifyCode({ email: registerEmail.value.trim(), ...captchaPayload() })
    verifyCodeCountdown.value = resp.countdown || 60
    if (verifyCodeTimer) clearInterval(verifyCodeTimer)
    verifyCodeTimer = setInterval(() => {
      verifyCodeCountdown.value -= 1
      if (verifyCodeCountdown.value <= 0 && verifyCodeTimer) {
        clearInterval(verifyCodeTimer)
        verifyCodeTimer = null
      }
    }, 1000)
    appStore.showSuccess(t('auth.codeSentSuccess'))
    resetCaptchaProof(registerCaptchaRef.value)
  } catch (error: unknown) {
    registerError.value = extractI18nErrorMessage(error, t, 'auth.errors', t('auth.sendCodeFailed'))
    resetCaptchaProof(registerCaptchaRef.value)
  } finally {
    verifyCodeSending.value = false
  }
}

onBeforeUnmount(() => {
  if (verifyCodeTimer) clearInterval(verifyCodeTimer)
})

async function handleHomeRegister() {
  registerError.value = ''
  if (!registerEmail.value.trim()) {
    registerError.value = t('auth.emailRequired')
    return
  }
  if (!registerPassword.value || registerPassword.value.length < 6) {
    registerError.value = t('auth.passwordMinLength')
    return
  }
  if (emailVerifyEnabled.value && !registerVerifyCode.value.trim()) {
    registerError.value = t('auth.codeRequired')
    return
  }
  // 邮箱验证模式：proof 已在发送验证码时消费，后端 VerifyCaptchaForRegister
  // 检测到 verify_code 会跳过二次校验；其余模式提交前取 proof。
  const needCaptchaProof = !(emailVerifyEnabled.value && registerVerifyCode.value.trim())
  if (needCaptchaProof && !(await acquireCaptchaProof(registerCaptchaRef.value, (m) => (registerError.value = m)))) {
    return
  }
  registerLoading.value = true
  try {
    const user = await authStore.register({
      email: registerEmail.value.trim(),
      password: registerPassword.value,
      verify_code: emailVerifyEnabled.value ? registerVerifyCode.value.trim() : undefined,
      invitation_code: registerInviteCode.value.trim() || undefined,
      ...captchaPayload(),
    })
    if (user) {
      appStore.showSuccess(t('auth.accountCreatedSuccess', { siteName: siteName.value }))
      await router.push(resolvePostAuthDestination())
    }
  } catch (error: unknown) {
    registerError.value = extractI18nErrorMessage(error, t, 'auth.errors', t('auth.registrationFailed'))
    resetCaptchaProof(registerCaptchaRef.value)
  } finally {
    registerLoading.value = false
  }
}

async function handleHomeLogin() {
  loginError.value = ''
  if (!loginEmail.value.trim()) {
    loginError.value = t('auth.emailRequired')
    return
  }
  if (!loginPassword.value) {
    loginError.value = t('auth.passwordRequired')
    return
  }
  if (!(await acquireCaptchaProof(loginCaptchaRef.value, (m) => (loginError.value = m)))) {
    return
  }
  loginLoading.value = true
  try {
    const response = await authStore.login({
      email: loginEmail.value.trim(),
      password: loginPassword.value,
      ...captchaPayload(),
    })
    if (isTotp2FARequired(response)) {
      // 2FA 等增强验证在完整登录页完成
      await router.push('/login')
      return
    }
    appStore.showSuccess(t('auth.loginSuccess'))
    await router.push(resolvePostAuthDestination())
  } catch (error: unknown) {
    loginError.value = extractI18nErrorMessage(error, t, 'auth.errors', t('auth.loginFailed'))
    resetCaptchaProof(loginCaptchaRef.value)
  } finally {
    loginLoading.value = false
  }
}
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
// 登录后的首页：普通用户是创作中心，简易模式是仪表盘，管理员是管理后台。
const homePath = computed(() => resolveUserHomePath(isAdmin.value, !!authStore.isSimpleMode))
const homeIsStudio = computed(() => homePath.value === USER_HOME_PATH)
const homeNavLabel = computed(() => homeIsStudio.value ? t('nav.creationStudio') : t('nav.dashboard'))
const homeEnterLabel = computed(() => homeIsStudio.value ? t('home.goToStudio') : t('home.goToDashboard'))

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Use the saved theme or follow system appearance on first visit.
let stopSystemThemeWatch: (() => void) | null = null

function initTheme() {
  const shouldUseDark = resolvePreferredDarkMode()
  isDark.value = shouldUseDark
  document.documentElement.classList.toggle('dark', shouldUseDark)
  stopSystemThemeWatch?.()
  stopSystemThemeWatch = subscribeSystemThemeChange((systemDark) => {
    isDark.value = systemDark
    document.documentElement.classList.toggle('dark', systemDark)
  })
}

onBeforeUnmount(() => {
  stopSystemThemeWatch?.()
  stopSystemThemeWatch = null
})

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }

  void loadModelCount()
})
</script>
