<template>
  <section class="text-chat" :aria-label="t('canvas.tabConversation')">
    <aside v-if="!sidebarCollapsed" class="studio-panel text-chat-sidebar" :aria-label="t('studioChat.history')">
      <StudioChatHistory :show-create="false" />
    </aside>
    <Teleport to="body">
      <div v-if="historyOpen" class="studio-shell chat-history-overlay" :data-studio-theme="studioTheme" @click.self="historyOpen = false">
        <aside ref="historyDialog" class="studio-panel chat-history-drawer" role="dialog" aria-modal="true" :aria-label="t('studioChat.history')" tabindex="-1"><StudioChatHistory closable @close="historyOpen = false" @navigate="historyOpen = false" /></aside>
      </div>
    </Teleport>
    <main
      class="studio-panel text-chat-main"
      :class="{ 'is-pollo-hero': isHeroEmpty, 'has-chat-sky': !isHeroEmpty && cloud?.enabled.value && !focusReading }"
      @dragenter.prevent="onDragEnter"
      @dragover.prevent="onDragOver"
      @dragleave="onDragLeave"
      @drop.prevent="onDropAttachments"
    >
      <div v-if="dragOver" class="chat-drop-overlay" aria-hidden="true">
        <Icon name="upload" size="md" />
        <span>{{ t('studioChat.dropAttachments') }}</span>
      </div>
      <header v-if="!isHeroEmpty" class="text-chat-head">
        <div class="chat-head-identity">
          <div class="chat-head-text"><h1 :title="activeChat?.title || t('studioChat.untitled')">{{ activeChat?.title || t('studioChat.untitled') }}</h1><p role="status"><span class="studio-dot" :class="{ 'studio-dot--ok': chatReady && !chatActiveBusy && !chatOptionsError && !chatStorageError }" aria-hidden="true"></span>{{ t(chatActiveBusy ? 'studioChat.replying' : chatOptionsLoading ? 'studioChat.loadingModels' : chatReady ? 'studioChat.ready' : 'studioChat.loading') }}</p></div>
        </div>
        <div class="chat-head-tools">
          <button
            v-if="cloud?.enabled.value"
            type="button"
            class="studio-btn studio-btn--ghost studio-btn--sm"
            data-testid="chat-focus-reading"
            :aria-pressed="focusReading"
            :aria-label="t('studioChat.focusReading')"
            :title="t('studioChat.focusReading')"
            @click="focusReading = !focusReading"
          >
            <Icon name="book" size="sm" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('studioChat.focusReading') }}</span>
          </button>
          <button
            v-if="activeChat?.messages.length"
            type="button"
            class="studio-btn studio-btn--ghost studio-btn--sm"
            data-testid="chat-export-md"
            :aria-label="t('studioChat.exportMarkdown')"
            :title="t('studioChat.exportMarkdown')"
            @click="exportActiveMarkdown"
          >
            <Icon name="download" size="xs" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('studioChat.exportMarkdown') }}</span>
          </button>
        </div>
      </header>
      <div v-if="chatOptionsError" role="alert" class="studio-alert text-chat-alert">{{ chatOptionsError }}<button type="button" class="underline" @click="refreshChatOptions">{{ t('common.retry') }}</button></div>
      <div v-if="chatStorageError" role="alert" class="studio-alert text-chat-alert"><span>{{ chatStorageError }}</span><button type="button" class="underline" :disabled="chatBusy" @click="retryChatSave">{{ t('studioChat.retrySave') }}</button><button type="button" class="underline" :disabled="chatBusy" @click="reloadHistory">{{ t('studioChat.reloadHistory') }}</button></div>
      <div v-if="backgroundChatId" class="text-chat-background" role="status"><span>{{ t('studioChat.backgroundReply') }}</span><button type="button" class="underline" @click="selectChat(backgroundChatId)">{{ t('studioChat.viewReply') }}</button></div>

      <!-- 空对话首页：头像 + 标题 + 一句说明 -->
      <StudioPolloHeroHeader v-if="isHeroEmpty" mascot :title="t('studioAgentHome.title')" :subtitle="t('studioAgentHome.subtitle')" />

      <div v-if="!isHeroEmpty" class="text-chat-thread">
        <div ref="scroller" class="studio-scroll text-chat-messages" role="log" :aria-label="t('studioChat.messages')" aria-live="polite" @scroll="trackScroll">
          <div v-if="!chatReady && !chatStorageError" class="studio-empty" role="status"><p class="studio-note">{{ t('studioChat.loading') }}</p></div>
          <div v-else class="chat-message-list">
            <StudioChatMessageRow
              v-for="(message, index) in activeChat?.messages || []"
              :key="message.id"
              :message="message"
              :last="index === (activeChat?.messages.length || 0) - 1"
              :retry-disabled="chatActiveBusy || !!chatStorageError"
              :copied="copied === message.id"
              :preview-visible="!!htmlPreview[message.id]"
              :preview-created="!!htmlPreviewCreated[message.id]"
              :zoomed="htmlZoomId === message.id"
              :available-models="chatModels"
              :comparing="chatComparingMessageIds.has(message.id)"
              @copy="copy(message.id, message.content)"
              @toggle-preview="toggleHtmlPreview(message.id)"
              @toggle-zoom="toggleHtmlZoom(message.id, $event)"
              @exit-zoom="exitHtmlZoom"
              @frame="registerHtmlFrame(message.id, $event)"
              @retry="sendChat(true)"
              @edit-resend="onEditAndResend(message.id, $event)"
              @fork="onForkMessage(message.id)"
              @compare="onCompareMessage(message.id, $event)"
              @adopt-alt="onAdoptAlternative(message.id, $event)"
              @dismiss-alt="dismissChatAlternative(message.id, $event)"
              @stop-alt="stopChatCompare(message.id, $event)"
              @delete-msg="onDeleteMessage(message.id)"
              @queue-video-shots="onQueueVideoShots"
            />
          </div>
        </div>
        <button v-if="!atBottom && activeChat?.messages.length" type="button" class="studio-icon-btn chat-latest" :aria-label="t('studioChat.latest')" :title="t('studioChat.latest')" @click="scrollToBottom"><Icon name="arrowDown" size="sm" /></button>
      </div>

      <div class="text-chat-composer">
        <div class="chat-composer-content">
          <div v-if="chatReady && !chatOptionsLoading && !chatKeys.length" class="chat-no-key mb-4">
            <p>{{ t('studioChat.noKeys') }}</p>
            <div class="chat-no-key-actions">
              <button
                type="button"
                class="studio-btn studio-btn--primary"
                data-testid="chat-quick-create-key"
                :disabled="creatingStudioKey"
                @click="quickCreateChatKey"
              >
                <Icon name="plus" size="xs" aria-hidden="true" />
                <span>{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKey') }}</span>
              </button>
              <RouterLink class="studio-btn studio-btn--ghost" to="/keys">{{ t('studioChat.manageKeys') }}</RouterLink>
            </div>
          </div>
          <div v-else-if="chatReady && !chatOptionsLoading && chatKeys.length && !chatModels.length" class="chat-no-key chat-model-recovery mb-4" role="alert">
            <p>{{ t('studioChat.noModelsRecovery') }}</p>
            <button type="button" class="studio-btn studio-btn--ghost studio-btn--sm min-h-[32px]" :disabled="chatOptionsLoading" @click="refreshChatOptions">
              <Icon name="refresh" size="xs" aria-hidden="true" />{{ t('studioChat.retryModels') }}
            </button>
          </div>
          <StudioChatRoles
            v-if="activeChat && !isHeroEmpty"
            :key="activeChat.id"
            :role-id="activeChat.roleId"
            :saved-ids="savedChatRoleIds"
            :disabled="!chatReady || chatActiveBusy || !!chatStorageError"
            @select="setChatRole"
            @toggle-saved="toggleRoleSaved"
            @example="applyRoleExample"
          />
          <form class="chat-input-box pollo-omni-box" @submit.prevent="sendChat()">
            <StudioCloudTabs v-if="isHeroEmpty" />
            <StudioSlashMenu
              ref="slashMenu"
              :model-value="draft"
              mode="chat"
              :disabled="!chatReady || chatActiveBusy || !!chatStorageError"
              @insert-prompt="onSlashPrompt"
              @action="onSlashAction"
            />
            <input ref="attachmentInput" type="file" multiple hidden data-testid="chat-attachment-input" :accept="studioChatAttachmentAccept" @change="pickAttachments" />
            <StudioChatAttachments v-if="activeChat?.draftAttachments?.length" :attachments="activeChat.draftAttachments" :disabled="!canAttach" editable @remove="removeChatAttachment" />
            <p v-if="chatAttachmentError" class="chat-attachment-error" role="alert">{{ chatAttachmentError }}</p>
            <p v-else-if="chatAttachmentsLoading" class="studio-note" role="status">{{ t('studioChat.readingAttachments') }}</p>

            <div class="pollo-omni-top">
              <button
                type="button"
                class="pollo-ref-slot chat-attach"
                data-testid="chat-attach"
                :aria-label="t('studioChat.addAttachments')"
                :title="t('studioChat.attachmentHint')"
                :disabled="!canAttach"
                @click="attachmentInput?.click()"
              ><Icon name="plus" size="md" /></button>
              <textarea ref="input" v-model="draft" rows="2" maxlength="32000" data-testid="chat-input" :aria-label="t('studioChat.input')" :placeholder="t(isHeroEmpty ? 'studioAgentHome.placeholder' : 'studioChat.placeholder')" :disabled="!chatReady" @blur="saveChatDraft" @keydown="onKeydown" @paste="pasteAttachments"></textarea>
            </div>

            <div class="chat-composer-bottom pollo-omni-bar">
              <div class="text-chat-options">
                <StudioChatRoles
                  v-if="activeChat && isHeroEmpty"
                  :key="`hero-${activeChat.id}`"
                  hide-skills
                  :role-id="activeChat.roleId"
                  :saved-ids="savedChatRoleIds"
                  :disabled="!chatReady || chatActiveBusy || !!chatStorageError"
                  @select="setChatRole"
                  @toggle-saved="toggleRoleSaved"
                  @example="applyRoleExample"
                />
                <ChatDrawToolbarSelect
                  testid="chat-model"
                  hide-label-on-mobile
                  :menu-min-width="240"
                  :model-value="chatModel"
                  :options="chatModelOptions"
                  :label="t('studioChat.model')"
                  :disabled="chatOptionsLoading || !chatModels.length"
                  :empty-text="t(chatOptionsLoading ? 'studioChat.loadingModels' : 'studioChat.noModels')"
                  @change="onSelectChatModel"
                />
                <span class="pollo-sep" aria-hidden="true"></span>
                <ChatDrawToolbarSelect
                  testid="chat-effort"
                  hide-label-on-mobile
                  :menu-min-width="144"
                  :model-value="chatEffort"
                  :options="effortOptions"
                  :label="t('studioChat.effort')"
                  :disabled="chatOptionsLoading"
                  @change="onSelectChatEffort"
                />
                <span class="pollo-sep" aria-hidden="true"></span>
                <StudioPromptPicker
                  testid="chat-prompt-picker"
                  :disabled="!chatReady || chatActiveBusy || !!chatStorageError"
                  @pick="insertPromptFromPicker"
                />
                <span class="pollo-sep" aria-hidden="true"></span>
                <button
                  v-if="!isHeroEmpty && !chatKeys.length && !chatOptionsLoading"
                  type="button"
                  class="pollo-inline-btn is-active"
                  :disabled="creatingStudioKey"
                  @click="quickCreateChatKey"
                >
                  <Icon name="plus" size="xs" aria-hidden="true" />
                  <span>{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKeyShort') }}</span>
                </button>
                <ChatDrawToolbarSelect
                  v-else
                  testid="chat-key"
                  hide-label-on-mobile
                  :menu-min-width="180"
                  :model-value="chatKeyId"
                  :options="chatKeyOptions"
                  :label="t('studioChat.apiKey')"
                  :disabled="chatOptionsLoading"
                  :empty-text="t('studioChat.chooseKey')"
                  @change="onSelectChatKey"
                />
                <button type="button" class="pollo-inline-btn chat-refresh" :disabled="chatOptionsLoading" :aria-label="t('studioChat.refresh')" :title="t('studioChat.refresh')" @click="refreshChatOptions"><Icon name="refresh" size="xs" /></button>
              </div>
              <button v-if="chatActiveBusy" type="button" class="chat-submit is-stop" data-testid="chat-stop" :aria-label="t('studioChat.stop')" :title="t('studioChat.stop')" @click="stopChat()"><span class="chat-stop-icon" aria-hidden="true"></span></button>
              <button v-else type="submit" class="chat-submit pollo-send-pill is-labeled" data-testid="chat-send" :aria-label="t('studioChat.send')" :title="sendDisabledReason || t('studioChat.send')" :disabled="!canSend"><Icon name="arrowUp" size="sm" /><span>{{ t('studioChat.send') }}</span></button>
            </div>
          </form>
          <div v-if="!isHeroEmpty" class="chat-composer-footer">
            <p class="chat-composer-note">{{ t('studioChat.billingNote') }}</p>
            <div
              v-if="showContextMeter"
              class="chat-context-meter"
              :class="{ 'is-warn': chatContextUsage.ratio >= 0.8, 'is-danger': chatContextUsage.ratio >= 0.95 }"
              data-testid="chat-context-meter"
            >
              <span class="tabular-nums">{{ t('studioChat.contextUsage', { pct: Math.round(chatContextUsage.ratio * 100) }) }}</span>
              <button
                type="button"
                class="chat-context-continue"
                data-testid="chat-continue-summary"
                :disabled="chatActiveBusy"
                @click="onContinueWithSummary"
              >
                {{ t('studioChat.continueCompact') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <StudioCloudGallery v-if="isHeroEmpty && cloud?.enabled.value && activeTab === 'conversation'" mode="conversation" @skill="useSkill" />
      <StudioAgentHome
        v-if="isHeroEmpty"
        :role-id="activeChat?.roleId"
        :disabled="!chatReady || chatActiveBusy || !!chatStorageError"
        @select-role="onSelectHeroRole"
        @use="useSkill"
      />
    </main>
  </section>
</template>
<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import StudioPolloHeroHeader from './StudioPolloHeroHeader.vue'
import StudioCloudTabs from './StudioCloudTabs.vue'
import StudioCloudGallery from './StudioCloudGallery.vue'
import { useCloud, useCloudStart } from './studioCloud'
import StudioAgentHome from './StudioAgentHome.vue'
import StudioChatHistory from './StudioChatHistory.vue'
import StudioChatMessageRow from './StudioChatMessageRow.vue'
import StudioChatAttachments from './StudioChatAttachments.vue'
import StudioChatRoles from './StudioChatRoles.vue'
import StudioPromptPicker from './StudioPromptPicker.vue'
import StudioSlashMenu, { type SlashActionName } from './StudioSlashMenu.vue'
import ChatDrawToolbarSelect from './chatdraw/ChatDrawToolbarSelect.vue'
import type { ToolbarOption, ToolbarValue } from './chatdraw/format'
import type { StudioChatRoleId } from '@/composables/studioChatRoles'
import { useAppStore } from '@/stores/app'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { shouldSendOnKeydown, studioPreferences } from '@/composables/useStudioPreferences'
import { registerStudioTopbar } from '@/composables/useStudioTopbar'
import { studioChatAttachmentAccept } from '@/composables/studioChatAttachments'
import { activeTab, studioTheme } from '@/composables/useInfiniteCanvas'
import { enqueueVideoStoryboardShots } from '@/composables/studioVideoQueue'
import { activeChat, addChatAttachments, adoptChatAlternative, CHAT_EFFORTS, chatActiveBusy, chatActiveId, chatAttachmentError, chatAttachmentsLoading, chatBusy, chatComparingMessageIds, chatContextUsage, chatEffort, chatKeyId, chatKeys, chatModel, chatModels, chatOptionsError, chatOptionsLoading, chatReady, chatRunningIds, chatStorageError, compareChatReplyWithModel, continueChatWithSummary, creatingStudioKey, deleteChatMessage, dismissChatAlternative, editAndResendChatMessage, exportChatAsMarkdown, forkChatFromMessage, initStudioChat, newChat, quickCreateChatKey, refreshChatOptions, reloadChatHistory, removeChatAttachment, retryChatSave, saveChatDraft, savedChatRoleIds, selectChat, selectChatEffort, selectChatKey, selectChatModel, sendChat, setChatRole, sortedChats, stopChat, stopChatCompare, toggleSavedChatRole, type StudioChatEffort } from '@/composables/useStudioChat'
import './studio-shell.css'
const LS_CHAT_SIDEBAR = 'pollo_chat_rail_open'
const { t } = useI18n(), app = useAppStore()
const scroller = ref<HTMLElement>(), input = ref<HTMLTextAreaElement>(), atBottom = ref(true), historyOpen = ref(false), historyDialog = ref<HTMLElement>(), copied = ref(''), dragOver = ref(false)
let copyTimer: number | undefined
const attachmentInput = ref<HTMLInputElement>()
const htmlPreview = ref<Record<string, boolean>>({})
const htmlPreviewCreated = ref<Record<string, boolean>>({})
const htmlZoomId = ref('')
const storedSidebarPref = localStorage.getItem(LS_CHAT_SIDEBAR)
const sidebarCollapsed = ref(storedSidebarPref === null ? !studioPreferences.autoOpenHistory : storedSidebarPref !== '1')
function setSidebarCollapsed(value: boolean) {
  sidebarCollapsed.value = value
  try { localStorage.setItem(LS_CHAT_SIDEBAR, value ? '0' : '1') } catch { /* Ignore storage failures */ }
}
const isCompactRail = () => typeof window !== 'undefined' && window.matchMedia('(max-width: 1023px)').matches
function toggleChatHistory() {
  if (isCompactRail()) historyOpen.value = !historyOpen.value
  else setSidebarCollapsed(!sidebarCollapsed.value)
}
const chatHistoryCount = computed(() => sortedChats.value.filter(chat => chat.messages.length > 0).length)
const cloud = useCloud()
const focusReading = useLocalStorage('studio-chat-focus-reading', false)
const isHeroEmpty = computed(() => chatReady.value && !chatStorageError.value && !activeChat.value?.messages.length)
const showContextMeter = computed(() =>
  !isHeroEmpty.value && (chatContextUsage.value.ratio >= 0.55 || chatOptionsError.value === t('studioChat.contextTooLong'))
)
const effortLabels: Record<StudioChatEffort, string> = {
  auto: 'studioChat.effortAuto',
  off: 'studioChat.effortOff',
  low: 'studioChat.effortLow',
  medium: 'studioChat.effortMedium',
  high: 'studioChat.effortHigh',
  max: 'studioChat.effortMax',
}
const effortOptions = computed<ToolbarOption[]>(() => CHAT_EFFORTS.map(value => ({ value, label: t(effortLabels[value]) })))
const chatKeyOptions = computed<ToolbarOption[]>(() => chatKeys.value.map(k => ({ value: k.id, label: k.name })))
const chatModelOptions = computed<ToolbarOption[]>(() => chatModels.value.map(m => ({ value: m, label: m })))
function onSelectChatKey(value: ToolbarValue) {
  void selectChatKey(value === null || value === '' ? null : Number(value))
}
function onSelectChatModel(value: ToolbarValue) {
  if (typeof value === 'string') selectChatModel(value)
}
function onSelectChatEffort(value: ToolbarValue) {
  if (typeof value === 'string') selectChatEffort(value as StudioChatEffort)
}
let zoomOrigin: HTMLElement | null = null
const htmlFrames = new Map<string, HTMLElement>()
const zoomDialog = computed(() => htmlZoomId.value ? htmlFrames.get(htmlZoomId.value) : undefined)
useStudioDialog(zoomDialog, exitHtmlZoom, computed(() => Boolean(htmlZoomId.value)))
useStudioDialog(historyDialog, () => { historyOpen.value = false }, historyOpen)
const draft = computed({ get: () => activeChat.value?.draft || '', set: value => { if (activeChat.value) activeChat.value.draft = value } })
const backgroundChatId = computed(() => chatRunningIds.value.find(id => id !== chatActiveId.value) || '')
const canAttach = computed(() => chatReady.value && !chatActiveBusy.value && !chatAttachmentsLoading.value && !chatStorageError.value)
const canSend = computed(() => canAttach.value && !chatOptionsLoading.value && !!chatKeyId.value && chatModels.value.includes(chatModel.value) && Boolean(draft.value.trim() || activeChat.value?.draftAttachments?.length))
const sendDisabledReason = computed(() => {
  if (canSend.value) return ''
  if (chatActiveBusy.value || chatAttachmentsLoading.value) return t('canvas.sendBlockedBusy')
  if (!chatKeyId.value) return t('canvas.sendBlockedNoKey')
  if (chatOptionsLoading.value || !chatModels.value.includes(chatModel.value)) return t('canvas.sendBlockedNoModel')
  if (!draft.value.trim() && !activeChat.value?.draftAttachments?.length) return t('canvas.sendBlockedNoPrompt')
  return ''
})
function pickAttachments(event: Event) {
  const picker = event.target as HTMLInputElement
  const files = Array.from(picker.files || [])
  picker.value = ''
  void addChatAttachments(files)
}
function pasteAttachments(event: ClipboardEvent) {
  const clipboard = event.clipboardData
  if (!clipboard || !canAttach.value) return
  const files = Array.from(clipboard.files)
  if (!files.length) return
  if (!clipboard.types.includes('text/plain')) event.preventDefault()
  void addChatAttachments(files)
}
function onDragEnter(event: DragEvent) {
  if (canAttach.value && event.dataTransfer?.types.includes('Files')) dragOver.value = true
}
function onDragOver(event: DragEvent) {
  if (canAttach.value && event.dataTransfer?.types.includes('Files')) dragOver.value = true
}
function onDragLeave(event: DragEvent) {
  const next = event.relatedTarget as Node | null
  if (!next || !(event.currentTarget as HTMLElement).contains(next)) dragOver.value = false
}
function onDropAttachments(event: DragEvent) {
  dragOver.value = false
  if (!canAttach.value) return
  const files = Array.from(event.dataTransfer?.files || [])
  if (files.length) void addChatAttachments(files)
}
function toggleHtmlPreview(messageId: string) {
  htmlPreviewCreated.value[messageId] = true
  htmlPreview.value[messageId] = !htmlPreview.value[messageId]
  if (!htmlPreview.value[messageId] && htmlZoomId.value === messageId) exitHtmlZoom()
}
function registerHtmlFrame(messageId: string, element: unknown) {
  if (element instanceof HTMLElement) htmlFrames.set(messageId, element)
  else htmlFrames.delete(messageId)
}
function toggleHtmlZoom(messageId: string, event?: Event) {
  if (htmlZoomId.value === messageId) { exitHtmlZoom(); return }
  zoomOrigin = (event?.currentTarget as HTMLElement) ?? null
  htmlZoomId.value = messageId
  void nextTick(() => document.querySelector<HTMLElement>('.chat-html-frame.is-zoomed .chat-html-exit')?.focus())
}
function exitHtmlZoom() {
  if (!htmlZoomId.value) return
  htmlZoomId.value = ''
  const origin = zoomOrigin
  zoomOrigin = null
  void nextTick(() => origin?.focus())
}
function trackScroll() { const element = scroller.value; if (element) atBottom.value = element.scrollHeight - element.scrollTop - element.clientHeight < 90 }
function scrollToBottom() { if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight; atBottom.value = true }
watch(() => [chatActiveId.value, activeChat.value?.messages.length], async () => { await nextTick(); scrollToBottom() }, { flush: 'post', immediate: true })
watch([
  () => activeChat.value?.messages.at(-1)?.content,
  () => activeChat.value?.messages.at(-1)?.reasoning,
  () => activeChat.value?.messages.at(-1)?.status
], async () => {
  if (atBottom.value) { await nextTick(); scrollToBottom() }
}, { flush: 'post' })
function onQueueVideoShots(shots: string[]) {
  const count = enqueueVideoStoryboardShots(shots)
  if (!count) return
  activeTab.value = 'video'
  app.showSuccess(t('studioChat.queuedVideoShotsNotice', { n: count }))
}
const slashMenu = ref<InstanceType<typeof StudioSlashMenu> | null>(null)
function onSlashPrompt(text: string) {
  draft.value = text
  void nextTick(() => input.value?.focus())
}
function onSlashAction(name: SlashActionName) {
  if (name === 'clear') {
    draft.value = ''
    void nextTick(() => input.value?.focus())
  } else if (name === 'library') {
    draft.value = ''
    activeTab.value = 'prompts'
  } else if (name === 'role') {
    draft.value = ''
    void nextTick(() => document.querySelector<HTMLButtonElement>('[data-testid="chat-role-picker"]')?.click())
  }
}
function onKeydown(event: KeyboardEvent) {
  if (slashMenu.value?.handleKeydown(event)) return
  if (shouldSendOnKeydown(event)) { event.preventDefault(); if (canSend.value) void sendChat() }
}
async function acceptsExample(prompt: string) {
  if (!draft.value.trim() || draft.value === prompt) return true
  return confirmStudio({ message: t('canvas.replaceDraftConfirm', { destination: t('canvas.tabConversation') }) })
}
async function applyRoleExample(prompt: string) {
  const roleId = activeChat.value?.roleId
  if (!roleId || !chatReady.value || chatActiveBusy.value || chatStorageError.value || !(await acceptsExample(prompt))) return
  void setChatRole(roleId, prompt)
  input.value?.focus()
}
function onSelectHeroRole(roleId: StudioChatRoleId | null) {
  if (!chatReady.value || chatActiveBusy.value || chatStorageError.value) return
  void setChatRole(roleId)
}
async function useSkill(roleId: StudioChatRoleId | null, prompt: string) {
  if (!chatReady.value || chatActiveBusy.value || chatStorageError.value || !(await acceptsExample(prompt))) return
  if (roleId) {
    void setChatRole(roleId, prompt)
  } else {
    draft.value = prompt.slice(0, 32000)
    void saveChatDraft()
  }
  input.value?.focus()
}
async function insertPromptFromPicker(content: string) {
  if (!chatReady.value || chatActiveBusy.value || chatStorageError.value) return
  if (!(await acceptsExample(content))) return
  draft.value = content.slice(0, 32000)
  void saveChatDraft()
  app.showSuccess(t('canvas.promptInserted'))
  void nextTick(() => input.value?.focus())
}
function toggleRoleSaved(id: string) {
  if (!toggleSavedChatRole(id)) app.showError(t('studioChat.saveFailed'))
}
async function onEditAndResend(messageId: string, content: string) {
  const ok = await editAndResendChatMessage(messageId, content)
  if (!ok) {
    app.showError(sendDisabledReason.value || t('studioChat.noModels'))
  }
}
async function onForkMessage(messageId: string) {
  const branched = await forkChatFromMessage(messageId)
  if (branched) app.showSuccess(t('studioChat.forkedNotice'))
}
function onCompareMessage(messageId: string, targetModel: string) {
  void compareChatReplyWithModel(messageId, targetModel)
}
async function onAdoptAlternative(messageId: string, altId: string) {
  const modelName = await adoptChatAlternative(messageId, altId)
  if (modelName) app.showSuccess(t('studioChat.compareAdopted', { model: modelName }))
}
async function onDeleteMessage(messageId: string) {
  if (!(await confirmStudio({ message: t('studioChat.deleteMessageConfirm'), danger: true }))) return
  if (await deleteChatMessage(messageId)) app.showSuccess(t('studioChat.messageDeleted'))
}
async function onContinueWithSummary() {
  const next = await continueChatWithSummary()
  if (next) {
    app.showSuccess(t('studioChat.continueCompactNotice'))
    void nextTick(() => {
      autoGrow()
      input.value?.focus()
    })
  }
}
function exportActiveMarkdown() {
  if (activeChat.value && exportChatAsMarkdown(activeChat.value)) {
    app.showSuccess(t('studioChat.exportedMarkdown'))
  }
}
async function reloadHistory() {
  if (!(await confirmStudio({ message: t('studioChat.reloadConfirm'), danger: true }))) return
  await reloadChatHistory()
}
async function copy(id: string, text: string) {
  let element: HTMLTextAreaElement | undefined
  try {
    if (navigator.clipboard?.writeText) await navigator.clipboard.writeText(text)
    else { element = document.createElement('textarea'); element.value = text; element.style.position = 'fixed'; element.style.opacity = '0'; document.body.append(element); element.select(); if (!document.execCommand('copy')) throw new Error('Copy failed') }
    copied.value = id
    window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => { if (copied.value === id) copied.value = '' }, 2000)
  } catch { app.showError(t('common.copyFailed')) }
  finally { element?.remove() }
}
watch(chatActiveId, () => { if (htmlZoomId.value) { htmlZoomId.value = ''; zoomOrigin = null } })
function autoGrow() {
  const element = input.value
  if (!element) return
  element.style.height = 'auto'
  const maxHeight = parseFloat(getComputedStyle(element).maxHeight) || 144
  element.style.height = `${Math.min(element.scrollHeight, maxHeight)}px`
  element.style.overflowY = element.scrollHeight > maxHeight ? 'auto' : 'hidden'
}
watch([draft, chatActiveId], () => { void nextTick(autoGrow) }, { flush: 'post' })
let messageResize: ResizeObserver | undefined
let unregisterTopbar: (() => void) | undefined
onMounted(() => {
  void initStudioChat()
  void nextTick(autoGrow)
  unregisterTopbar = registerStudioTopbar('conversation', {
    historyOpen: () => (isCompactRail() ? historyOpen.value : !sidebarCollapsed.value),
    historyCount: () => chatHistoryCount.value,
    toggleHistory: toggleChatHistory,
    newCreation: () => {
      newChat()
      void nextTick(() => input.value?.focus())
    },
    newDisabled: () => !chatReady.value
  })
  messageResize = new ResizeObserver(() => { if (atBottom.value) scrollToBottom() })
  if (scroller.value) messageResize.observe(scroller.value)
})
useCloudStart('conversation', chatReady, () => {
  const chat = activeChat.value
  if (chat?.messages.length && !chatBusy.value && !chat.draft && !chat.draftAttachments?.length &&
    !chatAttachmentsLoading.value && !chatStorageError.value) newChat()
})
onUnmounted(() => { unregisterTopbar?.(); messageResize?.disconnect(); window.clearTimeout(copyTimer) })
</script>
<style scoped>
.text-chat { display: flex; gap: 12px; height: 100%; min-height: 0; min-width: 0; }
.text-chat-sidebar { display: flex; width: 248px; flex-shrink: 0; min-height: 0; overflow: hidden; padding: 12px; }
.text-chat-main { position: relative; display: flex; flex: 1; flex-direction: column; min-width: 0; min-height: 0; overflow: hidden; }
.chat-drop-overlay { pointer-events: none; position: absolute; inset: 12px; z-index: 30; display: flex; align-items: center; justify-content: center; gap: 8px; border: 2px dashed var(--st-accent-border); border-radius: 16px; background: color-mix(in srgb, var(--st-panel) 88%, transparent); color: var(--st-accent-text); font-size: 14px; font-weight: 600; backdrop-filter: blur(4px); }
.text-chat-head { display: flex; flex-shrink: 0; align-items: center; justify-content: space-between; gap: 12px; min-height: 48px; padding: 8px 16px; border-bottom: 1px solid var(--st-border); }
.chat-head-identity { display: flex; align-items: center; gap: 8px; min-width: 0; }
.chat-head-text { min-width: 0; }
.chat-head-tools { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.chat-head-tools .studio-btn { min-width: 34px; min-height: 34px; }
.chat-head-tools .studio-btn[aria-pressed="true"] { color: var(--st-accent-text); background: var(--st-accent-soft); }

.chat-head-text h1 { margin: 0; max-width: min(32rem, 48vw); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 14px; font-weight: 700; color: var(--st-text); }
.chat-head-text p { display: flex; align-items: center; gap: 6px; margin-top: 2px; font-size: 12px; line-height: 16px; color: var(--st-muted); }
.chat-new-button { flex-shrink: 0; }
.text-chat-history-toggle { display: none; }
.text-chat-sidebar-toggle { display: inline-flex; }
.text-chat-alert { margin: 8px 14px 0; flex-shrink: 0; }
.text-chat-background { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; padding: 8px; font-size: 12px; background: var(--st-accent-soft); color: var(--st-accent-text); }
.text-chat-thread { display: flex; position: relative; flex: 1; min-height: 0; }
.text-chat-messages { width: 100%; min-height: 0; padding: 16px 24px 24px; scroll-behavior: auto; }
.chat-no-key { display: grid; gap: 10px; justify-items: center; text-align: center; color: var(--st-text-soft); font-size: 13px; }
.chat-no-key-actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 8px; }
.chat-message-list { display: flex; flex-direction: column; gap: 20px; max-width: 832px; margin: 0 auto; }
.text-chat-composer { position: relative; z-index: 30; flex-shrink: 0; padding: 4px 16px 10px; }
.text-chat-composer::before { content: ''; pointer-events: none; position: absolute; inset: -24px 0 auto; height: 24px; background: linear-gradient(to top, var(--st-panel), transparent); }
.chat-composer-content { max-width: 780px; margin-inline: auto; }
.chat-input-box textarea { display: block; resize: none; width: 100%; flex: 1; min-height: 52px; max-height: 144px; padding: 2px 4px; border: 0; outline: 0; background: transparent; color: var(--st-text); font-size: 14.5px; line-height: 1.55; }
.chat-composer-bottom { justify-content: space-between; }
.text-chat-options { display: flex; flex-wrap: wrap; align-items: center; gap: 4px; min-width: 0; flex: 1; }
.chat-refresh { width: 32px; height: 32px; padding: 0; justify-content: center; border-radius: 999px; }
.chat-attachment-error { margin: 2px 4px; color: var(--st-danger); font-size: 12px; }
.chat-submit.is-stop { display: grid; place-items: center; width: 32px; height: 32px; flex-shrink: 0; border-radius: 999px; border: 1px solid var(--st-danger-border); background: var(--st-danger-soft); color: var(--st-danger); }
.chat-stop-icon { width: 11px; height: 11px; border-radius: 2px; background: currentColor; }
.chat-composer-footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 6px 12px; margin: 8px 0 0; }
.chat-composer-note { margin: 0; text-align: center; color: var(--st-muted); font-size: 10px; line-height: 1.5; }
.chat-context-meter { display: inline-flex; align-items: center; gap: 6px; padding: 2px 8px; border: 1px solid var(--st-border); border-radius: 999px; background: var(--st-surface); color: var(--st-text-soft); font-size: 11px; font-weight: 560; }
.chat-context-meter.is-warn { border-color: var(--st-warn-border); background: var(--st-warn-soft); color: var(--st-warn); }
.chat-context-meter.is-danger { border-color: var(--st-danger-border); background: var(--st-danger-soft); color: var(--st-danger); }
.chat-context-continue { padding: 1px 7px; border-radius: 999px; background: var(--st-panel-solid); color: var(--st-accent-text); font-size: 11px; font-weight: 650; border: 1px solid var(--st-accent-border); transition: background-color 140ms ease; }
.chat-context-continue:hover:not(:disabled) { background: var(--st-accent-soft); }
.chat-context-continue:disabled { opacity: 0.45; cursor: not-allowed; }
.chat-latest { position: absolute; bottom: 12px; left: 50%; transform: translateX(-50%); z-index: 5; width: 40px; height: 40px; border: 1px solid var(--st-border); border-radius: 50%; background: var(--st-dock-bg, var(--st-panel)); backdrop-filter: blur(16px); box-shadow: var(--st-shadow); }
.chat-history-overlay { position: fixed; inset: 0; z-index: 260; padding: 12px; background: rgba(6, 5, 8, 0.68); backdrop-filter: blur(4px); }
.chat-history-drawer { height: 100%; max-height: calc(100dvh - 24px); width: min(352px, 88vw); display: flex; flex-direction: column; padding: 14px; border-radius: 20px; background: var(--st-dock-bg, var(--st-panel)); backdrop-filter: blur(24px); box-shadow: var(--st-dock-shadow); }
/* 空对话首页：输入框更大，角色按钮和模型选择放进输入框底栏 */
.is-pollo-hero .chat-composer-content { max-width: 860px; }
.is-pollo-hero .chat-input-box { padding: 16px 16px 12px; border-radius: 22px; }
.is-pollo-hero .chat-input-box textarea { min-height: 76px; font-size: 15px; }
.is-pollo-hero .text-chat-options { gap: 4px; }
/* StudioChatRoles 有多个根节点，父组件传的 class 落不到它身上，只能从外层用 :deep 改 */
.text-chat-options :deep(.chat-roles) { flex: none; margin: 0; }
.text-chat-options :deep(.role-trigger) { min-height: 32px; padding: 0 11px; border-radius: 999px; font-size: 12px; }
.text-chat-options :deep(.role-trigger:not(.is-selected)) { background: color-mix(in srgb, var(--st-text) 5%, transparent); }
.pollo-send-pill.is-labeled { min-width: 76px; padding-inline: 14px 16px; }
@media (max-width: 1023px) {
  .text-chat-sidebar, .text-chat-sidebar-toggle { display: none; }
  .text-chat-history-toggle { display: inline-flex; }
  .text-chat-messages { padding: 16px 12px 24px; }
}
@media (max-width: 639px) {
  .text-chat-head { padding: 8px 10px; }
  .chat-composer-bottom { align-items: center; }
  .text-chat-options { display: contents; }
  .chat-submit { margin-left: auto; }
  .text-chat-options :deep(.role-trigger) { max-width: 124px; }
  .text-chat-options :deep([data-testid="chat-model"]) { max-width: 155px; }
  .is-pollo-hero .chat-input-box textarea { min-height: 52px; }
  .chat-refresh { width: 34px; height: 34px; }
  .text-chat-options :deep(.role-trigger) { min-height: 34px; }
  .text-chat-head :is(.pollo-mode-pill, .chat-new-button) { min-height: 34px; }
  .chat-new-button { min-width: 34px; justify-content: center; }
  .chat-new-button > span { display: none; }
  .chat-input-box textarea { font-size: 16px; }
}
@media (max-height: 700px) { .chat-composer-note { display: none; } }
</style>
