import { ref } from 'vue'

export interface StudioConfirmOptions {
  title?: string
  message: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}

export interface ActiveStudioConfirm extends StudioConfirmOptions {
  resolve: (accepted: boolean) => void
}

export const activeStudioConfirm = ref<ActiveStudioConfirm | null>(null)
const hostMounted = ref(false)

export function setStudioConfirmHostMounted(mounted: boolean) {
  hostMounted.value = mounted
  if (!mounted && activeStudioConfirm.value) {
    const pending = activeStudioConfirm.value
    activeStudioConfirm.value = null
    pending.resolve(false)
  }
}

export function resolveStudioConfirm(accepted: boolean) {
  const pending = activeStudioConfirm.value
  if (!pending) return
  activeStudioConfirm.value = null
  pending.resolve(accepted)
}

export function confirmStudio(options: StudioConfirmOptions | string): Promise<boolean> {
  const normalized: StudioConfirmOptions = typeof options === 'string' ? { message: options } : options
  if (!hostMounted.value) {
    if (typeof window !== 'undefined' && typeof window.confirm === 'function') {
      return Promise.resolve(window.confirm(normalized.message))
    }
    return Promise.resolve(false)
  }
  if (activeStudioConfirm.value) {
    activeStudioConfirm.value.resolve(false)
    activeStudioConfirm.value = null
  }
  return new Promise<boolean>((resolve) => {
    activeStudioConfirm.value = {
      ...normalized,
      resolve
    }
  })
}
