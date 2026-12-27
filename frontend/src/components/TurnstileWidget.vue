<template>
  <div v-if="siteKey" class="turnstile-wrapper relative">
    <div
      v-if="loading"
      role="status"
      class="absolute inset-0 flex items-center justify-center rounded-lg border border-gray-200 bg-gray-50 text-sm text-gray-500 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-400"
    >
      {{ t('auth.captchaLoading') }}
    </div>
    <div ref="containerRef" class="turnstile-container" :class="{ 'has-notice': message }"></div>
    <div v-if="message && !loading" class="flex flex-wrap items-center justify-between gap-2 p-2 text-left text-xs" role="alert">
      <span class="min-w-0 flex-1 break-words">{{ t(message) }}<span v-if="errorCode"> ({{ errorCode }})</span></span>
      <button type="button" class="btn btn-secondary min-h-9 px-3" @click="initialize">{{ t('common.retry') }}</button>
    </div>
  </div>
</template>

<script lang="ts">
interface TurnstileRenderOptions {
  sitekey: string
  callback: (token: string) => void
  'expired-callback'?: () => void
  'error-callback'?: (code?: string) => boolean
  'before-interactive-callback'?: () => void
  'timeout-callback'?: () => void
  theme?: 'light' | 'dark' | 'auto'
  size?: 'normal' | 'compact' | 'flexible'
}

interface TurnstileAPI {
  render: (container: HTMLElement, options: TurnstileRenderOptions) => string
  reset: (widgetId?: string) => void
  remove: (widgetId?: string) => void
}

declare global {
  interface Window {
    turnstile?: TurnstileAPI
  }
}

// Login and registration can switch while the SDK is in flight. All mounts
// share the same load attempt and can retry after either an error or a timeout.
let pending: Promise<void> | undefined

function loadScript(): Promise<void> {
  if (pending) return pending
  if (window.turnstile) return Promise.resolve()
  pending = new Promise<void>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    script.async = true
    const timer = window.setTimeout(() => finish(false), 15000)
    function finish(ok: boolean) {
      window.clearTimeout(timer)
      script.onload = script.onerror = null
      if (ok) {
        resolve()
      } else {
        script.remove()
        reject(new Error('Turnstile SDK unavailable'))
      }
    }
    script.onload = () => finish(!!window.turnstile)
    script.onerror = () => finish(false)
    document.head.appendChild(script)
  }).finally(() => { pending = undefined })
  return pending
}
</script>

<script setup lang="ts">
import { ref, onBeforeUnmount, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = withDefaults(
  defineProps<{
    siteKey: string
    theme?: 'light' | 'dark' | 'auto'
    size?: 'normal' | 'compact' | 'flexible'
  }>(),
  {
    theme: 'auto',
    size: 'flexible'
  }
)

const emit = defineEmits<{
  (e: 'verify', token: string): void
  (e: 'expire'): void
  (e: 'error'): void
}>()

const { t } = useI18n()
const loading = ref(true)
const message = ref('')
const errorCode = ref('')
const containerRef = ref<HTMLElement | null>(null)
let widgetId: string | undefined
let attempt = 0
let slowTimer: number | undefined

function clearNotice() {
  window.clearTimeout(slowTimer)
  message.value = ''
  errorCode.value = ''
}

function watchProgress() {
  clearNotice()
  // A slow iframe may still complete. Offer a retry without resetting it
  // automatically or interrupting someone doing an interactive challenge.
  slowTimer = window.setTimeout(() => { message.value = 'auth.turnstileSlow' }, 15000)
}

function fail(key: string, code?: string) {
  clearNotice()
  message.value = key
  errorCode.value = code && /^\d{6}$/.test(code) ? code : ''
  emit('error')
}

function dispose() {
  attempt++
  clearNotice()
  if (widgetId) {
    try {
      window.turnstile?.remove(widgetId)
    } catch {
      // A failed iframe may already have removed itself.
    }
    widgetId = undefined
  }
  containerRef.value?.replaceChildren()
}

async function initialize() {
  dispose()
  if (!props.siteKey) return
  const current = attempt
  loading.value = true
  try {
    await loadScript()
    if (current !== attempt || !containerRef.value || !window.turnstile) return
    watchProgress()
    widgetId = window.turnstile.render(containerRef.value, {
      sitekey: props.siteKey,
      callback(token) {
        if (current !== attempt) return
        clearNotice()
        emit('verify', token)
      },
      'before-interactive-callback'() {
        if (current === attempt) clearNotice()
      },
      'expired-callback'() {
        if (current !== attempt) return
        watchProgress()
        emit('expire')
      },
      'timeout-callback'() {
        if (current === attempt) fail('auth.turnstileExpired')
      },
      'error-callback'(code) {
        if (current === attempt) fail(code === '200500' ? 'auth.turnstileFrameError' : 'auth.turnstileFailed', code)
        return true
      },
      theme: props.theme,
      size: props.size
    })
  } catch {
    if (current === attempt) fail(window.turnstile ? 'auth.turnstileFailed' : 'auth.turnstileScriptError')
  } finally {
    if (current === attempt) loading.value = false
  }
}

function reset() {
  if (window.turnstile && widgetId) {
    watchProgress()
    window.turnstile.reset(widgetId)
  }
}

defineExpose({ reset })
onBeforeUnmount(dispose)
watch(() => props.siteKey, (_key, previous) => {
  if (previous) emit('expire')
  void initialize()
}, { immediate: true, flush: 'post' })
</script>

<style scoped>
.turnstile-wrapper {
  width: 100%;
}

.turnstile-container {
  width: 100%;
  min-height: 65px;
}

.turnstile-container.has-notice:empty {
  min-height: 0;
}

/* Make the Turnstile iframe fill the container width */
.turnstile-container :deep(iframe) {
  width: 100% !important;
}
</style>
