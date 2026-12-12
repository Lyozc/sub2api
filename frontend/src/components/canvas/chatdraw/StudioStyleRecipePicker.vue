<template>
  <div ref="root" class="relative inline-flex shrink-0" @keydown.esc="onEscape">
    <button
      ref="trigger"
      type="button"
      class="pollo-inline-btn"
      :class="{ 'is-active': open || modelValue.length > 0 }"
      data-testid="image-recipe-picker"
      :disabled="disabled"
      :aria-label="t('canvasChat.recipeTitle')"
      :title="t('canvasChat.recipeTitle')"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click="open = !open"
    >
      <Icon name="slidersHorizontal" size="xs" aria-hidden="true" />
      <span class="hidden sm:inline">{{ t('canvasChat.recipeBtn') }}</span>
      <span v-if="modelValue.length" class="recipe-badge">{{ modelValue.length }}</span>
    </button>

    <div
      v-if="open"
      role="dialog"
      :aria-label="t('canvasChat.recipeTitle')"
      :style="panelStyle"
      class="recipe-panel"
      :class="openUp ? 'is-up' : 'is-down'"
      @click.stop
    >
      <header class="recipe-head">
        <div>
          <strong>{{ t('canvasChat.recipeTitle') }}</strong>
          <p>{{ t('canvasChat.recipeHint') }}</p>
        </div>
        <button
          v-if="modelValue.length"
          type="button"
          class="recipe-clear"
          @click="emit('update:modelValue', [])"
        >{{ t('canvasChat.recipeClear') }}</button>
      </header>

      <div v-for="group in STUDIO_RECIPE_GROUPS" :key="group.id" class="recipe-group">
        <span class="recipe-group-label">{{ t(group.labelKey) }}</span>
        <div class="recipe-chips">
          <button
            v-for="item in group.items"
            :key="item.id"
            type="button"
            class="recipe-chip"
            :aria-pressed="modelValue.includes(item.id)"
            @click="toggle(item.id)"
          >{{ t(item.labelKey) }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts">
export interface StyleRecipeItem {
  id: string
  labelKey: string
  valueKey: string
}

export const STUDIO_RECIPE_GROUPS = [
  {
    id: 'style',
    labelKey: 'canvasChat.recipeCatStyle',
    items: [
      { id: 'cinema', labelKey: 'canvasChat.recipeStyleCinema', valueKey: 'canvasChat.recipeStyleCinemaVal' },
      { id: 'film', labelKey: 'canvasChat.recipeStyleFilm', valueKey: 'canvasChat.recipeStyleFilmVal' },
      { id: 'studio', labelKey: 'canvasChat.recipeStyleStudio', valueKey: 'canvasChat.recipeStyleStudioVal' },
      { id: 'anime', labelKey: 'canvasChat.recipeStyleAnime', valueKey: 'canvasChat.recipeStyleAnimeVal' }
    ]
  },
  {
    id: 'light',
    labelKey: 'canvasChat.recipeCatLight',
    items: [
      { id: 'tyndall', labelKey: 'canvasChat.recipeLightTyndall', valueKey: 'canvasChat.recipeLightTyndallVal' },
      { id: 'rim', labelKey: 'canvasChat.recipeLightRim', valueKey: 'canvasChat.recipeLightRimVal' },
      { id: 'neon', labelKey: 'canvasChat.recipeLightNeon', valueKey: 'canvasChat.recipeLightNeonVal' },
      { id: 'soft', labelKey: 'canvasChat.recipeLightSoft', valueKey: 'canvasChat.recipeLightSoftVal' }
    ]
  },
  {
    id: 'shot',
    labelKey: 'canvasChat.recipeCatShot',
    items: [
      { id: 'macro', labelKey: 'canvasChat.recipeShotMacro', valueKey: 'canvasChat.recipeShotMacroVal' },
      { id: 'wide', labelKey: 'canvasChat.recipeShotWide', valueKey: 'canvasChat.recipeShotWideVal' },
      { id: 'overhead', labelKey: 'canvasChat.recipeShotOverhead', valueKey: 'canvasChat.recipeShotOverheadVal' },
      { id: 'half', labelKey: 'canvasChat.recipeShotHalf', valueKey: 'canvasChat.recipeShotHalfVal' }
    ]
  }
] as const

export const ALL_STUDIO_RECIPES: readonly StyleRecipeItem[] = STUDIO_RECIPE_GROUPS.flatMap(g => [...g.items])

export function resolveRecipeLabelKey(id: string): string {
  return ALL_STUDIO_RECIPES.find(r => r.id === id)?.labelKey || ''
}

export function buildRecipePromptSuffix(ids: readonly string[], t: (key: string) => string): string {
  return Array.from(new Set(ids))
    .map(id => ALL_STUDIO_RECIPES.find(r => r.id === id))
    .filter((item): item is StyleRecipeItem => Boolean(item))
    .map(item => t(item.valueKey))
    .join('，')
}
</script>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ modelValue: string[]; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [ids: string[]] }>()
const { t } = useI18n()

const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const open = ref(false)
const openUp = ref(true)
const panelStyle = ref<Record<string, string>>({})

function toggle(id: string) {
  const next = props.modelValue.includes(id)
    ? props.modelValue.filter(x => x !== id)
    : [...props.modelValue, id]
  emit('update:modelValue', next)
}

function fitPanel() {
  const rect = root.value?.getBoundingClientRect()
  if (!rect) return
  const shellRect = root.value?.closest('.studio-shell')?.getBoundingClientRect()
  const topBound = Math.max(12, shellRect?.top ?? 12)
  const bottomBound = Math.min(window.innerHeight - 12, (shellRect?.bottom ?? window.innerHeight) - 12)
  const above = rect.top - topBound - 10
  const below = bottomBound - rect.bottom - 10
  const preferBelow = rect.top < window.innerHeight * 0.56 && below >= 240 && below >= above - 40
  openUp.value = !preferBelow && (above >= 220 || above > below)
  const width = Math.min(360, window.innerWidth - 24)
  const left = Math.max(12 - rect.left, Math.min(0, window.innerWidth - 12 - rect.left - width))
  panelStyle.value = {
    width: `${width}px`,
    maxHeight: `${Math.max(180, Math.min(380, openUp.value ? above : below))}px`,
    left: `${left}px`
  }
}

function onEscape(event: KeyboardEvent) {
  if (!open.value) return
  event.preventDefault()
  event.stopPropagation()
  open.value = false
  trigger.value?.focus()
}

function onOutside(event: PointerEvent) {
  if (root.value && !root.value.contains(event.target as Node)) open.value = false
}

watch(open, (isOpen) => {
  if (isOpen) {
    fitPanel()
    window.addEventListener('resize', fitPanel)
    document.addEventListener('pointerdown', onOutside)
  } else {
    window.removeEventListener('resize', fitPanel)
    document.removeEventListener('pointerdown', onOutside)
  }
})
onBeforeUnmount(() => {
  window.removeEventListener('resize', fitPanel)
  document.removeEventListener('pointerdown', onOutside)
})
</script>

<style scoped>
.recipe-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--st-accent);
  color: var(--st-accent-on);
  font-size: 10px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}
.recipe-panel {
  position: absolute;
  z-index: 65;
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow-y: auto;
  padding: 12px 14px;
  border: 1px solid var(--st-border);
  border-radius: 16px;
  background: var(--st-dock-bg, var(--st-panel-solid));
  box-shadow: var(--st-dock-shadow, var(--st-shadow-lg));
  backdrop-filter: blur(20px);
}
.recipe-panel.is-up { bottom: calc(100% + 10px); }
.recipe-panel.is-down { top: calc(100% + 10px); }
.recipe-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}
.recipe-head strong {
  display: block;
  font-size: 13px;
  font-weight: 700;
  color: var(--st-text);
}
.recipe-head p {
  margin: 2px 0 0;
  font-size: 11px;
  color: var(--st-muted);
}
.recipe-clear {
  flex-shrink: 0;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--st-accent-text);
}
.recipe-clear:hover { text-decoration: underline; }
.recipe-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.recipe-group-label {
  font-size: 11px;
  font-weight: 650;
  color: var(--st-muted);
}
.recipe-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.recipe-chip {
  min-height: 28px;
  padding: 0 10px;
  border: 1px solid var(--st-border);
  border-radius: 999px;
  background: var(--st-surface);
  color: var(--st-text-soft);
  font-size: 12px;
  font-weight: 550;
  transition: border-color 0.14s ease, background 0.14s ease, color 0.14s ease;
}
.recipe-chip:hover {
  border-color: var(--st-border-strong);
  color: var(--st-text);
}
.recipe-chip[aria-pressed='true'] {
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  font-weight: 650;
}
</style>
