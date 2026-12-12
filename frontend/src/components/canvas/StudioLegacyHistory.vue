<template>
  <div v-if="available" class="mb-2.5 rounded-xl border border-[var(--st-warn-border)] bg-[var(--st-warn-soft)] p-2.5 text-xs">
    <p class="mb-1 text-[var(--st-warn)]">{{ t('canvas.legacyHistoryNotice') }}</p>
    <button type="button" :disabled="importing" class="font-semibold text-[var(--st-accent-text)] underline-offset-2 hover:underline disabled:opacity-50" @click="recover">
      {{ t(importing ? 'canvas.legacyHistoryImporting' : 'canvas.legacyHistoryImport') }}
    </button>
    <p v-if="error" role="alert" class="mt-1 text-[var(--st-danger)]">{{ error }}</p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { hasLegacyStudioHistory, importLegacyStudioHistory, type StudioKind } from '@/composables/studioHistory'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { sessionOwnerKey } from '@/composables/studioSession'

const props = defineProps<{ kind: StudioKind }>()
const emit = defineEmits<{ imported: [] }>()
const { t } = useI18n()
const available = ref(false)
const importing = ref(false)
const error = ref('')
let epoch = 0

function snapshot() {
  const owner = sessionOwnerKey()
  const currentEpoch = epoch
  return { owner, isCurrent: () => epoch === currentEpoch && sessionOwnerKey() === owner }
}

async function probe() {
  const session = snapshot()
  try {
    const found = await hasLegacyStudioHistory(props.kind, session.owner)
    if (session.isCurrent()) available.value = found
  } catch {
    // Recovery remains available to retry if storage access temporarily fails.
    if (session.isCurrent()) available.value = true
  }
}

async function recover() {
  if (importing.value) return
  const session = snapshot()
  if (!(await confirmStudio({ message: t('canvas.legacyHistoryConfirm') })) || !session.isCurrent()) return
  importing.value = true
  error.value = ''
  try {
    await importLegacyStudioHistory(props.kind, session.owner, session.isCurrent)
    if (!session.isCurrent()) return
    available.value = false
    emit('imported')
  } catch {
    if (session.isCurrent()) error.value = t('canvas.legacyHistoryFailed')
  } finally {
    if (session.isCurrent()) importing.value = false
  }
}

function reset() {
  epoch++
  available.value = false
  importing.value = false
  error.value = ''
}

onMounted(() => {
  window.addEventListener('studio-session-ended', reset)
  void probe()
})
onUnmounted(() => {
  reset()
  window.removeEventListener('studio-session-ended', reset)
})
</script>
