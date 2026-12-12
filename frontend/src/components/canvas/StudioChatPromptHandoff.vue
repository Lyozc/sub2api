<template>
  <Teleport to="body">
    <div class="studio-shell studio-overlay" :data-studio-theme="studioTheme" @click.self="emit('close')">
      <form ref="dialog" class="studio-dialog" role="dialog" aria-modal="true" :aria-labelledby="titleId" tabindex="-1" @submit.prevent="apply">
        <header class="studio-dialog-head">
          <h2 :id="titleId" class="studio-heading">{{ t(actionKey) }}</h2>
          <button type="button" class="studio-icon-btn" :aria-label="t('common.close')" @click="emit('close')">
            <Icon name="x" size="sm" aria-hidden="true" />
          </button>
        </header>
        <div class="studio-dialog-body">
          <div v-if="options.length > 1" class="studio-label">
            <span>{{ t(destination === 'video' ? 'studioChatRoles.handoff.chooseShot' : 'studioChatRoles.handoff.chooseConcept') }}</span>
            <ChatDrawToolbarSelect
              testid="handoff-choice"
              :menu-min-width="220"
              :model-value="choice"
              :options="choiceOptions"
              :label="t(destination === 'video' ? 'studioChatRoles.handoff.chooseShot' : 'studioChatRoles.handoff.chooseConcept')"
              @change="onChoiceChange"
            />
          </div>
          <label class="studio-label">
            {{ t('studioChatRoles.handoff.editPrompt') }}
            <textarea
              v-model="draft" rows="8" class="studio-textarea" tabindex="0"
              :aria-invalid="tooLong || undefined" :aria-describedby="tooLong ? limitId : undefined"
            ></textarea>
          </label>
          <p v-if="tooLong" :id="limitId" class="studio-alert">
            {{ t('studioChatRoles.handoff.limit', { max: STUDIO_MEDIA_PROMPT_LIMIT }) }}
          </p>
          <p v-if="failed" class="studio-alert" role="alert">{{ t('common.error') }}</p>
        </div>
        <footer class="studio-dialog-foot">
          <button type="button" class="studio-btn studio-btn--ghost" @click="emit('close')">{{ t('common.cancel') }}</button>
          <button type="submit" class="studio-btn studio-btn--primary" :disabled="!draft.trim() || tooLong || busy">
            {{ t(destination === 'video' ? 'studioChatRoles.handoff.videoDraft' : 'studioChatRoles.handoff.imageDraft') }}
          </button>
        </footer>
      </form>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ChatDrawToolbarSelect from './chatdraw/ChatDrawToolbarSelect.vue'
import type { ToolbarOption, ToolbarValue } from './chatdraw/format'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { STUDIO_MEDIA_PROMPT_LIMIT, useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'

const props = defineProps<{
  destination: 'image' | 'video'
  content: string
  prompts: string[]
  selection: string
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { fillPrompt } = useStudioPromptHandoff()
const dialog = ref<HTMLElement>()
useStudioDialog(dialog, () => emit('close'))

const titleId = useId()
const limitId = useId()
const actionKey = computed(() => props.destination === 'video' ? 'studioChatRoles.handoff.useVideo' : 'studioChatRoles.handoff.useImage')
const options = computed(() => {
  const key = props.destination === 'video' ? 'studioChatRoles.handoff.shot' : 'studioChatRoles.handoff.concept'
  return [
    ...(props.selection ? [{ id: 'selection', label: t('studioChatRoles.handoff.selection'), text: props.selection }] : []),
    ...props.prompts.map((text, index) => ({ id: String(index), label: t(key, { n: index + 1 }), text })),
    { id: 'all', label: t('studioChatRoles.handoff.allText'), text: props.content }
  ]
})
const choice = ref(options.value[0].id)
const choiceOptions = computed<ToolbarOption[]>(() => options.value.map(option => ({ value: option.id, label: option.label })))
function onChoiceChange(value: ToolbarValue) {
  if (typeof value === 'string') choice.value = value
}
const edits = ref<Record<string, string>>({})
const draft = computed({
  get: () => edits.value[choice.value] ?? options.value.find(option => option.id === choice.value)?.text ?? '',
  set: value => { edits.value[choice.value] = value }
})
const tooLong = computed(() => draft.value.trim().length > STUDIO_MEDIA_PROMPT_LIMIT)
const busy = ref(false)
const failed = ref(false)
async function apply() {
  const prompt = draft.value.trim()
  if (!prompt || tooLong.value || busy.value) return
  busy.value = true
  failed.value = false
  try {
    if (await fillPrompt(props.destination, prompt)) emit('close')
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>
