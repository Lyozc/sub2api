<template>
  <div class="cloud-hero">
    <div class="cloud-greeting">
      <p><Icon name="sparkles" size="sm" aria-hidden="true" /><span>{{ t('studioAgentHome.greeting', { name }) }}</span></p>
      <h1><span v-for="line in t('studioAgentHome.question').split('\n')" :key="line">{{ line }}</span></h1>
    </div>
    <div class="cloud-art">
      <svg class="cloud-orbit" viewBox="0 0 520 420" aria-hidden="true" fill="none">
        <g stroke="#ffffff73">
          <circle cx="267" cy="222" r="209" />
          <circle cx="267" cy="222" r="191" stroke-dasharray="1 7" />
          <ellipse cx="267" cy="232" rx="260" ry="115" transform="rotate(-29 267 232)" />
        </g>
        <path fill="#fff7d8" d="M117 61q0 14 13 14-13 0-13 14 0-14-13-14 13 0 13-14M422 70q0 9 9 9-9 0-9 9 0-9-9-9 9 0 9-9M74 203q0 11 10 11-10 0-10 11 0-11-10-11 10 0 10-11M467 263q0 14 12 14-12 0-12 14 0-14-12-14 12 0 12-14"/>
      </svg>
      <div v-if="cloud.hasCast.value" class="cloud-portrait">
        <img v-if="!ready" :src="poster" :class="{ 'cloud-preview-icon': cloud.selected.value !== 0 }" alt="" />
        <canvas ref="canvas" aria-hidden="true" />
        <button v-if="ready" type="button" :aria-label="label" :title="label" @mousedown.prevent @click="cloud.greet" />
      </div>
      <img v-else class="cloud-plane" src="@/assets/studio/cloud-plane.svg" alt="" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { animateCast, castFiles, characters } from '@/components/home/welcomeCast'
import { useAuthStore } from '@/stores/auth'
import Icon from '@/components/icons/Icon.vue'
import { studioCharacterIcons, useCloud } from './studioCloud'

const { t } = useI18n()
const auth = useAuthStore()
const name = computed(() => auth.user?.username || auth.user?.email?.split('@')[0] || t('nav.profile'))
const cloud = useCloud()!
// The pack only includes a full-size loading poster for Claude.
const poster = computed(() => cloud.selected.value === 0
  ? castFiles['./cast/studio-poster.webp']
  : studioCharacterIcons[cloud.selected.value])
const label = computed(() => t('home.hero.greet', { name: characters[cloud.selected.value] }))
const canvas = ref<HTMLCanvasElement>()
const ready = ref(false)
let player: ReturnType<typeof animateCast> | undefined
let host: HTMLElement | null = null
let mounted = false
let generation = 0
function focus(event: Event) {
  if (event.target instanceof HTMLTextAreaElement) {
    player?.setFocus(event.type === 'focusout' ? null : 'prompt')
  }
}
async function start() {
  if (!cloud.hasCast.value || mounted || !canvas.value || typeof ResizeObserver === 'undefined') return
  host = canvas.value.closest('.is-pollo-hero, .wb-main')
  if (!host) return
  mounted = true
  const token = ++generation
  try {
    const actors = await cloud.actors()
    if (token !== generation || !canvas.value || !host) return
    player = animateCast(canvas.value, actors, null, [], host, cloud.selected.value)
    player.pause(cloud.paused.value)
    for (const type of ['focusin', 'focusout', 'input']) host.addEventListener(type, focus)
    ready.value = true
  } catch {
    if (token === generation) cloud.hasCast.value = false
  }
}
function stop() {
  mounted = false
  ready.value = false
  generation++
  player?.dispose()
  player = undefined
  for (const type of ['focusin', 'focusout', 'input']) host?.removeEventListener(type, focus)
  host = null
}
watch(cloud.selected, index => player?.selectPortrait(index))
watch(cloud.paused, value => player?.pause(value))
watch(cloud.greeting, () => player?.react(cloud.selected.value))
onMounted(start)
onActivated(start)
onDeactivated(stop)
onBeforeUnmount(stop)
</script>
