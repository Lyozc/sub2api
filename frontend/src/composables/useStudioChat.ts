import { computed, ref } from 'vue'
import { i18n } from '@/i18n'
import { listChatModelsForKey, listStudioKeys, type StudioKeyOption } from './useAIPrompt'
import { sessionOwnerKey, StudioSessionChangedError } from './studioSession'
import { studioId } from './studioIdentity'
import { readStudioChatResponse } from './studioChatStream'
import { loadStudioChatHistory, saveStudioChatConversation, StudioChatConflictError, type StudioChatConversation, type StudioChatMessage } from './studioChatStorage'
import { readStudioChatAttachment, studioChatAttachmentBytes, studioChatAttachmentLimit, studioChatAttachmentTotalBytes } from './studioChatAttachments'

const t = i18n.global.t
export const CHAT_EFFORTS = ['auto', 'off', 'low', 'medium', 'high', 'max'] as const
export type StudioChatEffort = typeof CHAT_EFFORTS[number]

export const chatConversations = ref<StudioChatConversation[]>([])
export const chatActiveId = ref('')
export const chatKeys = ref<StudioKeyOption[]>([])
export const chatKeyId = ref<number | null>(null)
export const chatModels = ref<string[]>([])
export const chatModel = ref('')
export const chatEffort = ref<StudioChatEffort>('auto')
export const chatOptionsLoading = ref(false)
export const chatOptionsError = ref('')
export const chatStorageError = ref('')
export const chatReady = ref(false)
const runningConversationIds = ref<Set<string>>(new Set())
const readingAttachments = ref(new Set<string>())
const attachmentErrors = ref(new Map<string, string>())
export const chatAttachmentsLoading = computed(() => readingAttachments.value.has(chatActiveId.value))
export const chatAttachmentError = computed(() => attachmentErrors.value.get(chatActiveId.value) || '')
/** True when at least one conversation is receiving a reply. */
export const chatBusy = computed(() => runningConversationIds.value.size > 0)
/** True when the currently selected conversation is receiving a reply. */
export const chatActiveBusy = computed(() => runningConversationIds.value.has(chatActiveId.value))
export const chatRunningIds = computed(() => [...runningConversationIds.value])
/** Kept for the history/background indicator API; use chatRunningIds for all active runs. */
export const chatRunningId = computed(() => chatRunningIds.value[0] || '')
export const activeChat = computed(() => chatConversations.value.find(row => row.id === chatActiveId.value))
export const sortedChats = computed(() => [...chatConversations.value].sort((a, b) => b.updatedAt - a.updatedAt))
let epoch = 0, owner = '', optionSequence = 0
let initializing: Promise<void> | undefined
let persistence = Promise.resolve()
const removed = new Set<string>()
const controllers = new Map<string, AbortController>()
const stoppedConversations = new Set<string>()
function setRunning(id: string, running: boolean) {
  const next = new Set(runningConversationIds.value)
  if (running) next.add(id); else next.delete(id)
  runningConversationIds.value = next
}
export function isChatRunning(id: string) { return runningConversationIds.value.has(id) }
function snapshot() { const account = sessionOwnerKey(), version = epoch; return { account, current: () => account === sessionOwnerKey() && version === epoch } }
function errorMessage(error: unknown) { return error instanceof Error ? error.message : String(error) }

async function persist(conversation: StudioChatConversation, deleted = false): Promise<boolean> {
  const state = snapshot()
  if (owner !== state.account || !chatConversations.value.includes(conversation)) return false
  let saved = false
  const task = persistence.then(async () => {
    if (!state.current() || removed.has(conversation.id) && !deleted) return
    try {
      conversation.revision = await saveStudioChatConversation(state.account, conversation, state.current, deleted)
      saved = true
    } catch (error) {
      if (state.current() && !(error instanceof StudioSessionChangedError)) chatStorageError.value = t(error instanceof StudioChatConflictError ? 'studioChat.storageConflict' : 'studioChat.saveFailed')
    }
  })
  persistence = task.catch(() => {})
  await task
  return saved
}
function rememberSelection() {
  try { localStorage.setItem(`studio_text_chat_settings:${owner}`, JSON.stringify({ keyId: chatKeyId.value, model: chatModel.value, effort: chatEffort.value })) } catch { /* History errors are reported independently. */ }
}
export function selectChatModel(model: string) { if (chatModels.value.includes(model)) { chatModel.value = model; rememberSelection() } }
export function selectChatEffort(effort: StudioChatEffort) {
  if ((CHAT_EFFORTS as readonly string[]).includes(effort)) {
    chatEffort.value = effort
    rememberSelection()
  }
}

export async function selectChatKey(keyId: number | null) {
  const state = snapshot(), sequence = ++optionSequence
  chatKeyId.value = keyId
  chatModels.value = []; chatModel.value = ''; chatOptionsError.value = ''; chatOptionsLoading.value = true
  const selected = chatKeys.value.find(key => key.id === keyId)
  try {
    if (selected) {
      const models = (await listChatModelsForKey(selected.key)).filter(model => !/(embed|rerank|whisper|(?:^|[-_/])tts(?:$|[-_/])|moderation|transcrib|realtime)/i.test(model))
      if (!state.current() || sequence !== optionSequence) return
      chatModels.value = [...new Set(models)]
      let savedModel = ''
      try { savedModel = JSON.parse(localStorage.getItem(`studio_text_chat_settings:${state.account}`) || '{}').model } catch { /* Invalid preferences use the first model. */ }
      chatModel.value = models.includes(savedModel) ? savedModel : models[0] || ''
    }
    if (state.current() && sequence === optionSequence) rememberSelection()
  } catch (error) {
    if (state.current() && sequence === optionSequence) chatOptionsError.value = errorMessage(error)
  } finally { if (state.current() && sequence === optionSequence) chatOptionsLoading.value = false }
}
export async function refreshChatOptions() {
  const state = snapshot(), sequence = ++optionSequence
  chatOptionsLoading.value = true; chatOptionsError.value = ''
  try {
    const keys = await listStudioKeys()
    if (!state.current() || sequence !== optionSequence) return
    chatKeys.value = keys
    let savedId: number | null = chatKeyId.value
    try {
      const parsed = JSON.parse(localStorage.getItem(`studio_text_chat_settings:${state.account}`) || '{}')
      savedId ||= parsed.keyId
      if ((CHAT_EFFORTS as readonly string[]).includes(parsed.effort)) chatEffort.value = parsed.effort
    } catch { /* Invalid preferences use the first key. */ }
    await selectChatKey(keys.find(key => key.id === savedId)?.id || keys[0]?.id || null)
  } catch (error) {
    if (state.current() && sequence === optionSequence) { chatKeys.value = []; chatModels.value = []; chatModel.value = ''; chatOptionsError.value = errorMessage(error) }
  } finally { if (state.current() && sequence === optionSequence) chatOptionsLoading.value = false }
}
export async function reloadChatHistory() {
  if (chatBusy.value) return
  const state = snapshot()
  chatReady.value = false; chatStorageError.value = ''
  try {
    const rows = await loadStudioChatHistory(state.account, state.current)
    if (!state.current()) return
    chatConversations.value = rows
    if (!rows.some(row => row.id === chatActiveId.value)) chatActiveId.value = [...rows].sort((a, b) => b.updatedAt - a.updatedAt)[0]?.id || ''
    chatReady.value = true
    if (!rows.length) newChat()
  } catch (error) { if (state.current() && !(error instanceof StudioSessionChangedError)) chatStorageError.value = t('studioChat.loadFailed') }
}
export function initStudioChat(): Promise<void> {
  if (owner !== sessionOwnerKey()) resetStudioChat()
  owner = sessionOwnerKey()
  if (!initializing) {
    const version = epoch
    initializing = Promise.all([reloadChatHistory(), refreshChatOptions()]).then(() => {})
      .finally(() => { if (version === epoch) initializing = undefined })
  }
  return initializing
}
export function newChat() {
  if (!chatReady.value) return
  const empty = chatConversations.value.find(row => !row.messages.length && !row.draft && !row.draftAttachments?.length && !row.revision && !readingAttachments.value.has(row.id))
  if (empty) { chatActiveId.value = empty.id; return }
  const now = Date.now()
  const conversation: StudioChatConversation = { id: studioId(), title: '', createdAt: now, updatedAt: now, revision: 0, draft: '', messages: [] }
  chatConversations.value.push(conversation); chatActiveId.value = conversation.id
}
export function selectChat(id: string) { if (chatConversations.value.some(row => row.id === id)) chatActiveId.value = id }
export function stopChat(id = chatActiveId.value) {
  if (!id || !runningConversationIds.value.has(id)) return
  stoppedConversations.add(id)
  controllers.get(id)?.abort()
}
export async function deleteChat(id: string) {
  const state = snapshot()
  const conversation = chatConversations.value.find(row => row.id === id)
  if (!conversation) return
  if (isChatRunning(id)) stopChat(id)
  removed.add(id)
  if (!await persist(conversation, true)) { removed.delete(id); return }
  if (!state.current()) return
  attachmentErrors.value.delete(id)
  chatConversations.value = chatConversations.value.filter(row => row.id !== id)
  if (chatActiveId.value === id) { chatActiveId.value = sortedChats.value[0]?.id || ''; if (!chatActiveId.value) newChat() }
}
export async function renameChat(id: string, title: string) {
  const conversation = chatConversations.value.find(row => row.id === id)
  if (!conversation || !title.trim()) return
  conversation.title = title.trim().slice(0, 80); conversation.updatedAt = Date.now()
  await persist(conversation)
}
export async function saveChatDraft() { if (activeChat.value && chatReady.value && !chatStorageError.value) await persist(activeChat.value) }

function attachmentBytes(conversation: StudioChatConversation) {
  const attachments = conversation.messages.flatMap(message => message.attachments || []).concat(conversation.draftAttachments || [])
  return attachments.reduce((total, attachment) => total + studioChatAttachmentBytes(attachment), 0)
}

export async function addChatAttachments(files: File[]) {
  const conversation = activeChat.value
  if (!files.length || !conversation || !chatReady.value || chatStorageError.value || isChatRunning(conversation.id) || readingAttachments.value.has(conversation.id)) return
  const state = snapshot()
  const id = conversation.id
  attachmentErrors.value.delete(id)
  if (files.length + (conversation.draftAttachments?.length ?? 0) > studioChatAttachmentLimit) {
    attachmentErrors.value.set(id, t('studioChat.attachmentCount'))
    return
  }
  if (attachmentBytes(conversation) + files.reduce((total, file) => total + file.size, 0) > studioChatAttachmentTotalBytes) {
    attachmentErrors.value.set(id, t('studioChat.attachmentTotal'))
    return
  }
  readingAttachments.value.add(id)
  try {
    const attachments = await Promise.all(files.map(readStudioChatAttachment))
    if (!state.current() || removed.has(id)) return
    conversation.draftAttachments = [...(conversation.draftAttachments || []), ...attachments]
    await persist(conversation)
  } catch (error) {
    if (state.current() && !removed.has(id)) attachmentErrors.value.set(id, t(`studioChat.${errorMessage(error)}`))
  } finally {
    if (state.current()) readingAttachments.value.delete(id)
  }
}

export async function removeChatAttachment(index: number) {
  const conversation = activeChat.value
  if (!conversation?.draftAttachments || readingAttachments.value.has(conversation.id) || isChatRunning(conversation.id)) return
  conversation.draftAttachments.splice(index, 1)
  attachmentErrors.value.delete(conversation.id)
  await persist(conversation)
}

export async function retryChatSave() {
  const state = snapshot()
  if (!chatReady.value) { await reloadChatHistory(); return }
  chatStorageError.value = ''
  for (const conversation of chatConversations.value) {
    if (!state.current()) return
    if (!removed.has(conversation.id)) await persist(conversation)
  }
}

// The transport sends SSE comments even when the model has no tokens to emit.
// Track those separately so a healthy, slow generation can outlive five minutes
// while a relay sending only heartbeats cannot keep a conversation busy forever.
const CONNECTION_IDLE_MS = 5 * 60_000
const MODEL_IDLE_MS = 15 * 60_000

function watchChatActivity(controller: AbortController) {
  let lastActivity = Date.now()
  let lastProgress = lastActivity
  let timeoutKey: 'studioChat.timeout' | 'studioChat.modelTimeout' | undefined
  let timer: number
  function check() {
    const now = Date.now()
    const remaining = Math.min(lastActivity + CONNECTION_IDLE_MS, lastProgress + MODEL_IDLE_MS) - now
    if (remaining > 0) {
      timer = window.setTimeout(check, remaining)
    } else {
      timeoutKey = now - lastActivity >= CONNECTION_IDLE_MS ? 'studioChat.timeout' : 'studioChat.modelTimeout'
      controller.abort()
    }
  }
  timer = window.setTimeout(check, CONNECTION_IDLE_MS)
  return {
    activity(progress: boolean) {
      lastActivity = Date.now()
      if (progress) lastProgress = lastActivity
    },
    stop() { window.clearTimeout(timer) },
    get timeoutKey() { return timeoutKey }
  }
}

export async function sendChat(retry = false) {
  const conversation = activeChat.value, selected = chatKeys.value.find(key => key.id === chatKeyId.value)
  if (!conversation || !chatReady.value || isChatRunning(conversation.id) || readingAttachments.value.has(conversation.id) || chatStorageError.value || chatOptionsLoading.value || !selected || !chatModels.value.includes(chatModel.value)) return
  const state = snapshot(), model = chatModel.value, effort = chatEffort.value
  const last = conversation.messages.at(-1)
  if (retry && (!last || last.role !== 'assistant' || !['done', 'failed', 'stopped'].includes(last.status))) return
  const prompt = conversation.draft.trim()
  const attachments = conversation.draftAttachments
  if (!retry && ((!prompt && !attachments?.length) || prompt.length > 32000)) return
  const history = retry ? conversation.messages.slice(0, -1) : [...conversation.messages, {
    id: studioId(), role: 'user', content: prompt, status: 'done', attachments
  } satisfies StudioChatMessage]
  const context = history.filter(message => message.role === 'user' || message.status !== 'streaming' && Boolean(message.content))
    .map(({ role, content, attachments }) => ({ role, content, attachments }))
  if (context.length > 200 || context.some(message => message.content.length > 32000) || context.reduce((sum, message) => sum + message.content.length, 0) > 200000) {
    chatOptionsError.value = t('studioChat.contextTooLong'); return
  }
  const reply: StudioChatMessage = { id: studioId(), role: 'assistant', content: '', status: 'streaming', model, startedAt: Date.now() }
  conversation.messages = history
  conversation.messages.push(reply)
  // Use the reactive proxy for token updates after the plain object was inserted.
  const responseMessage = conversation.messages[conversation.messages.length - 1]
  if (!retry && !conversation.title) conversation.title = (prompt || attachments?.[0]?.name || '').slice(0, 48)
  conversation.updatedAt = Date.now()
  if (!retry) {
    conversation.draft = ''
    conversation.draftAttachments = undefined
    attachmentErrors.value.delete(conversation.id)
  }
  stoppedConversations.delete(conversation.id)
  chatOptionsError.value = ''
  const requestController = new AbortController()
  controllers.set(conversation.id, requestController)
  setRunning(conversation.id, true)
  const conversationId = conversation.id
  let watchdog: ReturnType<typeof watchChatActivity> | undefined
  let clientRequestId: string | undefined
  const pending = { content: '', reasoning: '' }
  let textTimer: number | undefined
  function flushText() {
    window.clearTimeout(textTimer)
    textTimer = undefined
    if (state.current() && !removed.has(conversationId)) {
      if (pending.content) responseMessage.content += pending.content
      if (pending.reasoning) responseMessage.reasoning = (responseMessage.reasoning || '') + pending.reasoning
    }
    pending.content = ''
    pending.reasoning = ''
  }
  function appendText(field: keyof typeof pending, text: string) {
    if (requestController.signal.aborted || !state.current() || removed.has(conversationId)) return
    const remaining = 200000 - (responseMessage[field]?.length || 0) - pending[field].length
    pending[field] += text.slice(0, remaining)
    if (field === 'content' && text.length > remaining) throw new Error(t('studioChat.replyTooLong'))
    if (!pending[field]) return
    if (!responseMessage[field]) flushText()
    else if (textTimer === undefined) textTimer = window.setTimeout(flushText, 50)
  }
  try {
    // Save the user message before starting a potentially billable request.
    if (!await persist(conversation) || !state.current() || removed.has(conversation.id) || requestController.signal.aborted) {
      responseMessage.status = 'stopped'; return
    }
    watchdog = watchChatActivity(requestController)
    const response = await fetch(`${window.location.origin}/api/v1/studio/chat`, {
      method: 'POST', headers: { Accept: 'text/event-stream, application/json', Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({ key_id: selected.id, model, ...(effort !== 'auto' ? { reasoning_effort: effort } : {}), messages: context }), signal: requestController.signal
    })
    watchdog.activity(false)
    const trace = response.headers.get('X-Client-Request-ID')
    if (trace && /^[a-zA-Z0-9._-]{1,64}$/.test(trace)) clientRequestId = trace
    const finishReason = await readStudioChatResponse(
      response, text => appendText('content', text), requestController.signal, watchdog.activity,
      text => appendText('reasoning', text)
    )
    flushText()
    if (state.current() && !removed.has(conversation.id)) {
      if (finishReason === 'length') throw new Error(t('studioChat.outputLimit'))
      if (!responseMessage.content) throw new Error(t('studioChat.emptyReply'))
      responseMessage.status = 'done'
    }
  } catch (error) {
    if (!state.current() || removed.has(conversation.id)) return
    responseMessage.status = stoppedConversations.has(conversation.id) && !watchdog?.timeoutKey ? 'stopped' : 'failed'
    if (responseMessage.status === 'failed') {
      responseMessage.error = watchdog?.timeoutKey ? t(watchdog.timeoutKey) : errorMessage(error)
      responseMessage.clientRequestId = clientRequestId
    }
  } finally {
    watchdog?.stop()
    flushText()
    if (state.current()) {
      if (!removed.has(conversation.id)) await persist(conversation)
      controllers.delete(conversation.id)
      stoppedConversations.delete(conversation.id)
      setRunning(conversation.id, false)
    }
  }
}
export function resetStudioChat() {
  epoch++; optionSequence++
  for (const requestController of controllers.values()) requestController.abort()
  controllers.clear(); initializing = undefined
  chatConversations.value = []; chatActiveId.value = ''; chatKeys.value = []; chatKeyId.value = null
  chatModels.value = []; chatModel.value = ''; chatEffort.value = 'auto'; runningConversationIds.value = new Set(); chatReady.value = false
  chatOptionsLoading.value = false; chatOptionsError.value = ''; chatStorageError.value = ''
  readingAttachments.value.clear(); attachmentErrors.value.clear()
  owner = ''; removed.clear(); stoppedConversations.clear(); persistence = Promise.resolve()
}
window.addEventListener('studio-session-ended', resetStudioChat)
