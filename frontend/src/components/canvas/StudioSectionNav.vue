<template>
  <nav class="studio-tools" :aria-label="t('canvas.toolsNav')">
    <div class="studio-tool-row">
      <button
        v-for="item in inlineTools"
        :key="item.id"
        type="button"
        class="studio-section-link studio-tool"
        :aria-current="active === item.id ? 'page' : undefined"
        :aria-label="t(item.label)"
        :title="itemTitle(item)"
        @click="select(item.id)"
      >
        <Icon :name="item.icon" size="sm" aria-hidden="true" />
        <span class="studio-tool-label" aria-hidden="true">{{ t(item.short) }}</span>
        <span
          v-if="item.id === 'config' && channelHealth && channelHealth !== 'loading'"
          class="studio-health-dot"
          :class="channelHealth === 'warn' ? 'is-warn' : 'is-ok'"
          aria-hidden="true"
        ></span>
      </button>
    </div>

    <div ref="disclosure" class="studio-section-overflow" @keydown.esc.stop="close(true)" @focusout="onFocusOut">
      <button
        ref="trigger"
        type="button"
        class="studio-tool studio-tool-more"
        :class="{ 'is-current-tool': currentTool }"
        :aria-expanded="open"
        :aria-label="currentTool ? t('canvas.currentToolMenu', { name: t(currentTool.label) }) : t('canvas.moreTools')"
        :title="t('canvas.moreTools')"
        :aria-controls="listId"
        @click="open = !open"
        @keydown.down.prevent="openList"
      >
        <Icon :name="currentTool?.icon ?? 'more'" size="sm" aria-hidden="true" />
        <span
          v-if="channelHealth === 'warn'"
          class="studio-health-dot is-warn is-corner"
          aria-hidden="true"
        ></span>
      </button>
      <div v-show="open" :id="listId" class="studio-section-list">
        <button
          v-for="item in tools"
          :key="item.id"
          type="button"
          :aria-current="active === item.id ? 'page' : undefined"
          @click="select(item.id, true)"
        >
          <Icon :name="item.icon" size="sm" aria-hidden="true" />
          <span>{{ t(item.label) }}</span>
          <span
            v-if="item.id === 'config' && channelHealth && channelHealth !== 'loading'"
            class="studio-health-dot"
            :class="channelHealth === 'warn' ? 'is-warn' : 'is-ok'"
            aria-hidden="true"
          ></span>
          <Icon v-if="active === item.id" name="check" size="xs" aria-hidden="true" />
        </button>
      </div>
    </div>
  </nav>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { studioTools, type StudioTab } from './studioSections'

const props = withDefaults(defineProps<{
  active: StudioTab
  batchAllowed?: boolean
  channelHealth?: 'loading' | 'ok' | 'warn'
}>(), { batchAllowed: false, channelHealth: 'loading' })
const emit = defineEmits<{ select: [tab: StudioTab] }>()
const { t } = useI18n()
// 批量工坊只对持有允许批量生图密钥的用户显示（与旧侧边栏的 canUseBatchImage 一致）。
const tools = computed(() => studioTools.filter(item => item.id !== 'batch' || props.batchAllowed))
// 对话/生图/视频的输入框已内置「词库」快捷入口（底部可直达完整词库管理），顶栏平铺行不再重复展示「词库」，仅在当前处于词库页时显示高亮。
const inlineTools = computed(() => tools.value.filter(item => item.id !== 'prompts' || props.active === 'prompts'))
const currentTool = computed(() => tools.value.find(item => item.id === props.active))
function itemTitle(item: (typeof studioTools)[number]) {
  if (item.id === 'config' && props.channelHealth && props.channelHealth !== 'loading') {
    const status = t(props.channelHealth === 'warn' ? 'canvas.channelHealthWarn' : 'canvas.channelHealthOk')
    return `${t(item.label)} · ${status}`
  }
  return t(item.label)
}
const disclosure = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const listId = useId()
const open = ref(false)

function close(restoreFocus = false) {
  open.value = false
  if (restoreFocus) trigger.value?.focus()
}
function select(tab: StudioTab, returnToTrigger = false) {
  close(returnToTrigger)
  emit('select', tab)
}
async function openList() {
  open.value = true
  await nextTick()
  disclosure.value?.querySelector<HTMLButtonElement>('.studio-section-list button')?.focus()
}
function onFocusOut(event: FocusEvent) {
  if (!disclosure.value?.contains(event.relatedTarget as Node | null)) close()
}
onClickOutside(disclosure, () => close())
watch(() => props.active, () => close())
</script>

<style scoped>
/* 次要工具：单色、无底色，只有当前工具才着色，避免和中间的创作模式抢视线。 */
.studio-tools {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}
.studio-tool-row { display: inline-flex; align-items: center; gap: 2px; }

.studio-tool,
.studio-section-list button {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 34px;
  min-height: 34px;
  padding: 0 10px;
  border: 1px solid transparent;
  border-radius: 10px;
  color: var(--st-text-soft);
  font-size: 13px;
  font-weight: 560;
  white-space: nowrap;
  transition: background-color 150ms ease, color 150ms ease;
}
.studio-tool:hover,
.studio-section-list button:hover {
  background: color-mix(in srgb, var(--st-text) 6%, transparent);
  color: var(--st-text);
}
.studio-tool[aria-current='page'],
.studio-tool.is-current-tool,
.studio-section-list button[aria-current] {
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
  font-weight: 640;
}
.studio-tool:active { transform: scale(0.97); }
.studio-tool:focus-visible,
.studio-section-list button:focus-visible { outline: 2px solid var(--st-focus); outline-offset: 1px; }

.studio-section-overflow { position: relative; display: none; }
.studio-tool-more { padding: 0; width: 36px; }
.studio-section-list {
  position: absolute;
  right: 0;
  top: calc(100% + 8px);
  z-index: 80;
  min-width: 184px;
  padding: 6px;
  border: 1px solid var(--st-border);
  border-radius: 14px;
  background: var(--st-dock-bg);
  box-shadow: var(--st-dock-shadow);
}
.studio-section-list button { display: flex; justify-content: flex-start; width: 100%; min-height: 38px; }
.studio-section-list button span { flex: 1; text-align: left; }
.studio-health-dot {
  flex: none !important;
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.studio-health-dot.is-ok {
  background: #22c55e;
  box-shadow: 0 0 0 2px color-mix(in srgb, #22c55e 22%, transparent);
}
.studio-health-dot.is-warn {
  background: #f59e0b;
  box-shadow: 0 0 0 2px color-mix(in srgb, #f59e0b 26%, transparent);
}
.studio-health-dot.is-corner {
  position: absolute;
  top: 6px;
  right: 6px;
}

@media (max-width: 1279px) {
  .studio-tool-label { display: none; }
  .studio-tool-row .studio-tool { padding: 0; width: 36px; }
}
@media (max-width: 1023px) {
  .studio-tool-row { display: none; }
  .studio-section-overflow { display: inline-flex; }
}
</style>
