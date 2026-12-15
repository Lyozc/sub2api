import { computed, onDeactivated, ref, watch, type Ref } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useStudioDialog } from '@/composables/useStudioDialog'

// A native modal escapes the composer stacking context without losing the studio theme.
export function useStudioSheet(open: Readonly<Ref<boolean>>, close: () => void) {
  const panel = ref<HTMLElement>()
  const desktop = useMediaQuery('(min-width: 768px)')
  const mobile = computed(() => !desktop.value)
  const modal = computed(() => mobile.value && open.value)
  useStudioDialog(panel, close, modal)
  watch([modal, panel], ([visible, el]) => {
    if (!(el instanceof HTMLDialogElement)) return
    if (visible && !el.open) el.showModal()
    if (!visible && el.open) el.close()
  }, { flush: 'post' })
  onDeactivated(() => { if (open.value) close() })
  return { mobile, panel }
}
