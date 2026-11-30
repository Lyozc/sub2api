import { onScopeDispose } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { draftText as imageDraft } from './useChatDrawEngine'
import { activeTab } from './useInfiniteCanvas'
import { activeChat, chatReady, chatStorageError, initStudioChat, newChat, saveChatDraft } from './useStudioChat'
import { applyVideoPrompt, conversationInitError } from './useVideoStudioConversations'

const PROMPT_LIMIT = 4000
const CHAT_PROMPT_LIMIT = 32000

export function useStudioPromptHandoff() {
  const { t } = useI18n()
  const app = useAppStore()
  let request = 0
  onScopeDispose(() => { request++ })

  async function fillPrompt(kind: 'chat' | 'image' | 'video', text: string) {
    if (!text?.trim()) return
    const id = ++request
    const destination = t(kind === 'chat' ? 'canvas.tabConversation' : kind === 'image' ? 'canvas.tabChat' : 'canvas.tabVideo')
    const max = kind === 'chat' ? CHAT_PROMPT_LIMIT : PROMPT_LIMIT
    const value = text.slice(0, max)
    function acceptDraft(current: string) {
      if (id !== request) return false
      return !current.trim() || current === value || window.confirm(t('canvas.replaceDraftConfirm', { destination }))
    }

    if (kind === 'chat') {
      await initStudioChat()
      if (id !== request) return
      if (!chatReady.value) {
        if (chatStorageError.value) app.showError(chatStorageError.value)
        return
      }
      if (!activeChat.value) newChat()
      if (!activeChat.value || !acceptDraft(activeChat.value.draft)) return
      activeChat.value.draft = value
      await saveChatDraft()
      if (id !== request) return
    } else if (kind === 'image') {
      if (!acceptDraft(imageDraft.value)) return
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
  }

  return { fillPrompt }
}
