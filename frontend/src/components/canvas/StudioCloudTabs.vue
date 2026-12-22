<template>
  <div v-if="cloud?.enabled.value" class="cloud-tabs" @click.stop>
    <StudioModeSwitch :active="activeTab" :indicators="cloud.indicators.value" @select="cloud.showStart" />
    <button type="button" :aria-label="t('canvas.tabPrompts')" :title="t('canvas.tabPrompts')" @click="activeTab = 'prompts'">
      <Icon name="book" size="sm" aria-hidden="true" /><span>{{ t('canvas.tabPrompts') }}</span>
    </button>
  </div>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { activeTab } from '@/composables/useInfiniteCanvas'
import Icon from '@/components/icons/Icon.vue'
import StudioModeSwitch from './StudioModeSwitch.vue'
import { useCloud } from './studioCloud'

const cloud = useCloud()
const { t } = useI18n()
</script>
