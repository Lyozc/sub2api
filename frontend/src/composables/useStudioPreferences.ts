import { reactive } from 'vue'
import { sessionOwnerKey } from './studioSession'
import type { StudioMode } from '@/components/canvas/studioSections'

export type StudioSendKey = 'enter' | 'mod_enter'

export interface StudioPreferences {
  defaultMode: StudioMode
  sendKey: StudioSendKey
  autoOpenHistory: boolean
  desktopNotify: boolean
}

const DEFAULTS: StudioPreferences = {
  defaultMode: 'conversation',
  sendKey: 'enter',
  autoOpenHistory: false,
  desktopNotify: false
}

const VALID_MODES: readonly StudioMode[] = ['conversation', 'chat', 'video']
const VALID_SEND_KEYS: readonly StudioSendKey[] = ['enter', 'mod_enter']

function storageKey(owner = sessionOwnerKey()) {
  return `studio_preferences:${owner}`
}

function readStored(owner = sessionOwnerKey()): StudioPreferences {
  try {
    const raw = localStorage.getItem(storageKey(owner))
    if (!raw) return { ...DEFAULTS }
    const parsed = JSON.parse(raw) as Partial<StudioPreferences> | null
    if (!parsed || typeof parsed !== 'object') return { ...DEFAULTS }
    return {
      defaultMode: VALID_MODES.includes(parsed.defaultMode as StudioMode) ? (parsed.defaultMode as StudioMode) : DEFAULTS.defaultMode,
      sendKey: VALID_SEND_KEYS.includes(parsed.sendKey as StudioSendKey) ? (parsed.sendKey as StudioSendKey) : DEFAULTS.sendKey,
      autoOpenHistory: parsed.autoOpenHistory === true,
      desktopNotify: parsed.desktopNotify === true
    }
  } catch {
    return { ...DEFAULTS }
  }
}

export const studioPreferences = reactive<StudioPreferences>(readStored())

function persist() {
  try {
    localStorage.setItem(storageKey(), JSON.stringify({
      defaultMode: studioPreferences.defaultMode,
      sendKey: studioPreferences.sendKey,
      autoOpenHistory: studioPreferences.autoOpenHistory,
      desktopNotify: studioPreferences.desktopNotify
    }))
  } catch {
    /* Preference storage must not block creation. */
  }
}

export function reloadStudioPreferences() {
  Object.assign(studioPreferences, readStored())
}

export function setStudioDefaultMode(mode: StudioMode) {
  if (!VALID_MODES.includes(mode)) return
  studioPreferences.defaultMode = mode
  persist()
}

export function setStudioSendKey(sendKey: StudioSendKey) {
  if (!VALID_SEND_KEYS.includes(sendKey)) return
  studioPreferences.sendKey = sendKey
  persist()
}

export function setStudioAutoOpenHistory(open: boolean) {
  studioPreferences.autoOpenHistory = open
  persist()
}

export function setStudioDesktopNotify(enabled: boolean) {
  studioPreferences.desktopNotify = enabled
  persist()
}

export function notifyStudioCompletion(title: string, body: string) {
  if (!studioPreferences.desktopNotify) return
  if (typeof document === 'undefined' || !document.hidden) return
  if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return
  try {
    new Notification(title, { body })
  } catch {
    /* Ignore restricted browser notification environments */
  }
}

export function shouldSendOnKeydown(event: KeyboardEvent): boolean {
  if (event.key !== 'Enter' || event.isComposing) return false
  if (studioPreferences.sendKey === 'mod_enter') {
    return event.ctrlKey || event.metaKey
  }
  return !event.shiftKey && !event.altKey
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', () => {
    reloadStudioPreferences()
  })
}
