import { computed, inject, onMounted, onScopeDispose, provide, ref, watch, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { activeTab } from '@/composables/useInfiniteCanvas'
import { castFiles, characters, loadCast } from '@/components/home/welcomeCast'
import type { StudioModeIndicator } from './StudioModeSwitch.vue'
import type { StudioMode } from './studioSections'

type Indicators = Partial<Record<StudioMode, StudioModeIndicator>>
const key: InjectionKey<ReturnType<typeof provideCloud>> = Symbol('studio-cloud')

export const studioCharacterIcons = ['claude', 'astra', 'gemini', 'deepseek'].map(name => castFiles['./cast/icon-' + name + '.webp'])

export function provideCloud(standalone: ComputedRef<boolean>, indicators: ComputedRef<Indicators>, landing: StudioMode | null) {
  const enabled = computed(() => !standalone.value)
  const hasCast = ref(Boolean(castFiles['./cast/layers.json']))
  const selected = ref(0)
  // Pick once per studio entry. All three modes share the same selection.
  function randomizeCharacter() {
    if (enabled.value && hasCast.value) selected.value = Math.floor(Math.random() * characters.length)
  }
  randomizeCharacter()
  const greeting = ref(0)
  const preference = window.matchMedia('(prefers-reduced-motion: reduce)')
  const paused = ref(preference.matches)
  const sync = () => { paused.value = preference.matches }
  preference.addEventListener?.('change', sync)
  const controller = new AbortController()
  let loaded: ReturnType<typeof loadCast> | undefined
  // Share decoded textures across the three cached tabs, but keep motion state private.
  async function actors() {
    loaded ??= loadCast(controller.signal).catch(error => {
      if (!controller.signal.aborted) hasCast.value = false
      loaded = undefined
      throw error
    })
    const textures = await loaded
    return textures.map(actor => ({ ...actor }))
  }
  function greet() {
    paused.value = false
    greeting.value++
  }
  function choose(index: number) {
    if (selected.value === index) greet()
    else selected.value = index
  }
  onScopeDispose(() => {
    controller.abort()
    preference.removeEventListener?.('change', sync)
  })
  const pendingStart = ref(landing)
  function showStart(mode: StudioMode) {
    pendingStart.value = mode
    activeTab.value = mode
  }
  const state = { enabled, hasCast, pendingStart, showStart, selected, randomizeCharacter, paused, actors, choose, greeting, greet, indicators }
  provide(key, state)
  return state
}

export function useCloud() {
  return inject(key, null)
}

// A start request can precede the async tab mount or target an already cached tab.
// Consume it only once so history selections and incoming prompts stay untouched.
export function useCloudStart(mode: StudioMode, ready: Ref<boolean>, open: () => void) {
  const cloud = useCloud()
  if (!cloud) return
  onMounted(() => {
    watch([cloud.pendingStart, activeTab, ready], ([request, active, loaded]) => {
      if (request !== mode) return
      if (active !== mode || !cloud.enabled.value) {
        cloud.pendingStart.value = null
        return
      }
      if (!loaded) return
      cloud.pendingStart.value = null
      open()
    }, { immediate: true })
  })
}
