<template>
  <div class="chat-history">
    <div class="chat-history-heading">
      <strong>{{ t('studioChat.history') }}</strong>
      <button v-if="closable" type="button" class="studio-icon-btn" :aria-label="closeLabel || t('common.close')" :title="closeLabel || t('common.close')" @click="emit('close')"><Icon :name="closeIcon ?? 'x'" size="sm" /></button>
    </div>
    <button v-if="showCreate" type="button" class="studio-btn studio-btn--ghost chat-history-new" :disabled="!chatReady" @click="create"><Icon name="plus" size="sm" />{{ t('studioChat.newChat') }}</button>
    <label class="studio-field chat-history-search"><Icon name="search" size="xs" /><input v-model="search" :placeholder="t('studioChat.search')" :aria-label="t('studioChat.search')" /></label>
    <div class="studio-scroll chat-history-list" role="list">
      <div
        v-for="entry in filtered"
        :key="entry.chat.id"
        class="chat-history-item"
        :class="{ 'is-active': entry.chat.id === chatActiveId, 'is-pinned': entry.pinned }"
        role="listitem"
      >
        <form v-if="editing === entry.chat.id" class="chat-history-rename" @submit.prevent="rename(entry.chat.id)">
          <input v-model="title" class="studio-input--boxed" :aria-label="t('studioChat.rename')" maxlength="80" @keydown.esc.prevent="editing = ''" />
          <button type="submit" class="studio-btn studio-btn--quiet studio-btn--sm">{{ t('common.save') }}</button>
        </form>
        <template v-else>
          <button type="button" class="chat-history-select" :aria-current="entry.chat.id === chatActiveId ? 'true' : undefined" @click="select(entry.chat.id)">
            <span class="chat-history-title">
              <span v-if="entry.pinned" class="chat-pin-tag">{{ t('studioChat.pinnedTag') }}</span>
              <span>{{ entry.chat.title || t('studioChat.untitled') }}</span>
            </span>
            <span v-if="entry.snippet" class="chat-history-snippet">{{ t('studioChat.searchHitPrefix') }}{{ entry.snippet }}</span>
            <small>{{ t('studioChat.messageCount', { n: entry.chat.messages.length }) }} · {{ formatDate(entry.chat.updatedAt) }}</small>
            <span v-if="isChatRunning(entry.chat.id)" class="chat-running-badge"><span class="studio-dot studio-dot--ok" aria-hidden="true"></span>{{ t('studioChat.replying') }}</span>
          </button>
          <div class="chat-history-actions">
            <button
              type="button"
              class="studio-icon-btn"
              :class="{ 'is-pinned-btn': entry.pinned }"
              :aria-pressed="entry.pinned"
              :aria-label="t(entry.pinned ? 'studioChat.unpinChat' : 'studioChat.pinChat')"
              :title="t(entry.pinned ? 'studioChat.unpinChat' : 'studioChat.pinChat')"
              @click="togglePinnedChat(entry.chat.id)"
            ><Icon name="pin" size="xs" /></button>
            <button type="button" class="studio-icon-btn" :aria-label="t('studioChat.rename')" :title="t('studioChat.rename')" @click="editing = entry.chat.id; title = entry.chat.title"><Icon name="edit" size="xs" /></button>
            <button type="button" class="studio-icon-btn chat-history-delete" :aria-label="t('studioChat.delete')" :title="t('studioChat.delete')" @click="remove(entry.chat.id)"><Icon name="trash" size="xs" /></button>
          </div>
        </template>
      </div>
      <p v-if="!filtered.length" class="studio-note p-3">{{ t('studioChat.noHistory') }}</p>
    </div>
    <div class="chat-history-summary">
      <div><span>{{ t('studioChat.totalMessages') }}</span><strong class="tabular-nums">{{ totalMessages }}</strong></div>
      <div><span>{{ t('canvasChat.statsSessions') }}</span><span class="tabular-nums">{{ sortedChats.length }}</span></div>
    </div>
    <p class="studio-note chat-history-note">{{ t('studioChat.localHistory') }}</p>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { chatActiveId, chatReady, sortedChats, newChat, selectChat, deleteChat, renameChat, isChatRunning } from '@/composables/useStudioChat'
import { pinnedChatIds, togglePinnedChat } from '@/composables/studioPinnedSessions'

withDefaults(defineProps<{ closable?: boolean; closeLabel?: string; closeIcon?: 'x' | 'chevronLeft'; showCreate?: boolean }>(), { showCreate: true })
const emit = defineEmits<{ close: []; navigate: [] }>()
const { t, locale } = useI18n()
const search = ref(''), editing = ref(''), title = ref('')

function matchSnippet(content: string, kw: string): string {
  const lower = content.toLowerCase()
  const pos = lower.indexOf(kw)
  if (pos < 0) return ''
  const start = Math.max(0, pos - 14)
  const raw = content.slice(start, start + 48).replace(/\s+/g, ' ').trim()
  return `${start > 0 ? '…' : ''}${raw}${start + 48 < content.length ? '…' : ''}`
}

const filtered = computed(() => {
  const kw = search.value.trim().toLowerCase()
  const pinnedSet = new Set(pinnedChatIds.value)
  return sortedChats.value
    .flatMap(chat => {
      const pinned = pinnedSet.has(chat.id)
      if (!kw) return [{ chat, pinned, snippet: '' }]
      if (chat.title.toLowerCase().includes(kw)) return [{ chat, pinned, snippet: '' }]
      for (const msg of chat.messages) {
        if (msg.content && msg.content.toLowerCase().includes(kw)) {
          return [{ chat, pinned, snippet: matchSnippet(msg.content, kw) }]
        }
      }
      return []
    })
    .sort((a, b) => Number(b.pinned) - Number(a.pinned))
})
const totalMessages = computed(() => sortedChats.value.reduce((total, chat) => total + chat.messages.length, 0))
function create() { newChat(); emit('navigate') }
function select(id: string) { selectChat(id); emit('navigate') }
async function remove(id: string) { if (await confirmStudio({ message: t('studioChat.deleteConfirm'), danger: true })) await deleteChat(id) }
async function rename(id: string) { await renameChat(id, title.value); editing.value = '' }
function formatDate(timestamp: number) { return new Intl.DateTimeFormat(locale.value, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(timestamp) }
</script>
<style scoped>
.chat-history { display: flex; flex-direction: column; gap: 10px; width: 100%; height: 100%; min-height: 0; }
.chat-history-heading { display: flex; align-items: center; justify-content: space-between; min-height: 36px; color: var(--st-text); font-size: 15px; }
.chat-history-new { min-height: 40px; width: 100%; border-radius: 12px; font-size: 14px; font-weight: 600; box-shadow: var(--st-shadow-sm); }
.chat-history-search { flex-shrink: 0; min-height: 36px; }
.chat-history-list { flex: 1; min-height: 0; margin-inline: -4px; padding-inline: 4px; }
.chat-history-item { display: flex; position: relative; align-items: center; min-height: 56px; padding: 8px 10px; margin-bottom: 4px; border: 1px solid transparent; border-radius: 12px; transition: border-color .15s ease, background-color .15s ease; }
.chat-history-item.is-active { background: var(--st-surface); border-color: var(--st-border-strong); }
.chat-history-item.is-pinned { border-color: color-mix(in srgb, var(--st-accent-border) 55%, transparent); }
.chat-history-item:hover { background: var(--st-panel-soft); border-color: var(--st-border); }
.chat-history-select { display: flex; flex-direction: column; align-items: flex-start; gap: 4px; min-width: 0; width: 100%; text-align: left; }
.chat-history-title { display: inline-flex; align-items: center; gap: 5px; width: 100%; padding-right: 72px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--st-text); font-size: 13px; font-weight: 600; }
.chat-history-title > span:last-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.chat-pin-tag { flex-shrink: 0; padding: 1px 5px; border-radius: 999px; background: var(--st-accent-soft); color: var(--st-accent-text); font-size: 9.5px; font-weight: 700; }
.chat-history-snippet { width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--st-accent-text); font-size: 11px; }
.chat-history-select small { color: var(--st-muted); font-size: 10px; white-space: nowrap; }
.chat-running-badge { display: inline-flex; align-items: center; gap: 5px; width: fit-content; padding: 2px 7px; border-radius: 999px; background: var(--st-accent-soft); color: var(--st-accent-text); font-size: 11px; }
.chat-history-actions { display: flex; position: absolute; right: 8px; top: 8px; gap: 2px; }
.chat-history-actions .studio-icon-btn { width: 24px; height: 24px; border-radius: 6px; background: var(--st-panel); }
.chat-history-actions .is-pinned-btn { color: var(--st-accent-text); border-color: var(--st-accent-border); background: var(--st-accent-soft); }
.chat-history-delete:hover { color: var(--st-danger); background: var(--st-danger-soft); }
.chat-history-rename { display: flex; flex-wrap: wrap; min-width: 0; width: 100%; gap: 4px; }
.chat-history-rename input { min-width: 0; width: 100%; }
.chat-history-summary { display: grid; gap: 5px; padding: 10px 12px; border: 1px solid var(--st-border); border-radius: 12px; background: var(--st-panel-soft); color: var(--st-text-soft); font-size: 11px; }
.chat-history-summary > div { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.chat-history-summary strong { color: var(--st-text); font-size: 16px; }
.chat-history-note { margin: 0; font-size: 10px; line-height: 1.5; }
.chat-history-select:focus-visible { outline: 2px solid var(--st-focus); outline-offset: 3px; border-radius: 4px; }
@media (hover: hover) and (min-width: 1024px) {
  .chat-history-item:not(:hover):not(:focus-within) .chat-history-title { padding-right: 0; }
  .chat-history-actions { opacity: 0; pointer-events: none; }
  .chat-history-item:hover .chat-history-actions, .chat-history-item:focus-within .chat-history-actions { opacity: 1; pointer-events: auto; }
}
</style>
