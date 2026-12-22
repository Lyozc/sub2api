<template>
  <StudioCloudHero v-if="cloud?.enabled.value" />
  <div v-else class="pollo-hero-header">
    <span v-if="mascot" class="pollo-hero-mascot" aria-hidden="true">
      <img :src="logo || '/logo.svg'" alt="" width="56" height="56" />
    </span>
    <span v-else-if="icon" class="pollo-hero-icon" aria-hidden="true">
      <Icon :name="icon" size="md" />
    </span>
    <h2 class="pollo-hero-title">{{ title || t('canvas.pollo.heroTitle') }}</h2>
    <p v-if="subtitle" class="pollo-hero-subtitle">{{ subtitle }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StudioCloudHero from './StudioCloudHero.vue'
import { useCloud } from './studioCloud'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { sanitizeUrl } from '@/utils/url'

defineProps<{
  title?: string
  subtitle?: string
  /** 在标题上方显示站点头像（聊天对话首页用）。 */
  mascot?: boolean
  /** 在标题上方显示统一模式徽标（生图 / 视频首页用）。 */
  icon?: 'sparkles' | 'play' | 'chat'
}>()

const cloud = useCloud()
const { t } = useI18n()
const appStore = useAppStore()
const logo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
</script>

<style scoped>
.pollo-hero-header {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: clamp(16px, 3.8vh, 40px) 16px 14px;
  text-align: center;
}

.pollo-hero-mascot {
  display: grid;
  width: 56px;
  height: 56px;
  place-items: center;
  overflow: hidden;
  border-radius: 50%;
  background: #ffffff;
  box-shadow: 0 0 0 1px var(--st-border), var(--st-shadow-sm);
}

.pollo-hero-mascot img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.pollo-hero-icon {
  display: grid;
  width: 48px;
  height: 48px;
  place-items: center;
  border-radius: 14px;
  border: 1px solid var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  box-shadow: var(--st-shadow-sm);
}

.pollo-hero-title {
  margin: 0;
  font-size: 30px;
  font-weight: 720;
  letter-spacing: 0;
  line-height: 1.25;
  color: var(--st-text);
}

.pollo-hero-subtitle {
  max-width: 36rem;
  margin: 0;
  color: var(--st-text-soft);
  font-size: 13.5px;
  line-height: 1.6;
}

@media (max-width: 639px) {
  .pollo-hero-title { font-size: 22px; }
  .pollo-hero-subtitle { font-size: 13px; text-wrap: balance; }
  .pollo-hero-header {
    gap: 6px;
    padding: 14px 12px 10px;
  }
  .pollo-hero-mascot {
    width: 48px;
    height: 48px;
  }
  .pollo-hero-icon {
    width: 42px;
    height: 42px;
    border-radius: 12px;
  }
}
</style>
