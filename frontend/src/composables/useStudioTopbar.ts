import { reactive, ref } from 'vue'
import type { StudioMode } from '@/components/canvas/studioSections'

export interface StudioTopbarBinding {
  historyOpen: () => boolean
  historyCount?: () => number
  toggleHistory: () => void
  newCreation: () => void
  newDisabled?: () => boolean
}

export const studioHomeRequest = ref(0)

export const studioTopbarBindings = reactive<Partial<Record<StudioMode, StudioTopbarBinding>>>({})

export const studioModeDoneFlags = reactive<Record<StudioMode, boolean>>({
  conversation: false,
  chat: false,
  video: false
})

export const studioChannelHealth = ref<'loading' | 'ok' | 'warn'>('loading')

export function registerStudioTopbar(mode: StudioMode, binding: StudioTopbarBinding) {
  studioTopbarBindings[mode] = binding
  return () => {
    if (studioTopbarBindings[mode] === binding) {
      delete studioTopbarBindings[mode]
    }
  }
}

export function markStudioModeDone(mode: StudioMode, activeMode: string) {
  if (activeMode !== mode) {
    studioModeDoneFlags[mode] = true
  }
}

export function clearStudioModeDone(mode: string) {
  if (mode === 'conversation' || mode === 'chat' || mode === 'video') {
    studioModeDoneFlags[mode] = false
  }
}
