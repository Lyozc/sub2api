import { ref } from 'vue'
import { sessionOwnerKey } from './studioSession'

function keyFor(kind: 'chat' | 'draw', owner = sessionOwnerKey()) {
  return `studio_pinned_${kind}:${owner}`
}

function readIds(kind: 'chat' | 'draw'): string[] {
  try {
    const raw = localStorage.getItem(keyFor(kind))
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter((id): id is string => typeof id === 'string' && Boolean(id)).slice(0, 100)
  } catch {
    return []
  }
}

function writeIds(kind: 'chat' | 'draw', ids: string[]) {
  try {
    localStorage.setItem(keyFor(kind), JSON.stringify(ids.slice(0, 100)))
  } catch {
    /* Storage failure must not disrupt history browsing. */
  }
}

export const pinnedChatIds = ref<string[]>(readIds('chat'))
export const pinnedDrawIds = ref<string[]>(readIds('draw'))

export function reloadPinnedSessions() {
  pinnedChatIds.value = readIds('chat')
  pinnedDrawIds.value = readIds('draw')
}

export function isChatPinned(id: string): boolean {
  return pinnedChatIds.value.includes(id)
}

export function isDrawPinned(id: string): boolean {
  return pinnedDrawIds.value.includes(id)
}

export function togglePinnedChat(id: string): boolean {
  const exists = pinnedChatIds.value.includes(id)
  pinnedChatIds.value = exists
    ? pinnedChatIds.value.filter((item) => item !== id)
    : [id, ...pinnedChatIds.value]
  writeIds('chat', pinnedChatIds.value)
  return !exists
}

export function togglePinnedDraw(id: string): boolean {
  const exists = pinnedDrawIds.value.includes(id)
  pinnedDrawIds.value = exists
    ? pinnedDrawIds.value.filter((item) => item !== id)
    : [id, ...pinnedDrawIds.value]
  writeIds('draw', pinnedDrawIds.value)
  return !exists
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', reloadPinnedSessions)
}
