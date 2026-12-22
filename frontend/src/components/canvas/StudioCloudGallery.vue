<template>
  <div v-if="mode === 'conversation' && skills.length" class="cloud-chips" :class="{ 'is-builtin': !studioShowcaseConfig.chat.use_custom }">
    <button v-for="skill in skills" :key="skill.id" type="button" @click="emit('skill', skill.role, skill.prompt)">
      <Icon :name="skill.icon" size="xs" aria-hidden="true" />{{ skill.title }}
    </button>
  </div>
  <section class="cloud-gallery" :class="{ 'is-empty': !cards.length }" :aria-label="heading">
    <template v-if="cards.length">
      <div class="cloud-gallery-heading">
        <h2>{{ heading }}</h2>
        <button type="button" @click="activeTab = 'assets'">{{ t('canvas.tabAssets') }}<Icon name="chevronRight" size="xs" /></button>
      </div>
      <div class="cloud-grid">
        <button v-for="item in cards" :key="item.key" type="button" class="cloud-card" :title="item.title" @click="item.open">
          <span class="cloud-cover">
            <video v-if="item.video" :src="item.cover()" muted playsinline preload="metadata" aria-hidden="true" />
            <img v-else :src="item.cover()" alt="" loading="lazy" />
            <span><Icon :name="item.icon" size="xs" aria-hidden="true" />{{ item.kind }}</span>
          </span>
          <span class="cloud-caption"><strong>{{ item.title }}</strong><time v-if="item.ts">{{ date.format(item.ts) }}</time></span>
        </button>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import { activeTab } from '@/composables/useInfiniteCanvas'
import { selectChat, sortedChats } from '@/composables/useStudioChat'
import { useStudioImageAssets } from '@/composables/useStudioImageAssets'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { history, historyVideoUrl, loadHistory } from '@/composables/useVideoStudioEngine'
import { getStudioChatRole, type StudioChatRoleId } from '@/composables/studioChatRoles'
import {
  buildBuiltinChatShowcaseItems, buildBuiltinImageCards, buildBuiltinVideoCards,
  ensureStudioShowcaseLoaded, studioMediaCover, studioShowcaseConfig, STUDIO_CHAT_ROLE_ARTS
} from '@/composables/useStudioShowcase'
import type { StudioMode } from './studioSections'

const props = defineProps<{ mode: StudioMode }>()
const emit = defineEmits<{ skill: [role: StudioChatRoleId | null, prompt: string] }>()
const { t, locale } = useI18n()
const { items, objectUrlFor } = useStudioImageAssets()
const { fillPrompt } = useStudioPromptHandoff()
const date = computed(() => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric' }))
onMounted(() => {
  void ensureStudioShowcaseLoaded()
  if (props.mode !== 'video') void loadHistory()
})
const skills = computed(() => {
  const cfg = studioShowcaseConfig.value.chat
  if (!cfg.enabled) return []
  if (cfg.use_custom) {
    return cfg.items.filter(s => s.title.trim() && s.prompt.trim()).map(s => {
      const role = getStudioChatRole(s.role_id)
      return { ...s, role: role?.id ?? null, icon: role?.icon ?? 'sparkles' }
    })
  }
  const builtin = buildBuiltinChatShowcaseItems(t)
  const shortcuts = [
    ['storyboard-sixShots', 'shots', 'film'],
    ['scriptwriter-voiceover', 'script', 'edit'],
    ['photographer-heroShots', 'product', 'cube'],
    ['photographer-lighting', 'light', 'sun']
  ] as const
  return shortcuts.flatMap(([id, label, icon]) => {
    const item = builtin.find(s => s.id === id)
    return item ? [{ ...item, title: t('studioAgentHome.shortcuts.' + label), role: item.role_id || null, icon }] : []
  })
})

interface Card {
  key: string
  title: string
  ts: number
  kind: string
  icon: IconName
  video?: boolean
  cover: () => string
  open: () => void
}
const recent = computed(() => {
  const rows: Card[] = []
  for (const chat of sortedChats.value.filter(c => c.messages.length).slice(0, 4)) {
    rows.push({
      key: 'chat-' + chat.id, ts: chat.updatedAt, title: chat.title || t('studioChat.untitled'),
      kind: t('canvas.modeConversation'), icon: 'chat',
      cover: () => STUDIO_CHAT_ROLE_ARTS[getStudioChatRole(chat.roleId)?.id ?? 'scriptwriter'],
      open: () => { selectChat(chat.id); activeTab.value = 'conversation' }
    })
  }
  for (const item of items.value.slice(0, 4)) {
    rows.push({
      key: 'image-' + item.id, ts: item.ts, title: item.prompt || item.model,
      kind: t('canvas.modeImage'), icon: 'sparkles', cover: () => objectUrlFor(item),
      open: () => { void fillPrompt('image', item.prompt) }
    })
  }
  for (const item of history.value.slice(0, 4)) {
    rows.push({
      key: 'video-' + item.id, ts: item.ts, title: item.prompt || item.model,
      kind: t('canvas.modeVideo'), icon: 'play', video: true, cover: () => historyVideoUrl(item),
      open: () => { void fillPrompt('video', item.prompt) }
    })
  }
  return rows.sort((a, b) => b.ts - a.ts).slice(0, 4)
})
const heading = computed(() => t(recent.value.length ? 'studioAgentHome.recent' : 'studioAgentHome.inspiration'))
const cards = computed<Card[]>(() => {
  if (recent.value.length || props.mode !== 'conversation') return recent.value
  // First-time visitors get explicitly labelled examples from the configured showcase.
  const rows: Card[] = []
  for (const kind of ['image', 'video'] as const) {
    const cfg = studioShowcaseConfig.value[kind]
    if (!cfg.enabled) continue
    const image = kind === 'image'
    const examples = cfg.use_custom_cards ? cfg.cards : image ? buildBuiltinImageCards(t) : buildBuiltinVideoCards(t)
    examples.forEach((item, index) => {
      if (!item.title.trim() || !item.prompt.trim()) return
      rows.push({
        key: kind + item.id, title: item.title, ts: 0, kind: t(image ? 'canvas.modeImage' : 'canvas.modeVideo'),
        icon: image ? 'sparkles' : 'play', cover: () => item.image_url || studioMediaCover(kind, index),
        open: () => { void fillPrompt(kind, item.prompt) }
      })
    })
  }
  return rows.slice(0, 4)
})
</script>
