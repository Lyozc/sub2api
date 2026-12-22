<template>
  <div v-if="mediaShowcase.enabled && (promptChips.length || cards.length)" class="pollo-showcase-wrap">
    <!-- 快捷示例提示词胶囊（移动端单行横向滑动） -->
    <div v-if="promptChips.length" class="pollo-chip-row">
      <button
        v-for="chip in promptChips"
        :key="chip.id"
        type="button"
        class="pollo-quick-chip"
        @click="emit('pick', chip.prompt)"
      >
        <Icon :name="chip.icon" size="xs" aria-hidden="true" />
        <span>{{ chip.label }}</span>
      </button>
    </div>

    <slot />
    <!-- 灵感风格示例卡片 -->
    <section v-if="cards.length" class="pollo-showcase-section" :aria-label="t('canvas.studioTitle')">
      <div class="pollo-cards-grid">
        <article
          v-for="card in cards"
          :key="card.id"
          class="pollo-feature-card"
          @click="emit('pick', card.prompt)"
          @pointerenter="onHover($event, card.id)"
          @pointerleave="onLeave($event, card.id)"
        >
          <div class="pollo-card-media">
            <video
              v-if="card.videoUrl && !failedVideoIds[card.id]"
              :ref="el => bindVideoRef(card.id, el as HTMLVideoElement | null)"
              class="pollo-card-video"
              :src="card.videoUrl"
              :poster="card.image"
              muted
              loop
              playsinline
              preload="none"
              aria-hidden="true"
              @error="onVideoError(card.id)"
            />
            <img v-else :src="card.image" width="480" height="270" loading="lazy" alt="" />
            <button
              v-if="card.videoUrl && !failedVideoIds[card.id]"
              type="button"
              class="pollo-video-badge"
              :aria-label="t(playing === card.id ? 'canvas.pollo.stopPreview' : 'canvas.pollo.playPreview', { title: card.title })"
              :title="t(playing === card.id ? 'canvas.pollo.stopPreview' : 'canvas.pollo.playPreview', { title: card.title })"
              @click.stop="togglePreview(card.id)"
            >
              <Icon :name="playing === card.id ? 'x' : 'play'" size="sm" />
            </button>
          </div>
          <div class="pollo-card-footer">
            <div class="pollo-card-meta">
              <span v-if="card.tag" class="pollo-card-tag">{{ card.tag }}</span>
              <button type="button" class="pollo-card-try" :aria-label="`${t('canvas.pollo.tryStyle')} · ${card.title}`" @click.stop="emit('pick', card.prompt)">
                {{ t('canvas.pollo.tryStyle') }} <Icon name="arrowRight" size="xs" />
              </button>
            </div>
            <strong>{{ card.title }}</strong>
            <p v-if="card.subtitle">{{ card.subtitle }}</p>
          </div>
        </article>
      </div>
    </section>
  </div>
  <slot v-else />
</template>

<script setup lang="ts">
import { computed, onDeactivated, onMounted, reactive, ref } from 'vue'
import dawnPreview from '@/assets/studio/dawn.webm'
import forestPreview from '@/assets/studio/forest.webm'
import auroraPreview from '@/assets/studio/aurora.webm'
import { useI18n } from 'vue-i18n'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import {
  studioMediaCover,
  buildBuiltinImageCards,
  buildBuiltinImageChips,
  buildBuiltinVideoCards,
  buildBuiltinVideoChips,
  ensureStudioShowcaseLoaded,
  isAllowedChipIcon,
  studioShowcaseConfig
} from '@/composables/useStudioShowcase'

const props = withDefaults(defineProps<{ kind?: 'image' | 'video' }>(), { kind: 'image' })
const emit = defineEmits<{ pick: [prompt: string] }>()
const { t } = useI18n()

const mediaShowcase = computed(() =>
  props.kind === 'video' ? studioShowcaseConfig.value.video : studioShowcaseConfig.value.image
)

interface ResolvedChip {
  id: string
  icon: IconName
  label: string
  prompt: string
}

interface ResolvedCard {
  id: string
  tag: string
  title: string
  subtitle: string
  prompt: string
  image: string
  videoUrl: string
}

const promptChips = computed<ResolvedChip[]>(() => {
  const source = mediaShowcase.value.use_custom_chips
    ? mediaShowcase.value.chips
    : (props.kind === 'video' ? buildBuiltinVideoChips(t) : buildBuiltinImageChips(t))
  return source
    .filter(chip => chip.label.trim() && chip.prompt.trim())
    .map(chip => ({
      id: chip.id,
      icon: isAllowedChipIcon(chip.icon) ? chip.icon : 'sparkles',
      label: chip.label,
      prompt: chip.prompt
    }))
})

const previewClips = [dawnPreview, forestPreview, auroraPreview]
const cards = computed<ResolvedCard[]>(() => {
  const source = mediaShowcase.value.use_custom_cards
    ? mediaShowcase.value.cards
    : (props.kind === 'video' ? buildBuiltinVideoCards(t) : buildBuiltinImageCards(t))
  return source
    .filter(card => card.title.trim() && card.prompt.trim())
    .map((card, idx) => ({
      id: card.id,
      tag: card.tag.trim(),
      title: card.title,
      subtitle: card.subtitle.trim(),
      prompt: card.prompt,
      image: (card.image_url || '').trim() || studioMediaCover(props.kind, idx),
      videoUrl: props.kind === 'video'
        ? (mediaShowcase.value.use_custom_cards ? (card.video_url || '').trim() : previewClips[idx])
        : ''
    }))
})

const videoRefs = new Map<string, HTMLVideoElement>()
const playing = ref('')
const failedVideoIds = reactive<Record<string, boolean>>({})

function bindVideoRef(id: string, el: HTMLVideoElement | null) {
  if (el) videoRefs.set(id, el)
  else videoRefs.delete(id)
}

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

function onHover(event: PointerEvent, id: string) {
  if (event.pointerType === 'mouse' && !prefersReducedMotion()) playPreviewVideo(id)
}
function onLeave(event: PointerEvent, id: string) {
  if (event.pointerType === 'mouse') pausePreviewVideo(id)
}
function togglePreview(id: string) {
  if (playing.value === id) pausePreviewVideo(id)
  else playPreviewVideo(id)
}
function playPreviewVideo(id: string) {
  const video = videoRefs.get(id)
  if (!video) return
  if (playing.value && playing.value !== id) pausePreviewVideo(playing.value)
  playing.value = id
  video.muted = true
  void video.play().catch(() => { if (playing.value === id) playing.value = '' })
}

function pausePreviewVideo(id: string) {
  if (playing.value === id) playing.value = ''
  const video = videoRefs.get(id)
  if (!video) return
  video.pause()
  try { video.currentTime = 0 } catch { /* Ignore seek before metadata loaded */ }
}

function onVideoError(id: string) {
  if (playing.value === id) playing.value = ''
  failedVideoIds[id] = true
}
onDeactivated(() => { if (playing.value) pausePreviewVideo(playing.value) })

onMounted(() => {
  void ensureStudioShowcaseLoaded()
})
</script>

<style scoped>
.pollo-showcase-wrap {
  display: flex;
  flex-direction: column;
  width: 100%;
  margin-top: 8px;
}

.pollo-chip-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  max-width: 980px;
  width: 100%;
  margin: 0 auto;
  padding: 0 16px;
}

.pollo-quick-chip {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 0 13px;
  border-radius: 999px;
  border: 1px solid var(--st-border);
  background: var(--st-panel);
  color: var(--st-text-soft);
  font-size: 12.5px;
  font-weight: 550;
  white-space: nowrap;
  cursor: pointer;
  transition: transform 0.16s ease, border-color 0.16s ease, color 0.16s ease, background 0.16s ease;
}

.pollo-quick-chip:hover {
  transform: translateY(-1px);
  border-color: var(--st-accent-border);
  color: var(--st-text);
  background: var(--st-accent-soft);
}

.pollo-quick-chip:focus-visible,
.pollo-feature-card:focus-visible {
  outline: 2px solid var(--st-focus);
  outline-offset: 2px;
}

.pollo-showcase-section {
  margin-top: clamp(14px, 2.2vh, 22px);
  width: 100%;
}

.pollo-cards-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  max-width: 1060px;
  margin: 0 auto;
  padding: 4px 20px;
}

.pollo-feature-card {
  appearance: none;
  display: flex;
  flex-direction: column;
  padding: 0;
  border-radius: 16px;
  overflow: hidden;
  border: 1px solid var(--st-border);
  background: var(--st-panel-solid);
  text-align: left;
  cursor: pointer;
  box-shadow: var(--st-shadow-sm);
  transition: transform 0.2s ease, border-color 0.2s ease, box-shadow 0.2s ease;
}

.pollo-feature-card:hover {
  transform: translateY(-2px);
  border-color: var(--st-accent-border);
  box-shadow: var(--st-shadow);
}

.pollo-card-media {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  overflow: hidden;
  background: var(--st-surface);
}

.pollo-card-media img,
.pollo-card-video {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform 0.18s ease;
}

.pollo-feature-card:hover .pollo-card-media img,
.pollo-feature-card:hover .pollo-card-video {
  transform: scale(1.035);
}

.pollo-video-badge {
  position: absolute;
  top: 8px;
  right: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 999px;
  background: rgba(15, 23, 42, 0.72);
  color: #ffffff;
  backdrop-filter: blur(4px);
  cursor: pointer;
}

.pollo-card-footer {
  padding: 12px 14px 13px;
  background: var(--st-panel-solid);
  display: flex;
  flex-direction: column;
  gap: 5px;
  width: 100%;
  flex: 1;
}

.pollo-card-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.pollo-card-tag {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid var(--st-border);
  background: var(--st-surface);
  color: var(--st-text-soft);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
}

.pollo-card-try {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 34px;
  font-size: 12px;
  font-weight: 650;
  color: var(--st-accent-text);
  white-space: nowrap;
  transition: transform 0.16s ease;
}

.pollo-feature-card:hover .pollo-card-try {
  transform: translateX(2px);
}

.pollo-card-footer strong {
  font-size: 14px;
  font-weight: 700;
  line-height: 1.35;
  color: var(--st-text);
}
@media (prefers-reduced-motion: reduce) {
  .pollo-feature-card:hover, .pollo-feature-card:hover :is(img,video,.pollo-card-try) { transform: none; }
}

.pollo-card-footer p {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: var(--st-text-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

@media (max-width: 900px) {
  .pollo-cards-grid {
    grid-template-columns: 1fr;
    max-width: 520px;
  }
}

@media (max-width: 639px) {
  .pollo-chip-row {
    flex-wrap: nowrap;
    justify-content: flex-start;
    overflow-x: auto;
    overscroll-behavior-x: contain;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
    gap: 7px;
    padding: 2px 12px;
  }
  .pollo-chip-row::-webkit-scrollbar {
    display: none;
  }
  .pollo-quick-chip {
    flex-shrink: 0;
    min-height: 32px;
    padding: 0 12px;
    font-size: 12px;
  }
  .pollo-cards-grid {
    padding: 4px 12px;
    gap: 12px;
  }
}
</style>
