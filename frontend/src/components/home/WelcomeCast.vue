<template>
  <template v-if="poster">
    <img
      ref="sky"
      class="welcome-sky"
      :src="castFiles[dark ? './cast/sky0.webp' : './cast/sky1.webp']"
      alt=""
    />
    <div class="cast-heading">
      <h1>{{ name }}</h1>
    </div>
    <div class="welcome-cast">
      <canvas ref="canvas" :class="{ ready }" aria-hidden="true" />
      <picture v-if="!ready">
        <source media="(max-width:680px),(max-aspect-ratio:4/5)" :srcset="castFiles['./cast/phone.webp']" />
        <source media="(max-width:1000px)" :srcset="castFiles['./cast/mid.webp']" />
        <img class="poster" :src="poster" alt="" fetchpriority="high" />
      </picture>
      <div ref="roles" class="cast-roles" v-show="ready">
        <button
          v-for="(character, i) in characters"
          :key="character"
          type="button"
          :aria-label="t(photo ? 'home.hero.greet' : 'home.hero.swap', { name: character })"
          :title="t(photo ? 'home.hero.greet' : 'home.hero.swap', { name: character })"
          @click="player?.swap(i)"
        >
          <span>{{ character }}</span>
        </button>
      </div>
    </div>
  </template>
  <template v-else>
    <div class="welcome-sky fallback-sky" :style="{ backgroundImage: studioSky(dark) }" />
    <div class="cast-heading"><h1>{{ name }}</h1></div>
    <div class="welcome-cast fallback-cast">
      <img src="@/assets/studio/cloud-plane.svg" alt="" />
    </div>
  </template>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { studioSky } from './studioSky'
import { animateCast, castFiles, characters, loadCast, type WelcomeFocus } from './welcomeCast'

const props = defineProps<{
  name: string
  dark: boolean
  focus: WelcomeFocus
  mode: string
  photo: boolean
}>()
const { t } = useI18n()
const poster = castFiles['./cast/poster.webp']
const canvas = ref<HTMLCanvasElement>()
const roles = ref<HTMLElement>()
const sky = ref<HTMLImageElement>()
const ready = ref(false)
const preference = window.matchMedia('(prefers-reduced-motion: reduce)')
const paused = ref(preference.matches)
const controller = new AbortController()
let player: ReturnType<typeof animateCast> | undefined

async function start() {
  const access = canvas.value?.closest('.proof-home-grid')?.querySelector<HTMLElement>('.proof-home-access')
  if (!access || !poster || typeof ResizeObserver === 'undefined') return
  try {
    const actors = await loadCast(controller.signal)
    if (controller.signal.aborted || !canvas.value || !roles.value) return
    player = animateCast(
      canvas.value,
      actors,
      props.focus,
      Array.from(roles.value.querySelectorAll('button')),
      access,
    )
    player.pause(paused.value)
    ready.value = true
  } catch {
    // The static composition remains available when the animation cannot load.
    ready.value = false
  }
}
function setPaused(value: boolean) {
  paused.value = value
  player?.pause(value)
}
function replay() {
  setPaused(false)
  player?.replay()
}
function syncPreference() {
  setPaused(preference.matches)
}
async function download() {
  const scene = canvas.value
  const background = sky.value
  if (!scene || !background || !props.photo) return false
  await background.decode()
  if (!props.photo || controller.signal.aborted) return false
  player?.finishPhoto()
  // Compose only the two artwork layers, never the form or DOM.
  const image = document.createElement('canvas')
  image.width = scene.width
  image.height = scene.height
  const ctx = image.getContext('2d')
  if (!ctx) return false
  ctx.drawImage(background, 0, 0, image.width, image.height)
  ctx.drawImage(scene, 0, 0)
  ctx.textAlign = 'center'
  ctx.textBaseline = 'middle'
  ctx.font =
    'bold italic ' + Math.round(Math.min(image.width * 0.1, image.height * 0.09)) + 'px Georgia,serif'
  ctx.shadowColor = '#26143b'
  ctx.shadowBlur = 8
  ctx.fillStyle = 'white'
  ctx.fillText(props.name, image.width / 2, image.height / 2, image.width * 0.32)
  const blob = await new Promise<Blob | null>((resolve) => image.toBlob(resolve))
  if (!blob) return false
  const link = document.createElement('a')
  link.download = props.name + '.png'
  link.href = URL.createObjectURL(blob)
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 30000)
  return true
}
defineExpose({ ready, paused, setPaused, replay, download })
watch(
  () => props.focus,
  (focus) => player?.setFocus(focus),
)
watch(
  () => props.mode,
  () => player?.react(),
)
watch(
  () => props.photo,
  (value) => player?.setPhoto(value),
  { flush: 'post' },
)
onMounted(() => {
  preference.addEventListener?.('change', syncPreference)
  void start()
})
onBeforeUnmount(() => {
  controller.abort()
  player?.dispose()
  preference.removeEventListener?.('change', syncPreference)
})
</script>

<style scoped>
.welcome-cast,
.welcome-sky,
canvas,
.poster {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.welcome-sky {
  z-index: -2;
}
.welcome-cast {
  z-index: -1;
  overflow: hidden;
}
canvas:not(.ready) {
  visibility: hidden;
}
.cast-heading {
  text-align: center;
  color: white;
  text-shadow: 0 2px 7px #38235aaa;
  pointer-events: none;
  max-width: 94%;
}
.cast-heading h1 {
  font:
    italic bold 66px/1 Georgia,
    serif;
  letter-spacing: 0;
  padding: 0 0.2em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cast-roles button {
  position: absolute;
  pointer-events: auto;
  transform: translate(-50%, -50%);
  border-radius: 45%;
  touch-action: manipulation;
}
.cast-roles span {
  position: absolute;
  top: 3%;
  left: 50%;
  transform: translateX(-50%);
  opacity: 0;
  background: #131830cc;
  color: white;
  font-size: 13px;
  font-weight: 600;
  padding: 4px 12px;
  border-radius: 5px;
}
.cast-roles button:focus-visible span {
  opacity: 1;
}
@media (max-height: 810px), (max-width: 1080px) {
  .cast-heading h1 {
    font-size: 51px;
  }
}
@media (max-width: 680px), (max-aspect-ratio: 4/5) {
  .welcome-sky {
    object-fit: cover;
  }
  .welcome-cast {
    position: relative;
    max-width: 610px;
    height: auto;
    aspect-ratio: 1.23;
    mask-image: linear-gradient(black 82%, transparent 100%);
  }
  .cast-heading {
    position: absolute;
    top: 0;
  }
  .cast-heading h1 {
    font-size: 37px;
  }
}
.orbit-photo .welcome-cast {
  position: absolute;
  max-width: none;
  height: 100%;
  aspect-ratio: auto;
  mask: none;
}
.orbit-photo .welcome-sky {
  object-fit: fill;
}
.orbit-photo .cast-heading {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  max-width: 32%;
}
.fallback-sky {
  background-size: cover;
  background-position: center;
}
.fallback-cast img {
  position: absolute;
  width: min(26vw, 440px);
  top: 18%;
  right: 6%;
}
@media (max-width: 680px), (max-aspect-ratio: 4/5) {
  .fallback-cast { aspect-ratio: 1.65; }
  .fallback-cast img { width: 46%; top: 10%; right: 27%; }
}
</style>
