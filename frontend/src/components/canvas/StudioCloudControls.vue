<template>
  <div v-if="cloud?.enabled.value && cloud.hasCast.value" class="cloud-controls" role="group" :aria-label="t('canvas.studioTitle')">
    <button
      v-for="(name, index) in characters" :key="name" type="button"
      :aria-label="t('studioAgentHome.selectCharacter', { name })" :title="name"
      :aria-pressed="cloud.selected.value === index" @click="cloud.choose(index)"
    >
      <img v-if="icons[index]" :src="icons[index]" alt="" />
      <span v-else>{{ name[0] }}</span>
    </button>
    <button type="button" class="cloud-pause" :title="pauseLabel" :aria-label="pauseLabel" @click="cloud.paused.value = !cloud.paused.value">
      <Icon v-if="cloud.paused.value" name="play" size="sm" aria-hidden="true" />
      <span v-else aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { castFiles, characters } from '@/components/home/welcomeCast'
import { useCloud } from './studioCloud'

const cloud = useCloud()
const { t } = useI18n()
const pauseLabel = computed(() => t(cloud?.paused.value ? 'home.hero.play' : 'home.hero.pause'))
const icons = ['claude', 'astra', 'gemini', 'deepseek'].map(name => castFiles['./cast/icon-' + name + '.webp'])
</script>
