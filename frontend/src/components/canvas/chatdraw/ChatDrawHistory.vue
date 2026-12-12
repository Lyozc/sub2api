<template>
  <div class="flex h-full min-h-0 flex-col gap-2.5">
    <div class="flex min-h-9 items-center justify-between gap-2">
      <span class="text-[15px] font-bold text-[var(--st-text)]">{{ t('canvasChat.history') }}</span>
      <div class="flex items-center gap-1">
        <button
          type="button"
          class="flex h-8 w-8 items-center justify-center rounded-xl text-[var(--st-muted)] transition-colors hover:bg-[var(--st-danger-soft)] hover:text-[var(--st-danger)] disabled:cursor-not-allowed disabled:opacity-40"
          :disabled="!sessions.length || (sessions.length === 1 && !sessions[0].turnCount)"
          :title="t('canvasChat.clearAll')"
          :aria-label="t('canvasChat.clearAll')"
          @click="emit('clear')"
        ><Icon name="trash" size="sm" /></button>
        <button
          v-if="closable"
          type="button"
          class="flex h-8 w-8 items-center justify-center rounded-xl text-[var(--st-muted)] transition-colors hover:bg-[var(--st-surface)] hover:text-[var(--st-text)]"
          :title="closeLabel"
          :aria-label="closeLabel"
          @click="emit('close')"
        ><Icon :name="closeIcon ?? 'x'" size="sm" /></button>
      </div>
    </div>

    <button
      v-if="showCreate"
      type="button"
      class="flex h-10 shrink-0 items-center justify-center gap-1.5 rounded-xl border border-[var(--st-border)] bg-[var(--st-panel)] text-sm font-semibold text-[var(--st-text)] shadow-sm transition-colors hover:border-[var(--st-border-strong)]"
      @click="emit('create')"
    ><Icon name="plus" size="sm" />{{ t('canvasChat.newChat') }}</button>

    <label v-if="sessions.length > 0" class="chat-history-search flex h-9 shrink-0 items-center gap-2 rounded-xl border border-[var(--st-border)] bg-[var(--st-panel)] px-3 text-[var(--st-muted)] transition-colors focus-within:border-[var(--st-accent-border)]">
      <Icon name="search" size="xs" class="shrink-0" />
      <input v-model="query" class="min-w-0 flex-1 bg-transparent text-[13px] text-[var(--st-text)] outline-none placeholder:text-[var(--st-muted)]" :placeholder="t('canvasChat.searchHistory')" :aria-label="t('canvasChat.searchHistory')" />
    </label>

    <div class="-mx-1 min-h-0 flex-1 overflow-y-auto px-1" role="list">
      <div
        v-for="entry in filtered"
        :key="entry.session.id"
        role="listitem"
        class="group relative mb-1 flex min-h-[3.25rem] items-center rounded-xl border px-2.5 py-2 transition-colors"
        :class="entry.session.id === activeId
          ? 'border-[var(--st-accent-border)] [background:var(--st-pill-gradient)]'
          : entry.pinned
            ? 'border-[var(--st-accent-border)]/50 hover:bg-[var(--st-panel-soft)]'
            : 'border-transparent hover:border-[var(--st-border)] hover:bg-[var(--st-panel-soft)]'"
      >
        <form v-if="editingId === entry.session.id" class="w-full" @submit.prevent="commitRename(entry.session.id)">
          <input
            ref="editInput"
            v-model="editingTitle"
            maxlength="80"
            :aria-label="t('canvasChat.rename')"
            class="h-8 w-full rounded-lg border border-[var(--st-border-strong)] bg-[var(--st-panel)] px-2 text-[13px] font-semibold outline-none focus:border-[var(--st-accent-border)]"
            @keydown.esc.prevent="editingId = ''"
            @blur="commitRename(entry.session.id)"
          />
        </form>
        <template v-else>
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-2.5 pr-16 text-left"
            :aria-current="entry.session.id === activeId ? 'true' : undefined"
            @click="emit('select', entry.session.id)"
            @dblclick.stop="beginRename(entry.session)"
          >
            <img
              v-if="thumbs?.[entry.session.id]"
              :src="thumbs[entry.session.id]"
              alt=""
              class="h-9 w-9 shrink-0 rounded-lg border border-[var(--st-border)] object-cover"
            />
            <span class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span class="flex items-center gap-1 text-[13px] font-semibold leading-5 text-[var(--st-text)]">
                <span v-if="entry.pinned" class="shrink-0 rounded-full bg-[var(--st-accent-soft)] px-1.5 py-px text-[9.5px] font-bold text-[var(--st-accent-text)]">{{ t('studioChat.pinnedTag') }}</span>
                <span class="min-w-0 truncate">{{ entry.session.title || t('canvasChat.untitled') }}</span>
              </span>
              <span class="flex min-w-0 items-center gap-1.5 truncate text-[11px] leading-4 text-[var(--st-muted)]">
                <span>{{ entry.session.turnCount ? t('canvasChat.sessionMeta', { turns: entry.session.turnCount, images: entry.session.imageCount }) : t('canvasChat.sessionEmpty') }}</span>
                <span aria-hidden="true">·</span>
                <span>{{ formatTime(entry.session.lastTs) }}</span>
              </span>
              <span
                v-if="running.has(entry.session.id) || notices[entry.session.id]"
                class="mt-0.5 w-fit rounded-full px-2 py-px text-[11px] font-semibold"
                :class="running.has(entry.session.id)
                  ? 'border border-[var(--st-accent-border)] bg-[var(--st-accent-soft)] text-[var(--st-accent-text)]'
                  : notices[entry.session.id] === 'error'
                    ? 'bg-[var(--st-danger-soft)] text-[var(--st-danger)]'
                    : 'bg-[var(--st-accent-soft)] text-[var(--st-accent-text)]'"
              >{{ running.has(entry.session.id) ? t('canvasChat.badgeRunning') : notices[entry.session.id] === 'error' ? t('canvasChat.badgeError') : t('canvasChat.badgeDone') }}</span>
            </span>
          </button>
          <div class="absolute right-1.5 top-1/2 flex -translate-y-1/2 items-center gap-px transition-opacity lg:opacity-0 lg:focus-within:opacity-100 lg:group-hover:opacity-100">
            <button
              type="button"
              class="flex h-6 w-6 items-center justify-center rounded-md transition-colors"
              :class="entry.pinned ? 'bg-[var(--st-accent-soft)] text-[var(--st-accent-text)]' : 'text-[var(--st-muted)] hover:bg-[var(--st-panel)] hover:text-[var(--st-text)]'"
              :aria-pressed="entry.pinned"
              :title="t(entry.pinned ? 'canvasChat.unpinSession' : 'canvasChat.pinSession')"
              :aria-label="t(entry.pinned ? 'canvasChat.unpinSession' : 'canvasChat.pinSession')"
              @click.stop="togglePinnedDraw(entry.session.id)"
            ><Icon name="pin" size="xs" /></button>
            <button
              type="button"
              class="flex h-6 w-6 items-center justify-center rounded-md text-[var(--st-muted)] hover:bg-[var(--st-panel)] hover:text-[var(--st-text)]"
              :title="t('canvasChat.rename')"
              :aria-label="t('canvasChat.rename')"
              @click.stop="beginRename(entry.session)"
            ><Icon name="edit" size="xs" /></button>
            <button
              type="button"
              class="flex h-6 w-6 items-center justify-center rounded-md text-[var(--st-muted)] hover:bg-[var(--st-danger-soft)] hover:text-[var(--st-danger)]"
              :title="t('canvasChat.deleteSession')"
              :aria-label="t('canvasChat.deleteSession')"
              @click.stop="emit('delete', entry.session.id)"
            ><Icon name="trash" size="xs" /></button>
          </div>
        </template>
      </div>
      <div v-if="!filtered.length" class="px-3 py-4 text-center text-xs leading-relaxed text-[var(--st-muted)]">
        {{ query.trim() ? t('canvasChat.noMatch') : t('canvasChat.historyEmpty') }}
      </div>
    </div>

    <!-- 底部统计 -->
    <div class="shrink-0 rounded-xl border border-[var(--st-border)] bg-[var(--st-panel-soft)] px-3 py-2.5">
      <div class="flex items-baseline justify-between gap-2">
        <span class="text-[11px] text-[var(--st-muted)]">{{ t('canvasChat.statsImages') }}</span>
        <span class="text-base font-bold tabular-nums text-[var(--st-text)]">{{ totalImages }}</span>
      </div>
      <div class="mt-0.5 flex items-baseline justify-between gap-2">
        <span class="text-[11px] text-[var(--st-muted)]">{{ t('canvasChat.statsSessions') }}</span>
        <span class="text-xs font-semibold tabular-nums text-[var(--st-text-soft)]">{{ savedCount }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { ChatSession, SessionNotice } from '@/composables/useChatDrawEngine'
import { pinnedDrawIds, togglePinnedDraw } from '@/composables/studioPinnedSessions'

const props = withDefaults(defineProps<{
  sessions: ChatSession[]
  activeId: string
  running: Set<string>
  notices: Record<string, SessionNotice>
  totalImages: number
  thumbs?: Record<string, string>
  promptIndex?: Record<string, string>
  closable?: boolean
  closeLabel?: string
  closeIcon?: 'chevronLeft' | 'x'
  showCreate?: boolean
}>(), { showCreate: true })
const emit = defineEmits<{
  create: []
  select: [id: string]
  rename: [id: string, title: string]
  delete: [id: string]
  clear: []
  close: []
}>()

const { t, locale } = useI18n()
const query = ref('')
const editingId = ref('')
const editingTitle = ref('')
const editInput = ref<HTMLInputElement[] | HTMLInputElement | null>(null)

const filtered = computed(() => {
  const k = query.value.trim().toLowerCase()
  const pinnedSet = new Set(pinnedDrawIds.value)
  return props.sessions
    .filter(s => {
      if (!k) return true
      const extra = props.promptIndex?.[s.id] || ''
      return `${s.title || ''} ${extra}`.toLowerCase().includes(k)
    })
    .map(session => ({ session, pinned: pinnedSet.has(session.id) }))
    .sort((a, b) => Number(b.pinned) - Number(a.pinned))
})
const savedCount = computed(() => props.sessions.filter(s => s.turnCount > 0).length)

function formatTime(ts: number): string {
  if (!ts) return ''
  return new Intl.DateTimeFormat(locale.value, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(new Date(ts))
}
function beginRename(s: ChatSession) {
  editingId.value = s.id
  editingTitle.value = s.title || ''
  void nextTick(() => {
    const el = Array.isArray(editInput.value) ? editInput.value[0] : editInput.value
    el?.focus()
    el?.select()
  })
}
function commitRename(id: string) {
  if (editingId.value !== id) return
  editingId.value = ''
  emit('rename', id, editingTitle.value)
}
</script>
