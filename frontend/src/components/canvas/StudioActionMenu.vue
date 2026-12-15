<template>
  <WorkbenchPopover class="studio-action-menu" :label="t('videoStudio.moreActions')" :width="210">
    <template #trigger><Icon name="more" size="sm" aria-hidden="true" /></template>
    <template #default="{ close }">
      <div class="action-list" @click="onAction($event, close)">
        <slot />
      </div>
    </template>
  </WorkbenchPopover>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import WorkbenchPopover from './WorkbenchPopover.vue'

const { t } = useI18n()
function onAction(event: MouseEvent, close: (returnFocus?: boolean) => void) {
  if ((event.target as Element).closest('button, a')) close(true)
}
</script>

<style scoped>
.studio-action-menu {
  --vs-border: var(--st-border);
  --vs-secondary: var(--st-text-soft);
  --vs-text: var(--st-text);
  --vs-focus: var(--st-focus);
  --vs-accent-border: var(--st-accent-border);
}
.studio-action-menu :deep(.wb-chip) { justify-content: center; width: 34px; height: 34px; padding: 0; background: transparent; border-radius: 8px; }
.studio-action-menu :deep(.wb-popover-body) { padding: 6px; }
.studio-action-menu :deep(.studio-sheet .wb-popover-body) { padding: 8px 12px max(12px, env(safe-area-inset-bottom)); }
.action-list { display: grid; gap: 2px; }
.action-list :deep(:is(button,a)) {
  display: flex;
  gap: 10px;
  width: 100%;
  min-height: 38px;
  align-items: center;
  padding: 6px 10px;
  border-radius: 7px;
  font-size: 13px;
  text-align: left;
}
.action-list :deep(:is(button,a):hover) { background: var(--st-panel-soft); }
.action-list :deep(button:disabled) { opacity: .5; }
.action-list :deep(.danger) { color: var(--st-danger); }
@media (max-width: 767px) {
  .studio-action-menu :deep(.wb-chip) { width: 36px; height: 36px; }
  .action-list :deep(:is(button,a)) { min-height: 44px; font-size: 14px; }
}
</style>
