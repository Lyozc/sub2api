<template>
  <Teleport to="body">
    <div
      v-if="activeTemplateFill"
      class="stf-backdrop studio-theme-root"
      :class="studioTheme === 'dark' ? 'dark' : ''"
      role="presentation"
      @click.self="cancelPromptTemplateFill"
    >
      <form
        ref="dialogEl"
        class="stf-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="activeTemplateFill.title || t('canvas.templateFillTitle')"
        tabindex="-1"
        data-testid="template-fill-dialog"
        @submit.prevent="onSubmit"
      >
        <header class="stf-head">
          <div class="stf-title-wrap">
            <h2>
              <Icon name="lightbulb" size="sm" aria-hidden="true" />
              <span>{{ activeTemplateFill.title || t('canvas.templateFillTitle') }}</span>
            </h2>
            <p>{{ t('canvas.templateFillSubtitle') }}</p>
          </div>
          <button
            type="button"
            class="stf-close"
            :aria-label="t('common.close')"
            :title="t('common.close')"
            @click="cancelPromptTemplateFill"
          >
            <Icon name="x" size="sm" />
          </button>
        </header>

        <div class="stf-body">
          <div class="stf-fields">
            <label
              v-for="varName in activeTemplateFill.variables"
              :key="varName"
              class="stf-field"
            >
              <span>{{ varName }}</span>
              <input
                v-model="values[varName]"
                type="text"
                :placeholder="t('canvas.templateFillPlaceholder', { name: varName })"
                :data-testid="`template-var-${varName}`"
              />
            </label>
          </div>

          <div class="stf-preview">
            <span class="stf-preview-label">{{ t('canvas.templateFillPreview') }}</span>
            <p class="stf-preview-text">{{ previewText }}</p>
          </div>
        </div>

        <footer class="stf-foot">
          <button type="button" class="stf-btn" @click="cancelPromptTemplateFill">
            {{ t('common.cancel') }}
          </button>
          <button type="submit" class="stf-btn primary" data-testid="template-fill-apply">
            <Icon name="check" size="xs" aria-hidden="true" />
            <span>{{ t('canvas.templateFillApply') }}</span>
          </button>
        </footer>
      </form>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { useStudioDialog } from '@/composables/useStudioDialog'
import {
  activeTemplateFill,
  cancelPromptTemplateFill,
  renderPromptTemplate,
  submitPromptTemplateFill
} from '@/composables/studioPromptTemplates'

const { t } = useI18n()
const dialogEl = ref<HTMLElement>()
const values = reactive<Record<string, string>>({})
const isOpen = computed(() => Boolean(activeTemplateFill.value))

useStudioDialog(dialogEl, cancelPromptTemplateFill, isOpen)

watch(activeTemplateFill, (pending) => {
  for (const key of Object.keys(values)) delete values[key]
  if (pending) {
    for (const v of pending.variables) values[v] = ''
  }
})

const previewText = computed(() =>
  activeTemplateFill.value ? renderPromptTemplate(activeTemplateFill.value.template, values) : ''
)

function onSubmit() {
  submitPromptTemplateFill({ ...values })
}
</script>

<style scoped>
.stf-backdrop {
  position: fixed;
  inset: 0;
  z-index: 960;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(6, 9, 16, 0.65);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
  --stf-bg: #ffffff;
  --stf-surface: #f4f6f9;
  --stf-border: #e2e8f0;
  --stf-text: #0f172a;
  --stf-soft: #475569;
  --stf-muted: #64748b;
  --stf-accent: #6d28d9;
  --stf-accent-on: #ffffff;
  --stf-accent-soft: rgba(109, 40, 217, 0.1);
  --stf-accent-border: rgba(109, 40, 217, 0.36);
}
.stf-backdrop.dark {
  --stf-bg: #131823;
  --stf-surface: #1b2232;
  --stf-border: #2a354a;
  --stf-text: #f1f5f9;
  --stf-soft: #cbd5e1;
  --stf-muted: #94a3b8;
  --stf-accent: #a78bfa;
  --stf-accent-on: #120a24;
  --stf-accent-soft: rgba(167, 139, 250, 0.16);
  --stf-accent-border: rgba(167, 139, 250, 0.44);
}
.stf-dialog {
  width: min(540px, 100%);
  max-height: min(86vh, 660px);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: 18px;
  border: 1px solid var(--stf-border);
  background: var(--stf-bg);
  color: var(--stf-text);
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.38);
}
.stf-dialog:focus {
  outline: none;
}
.stf-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 18px 12px;
  border-bottom: 1px solid var(--stf-border);
}
.stf-title-wrap h2 {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  margin: 0;
  font-size: 15.5px;
  font-weight: 680;
}
.stf-title-wrap p {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--stf-muted);
}
.stf-close {
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  border: 1px solid var(--stf-border);
  background: var(--stf-surface);
  color: var(--stf-soft);
  cursor: pointer;
}
.stf-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.stf-fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.stf-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.stf-field span {
  font-size: 12px;
  font-weight: 600;
  color: var(--stf-soft);
}
.stf-field input {
  width: 100%;
  height: 38px;
  padding: 0 12px;
  border-radius: 10px;
  border: 1px solid var(--stf-border);
  background: var(--stf-surface);
  color: var(--stf-text);
  font-size: 13px;
}
.stf-field input:focus {
  outline: none;
  border-color: var(--stf-accent-border);
  box-shadow: 0 0 0 2px var(--stf-accent-soft);
}
.stf-preview {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 11px 13px;
  border-radius: 12px;
  border: 1px solid var(--stf-border);
  background: var(--stf-surface);
}
.stf-preview-label {
  font-size: 11px;
  font-weight: 650;
  color: var(--stf-muted);
}
.stf-preview-text {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--stf-text);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.stf-foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 18px;
  border-top: 1px solid var(--stf-border);
}
.stf-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-height: 34px;
  padding: 0 14px;
  border-radius: 9px;
  border: 1px solid var(--stf-border);
  background: var(--stf-surface);
  color: var(--stf-text);
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}
.stf-btn.primary {
  border-color: transparent;
  background: var(--stf-accent);
  color: var(--stf-accent-on);
}
.stf-dialog button:focus-visible {
  outline: 2px solid var(--stf-accent);
  outline-offset: 2px;
}
</style>
