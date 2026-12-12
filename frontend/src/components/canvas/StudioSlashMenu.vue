<template>
  <div
    v-if="visible"
    ref="menuEl"
    class="slash-menu"
    :class="openUp ? 'is-up' : 'is-down'"
    role="listbox"
    :aria-label="t('canvas.slashTitle')"
    data-testid="studio-slash-menu"
    @mousedown.prevent
  >
    <div v-if="flatItems.length" class="slash-scroll" :style="{ maxHeight: `${scrollMaxHeight}px` }">
      <template v-if="matchedActions.length">
        <div class="slash-group-label">{{ t('canvas.slashActions') }}</div>
        <button
          v-for="item in matchedActions"
          :key="item.key"
          type="button"
          role="option"
          class="slash-item"
          :class="{ 'is-active': activeKey === item.key }"
          :aria-selected="activeKey === item.key"
          @mouseenter="activeIndex = indexOfKey(item.key)"
          @click="selectItem(item)"
        >
          <Icon :name="item.icon" size="xs" class="shrink-0" aria-hidden="true" />
          <span class="slash-cmd">{{ item.cmd }}</span>
          <span class="slash-label">{{ item.label }}</span>
        </button>
      </template>

      <template v-if="matchedPrompts.length">
        <div class="slash-group-label">{{ t('canvas.slashPrompts') }}</div>
        <button
          v-for="item in matchedPrompts"
          :key="item.key"
          type="button"
          role="option"
          class="slash-item is-prompt"
          :class="{ 'is-active': activeKey === item.key }"
          :aria-selected="activeKey === item.key"
          @mouseenter="activeIndex = indexOfKey(item.key)"
          @click="selectItem(item)"
        >
          <Icon name="lightbulb" size="xs" class="shrink-0" aria-hidden="true" />
          <span class="slash-prompt-copy">
            <strong>
              <span>{{ item.label }}</span>
              <em v-if="item.hasVars" class="slash-tpl-badge">{{ t('canvas.templateBadge') }}</em>
            </strong>
            <small>{{ item.preview }}</small>
          </span>
        </button>
      </template>
    </div>
    <p v-else class="slash-empty">{{ t('canvas.slashEmpty') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import { loadPrompts, prompts, type PromptItem } from '@/composables/useInfiniteCanvas'
import { hasTemplateVariables, requestPromptTemplateFill } from '@/composables/studioPromptTemplates'

export type SlashActionName = 'polish' | 'clear' | 'role' | 'library'

interface SlashActionEntry {
  kind: 'action'
  key: string
  action: SlashActionName
  cmd: string
  label: string
  icon: IconName
}

interface SlashPromptEntry {
  kind: 'prompt'
  key: string
  prompt: PromptItem
  label: string
  preview: string
  hasVars: boolean
}

type SlashEntry = SlashActionEntry | SlashPromptEntry

const props = defineProps<{
  modelValue: string
  mode: 'chat' | 'image' | 'video'
  canPolish?: boolean
  disabled?: boolean
}>()

const emit = defineEmits<{
  insertPrompt: [text: string]
  action: [name: SlashActionName]
}>()

const { t } = useI18n()
const menuEl = ref<HTMLElement | null>(null)
const openUp = ref(true)
const scrollMaxHeight = ref(280)
const dismissed = ref(false)
const activeIndex = ref(0)

function updateDirection() {
  const anchor = menuEl.value?.parentElement
  if (!anchor || typeof window === 'undefined') return
  const rect = anchor.getBoundingClientRect()
  const shellTop = anchor.closest('.studio-shell')?.getBoundingClientRect().top ?? 12
  const topBound = Math.max(12, shellTop > 52 ? Math.min(shellTop, 68) : 12)
  const spaceAbove = rect.top - topBound - 12
  const spaceBelow = window.innerHeight - rect.bottom - 16
  const preferDown = (rect.top < window.innerHeight * 0.56 && spaceBelow >= 200) || (spaceAbove < 200 && spaceBelow > spaceAbove)
  openUp.value = !preferDown
  scrollMaxHeight.value = Math.max(140, Math.min(280, Math.floor((openUp.value ? spaceAbove : spaceBelow) - 12)))
}

const rawTrigger = computed(() => {
  if (props.disabled) return null
  const val = props.modelValue
  if (!val.startsWith('/') || val.includes('\n') || val.length > 48) return null
  return val.slice(1).trim().toLowerCase()
})

const visible = computed(() => rawTrigger.value !== null && !dismissed.value)

watch(visible, (isVisible) => {
  if (isVisible) {
    void nextTick(updateDirection)
    window.addEventListener('resize', updateDirection)
  } else {
    window.removeEventListener('resize', updateDirection)
  }
})
onBeforeUnmount(() => window.removeEventListener('resize', updateDirection))

watch(rawTrigger, (next, prev) => {
  if (next !== null && prev === null) {
    dismissed.value = false
    if (!prompts.value.length) void loadPrompts()
  }
  if (next === null) {
    dismissed.value = false
  }
  activeIndex.value = 0
})

const allActions = computed<SlashActionEntry[]>(() => {
  const list: SlashActionEntry[] = []
  if (props.mode === 'chat') {
    list.push({ kind: 'action', key: 'act:role', action: 'role', cmd: '/role', label: t('canvas.slashRole'), icon: 'sparkles' })
  } else if (props.canPolish) {
    list.push({ kind: 'action', key: 'act:polish', action: 'polish', cmd: '/polish', label: t('canvas.slashPolish'), icon: 'sparkles' })
  }
  list.push(
    { kind: 'action', key: 'act:library', action: 'library', cmd: '/library', label: t('canvas.slashLibrary'), icon: 'lightbulb' },
    { kind: 'action', key: 'act:clear', action: 'clear', cmd: '/clear', label: t('canvas.slashClear'), icon: 'x' }
  )
  return list
})

const matchedActions = computed<SlashActionEntry[]>(() => {
  const q = rawTrigger.value ?? ''
  if (!q) return allActions.value
  return allActions.value.filter(
    (item) => item.cmd.toLowerCase().includes(q) || item.label.toLowerCase().includes(q)
  )
})

const matchedPrompts = computed<SlashPromptEntry[]>(() => {
  const q = rawTrigger.value ?? ''
  return prompts.value
    .filter((p) => !q || `${p.name} ${p.category} ${p.content}`.toLowerCase().includes(q))
    .slice(0, 7)
    .map<SlashPromptEntry>((p) => ({
      kind: 'prompt',
      key: `prompt:${p.id}`,
      prompt: p,
      label: p.name,
      preview: p.content,
      hasVars: hasTemplateVariables(p.content)
    }))
})

const flatItems = computed<SlashEntry[]>(() => [...matchedActions.value, ...matchedPrompts.value])

watch(flatItems, (list) => {
  if (activeIndex.value >= list.length) activeIndex.value = Math.max(0, list.length - 1)
})

const activeKey = computed(() => flatItems.value[activeIndex.value]?.key ?? '')

function indexOfKey(key: string): number {
  const idx = flatItems.value.findIndex((item) => item.key === key)
  return idx >= 0 ? idx : 0
}

async function selectItem(item: SlashEntry) {
  dismissed.value = true
  if (item.kind === 'action') {
    emit('action', item.action)
    return
  }
  const rendered = await requestPromptTemplateFill(item.prompt.content, item.prompt.name)
  if (rendered === null) return
  emit('insertPrompt', rendered)
}

function handleKeydown(event: KeyboardEvent): boolean {
  if (!visible.value) return false
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    dismissed.value = true
    return true
  }
  if (!flatItems.value.length) return false
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    activeIndex.value = (activeIndex.value + 1) % flatItems.value.length
    return true
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    activeIndex.value = (activeIndex.value - 1 + flatItems.value.length) % flatItems.value.length
    return true
  }
  if ((event.key === 'Enter' || event.key === 'Tab') && !event.isComposing) {
    event.preventDefault()
    const current = flatItems.value[activeIndex.value]
    if (current) void selectItem(current)
    return true
  }
  return false
}

defineExpose({ handleKeydown })
</script>

<style scoped>
.slash-menu {
  position: absolute;
  left: 12px;
  right: 12px;
  z-index: 80;
  max-width: 460px;
  border-radius: 16px;
  border: 1px solid var(--st-border);
  background: var(--st-dock-bg, var(--st-panel-solid, #141925));
  box-shadow: var(--st-dock-shadow, 0 18px 42px rgba(0, 0, 0, 0.35));
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  overflow: hidden;
}
.slash-menu.is-up {
  bottom: calc(100% + 8px);
}
.slash-menu.is-down {
  top: calc(100% + 8px);
}
.slash-scroll {
  max-height: 280px;
  overflow-y: auto;
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.slash-group-label {
  padding: 5px 9px 3px;
  font-size: 10.5px;
  font-weight: 700;
  color: var(--st-muted);
}
.slash-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  border-radius: 10px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--st-text-soft);
  text-align: left;
  font-size: 12.5px;
  transition: background-color 0.12s ease, border-color 0.12s ease, color 0.12s ease;
}
.slash-item.is-active,
.slash-item:hover {
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-text);
}
.slash-cmd {
  flex-shrink: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
  font-weight: 650;
  color: var(--st-accent-text);
}
.slash-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.slash-item.is-prompt {
  align-items: flex-start;
}
.slash-prompt-copy {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
  gap: 2px;
}
.slash-prompt-copy strong {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--st-text);
}
.slash-prompt-copy small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  color: var(--st-muted);
}
.slash-tpl-badge {
  font-style: normal;
  padding: 1px 5px;
  border-radius: 999px;
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  font-size: 10px;
  font-weight: 650;
}
.slash-empty {
  margin: 0;
  padding: 16px;
  text-align: center;
  font-size: 12px;
  color: var(--st-muted);
}
</style>
