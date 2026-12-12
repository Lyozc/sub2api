<template>
  <div ref="root" class="relative inline-flex shrink-0" @keydown.esc="onEscape">
    <button
      ref="trigger"
      type="button"
      class="pollo-inline-btn studio-prompt-picker-btn"
      :class="{ 'is-active': open }"
      :data-testid="testid"
      :disabled="disabled"
      :aria-label="t('canvas.promptPickerOpen')"
      :title="t('canvas.promptPickerOpen')"
      aria-haspopup="dialog"
      :aria-expanded="open"
      @click="toggle"
    >
      <Icon name="lightbulb" size="xs" aria-hidden="true" />
      <span class="hidden sm:inline">{{ t('canvas.promptPickerBtn') }}</span>
    </button>

    <div
      v-if="open"
      ref="panel"
      role="dialog"
      :aria-label="t('canvas.promptPickerTitle')"
      :style="panelStyle"
      class="studio-prompt-picker-panel"
      :class="openUp ? 'is-up' : 'is-down'"
      @click.stop
    >
      <div class="spp-head">
        <strong class="spp-title">{{ t('canvas.promptPickerTitle') }}</strong>
        <button
          type="button"
          class="studio-icon-btn !h-7 !w-7"
          :aria-label="t('common.close')"
          :title="t('common.close')"
          @click="close(true)"
        >
          <Icon name="x" size="xs" />
        </button>
      </div>

      <label class="studio-field chat-history-search spp-search">
        <Icon name="search" size="xs" aria-hidden="true" />
        <input
          ref="searchInput"
          v-model="query"
          type="text"
          :placeholder="t('canvas.promptSearch')"
          :aria-label="t('canvas.promptSearch')"
        />
      </label>

      <div v-if="categories.length > 1" class="spp-cats" role="group" :aria-label="t('canvas.promptCategory')">
        <button
          type="button"
          class="spp-cat"
          :aria-pressed="category === ''"
          @click="category = ''"
        >{{ t('canvas.promptPickerAll') }}</button>
        <button
          v-for="cat in categories"
          :key="cat"
          type="button"
          class="spp-cat"
          :aria-pressed="category === cat"
          @click="category = cat"
        >{{ cat }}</button>
      </div>

      <div class="spp-list">
        <button
          v-for="item in filtered"
          :key="item.id"
          type="button"
          class="spp-item"
          @click="pick(item)"
        >
          <span class="spp-item-head">
            <strong class="spp-item-name">{{ item.name }}</strong>
            <span class="spp-item-tags">
              <span v-if="hasTemplateVariables(item.content)" class="spp-item-tpl">{{ t('canvas.templateBadge') }}</span>
              <span v-if="item.category" class="spp-item-cat">{{ item.category }}</span>
            </span>
          </span>
          <span class="spp-item-text">{{ item.content }}</span>
        </button>
        <p v-if="!filtered.length" class="spp-empty">{{ t('canvas.promptPickerEmpty') }}</p>
      </div>

      <footer class="spp-foot">
        <button type="button" class="spp-manage" @click="openFullLibrary">
          <span>{{ t('canvas.promptPickerManage') }}</span>
          <Icon name="arrowRight" size="xs" aria-hidden="true" />
        </button>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { activeTab, loadPrompts, prompts, type PromptItem } from '@/composables/useInfiniteCanvas'
import { hasTemplateVariables, requestPromptTemplateFill } from '@/composables/studioPromptTemplates'

defineProps<{
  disabled?: boolean
  testid?: string
}>()
const emit = defineEmits<{ pick: [content: string] }>()
const { t } = useI18n()

const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const searchInput = ref<HTMLInputElement | null>(null)
const open = ref(false)
const openUp = ref(true)
const panelStyle = ref<Record<string, string>>({})
const query = ref('')
const category = ref('')

const categories = computed(() => {
  const seen = new Set<string>()
  for (const item of prompts.value) {
    if (item.category) seen.add(item.category)
  }
  return [...seen]
})

const filtered = computed(() => {
  const kw = query.value.trim().toLowerCase()
  return prompts.value.filter((item) => {
    if (category.value && item.category !== category.value) return false
    if (!kw) return true
    return `${item.name} ${item.category} ${item.content}`.toLowerCase().includes(kw)
  })
})

function fitPanel() {
  const rect = root.value?.getBoundingClientRect()
  if (!rect) return
  const shellRect = root.value?.closest('.studio-shell')?.getBoundingClientRect()
  const shellTop = shellRect?.top ?? 12
  const shellBottom = shellRect?.bottom ?? window.innerHeight
  const topBound = Math.max(12, shellTop > 52 ? Math.min(shellTop, 68) : 12)
  const bottomBound = Math.min(window.innerHeight - 12, shellBottom - 12)
  const spaceAbove = rect.top - topBound - 10
  const spaceBelow = bottomBound - rect.bottom - 10
  const preferBelow = rect.top < window.innerHeight * 0.56 && spaceBelow >= 260 && spaceBelow >= spaceAbove - 40
  openUp.value = !preferBelow && (spaceAbove >= 240 || spaceAbove > spaceBelow)
  const width = Math.min(360, window.innerWidth - 24)
  const left = Math.max(12 - rect.left, Math.min(0, window.innerWidth - 12 - rect.left - width))
  const maxHeight = Math.max(200, Math.min(410, openUp.value ? spaceAbove : spaceBelow))
  panelStyle.value = {
    width: `${width}px`,
    maxHeight: `${maxHeight}px`,
    left: `${left}px`
  }
}

function toggle() {
  if (open.value) {
    close()
    return
  }
  open.value = true
  if (!prompts.value.length) void loadPrompts()
}

function close(refocus = false) {
  open.value = false
  if (refocus) trigger.value?.focus()
}

function onEscape(event: KeyboardEvent) {
  if (!open.value) return
  event.preventDefault()
  event.stopPropagation()
  close(true)
}

function onPointerDown(event: PointerEvent) {
  if (root.value && !root.value.contains(event.target as Node)) close()
}

async function pick(item: PromptItem) {
  open.value = false
  const rendered = await requestPromptTemplateFill(item.content, item.name)
  if (rendered === null) return
  emit('pick', rendered)
}

function openFullLibrary() {
  open.value = false
  activeTab.value = 'prompts'
}

watch(open, (isOpen) => {
  if (isOpen) {
    fitPanel()
    window.addEventListener('resize', fitPanel)
    document.addEventListener('pointerdown', onPointerDown)
    void nextTick(() => {
      fitPanel()
      searchInput.value?.focus()
    })
  } else {
    window.removeEventListener('resize', fitPanel)
    document.removeEventListener('pointerdown', onPointerDown)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', fitPanel)
  document.removeEventListener('pointerdown', onPointerDown)
})
</script>

<style scoped>
.studio-prompt-picker-panel {
  position: absolute;
  z-index: 70;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--st-border);
  border-radius: 16px;
  background: var(--st-dock-bg, var(--st-panel-solid));
  box-shadow: var(--st-dock-shadow, var(--st-shadow-lg));
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
}

.studio-prompt-picker-panel.is-up {
  bottom: calc(100% + 10px);
}

.studio-prompt-picker-panel.is-down {
  top: calc(100% + 10px);
}

.spp-head {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.spp-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--st-text);
}

.spp-search {
  flex-shrink: 0;
  min-height: 34px;
}

.spp-cats {
  display: flex;
  flex-shrink: 0;
  flex-wrap: nowrap;
  align-items: center;
  gap: 5px;
  min-height: 28px;
  overflow-x: auto;
  scrollbar-width: none;
  padding-bottom: 2px;
}

.spp-cats::-webkit-scrollbar {
  display: none;
}

.spp-cat {
  flex-shrink: 0;
  min-height: 26px;
  padding: 0 10px;
  border: 1px solid var(--st-border);
  border-radius: 999px;
  background: var(--st-surface);
  color: var(--st-text-soft);
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
  transition: border-color 0.15s ease, color 0.15s ease, background 0.15s ease;
}

.spp-cat:hover {
  color: var(--st-text);
  border-color: var(--st-border-strong);
}

.spp-cat[aria-pressed='true'] {
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
}

.spp-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-height: 0;
  flex: 1;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding-right: 2px;
}

.spp-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  padding: 8px 10px;
  border: 1px solid transparent;
  border-radius: 12px;
  background: color-mix(in srgb, var(--st-surface) 60%, transparent);
  text-align: left;
  transition: border-color 0.14s ease, background 0.14s ease;
}

.spp-item:hover,
.spp-item:focus-visible {
  outline: none;
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
}

.spp-item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.spp-item-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  font-weight: 650;
  color: var(--st-text);
}

.spp-item-tags {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.spp-item-tpl {
  flex-shrink: 0;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  font-size: 10px;
  font-weight: 650;
}

.spp-item-cat {
  flex-shrink: 0;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--st-panel);
  color: var(--st-muted);
  font-size: 10px;
  font-weight: 600;
}

.spp-item-text {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--st-text-soft);
}

.spp-empty {
  margin: 0;
  padding: 20px 8px;
  text-align: center;
  font-size: 12px;
  color: var(--st-muted);
}

.spp-foot {
  flex-shrink: 0;
  border-top: 1px solid var(--st-border);
  padding-top: 8px;
}

.spp-manage {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  min-height: 30px;
  padding: 0 8px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 600;
  color: var(--st-accent-text);
  transition: background 0.14s ease;
}

.spp-manage:hover {
  background: var(--st-accent-soft);
}
</style>
