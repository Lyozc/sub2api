<template>
  <Teleport to="body">
    <div
      v-if="open && src"
      class="studio-shell ref-editor-backdrop"
      :data-studio-theme="studioTheme"
      @click.self="emit('close')"
    >
      <section
        ref="dialogEl"
        class="ref-editor-dialog"
        role="dialog"
        aria-modal="true"
        :aria-labelledby="titleId"
        tabindex="-1"
      >
        <header class="ref-editor-head">
          <div class="min-w-0">
            <h2 :id="titleId" class="ref-editor-title">{{ t('canvasChat.refEditorTitle') }}</h2>
            <p class="ref-editor-sub">{{ t('canvasChat.refEditorBrushHint') }}</p>
          </div>
          <button
            type="button"
            class="studio-icon-btn"
            :aria-label="t('common.close')"
            :title="t('common.close')"
            @click="emit('close')"
          ><Icon name="x" size="sm" /></button>
        </header>

        <div class="ref-editor-tools">
          <div class="ref-tool-group">
            <span class="ref-tool-label">{{ t('canvasChat.refEditorCrop') }}</span>
            <div class="studio-segment" role="group" :aria-label="t('canvasChat.refEditorCrop')">
              <button
                v-for="opt in CROP_RATIOS"
                :key="opt.id"
                type="button"
                class="studio-segment-item"
                :class="cropId === opt.id ? 'is-active' : ''"
                :aria-pressed="cropId === opt.id"
                @click="setCrop(opt.id)"
              >{{ opt.id === 'orig' ? t('canvasChat.refEditorCropOrig') : opt.label }}</button>
            </div>
          </div>

          <div class="ref-tool-group">
            <span class="ref-tool-label">{{ t('canvasChat.refEditorBrush') }}</span>
            <div class="ref-colors" role="radiogroup" :aria-label="t('canvasChat.refEditorBrush')">
              <button
                v-for="c in BRUSH_COLORS"
                :key="c"
                type="button"
                role="radio"
                class="ref-color-dot"
                :class="{ 'is-active': brushColor === c }"
                :aria-checked="brushColor === c"
                :aria-label="c"
                :style="{ background: c }"
                @click="brushColor = c"
              ></button>
            </div>
            <button
              type="button"
              class="studio-btn studio-btn--ghost studio-btn--sm"
              :disabled="!strokes.length"
              @click="undoStroke"
            >{{ t('canvasChat.refEditorUndo') }}</button>
            <button
              type="button"
              class="studio-btn studio-btn--ghost studio-btn--sm"
              :disabled="!strokes.length"
              @click="clearStrokes"
            >{{ t('canvasChat.refEditorClear') }}</button>
          </div>
        </div>

        <div class="ref-editor-stage">
          <canvas
            ref="canvasEl"
            class="ref-editor-canvas"
            data-testid="ref-editor-canvas"
            @pointerdown="onPointerDown"
            @pointermove="onPointerMove"
            @pointerup="onPointerUp"
            @pointercancel="onPointerUp"
          ></canvas>
        </div>

        <footer class="ref-editor-foot">
          <button type="button" class="studio-btn studio-btn--ghost" @click="emit('close')">{{ t('common.cancel') }}</button>
          <button
            type="button"
            class="studio-btn studio-btn--primary"
            data-testid="ref-editor-apply"
            :disabled="!imageLoaded || saving"
            @click="applyEdit"
          >{{ t('canvasChat.refEditorApply') }}</button>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { nextTick, ref, toRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { useStudioDialog } from '@/composables/useStudioDialog'

interface Point { x: number; y: number }
interface Stroke { color: string; width: number; points: Point[] }

const CROP_RATIOS = [
  { id: 'orig', label: 'orig', ratio: 0 },
  { id: '1:1', label: '1:1', ratio: 1 },
  { id: '16:9', label: '16:9', ratio: 16 / 9 },
  { id: '9:16', label: '9:16', ratio: 9 / 16 },
  { id: '4:3', label: '4:3', ratio: 4 / 3 },
  { id: '3:4', label: '3:4', ratio: 3 / 4 }
] as const
const BRUSH_COLORS = ['#ef4444', '#f59e0b', '#a855f7'] as const

const props = defineProps<{ open: boolean; src: string }>()
const emit = defineEmits<{ close: []; apply: [blob: Blob] }>()
const { t } = useI18n()

const titleId = useId()
const dialogEl = ref<HTMLElement>()
const canvasEl = ref<HTMLCanvasElement | null>(null)
const cropId = ref<(typeof CROP_RATIOS)[number]['id']>('orig')
const brushColor = ref<(typeof BRUSH_COLORS)[number]>('#ef4444')
const strokes = ref<Stroke[]>([])
const imageLoaded = ref(false)
const saving = ref(false)

let sourceImg: HTMLImageElement | null = null
let activeStroke: Stroke | null = null

useStudioDialog(dialogEl, () => emit('close'), toRef(props, 'open'))

function cropRect(img: HTMLImageElement) {
  const nw = img.naturalWidth || 1
  const nh = img.naturalHeight || 1
  const preset = CROP_RATIOS.find(r => r.id === cropId.value)
  if (!preset || !preset.ratio) return { sx: 0, sy: 0, sw: nw, sh: nh }
  const current = nw / nh
  if (current > preset.ratio) {
    const sw = Math.round(nh * preset.ratio)
    return { sx: Math.round((nw - sw) / 2), sy: 0, sw, sh: nh }
  }
  const sh = Math.round(nw / preset.ratio)
  return { sx: 0, sy: Math.round((nh - sh) / 2), sw: nw, sh }
}

function redraw() {
  const canvas = canvasEl.value
  const img = sourceImg
  if (!canvas || !img) return
  const { sx, sy, sw, sh } = cropRect(img)
  const maxW = 680
  const maxH = 440
  const scale = Math.min(1, maxW / sw, maxH / sh)
  const cw = Math.max(1, Math.round(sw * scale))
  const ch = Math.max(1, Math.round(sh * scale))
  if (canvas.width !== cw || canvas.height !== ch) {
    canvas.width = cw
    canvas.height = ch
  }
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.clearRect(0, 0, cw, ch)
  ctx.drawImage(img, sx, sy, sw, sh, 0, 0, cw, ch)
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  for (const stroke of strokes.value) {
    if (stroke.points.length < 2) continue
    ctx.strokeStyle = stroke.color
    ctx.lineWidth = Math.max(3, Math.round(Math.min(cw, ch) * stroke.width))
    ctx.beginPath()
    ctx.moveTo(stroke.points[0].x * cw, stroke.points[0].y * ch)
    for (let i = 1; i < stroke.points.length; i++) {
      ctx.lineTo(stroke.points[i].x * cw, stroke.points[i].y * ch)
    }
    ctx.stroke()
  }
}

function loadSource(src: string) {
  imageLoaded.value = false
  sourceImg = null
  strokes.value = []
  cropId.value = 'orig'
  if (!src) return
  const img = new Image()
  img.crossOrigin = 'anonymous'
  img.onload = () => {
    sourceImg = img
    imageLoaded.value = true
    void nextTick(redraw)
  }
  img.src = src
}

watch(() => [props.open, props.src] as const, ([open, src]) => {
  if (open && src) loadSource(src)
  else if (!open) { sourceImg = null; imageLoaded.value = false; strokes.value = [] }
}, { immediate: true })

function setCrop(id: (typeof CROP_RATIOS)[number]['id']) {
  if (cropId.value === id) return
  cropId.value = id
  strokes.value = []
  redraw()
}

function pointFromEvent(event: PointerEvent): Point | null {
  const canvas = canvasEl.value
  if (!canvas) return null
  const rect = canvas.getBoundingClientRect()
  if (!rect.width || !rect.height) return null
  return {
    x: Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width)),
    y: Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height))
  }
}

function onPointerDown(event: PointerEvent) {
  if (!imageLoaded.value) return
  const pt = pointFromEvent(event)
  if (!pt) return
  canvasEl.value?.setPointerCapture?.(event.pointerId)
  activeStroke = { color: brushColor.value, width: 0.011, points: [pt, pt] }
  strokes.value = [...strokes.value, activeStroke]
  redraw()
}

function onPointerMove(event: PointerEvent) {
  if (!activeStroke) return
  const pt = pointFromEvent(event)
  if (!pt) return
  activeStroke.points.push(pt)
  redraw()
}

function onPointerUp(event: PointerEvent) {
  if (!activeStroke) return
  canvasEl.value?.releasePointerCapture?.(event.pointerId)
  activeStroke = null
}

function undoStroke() {
  if (!strokes.value.length) return
  strokes.value = strokes.value.slice(0, -1)
  redraw()
}

function clearStrokes() {
  strokes.value = []
  redraw()
}

async function applyEdit() {
  const img = sourceImg
  if (!img || saving.value) return
  saving.value = true
  try {
    const { sx, sy, sw, sh } = cropRect(img)
    const maxEdge = 1536
    const scale = Math.min(1, maxEdge / Math.max(sw, sh))
    const outW = Math.max(1, Math.round(sw * scale))
    const outH = Math.max(1, Math.round(sh * scale))
    const out = document.createElement('canvas')
    out.width = outW
    out.height = outH
    const ctx = out.getContext('2d')
    if (!ctx) return
    ctx.drawImage(img, sx, sy, sw, sh, 0, 0, outW, outH)
    ctx.lineCap = 'round'
    ctx.lineJoin = 'round'
    for (const stroke of strokes.value) {
      if (stroke.points.length < 2) continue
      ctx.strokeStyle = stroke.color
      ctx.lineWidth = Math.max(4, Math.round(Math.min(outW, outH) * stroke.width))
      ctx.beginPath()
      ctx.moveTo(stroke.points[0].x * outW, stroke.points[0].y * outH)
      for (let i = 1; i < stroke.points.length; i++) {
        ctx.lineTo(stroke.points[i].x * outW, stroke.points[i].y * outH)
      }
      ctx.stroke()
    }
    const blob = await new Promise<Blob | null>(resolve => out.toBlob(resolve, 'image/png'))
    if (blob) emit('apply', blob)
    emit('close')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.ref-editor-backdrop {
  position: fixed;
  inset: 0;
  z-index: 310;
  display: grid;
  place-items: center;
  padding: 16px;
  background: rgba(2, 6, 23, 0.72);
  backdrop-filter: blur(8px);
}
.ref-editor-dialog {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: min(100%, 48rem);
  max-height: calc(100dvh - 32px);
  padding: 16px 18px;
  border: 1px solid var(--st-border);
  border-radius: 18px;
  background: var(--st-dock-bg, var(--st-panel-solid));
  color: var(--st-text);
  box-shadow: var(--st-dock-shadow, var(--st-shadow-lg));
}
.ref-editor-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}
.ref-editor-title {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
}
.ref-editor-sub {
  margin: 2px 0 0;
  font-size: 12px;
  color: var(--st-muted);
}
.ref-editor-tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 14px;
}
.ref-tool-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.ref-tool-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--st-text-soft);
}
.ref-colors {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.ref-color-dot {
  width: 22px;
  height: 22px;
  border-radius: 999px;
  border: 2px solid transparent;
  transition: transform 0.14s ease, box-shadow 0.14s ease;
}
.ref-color-dot.is-active {
  transform: scale(1.1);
  border-color: #ffffff;
  box-shadow: 0 0 0 2px var(--st-accent);
}
.ref-editor-stage {
  display: grid;
  place-items: center;
  min-height: 220px;
  flex: 1;
  overflow: auto;
  padding: 12px;
  border: 1px solid var(--st-border);
  border-radius: 14px;
  background: var(--st-surface);
}
.ref-editor-canvas {
  display: block;
  max-width: 100%;
  max-height: 54dvh;
  border-radius: 10px;
  cursor: crosshair;
  touch-action: none;
  box-shadow: var(--st-shadow);
}
.ref-editor-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
