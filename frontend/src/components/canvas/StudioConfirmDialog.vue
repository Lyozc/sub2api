<template>
  <Teleport to="body">
    <Transition
      enter-from-class="opacity-0"
      leave-to-class="opacity-0"
      enter-active-class="transition-opacity duration-150"
      leave-active-class="transition-opacity duration-120"
    >
      <div
        v-if="activeStudioConfirm"
        class="studio-shell studio-confirm-backdrop"
        :data-studio-theme="studioTheme"
        @click.self="resolveStudioConfirm(false)"
      >
        <div
          ref="dialogEl"
          class="studio-confirm-card"
          role="alertdialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="descId"
          tabindex="-1"
        >
          <header class="studio-confirm-head">
            <span
              class="studio-confirm-mark"
              :class="activeStudioConfirm.danger ? 'is-danger' : ''"
              aria-hidden="true"
            >
              <Icon :name="activeStudioConfirm.danger ? 'exclamationTriangle' : 'infoCircle'" size="sm" />
            </span>
            <h2 :id="titleId" class="studio-confirm-title">
              {{ activeStudioConfirm.title || t(activeStudioConfirm.danger ? 'canvas.confirmDangerTitle' : 'canvas.confirmTitle') }}
            </h2>
            <button
              type="button"
              class="studio-icon-btn"
              :aria-label="t('common.close')"
              :title="t('common.close')"
              @click="resolveStudioConfirm(false)"
            >
              <Icon name="x" size="sm" />
            </button>
          </header>

          <p :id="descId" class="studio-confirm-message">{{ activeStudioConfirm.message }}</p>

          <footer class="studio-confirm-foot">
            <button
              type="button"
              class="studio-btn studio-btn--ghost"
              data-testid="studio-confirm-cancel"
              @click="resolveStudioConfirm(false)"
            >
              {{ activeStudioConfirm.cancelText || t('common.cancel') }}
            </button>
            <button
              ref="confirmButton"
              type="button"
              class="studio-btn"
              :class="activeStudioConfirm.danger ? 'studio-confirm-danger-btn' : 'studio-btn--primary'"
              data-testid="studio-confirm-ok"
              @click="resolveStudioConfirm(true)"
            >
              {{ activeStudioConfirm.confirmText || t('common.confirm') }}
            </button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { activeStudioConfirm, resolveStudioConfirm, setStudioConfirmHostMounted } from '@/composables/useStudioConfirm'

const { t } = useI18n()
const titleId = useId()
const descId = useId()
const dialogEl = ref<HTMLElement>()
const confirmButton = ref<HTMLButtonElement>()
const isOpen = computed(() => Boolean(activeStudioConfirm.value))

useStudioDialog(dialogEl, () => resolveStudioConfirm(false), isOpen)

watch(isOpen, (open) => {
  if (open) {
    void nextTick(() => confirmButton.value?.focus())
  }
})

onMounted(() => { setStudioConfirmHostMounted(true) })
onUnmounted(() => { setStudioConfirmHostMounted(false) })
</script>

<style scoped>
.studio-confirm-backdrop {
  position: fixed;
  inset: 0;
  z-index: 320;
  display: grid;
  place-items: center;
  padding: 16px;
  background: rgba(2, 6, 23, 0.62);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
}

.studio-confirm-card {
  width: min(100%, 25.5rem);
  padding: 18px 20px 16px;
  border: 1px solid var(--st-border);
  border-radius: 18px;
  background: var(--st-dock-bg, var(--st-panel-solid));
  color: var(--st-text);
  box-shadow: var(--st-dock-shadow, var(--st-shadow-lg));
}

.studio-confirm-head {
  display: flex;
  align-items: center;
  gap: 10px;
}

.studio-confirm-mark {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 32px;
  height: 32px;
  border-radius: 10px;
  border: 1px solid var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
}

.studio-confirm-mark.is-danger {
  border-color: var(--st-danger-border);
  background: var(--st-danger-soft);
  color: var(--st-danger);
}

.studio-confirm-title {
  margin: 0;
  flex: 1;
  min-width: 0;
  font-size: 15px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--st-text);
}

.studio-confirm-message {
  margin: 12px 0 18px;
  font-size: 13.5px;
  line-height: 1.65;
  color: var(--st-text-soft);
  overflow-wrap: anywhere;
}

.studio-confirm-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.studio-confirm-danger-btn {
  border: 1px solid var(--st-danger-border);
  border-radius: 999px;
  padding-inline: 15px;
  background: var(--st-danger);
  color: #ffffff;
  font-weight: 650;
  transition: opacity 0.15s ease, transform 0.15s ease;
}

.studio-confirm-danger-btn:hover:enabled {
  opacity: 0.92;
  transform: translateY(-1px);
}
</style>
