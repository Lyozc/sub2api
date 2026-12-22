import { computed, ref, watch } from 'vue'
import { i18n } from '@/i18n'
import { createStudioDefaultKey, creatingStudioKey, listChatModelsForKey, listStudioKeys, type StudioKeyOption } from './useAIPrompt'
import { sessionOwnerKey, StudioSessionChangedError } from './studioSession'
import { activeTab, clearRequestedStudioModel, requestedStudioModel } from './useInfiniteCanvas'
import { studioId } from './studioIdentity'
import { readStudioChatResponse } from './studioChatStream'
import { loadStudioChatHistory, saveStudioChatConversation, StudioChatConflictError, type StudioChatAlternative, type StudioChatConversation, type StudioChatMessage } from './studioChatStorage'
import { readStudioChatAttachment, studioChatAttachmentBytes, studioChatAttachmentLimit, studioChatAttachmentTotalBytes, type StudioChatAttachment } from './studioChatAttachments'
import { getStudioChatRole, studioChatRoles } from './studioChatRoles'
import { customChatRoles, getCustomChatRole, reloadCustomChatRoles, resolveStudioChatRole } from './studioCustomRoles'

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
export const savedChatRoleIds = ref<string[]>([])
export const chatComparingMessageIds = ref<Set<string>>(new Set())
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
const compareControllers = new Map<string, { conversationId: string; messageId: string; altId: string; controller: AbortController }>()
const stoppedCompareKeys = new Set<string>()
const GATEWAY_MESSAGE_MAX_CHARS = 32000
const GATEWAY_CONTEXT_MAX_CHARS = 200000
const GATEWAY_CONTEXT_MAX_MESSAGES = 200

function clampGatewayMessageContent(content: string): string {
  if (content.length <= GATEWAY_MESSAGE_MAX_CHARS) return content
  const marker = '\n\n…\n\n'
  const head = 18000
  const tail = GATEWAY_MESSAGE_MAX_CHARS - head - marker.length
  return `${content.slice(0, head)}${marker}${content.slice(-tail)}`
}

export const chatContextUsage = computed(() => {
  const conversation = activeChat.value
  if (!conversation) {
    return { chars: 0, maxChars: GATEWAY_CONTEXT_MAX_CHARS, messages: 0, maxMessages: GATEWAY_CONTEXT_MAX_MESSAGES, ratio: 0 }
  }
  const role = resolveStudioChatRole(conversation.roleId, t)
  const validMsgs = conversation.messages.filter(m => m.role === 'user' || (m.status !== 'streaming' && Boolean(m.content)))
  const messageCount = validMsgs.length + (role ? 1 : 0)
  const chars = (role ? role.system.length : 0) + validMsgs.reduce((sum, m) => sum + Math.min(m.content.length, GATEWAY_MESSAGE_MAX_CHARS), 0)
  const ratio = Math.min(1, Math.max(chars / GATEWAY_CONTEXT_MAX_CHARS, messageCount / GATEWAY_CONTEXT_MAX_MESSAGES))
  return { chars, maxChars: GATEWAY_CONTEXT_MAX_CHARS, messages: messageCount, maxMessages: GATEWAY_CONTEXT_MAX_MESSAGES, ratio }
})

function abortComparesForConversation(conversationId: string) {
  for (const [key, entry] of compareControllers) {
    if (entry.conversationId === conversationId) {
      stoppedCompareKeys.add(key)
      entry.controller.abort()
    }
  }
}

export function stopChatCompare(messageId: string, altId?: string) {
  for (const [key, entry] of compareControllers) {
    if (entry.messageId === messageId && (!altId || entry.altId === altId)) {
      stoppedCompareKeys.add(key)
      entry.controller.abort()
    }
  }
}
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

const favoritePrefix = (account: string) => `studio_text_chat_favorite:${account}:`
function loadSavedChatRoles() {
  try {
    const prefix = favoritePrefix(owner)
    const ids = [...studioChatRoles.map(role => role.id), ...customChatRoles.value.map(role => role.id)]
    savedChatRoleIds.value = ids.filter(id => localStorage.getItem(prefix + id) === '1')
  } catch { savedChatRoleIds.value = [] }
}

export function toggleSavedChatRole(roleId: string): boolean {
  if (!owner || owner !== sessionOwnerKey() || (!getStudioChatRole(roleId) && !getCustomChatRole(roleId))) return false
  const key = favoritePrefix(owner) + roleId
  try {
    if (localStorage.getItem(key) === '1') localStorage.removeItem(key)
    else localStorage.setItem(key, '1')
    loadSavedChatRoles()
    return true
  } catch { return false }
}

export async function setChatRole(roleId: string | null, draft?: string): Promise<boolean> {
  const conversation = activeChat.value
  if (!conversation || !chatReady.value || owner !== sessionOwnerKey() || chatStorageError.value || isChatRunning(conversation.id)) return false
  const role = resolveStudioChatRole(roleId, t)
  if (roleId !== null && !role) return false
  if (conversation.roleId === role?.id && (draft === undefined || conversation.draft === draft)) return true
  conversation.roleId = role?.id
  if (draft !== undefined) conversation.draft = draft
  conversation.updatedAt = Date.now()
  return persist(conversation)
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
      const models = (await listChatModelsForKey(selected.key)).filter(model => !/^(?:muse-image|muse-video|omni-1\.2-flash|veo-3\.1)(?:-|$)/i.test(model) && !/(embed|rerank|whisper|(?:^|[-_/])tts(?:$|[-_/])|moderation|transcrib|realtime)/i.test(model))
      if (!state.current() || sequence !== optionSequence) return
      chatModels.value = [...new Set(models)]
      let savedModel = ''
      try { savedModel = JSON.parse(localStorage.getItem(`studio_text_chat_settings:${state.account}`) || '{}').model } catch { /* Invalid preferences use the first model. */ }
      const pending = activeTab.value === 'conversation' ? requestedStudioModel.value : null
      const groupMatches = pending?.groupId == null || selected.group_id === pending.groupId
      const pendingMatch = pending && groupMatches ? models.find(m => m.toLowerCase() === pending.model.toLowerCase()) : undefined
      if (pendingMatch) {
        chatModel.value = pendingMatch
        clearRequestedStudioModel()
      } else {
        chatModel.value = models.includes(savedModel) ? savedModel : models[0] || ''
      }
    }
    if (state.current() && sequence === optionSequence) rememberSelection()
  } catch (error) {
    if (state.current() && sequence === optionSequence) chatOptionsError.value = errorMessage(error)
  } finally { if (state.current() && sequence === optionSequence) chatOptionsLoading.value = false }
}
watch(
  [chatKeys, chatModels, requestedStudioModel, activeTab, chatOptionsLoading],
  () => {
    const req = requestedStudioModel.value
    if (!req || activeTab.value !== 'conversation' || chatOptionsLoading.value) return
    if (req.groupId != null) {
      const currentKey = chatKeys.value.find(k => k.id === chatKeyId.value)
      if (!currentKey || currentKey.group_id !== req.groupId) {
        const groupKey = chatKeys.value.find(k => k.group_id === req.groupId)
        if (groupKey) {
          void selectChatKey(groupKey.id)
          return
        }
        if (chatKeys.value.length) {
          chatOptionsError.value = t('studioChat.requestedGroupNoKey')
          clearRequestedStudioModel()
        }
        return
      }
    }
    if (!chatModels.value.length) return
    const matched = chatModels.value.find(m => m.toLowerCase() === req.model.toLowerCase())
    if (matched) {
      selectChatModel(matched)
      clearRequestedStudioModel()
    } else if (req.groupId != null) {
      clearRequestedStudioModel()
    }
  },
  { immediate: true }
)
export { creatingStudioKey }

export async function quickCreateChatKey(): Promise<boolean> {
  const created = await createStudioDefaultKey()
  if (!created) return false
  await refreshChatOptions()
  if (created.id && chatKeys.value.some(k => k.id === created.id)) {
    await selectChatKey(created.id)
  } else if (created.id && created.key) {
    chatKeys.value = [created, ...chatKeys.value.filter(k => k.id !== created.id)]
    await selectChatKey(created.id)
  }
  return true
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-key-created', (event) => {
    const detail = (event as CustomEvent<StudioKeyOption | undefined>).detail
    if (!owner || owner !== sessionOwnerKey()) return
    void refreshChatOptions().then(() => {
      if (detail?.id && chatKeys.value.some(k => k.id === detail.id)) {
        void selectChatKey(detail.id)
      }
    })
  })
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
    const pendingReq = activeTab.value === 'conversation' ? requestedStudioModel.value : null
    const requestedGroupKey = pendingReq?.groupId != null ? keys.find(key => key.group_id === pendingReq.groupId) : undefined
    const targetKeyId = requestedGroupKey?.id || keys.find(key => key.id === savedId)?.id || keys[0]?.id || null
    await selectChatKey(targetKeyId)
    if (state.current() && sequence === optionSequence && pendingReq?.groupId != null && !requestedGroupKey && keys.length) {
      chatOptionsError.value = t('studioChat.requestedGroupNoKey')
      clearRequestedStudioModel()
    }
  } catch (error) {
    if (state.current() && sequence === optionSequence) { chatKeys.value = []; chatModels.value = []; chatModel.value = ''; chatOptionsError.value = errorMessage(error) }
  } finally { if (state.current() && sequence === optionSequence) chatOptionsLoading.value = false }
}
export async function reloadChatHistory() {
  if (chatBusy.value) return
  const state = snapshot()
  chatReady.value = false; chatStorageError.value = ''
  try {
    await persistence
    if (!state.current()) return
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
    reloadCustomChatRoles()
    loadSavedChatRoles()
    initializing = Promise.all([reloadChatHistory(), refreshChatOptions()]).then(() => {})
      .finally(() => { if (version === epoch) initializing = undefined })
  }
  return initializing
}
export function newChat() {
  if (!chatReady.value) return
  const empty = chatConversations.value.find(row => !row.roleId && !row.messages.length && !row.draft && !row.draftAttachments?.length && !row.revision && !readingAttachments.value.has(row.id))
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
  abortComparesForConversation(id)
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
  const role = resolveStudioChatRole(conversation.roleId, t)
  const context: { role: 'system' | StudioChatMessage['role']; content: string; attachments?: StudioChatAttachment[] }[] = history
    .filter(message => message.role === 'user' || message.status !== 'streaming' && Boolean(message.content))
    .map(({ role, content, attachments }) => ({
      role,
      // 历史 AI 超长回复超过网关单条 32k 限制时仅对上报上下文做首尾保留裁剪，避免整段对话永久“砖化”，本地仍保留完整原文。
      content: role === 'assistant' ? clampGatewayMessageContent(content) : content,
      attachments
    }))
  if (role) context.unshift({ role: 'system', content: role.system })
  if (context.length > GATEWAY_CONTEXT_MAX_MESSAGES || context.some(message => message.content.length > GATEWAY_MESSAGE_MAX_CHARS) || context.reduce((sum, message) => sum + message.content.length, 0) > GATEWAY_CONTEXT_MAX_CHARS) {
    chatOptionsError.value = t('studioChat.contextTooLong'); return
  }
  const reply: StudioChatMessage = { id: studioId(), role: 'assistant', roleId: role?.id, content: '', status: 'streaming', model, startedAt: Date.now() }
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

export async function editAndResendChatMessage(messageId: string, newContent: string) {
  const conversation = activeChat.value
  const trimmed = newContent.trim()
  const selected = chatKeys.value.find(key => key.id === chatKeyId.value)
  if (
    !conversation ||
    !trimmed ||
    !chatReady.value ||
    chatOptionsLoading.value ||
    isChatRunning(conversation.id) ||
    chatStorageError.value ||
    !selected ||
    !chatModels.value.includes(chatModel.value)
  ) return false
  const idx = conversation.messages.findIndex(m => m.id === messageId && m.role === 'user')
  if (idx < 0) return false
  const target = conversation.messages[idx]
  conversation.messages = conversation.messages.slice(0, idx)
  conversation.draft = trimmed.slice(0, 32000)
  conversation.draftAttachments = target.attachments ? [...target.attachments] : undefined
  if (idx === 0) conversation.title = trimmed.slice(0, 48)
  conversation.updatedAt = Date.now()
  await sendChat(false)
  return true
}

export async function forkChatFromMessage(messageId: string): Promise<StudioChatConversation | null> {
  const source = activeChat.value
  if (!source || !chatReady.value || chatStorageError.value) return null
  const idx = source.messages.findIndex(m => m.id === messageId)
  if (idx < 0) return null
  const now = Date.now()
  const baseTitle = (source.title || t('studioChat.untitled')).slice(0, 56)
  const clonedMessages: StudioChatMessage[] = JSON.parse(
    JSON.stringify(source.messages.slice(0, idx + 1), (key, val) => (key === 'reasoning' ? undefined : val))
  ).map((msg: StudioChatMessage) => ({
    ...msg,
    id: studioId(),
    status: msg.status === 'streaming' ? 'stopped' : msg.status
  }))
  const branched: StudioChatConversation = {
    id: studioId(),
    roleId: source.roleId,
    title: `${baseTitle} · ${t('studioChat.forkSuffix')}`.slice(0, 80),
    createdAt: now,
    updatedAt: now,
    revision: 0,
    draft: '',
    messages: clonedMessages
  }
  chatConversations.value.push(branched)
  chatActiveId.value = branched.id
  await persist(branched)
  return branched
}

function setComparing(messageId: string, on: boolean) {
  const next = new Set(chatComparingMessageIds.value)
  if (on) next.add(messageId)
  else next.delete(messageId)
  chatComparingMessageIds.value = next
}

export async function compareChatReplyWithModel(messageId: string, targetModel: string) {
  const conversation = activeChat.value
  const selected = chatKeys.value.find(key => key.id === chatKeyId.value)
  if (!conversation || !selected || !chatReady.value || chatStorageError.value || !chatModels.value.includes(targetModel)) return
  const idx = conversation.messages.findIndex(m => m.id === messageId && m.role === 'assistant')
  if (idx < 1) return
  const targetMessage = conversation.messages[idx]
  if (targetMessage.status === 'streaming') return
  const state = snapshot(), effort = chatEffort.value, conversationId = conversation.id
  const prefix = conversation.messages.slice(0, idx)
  const role = resolveStudioChatRole(targetMessage.roleId ?? conversation.roleId, t)
  const context: { role: 'system' | StudioChatMessage['role']; content: string; attachments?: StudioChatAttachment[] }[] = prefix
    .filter(message => message.role === 'user' || (message.status !== 'streaming' && Boolean(message.content)))
    .map(({ role, content, attachments }) => ({
      role,
      content: role === 'assistant' ? clampGatewayMessageContent(content) : content,
      attachments
    }))
  if (role) context.unshift({ role: 'system', content: role.system })
  if (context.length > GATEWAY_CONTEXT_MAX_MESSAGES || context.some(message => message.content.length > GATEWAY_MESSAGE_MAX_CHARS) || context.reduce((sum, message) => sum + message.content.length, 0) > GATEWAY_CONTEXT_MAX_CHARS) {
    chatOptionsError.value = t('studioChat.contextTooLong')
    return
  }
  const alt: StudioChatAlternative = {
    id: studioId(),
    model: targetModel,
    content: '',
    status: 'streaming',
    startedAt: Date.now()
  }
  targetMessage.alternatives = [...(targetMessage.alternatives || []).filter(a => a.model !== targetModel), alt]
  const liveAlt = targetMessage.alternatives[targetMessage.alternatives.length - 1]
  const controller = new AbortController()
  const compareKey = `${messageId}:${alt.id}`
  compareControllers.set(compareKey, { conversationId, messageId, altId: alt.id, controller })
  stoppedCompareKeys.delete(compareKey)
  setComparing(messageId, true)
  const watchdog = watchChatActivity(controller)
  try {
    const response = await fetch(`${window.location.origin}/api/v1/studio/chat`, {
      method: 'POST',
      headers: {
        Accept: 'text/event-stream, application/json',
        Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}`,
        'Content-Type': 'application/json'
      },
      body: JSON.stringify({
        key_id: selected.id,
        model: targetModel,
        ...(effort !== 'auto' ? { reasoning_effort: effort } : {}),
        messages: context
      }),
      signal: controller.signal
    })
    watchdog.activity(false)
    const finishReason = await readStudioChatResponse(
      response,
      text => {
        if (state.current() && !removed.has(conversationId) && liveAlt.content.length < 200000) {
          liveAlt.content += text
        }
      },
      controller.signal,
      watchdog.activity,
      text => {
        if (state.current() && !removed.has(conversationId)) {
          liveAlt.reasoning = (liveAlt.reasoning || '') + text
        }
      }
    )
    if (state.current() && !removed.has(conversationId)) {
      if (finishReason === 'length') throw new Error(t('studioChat.outputLimit'))
      if (!liveAlt.content) throw new Error(t('studioChat.emptyReply'))
      liveAlt.status = 'done'
    }
  } catch (error) {
    if (!state.current() || removed.has(conversationId)) return
    if (stoppedCompareKeys.has(compareKey) && !watchdog.timeoutKey) {
      liveAlt.status = 'stopped'
    } else {
      liveAlt.status = 'failed'
      liveAlt.error = watchdog.timeoutKey ? t(watchdog.timeoutKey) : errorMessage(error)
    }
  } finally {
    watchdog.stop()
    compareControllers.delete(compareKey)
    stoppedCompareKeys.delete(compareKey)
    if (state.current()) {
      const stillComparing = [...compareControllers.values()].some(entry => entry.messageId === messageId)
      if (!stillComparing) setComparing(messageId, false)
      if (!removed.has(conversationId)) await persist(conversation)
    }
  }
}

export async function deleteChatMessage(messageId: string): Promise<boolean> {
  const conversation = activeChat.value
  if (!conversation || !chatReady.value || isChatRunning(conversation.id) || chatStorageError.value) return false
  const idx = conversation.messages.findIndex(m => m.id === messageId)
  if (idx < 0) return false
  stopChatCompare(messageId)
  conversation.messages = conversation.messages.filter(m => m.id !== messageId)
  conversation.updatedAt = Date.now()
  chatOptionsError.value = ''
  return persist(conversation)
}

export async function continueChatWithSummary(): Promise<StudioChatConversation | null> {
  const source = activeChat.value
  if (!source || !chatReady.value || chatStorageError.value || !source.messages.length) return null
  const recent = source.messages.filter(m => m.content.trim()).slice(-6)
  const digestLines = recent.map(m => {
    const speaker = m.role === 'user' ? t('studioChat.you') : (m.model || t('studioChat.assistant'))
    const body = m.content.trim().replace(/\s+/g, ' ').slice(0, 520)
    return `- ${speaker}: ${body}${m.content.trim().length > 520 ? '…' : ''}`
  })
  const draft = `${t('studioChat.continueDigestHeader', { title: source.title || t('studioChat.untitled') })}\n\n${digestLines.join('\n')}\n\n${t('studioChat.continueDigestPrompt')}`.slice(0, 6000)
  const now = Date.now()
  const baseTitle = (source.title || t('studioChat.untitled')).slice(0, 56)
  const next: StudioChatConversation = {
    id: studioId(),
    roleId: source.roleId,
    title: `${baseTitle} · ${t('studioChat.continueSuffix')}`.slice(0, 80),
    createdAt: now,
    updatedAt: now,
    revision: 0,
    draft,
    messages: []
  }
  chatConversations.value.push(next)
  chatActiveId.value = next.id
  chatOptionsError.value = ''
  await persist(next)
  return next
}

export async function adoptChatAlternative(messageId: string, altId: string): Promise<string | null> {
  const conversation = activeChat.value
  if (!conversation || !chatReady.value || chatStorageError.value) return null
  const message = conversation.messages.find(m => m.id === messageId && m.role === 'assistant')
  if (!message?.alternatives?.length) return null
  const altIndex = message.alternatives.findIndex(a => a.id === altId)
  if (altIndex < 0) return null
  const chosen = message.alternatives[altIndex]
  if (!chosen.content && chosen.status !== 'done') return null
  const previousAsAlt: StudioChatAlternative = {
    id: studioId(),
    model: message.model || t('studioChat.assistant'),
    content: message.content,
    reasoning: message.reasoning,
    status: message.status,
    error: message.error,
    startedAt: message.startedAt
  }
  const others = message.alternatives.filter((_, i) => i !== altIndex)
  message.model = chosen.model
  message.content = chosen.content
  message.reasoning = chosen.reasoning
  message.status = chosen.status
  message.error = chosen.error
  message.alternatives = [previousAsAlt, ...others]
  conversation.updatedAt = Date.now()
  await persist(conversation)
  return chosen.model
}

export async function dismissChatAlternative(messageId: string, altId: string) {
  const conversation = activeChat.value
  if (!conversation || !chatReady.value || chatStorageError.value) return
  const message = conversation.messages.find(m => m.id === messageId && m.role === 'assistant')
  if (!message?.alternatives?.length) return
  message.alternatives = message.alternatives.filter(a => a.id !== altId)
  if (!message.alternatives.length) message.alternatives = undefined
  conversation.updatedAt = Date.now()
  await persist(conversation)
}

export function buildChatMarkdown(conversation: StudioChatConversation): string {
  const title = conversation.title || t('studioChat.untitled')
  const role = resolveStudioChatRole(conversation.roleId, t)
  const lines: string[] = [`# ${title}`, '']
  if (role) {
    lines.push(`> ${t('studioChatRoles.current', { name: role.name })}`, '')
  }
  for (const msg of conversation.messages) {
    const heading = msg.role === 'user' ? t('studioChat.you') : (msg.model || t('studioChat.assistant'))
    lines.push(`## ${heading}`, '', msg.content || '', '')
  }
  return lines.join('\n').trim() + '\n'
}

export function exportChatAsMarkdown(conversation: StudioChatConversation): boolean {
  if (!conversation.messages.length || typeof document === 'undefined') return false
  const md = buildChatMarkdown(conversation)
  const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const safeName = (conversation.title || 'studio-chat').replace(/[\\/:*?"<>|]+/g, '-').slice(0, 60)
  const a = document.createElement('a')
  a.href = url
  a.download = `${safeName}.md`
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  return true
}
export function resetStudioChat() {
  epoch++; optionSequence++
  for (const requestController of controllers.values()) requestController.abort()
  controllers.clear(); initializing = undefined
  for (const entry of compareControllers.values()) entry.controller.abort()
  compareControllers.clear(); stoppedCompareKeys.clear()
  chatConversations.value = []; chatActiveId.value = ''; chatKeys.value = []; chatKeyId.value = null
  chatModels.value = []; chatModel.value = ''; chatEffort.value = 'auto'; runningConversationIds.value = new Set(); chatComparingMessageIds.value = new Set(); chatReady.value = false
  chatOptionsLoading.value = false; chatOptionsError.value = ''; chatStorageError.value = ''
  readingAttachments.value.clear(); attachmentErrors.value.clear()
  savedChatRoleIds.value = []
  owner = ''; removed.clear(); stoppedConversations.clear(); persistence = Promise.resolve()
}
window.addEventListener('studio-session-ended', resetStudioChat)
window.addEventListener('storage', event => {
  if (owner && event.key?.startsWith(favoritePrefix(owner)) && owner === sessionOwnerKey()) loadSavedChatRoles()
})
