import { onScopeDispose } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { addDraftRefs, draftText as imageDraft } from './useChatDrawEngine'
import { activeTab } from './useInfiniteCanvas'
import { confirmStudio } from './useStudioConfirm'
import { requestPromptTemplateFill } from './studioPromptTemplates'
import { activeChat, chatReady, chatStorageError, initStudioChat, newChat, saveChatDraft } from './useStudioChat'
import {
  activeConversation,
  applyVideoPrompt,
  conversationInitError,
  conversationsReady,
  initVideoConversations,
  newVideoConversation,
  persistConversations
} from './useVideoStudioConversations'
import { addRefImages, prompt as videoPrompt } from './useVideoStudioEngine'

export const STUDIO_MEDIA_PROMPT_LIMIT = 4000
const CHAT_PROMPT_LIMIT = 32000
export const STUDIO_PENDING_PROMPT_KEY = 'sub2api_pending_studio_prompt'

export type StudioPromptKind = 'chat' | 'image' | 'video'

export interface PendingStudioPrompt {
  kind: StudioPromptKind
  text: string
}

export function savePendingStudioPrompt(kind: StudioPromptKind, text: string): boolean {
  const cleaned = text.trim()
  if (!cleaned || typeof sessionStorage === 'undefined') return false
  try {
    sessionStorage.setItem(STUDIO_PENDING_PROMPT_KEY, JSON.stringify({ kind, text: cleaned }))
    return true
  } catch {
    return false
  }
}

export function readPendingStudioPrompt(): PendingStudioPrompt | null {
  if (typeof sessionStorage === 'undefined') return null
  try {
    const raw = sessionStorage.getItem(STUDIO_PENDING_PROMPT_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<PendingStudioPrompt> | null
    if (!parsed || typeof parsed.text !== 'string' || !parsed.text.trim()) return null
    if (parsed.kind !== 'chat' && parsed.kind !== 'image' && parsed.kind !== 'video') return null
    return { kind: parsed.kind, text: parsed.text.trim() }
  } catch {
    return null
  }
}

export function consumePendingStudioPrompt(): PendingStudioPrompt | null {
  const pending = readPendingStudioPrompt()
  if (!pending || typeof sessionStorage === 'undefined') return null
  try {
    sessionStorage.removeItem(STUDIO_PENDING_PROMPT_KEY)
  } catch {
    /* Ignore storage removal errors */
  }
  return pending
}

export function useStudioPromptHandoff() {
  const { t } = useI18n()
  const app = useAppStore()
  let request = 0
  onScopeDispose(() => { request++ })

  async function fillPrompt(kind: 'chat' | 'image' | 'video', text: string) {
    if (!text?.trim()) return
    const id = ++request
    const rendered = await requestPromptTemplateFill(text)
    if (rendered === null || id !== request) return
    const destination = t(kind === 'chat' ? 'canvas.tabConversation' : kind === 'image' ? 'canvas.tabChat' : 'canvas.tabVideo')
    const max = kind === 'chat' ? CHAT_PROMPT_LIMIT : STUDIO_MEDIA_PROMPT_LIMIT
    const value = rendered.slice(0, max)
    async function acceptDraft(current: string) {
      if (id !== request) return false
      if (!current.trim() || current === value) return true
      const confirmed = await confirmStudio({
        message: t('canvas.replaceDraftConfirm', { destination })
      })
      return confirmed && id === request
    }

    if (kind === 'chat') {
      await initStudioChat()
      if (id !== request) return
      if (!chatReady.value) {
        if (chatStorageError.value) app.showError(chatStorageError.value)
        return
      }
      if (!activeChat.value) newChat()
      if (!activeChat.value || !(await acceptDraft(activeChat.value.draft))) return
      activeChat.value.draft = value
      await saveChatDraft()
      if (id !== request) return
    } else if (kind === 'image') {
      if (!(await acceptDraft(imageDraft.value))) return
      imageDraft.value = value
    } else {
      const applied = await applyVideoPrompt(value, acceptDraft)
      if (id !== request) return
      if (!applied) {
        if (conversationInitError.value) app.showError(conversationInitError.value)
        return
      }
    }

    activeTab.value = kind === 'chat' ? 'conversation' : kind === 'image' ? 'chat' : 'video'
    if (text.length > max) {
      app.showInfo(t('canvas.promptTruncated', { max, destination }))
    } else {
      app.showSuccess(t(kind === 'chat' ? 'canvas.sentToChat' : kind === 'image' ? 'canvas.sentToImage' : 'canvas.sentToVideo'))
    }
    return true
  }

  async function sendImageToVideo(blob: Blob, promptText?: string) {
    const id = ++request
    await initVideoConversations().catch(() => undefined)
    if (id !== request) return false
    if (conversationsReady.value && !activeConversation.value) newVideoConversation()
    const mime = blob.type && blob.type.startsWith('image/') ? blob.type : 'image/png'
    const ext = mime === 'image/jpeg' ? 'jpg' : mime === 'image/webp' ? 'webp' : 'png'
    const file = new File([blob], `first-frame.${ext}`, { type: mime })
    const ok = await addRefImages([file], true)
    if (id !== request || !ok) return false
    const cleaned = promptText?.trim()
    if (cleaned && !videoPrompt.value.trim()) {
      videoPrompt.value = cleaned.slice(0, STUDIO_MEDIA_PROMPT_LIMIT)
      if (conversationsReady.value) void persistConversations()
    }
    activeTab.value = 'video'
    app.showSuccess(t('canvas.sentImageToVideo'))
    return true
  }

  async function sendImageAsDrawRef(blob: Blob, promptText?: string) {
    const id = ++request
    const added = await addDraftRefs([blob])
    if (id !== request || !added) return false
    const cleaned = promptText?.trim()
    if (cleaned && !imageDraft.value.trim()) {
      imageDraft.value = cleaned.slice(0, STUDIO_MEDIA_PROMPT_LIMIT)
    }
    activeTab.value = 'chat'
    app.showSuccess(t('canvas.sentImageToDrawRef'))
    return true
  }

  return { fillPrompt, sendImageToVideo, sendImageAsDrawRef }
}
