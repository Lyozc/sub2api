<template>
  <article class="chat-message" :class="`is-${message.role}`" :data-testid="`chat-${message.role}-message`">
    <div class="chat-message-heading">
      <span class="chat-avatar" aria-hidden="true"><Icon :name="assistant ? 'sparkles' : 'user'" size="xs" /></span>
      <strong>{{ assistant ? message.model || t('studioChat.assistant') : t('studioChat.you') }}</strong>
      <span v-if="streaming" class="chat-stream-dot" :aria-label="t('studioChat.replying')"></span>
    </div>

    <details v-if="assistant && message.reasoning" class="chat-reasoning" :open="waiting">
      <summary>
        {{ t('studioChat.reasoning') }}
        <span v-if="waiting" role="timer" aria-live="off">{{ t('studioChat.waitingElapsed', { seconds: elapsedSeconds }) }}</span>
        <span v-else-if="thoughtSeconds > 0">{{ t('studioChat.thoughtFor', { seconds: thoughtSeconds }) }}</span>
      </summary>
      <div ref="reasoningBody" class="chat-reasoning-text" tabindex="0" aria-live="off">{{ message.reasoning }}</div>
    </details>

    <div v-if="assistant && message.content && streaming && liveMarkdown" class="chat-markdown chat-streaming-markdown" @click="onMarkdownClick" v-html="liveMarkdown"></div>
    <div v-else-if="assistant && message.content && streaming" class="chat-markdown chat-live-text">{{ message.content }}</div>
    <div v-else-if="assistant && message.content" v-show="!previewVisible" ref="answerBody" class="chat-markdown" @click="onMarkdownClick" v-html="markdown"></div>
    <form v-else-if="!assistant && editingUser" class="chat-edit-form" @submit.prevent="submitUserEdit">
      <textarea
        ref="editTextarea"
        v-model="editDraft"
        rows="3"
        maxlength="32000"
        class="studio-textarea"
        :aria-label="t('studioChat.editMessage')"
        @keydown.esc.prevent="editingUser = false"
      ></textarea>
      <div class="chat-edit-actions">
        <button type="button" class="studio-btn studio-btn--ghost studio-btn--sm" @click="editingUser = false">{{ t('common.cancel') }}</button>
        <button type="submit" class="studio-btn studio-btn--primary studio-btn--sm" :disabled="!editDraft.trim() || retryDisabled">{{ t('studioChat.saveAndResend') }}</button>
      </div>
    </form>
    <p v-else-if="message.content" class="chat-user-text">{{ message.content }}</p>
    <p v-else-if="waiting && !message.reasoning" class="studio-note">
      {{ t('studioChat.thinking') }}
      <span role="timer" aria-live="off">{{ t('studioChat.waitingElapsed', { seconds: elapsedSeconds }) }}</span>
    </p>
    <StudioChatAttachments v-if="!assistant && message.attachments?.length" :attachments="message.attachments" />

    <p v-if="message.status === 'stopped'" class="chat-message-note">{{ t('studioChat.stopped') }}</p>
    <template v-if="message.status === 'failed'">
      <p class="chat-message-error" role="alert">
        <template v-if="http2Interrupted">
          {{ t(message.content ? 'studioChat.http2InterruptedPartial' : 'studioChat.http2Interrupted') }}
          <span v-if="last">{{ t('studioChat.interruptedRetry') }}</span>
        </template>
        <template v-else>{{ message.error || t('studioChat.requestFailed') }}</template>
      </p>
      <p v-if="message.clientRequestId" class="chat-message-note">{{ t('studioChat.traceId', { id: message.clientRequestId }) }}</p>
    </template>

    <!-- 同题多模型对比 PK 面板 -->
    <section v-if="assistant && message.alternatives?.length" class="chat-compare-deck" :aria-label="t('studioChat.compareTitle')">
      <article v-for="alt in message.alternatives" :key="alt.id" class="chat-compare-card" :data-testid="`chat-compare-${alt.model}`">
        <header class="chat-compare-head">
          <span class="chat-compare-model">
            <Icon name="sparkles" size="xs" aria-hidden="true" />
            <strong>{{ alt.model }}</strong>
            <span v-if="alt.status === 'streaming'" class="chat-stream-dot" :aria-label="t('studioChat.replying')"></span>
          </span>
          <div class="chat-compare-tools">
            <button
              v-if="alt.status === 'streaming'"
              type="button"
              class="studio-btn studio-btn--ghost studio-btn--sm"
              data-testid="chat-compare-stop"
              @click="emit('stopAlt', alt.id)"
            >
              <Icon name="x" size="xs" aria-hidden="true" />
              {{ t('studioChat.stop') }}
            </button>
            <button
              v-if="alt.status === 'done' && alt.content"
              type="button"
              class="studio-btn studio-btn--accent-soft studio-btn--sm"
              :data-testid="`chat-adopt-${alt.model}`"
              @click="emit('adoptAlt', alt.id)"
            >
              <Icon name="check" size="xs" aria-hidden="true" />
              {{ t('studioChat.compareAdopt') }}
            </button>
            <button
              v-if="alt.status !== 'streaming'"
              type="button"
              class="studio-icon-btn !h-7 !w-7"
              :aria-label="t('studioChat.compareRemove')"
              :title="t('studioChat.compareRemove')"
              @click="emit('dismissAlt', alt.id)"
            ><Icon name="x" size="xs" /></button>
          </div>
        </header>
        <div v-if="alt.status === 'streaming' && !alt.content" class="studio-note p-2">{{ t('studioChat.thinking') }}</div>
        <div v-else-if="alt.status === 'streaming'" class="chat-markdown chat-live-text chat-compare-body">{{ alt.content }}</div>
        <div v-else-if="alt.content" class="chat-markdown chat-compare-body" @click="onMarkdownClick" v-html="renderSimpleMarkdown(alt.content)"></div>
        <p v-if="alt.status === 'stopped'" class="chat-message-note">{{ t('studioChat.stopped') }}</p>
        <p v-if="alt.status === 'failed'" class="chat-message-error" role="alert">{{ alt.error || t('studioChat.requestFailed') }}</p>
      </article>
    </section>

    <div v-if="(message.content || retryable) && !editingUser" class="chat-message-actions">
      <button
        v-for="target in handoffTargets"
        :key="target"
        type="button"
        class="studio-btn studio-btn--ghost studio-btn--sm"
        :data-testid="`chat-handoff-${target}`"
        aria-haspopup="dialog"
        @pointerdown="pointerSelection = selectedAnswerText()"
        @pointercancel="pointerSelection = ''"
        @click="openHandoff(target, $event)"
      >
        <Icon :name="target === 'video' ? 'play' : 'sparkles'" size="xs" aria-hidden="true" />
        {{ t(target === 'video' ? 'studioChatRoles.handoff.useVideo' : 'studioChatRoles.handoff.useImage') }}
      </button>
      <button
        v-if="multiVideoPrompts.length >= 2"
        type="button"
        class="studio-btn studio-btn--accent-soft studio-btn--sm"
        data-testid="chat-queue-video-shots"
        @click="emit('queueVideoShots', multiVideoPrompts)"
      >
        <Icon name="film" size="xs" aria-hidden="true" />
        {{ t('studioChat.queueVideoShots', { n: multiVideoPrompts.length }) }}
      </button>
      <div v-if="canCompare" ref="compareAnchor" class="relative inline-flex" @keydown.esc.stop="compareOpen = false">
        <button
          type="button"
          class="studio-btn studio-btn--quiet studio-btn--sm"
          data-testid="chat-compare-trigger"
          :disabled="comparing || retryDisabled"
          :aria-expanded="compareOpen"
          :title="t('studioChat.comparePickModel')"
          @click="compareOpen = !compareOpen"
        >
          <Icon name="swap" size="xs" aria-hidden="true" />{{ t('studioChat.compareModel') }}
        </button>
        <div v-if="compareOpen" class="chat-compare-menu" role="menu" :aria-label="t('studioChat.comparePickModel')">
          <button
            v-for="modelName in compareCandidates"
            :key="modelName"
            type="button"
            role="menuitem"
            class="chat-compare-opt"
            @click="pickCompareModel(modelName)"
          >{{ modelName }}</button>
        </div>
      </div>
      <button v-if="message.content" type="button" class="studio-btn studio-btn--quiet studio-btn--sm" :aria-label="t('studioChat.copy')" @click="emit('copy')">
        <Icon name="copy" size="xs" />{{ copied ? t('studioChat.copied') : t('studioChat.copy') }}
      </button>
      <button v-if="!assistant && message.content" type="button" class="studio-btn studio-btn--quiet studio-btn--sm" data-testid="chat-edit-user" :disabled="retryDisabled" @click="startUserEdit">
        <Icon name="edit" size="xs" />{{ t('studioChat.editMessage') }}
      </button>
      <button v-if="previewable" type="button" class="studio-btn studio-btn--quiet studio-btn--sm" :aria-pressed="previewVisible" @click="emit('togglePreview')">
        <Icon name="eye" size="xs" />{{ previewVisible ? t('studioChat.showHtmlCode') : t('studioChat.previewHtml') }}
      </button>
      <button v-if="previewVisible && previewable" type="button" class="studio-btn studio-btn--quiet studio-btn--sm" :aria-pressed="zoomed" @click="emit('toggleZoom', $event)">
        <Icon name="arrowsUpDown" size="xs" />{{ t(zoomed ? 'studioChat.exitHtmlZoom' : 'studioChat.zoomHtml') }}
      </button>
      <button v-if="previewVisible && previewable" type="button" class="studio-btn studio-btn--quiet studio-btn--sm" @click="replayPreview">
        <Icon name="refresh" size="xs" />{{ t('studioChat.replayHtml') }}
      </button>
      <button v-if="canRegenerate" type="button" class="studio-btn studio-btn--ghost studio-btn--sm" data-testid="chat-regenerate" :title="t('studioChat.retryHint')" :disabled="retryDisabled" @click="emit('retry')">
        <Icon name="refresh" size="xs" />{{ t(retryable ? 'studioChat.retryReply' : 'studioChat.regenerate') }}
      </button>
      <StudioActionMenu v-if="!streaming">
        <button v-if="message.content" type="button" data-testid="chat-fork-msg" :disabled="retryDisabled" @click="emit('fork')">
          <Icon name="branch" size="sm" />{{ t('studioChat.forkHere') }}
        </button>
        <button type="button" class="danger" data-testid="chat-delete-msg" :disabled="retryDisabled" @click="emit('deleteMsg')">
          <Icon name="trash" size="sm" />{{ t('studioChat.deleteMessage') }}
        </button>
      </StudioActionMenu>
    </div>

    <StudioChatPromptHandoff
      v-if="handoff"
      :destination="handoff.destination"
      :content="message.content"
      :prompts="handoff.prompts"
      :selection="handoff.selection"
      @close="handoff = null"
    />

    <div
      v-if="previewCreated && previewable"
      v-show="previewVisible"
      :ref="element => emit('frame', element)"
      class="chat-html-frame"
      :class="{ 'is-zoomed': zoomed }"
      :role="zoomed ? 'dialog' : undefined"
      :aria-modal="zoomed || undefined"
      :aria-label="zoomed ? t('studioChat.htmlPreview') : undefined"
      tabindex="-1"
    >
      <div v-if="zoomed" class="chat-html-fullscreen-tools">
        <button type="button" class="studio-btn studio-btn--ghost studio-btn--sm" @click="replayPreview">
          <Icon name="refresh" size="xs" />{{ t('studioChat.replayHtml') }}
        </button>
        <button type="button" class="studio-btn studio-btn--ghost studio-btn--sm chat-html-exit" @click="emit('exitZoom')">
          <Icon name="x" size="xs" />{{ t('studioChat.exitHtmlZoom') }}
        </button>
      </div>
      <iframe :key="previewRun" class="chat-html-preview" :srcdoc="previewDocument" :title="t('studioChat.htmlPreview')" sandbox="allow-scripts" referrerpolicy="no-referrer" tabindex="0"></iframe>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import Icon from '@/components/icons/Icon.vue'
import StudioActionMenu from './StudioActionMenu.vue'
import StudioChatAttachments from './StudioChatAttachments.vue'
import type { StudioChatMessage } from '@/composables/studioChatStorage'
import { studioChatHTTP2ErrorMessage } from '@/composables/studioChatStream'
import { useStudioPromptHandoff } from '@/composables/useStudioPromptHandoff'
import { extractStudioChatHtml, studioChatHtmlDocument } from './studioChatHtml'

const StudioChatPromptHandoff = defineAsyncComponent(() => import('./StudioChatPromptHandoff.vue'))

const props = defineProps<{
  message: StudioChatMessage
  last: boolean
  copied: boolean
  retryDisabled: boolean
  previewVisible: boolean
  previewCreated: boolean
  zoomed: boolean
  availableModels?: string[]
  comparing?: boolean
}>()
const emit = defineEmits<{
  copy: []
  retry: []
  togglePreview: []
  toggleZoom: [event: MouseEvent]
  exitZoom: []
  frame: [element: unknown]
  editResend: [content: string]
  fork: []
  compare: [model: string]
  adoptAlt: [altId: string]
  dismissAlt: [altId: string]
  stopAlt: [altId: string]
  deleteMsg: []
  queueVideoShots: [shots: string[]]
}>()
const { t } = useI18n()
const { fillPrompt } = useStudioPromptHandoff()
const editingUser = ref(false)
const editDraft = ref('')
const editTextarea = ref<HTMLTextAreaElement>()
const compareOpen = ref(false)
const compareAnchor = ref<HTMLElement>()
const compareCandidates = computed(() =>
  (props.availableModels || []).filter(modelName => modelName !== props.message.model)
)
const assistant = computed(() => props.message.role === 'assistant')
const streaming = computed(() => props.message.status === 'streaming')
const canCompare = computed(() =>
  assistant.value && !streaming.value && Boolean(props.message.content.trim()) && compareCandidates.value.length > 0
)
function startUserEdit() {
  editDraft.value = props.message.content
  editingUser.value = true
  void nextTick(() => editTextarea.value?.focus())
}
function submitUserEdit() {
  const next = editDraft.value.trim()
  if (!next) return
  editingUser.value = false
  emit('editResend', next)
}
function pickCompareModel(modelName: string) {
  compareOpen.value = false
  emit('compare', modelName)
}
function onCompareOutside(event: PointerEvent) {
  if (compareAnchor.value && !compareAnchor.value.contains(event.target as Node)) compareOpen.value = false
}
watch(compareOpen, (isOpen) => {
  if (isOpen) document.addEventListener('pointerdown', onCompareOutside)
  else document.removeEventListener('pointerdown', onCompareOutside)
})
const liveMarkdown = ref('')
const LIVE_MD_MAX_CHARS = 24000
const LIVE_MD_THROTTLE_MS = 160
const LIVE_MD_SYNTAX_RE = /(?:^|\n)\s*(?:#{1,6}\s|[-*+]\s|\d+\.\s|>\s|```|\|)|[*`~]|\[[^\]]+\]\([^)]+\)/
let liveMdTimer: number | undefined

function clearLiveMdTimer() {
  if (liveMdTimer !== undefined) {
    window.clearTimeout(liveMdTimer)
    liveMdTimer = undefined
  }
}

watch(
  () => [assistant.value && streaming.value, props.message.content] as const,
  ([isLive, content]) => {
    if (!isLive || !content || content.length > LIVE_MD_MAX_CHARS || !LIVE_MD_SYNTAX_RE.test(content)) {
      clearLiveMdTimer()
      liveMarkdown.value = ''
      return
    }
    if (liveMdTimer !== undefined) return
    liveMdTimer = window.setTimeout(() => {
      liveMdTimer = undefined
      if (assistant.value && streaming.value && props.message.content && props.message.content.length <= LIVE_MD_MAX_CHARS) {
        liveMarkdown.value = renderSimpleMarkdown(props.message.content)
      }
    }, LIVE_MD_THROTTLE_MS)
  }
)

onBeforeUnmount(() => {
  clearLiveMdTimer()
  document.removeEventListener('pointerdown', onCompareOutside)
})
const handoffTargets = computed<readonly ('image' | 'video')[]>(() => {
  if (!assistant.value || streaming.value || !props.message.content.trim()) return []
  if (props.message.roleId === 'storyboard') return ['video', 'image']
  return ['image', 'video']
})
const multiVideoPrompts = computed<string[]>(() => {
  if (!assistant.value || streaming.value) return []
  const out: string[] = []
  const re = /```video-prompt\s*\n([\s\S]*?)```/gi
  for (const match of props.message.content.matchAll(re)) {
    const text = match[1].trim()
    if (text) out.push(text)
  }
  return out
})
const answerBody = ref<HTMLElement>()
const handoff = ref<{ destination: 'image' | 'video'; prompts: string[]; selection: string } | null>(null)
let pointerSelection = ''

function selectedAnswerText() {
  const selection = window.getSelection()
  if (!selection || selection.isCollapsed || !answerBody.value?.contains(selection.anchorNode) || !answerBody.value.contains(selection.focusNode)) return ''
  return selection.toString().trim()
}

function openHandoff(target: 'image' | 'video', event: MouseEvent) {
  const selection = selectedAnswerText() || (event.detail ? pointerSelection : '')
  pointerSelection = ''
  // Read the code blocks that Markdown already parsed. Backticks inside prose
  // and examples in unrelated languages never become selectable shots.
  const blocks = answerBody.value?.querySelectorAll(`pre > code.language-${target}-prompt`)
  const prompts = Array.from(blocks || [], code => code.textContent?.trim() || '').filter(Boolean)
  ;(event.currentTarget as HTMLButtonElement).focus()
  handoff.value = { destination: target, prompts, selection }
}

onDeactivated(() => { handoff.value = null; pointerSelection = '' })
const http2Interrupted = computed(() => props.message.error === studioChatHTTP2ErrorMessage)
const retryable = computed(() => assistant.value && (props.message.status === 'failed' || props.message.status === 'stopped'))
const canRegenerate = computed(() => assistant.value && props.last && (retryable.value || props.message.status === 'done'))
const waiting = computed(() => streaming.value && !props.message.content)
const elapsedSeconds = ref(0)
const thoughtSeconds = ref(0)
watch(waiting, (isWaiting, wasWaiting, onCleanup) => {
  if (!isWaiting) {
    if (wasWaiting && props.message.reasoning && elapsedSeconds.value > 0) {
      thoughtSeconds.value = elapsedSeconds.value
    }
    return
  }
  thoughtSeconds.value = 0
  const start = props.message.startedAt ?? Date.now()
  function update() { elapsedSeconds.value = Math.max(0, Math.floor((Date.now() - start) / 1000)) }
  update()
  const timer = window.setInterval(update, 1000)
  onCleanup(() => window.clearInterval(timer))
}, { immediate: true })
const reasoningBody = ref<HTMLElement>()
watch(() => props.message.reasoning, async () => {
  const element = reasoningBody.value
  if (!waiting.value || (element && element.scrollHeight - element.scrollTop - element.clientHeight > 24)) return
  await nextTick()
  if (waiting.value && reasoningBody.value) reasoningBody.value.scrollTop = reasoningBody.value.scrollHeight
})

function decorateSanitizedHtml(sanitized: string): string {
  if (!sanitized.includes('<a ') && !sanitized.includes('<pre>')) return sanitized
  const doc = new DOMParser().parseFromString(sanitized, 'text/html')
  for (const anchor of doc.querySelectorAll('a[href]')) {
    const href = anchor.getAttribute('href') || ''
    if (!href.startsWith('#')) {
      anchor.setAttribute('target', '_blank')
      anchor.setAttribute('rel', 'noopener noreferrer')
    }
  }
  const copyLabel = t('studioChat.copyCode')
  for (const pre of doc.querySelectorAll('pre')) {
    pre.classList.add('chat-code-block')
    const codeEl = pre.querySelector('code')
    const isVideoPrompt = codeEl?.classList.contains('language-video-prompt')
    const isImagePrompt = codeEl?.classList.contains('language-image-prompt')
    if (isVideoPrompt || isImagePrompt) {
      pre.classList.add('is-prompt-card')
      const bar = doc.createElement('div')
      bar.className = 'chat-prompt-card-bar'
      const tag = doc.createElement('span')
      tag.className = 'chat-prompt-card-tag'
      tag.textContent = t(isVideoPrompt ? 'studioChat.codeCardVideo' : 'studioChat.codeCardImage')
      const sendBtn = doc.createElement('button')
      sendBtn.type = 'button'
      sendBtn.className = 'chat-prompt-card-send'
      sendBtn.setAttribute('data-direct-handoff', isVideoPrompt ? 'video' : 'image')
      sendBtn.textContent = t(isVideoPrompt ? 'studioChat.codeDirectVideo' : 'studioChat.codeDirectImage')
      const copyBtn = doc.createElement('button')
      copyBtn.type = 'button'
      copyBtn.className = 'chat-code-copy is-inline'
      copyBtn.setAttribute('data-copy-code', '1')
      copyBtn.setAttribute('aria-label', copyLabel)
      copyBtn.setAttribute('title', copyLabel)
      copyBtn.innerHTML = '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>'
      bar.append(tag, sendBtn, copyBtn)
      pre.prepend(bar)
    } else {
      const btn = doc.createElement('button')
      btn.type = 'button'
      btn.className = 'chat-code-copy'
      btn.setAttribute('data-copy-code', '1')
      btn.setAttribute('aria-label', copyLabel)
      btn.setAttribute('title', copyLabel)
      btn.innerHTML = '<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>'
      pre.prepend(btn)
    }
  }
  return doc.body.innerHTML
}
const rawMarkdown = computed(() => DOMPurify.sanitize(marked.parse(props.message.content, { async: false, gfm: true, breaks: true }), {
  ALLOWED_TAGS: ['p', 'br', 'strong', 'em', 'del', 'a', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'table', 'thead', 'tbody', 'tr', 'th', 'td'],
  ALLOWED_ATTR: ['href', 'title', 'class'], ALLOW_DATA_ATTR: false
}))
const markdown = computed(() => decorateSanitizedHtml(rawMarkdown.value))
function renderSimpleMarkdown(source: string): string {
  const sanitized = DOMPurify.sanitize(marked.parse(source, { async: false, gfm: true, breaks: true }), {
    ALLOWED_TAGS: ['p', 'br', 'strong', 'em', 'del', 'a', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'table', 'thead', 'tbody', 'tr', 'th', 'td'],
    ALLOWED_ATTR: ['href', 'title', 'class'], ALLOW_DATA_ATTR: false
  })
  return decorateSanitizedHtml(sanitized)
}
async function onMarkdownClick(event: MouseEvent) {
  const handoffBtn = (event.target as HTMLElement | null)?.closest<HTMLButtonElement>('button[data-direct-handoff]')
  if (handoffBtn) {
    const kind = handoffBtn.getAttribute('data-direct-handoff')
    const pre = handoffBtn.closest('pre')
    const code = pre?.querySelector('code')?.textContent?.trim() ?? ''
    if (code && (kind === 'video' || kind === 'image')) {
      void fillPrompt(kind, code)
    }
    return
  }
  const target = (event.target as HTMLElement | null)?.closest<HTMLButtonElement>('button[data-copy-code]')
  if (!target) return
  const pre = target.closest('pre')
  const code = pre?.querySelector('code')?.textContent ?? pre?.textContent ?? ''
  if (!code) return
  try {
    await navigator.clipboard?.writeText(code)
    target.classList.add('is-copied')
    window.setTimeout(() => target.classList.remove('is-copied'), 1500)
  } catch { /* Ignore clipboard errors on inline code copy */ }
}
const previewable = computed(() => assistant.value && !streaming.value && !!extractStudioChatHtml(props.message.content))
const previewDocument = computed(() => studioChatHtmlDocument(props.message.content))
const previewRun = ref(0)
function replayPreview() { previewRun.value++ }
</script>

<style scoped>
.chat-message { min-width: 0; }
.chat-message-heading { display: flex; align-items: center; gap: 6px; min-height: 28px; margin-bottom: 6px; color: var(--st-muted); font-size: 11px; }
.chat-message-heading strong { font-weight: 500; }
.chat-avatar { display: grid; place-items: center; flex-shrink: 0; width: 28px; height: 28px; border: 1px solid var(--st-accent-border); border-radius: 50%; background: var(--st-pill-gradient, var(--st-panel)); color: var(--st-accent-text); }
.chat-message.is-user { display: flex; flex-direction: column; align-items: flex-end; margin-left: auto; max-width: min(100%, 38rem); }
.chat-message.is-user .chat-message-heading { flex-direction: row-reverse; }
.chat-message.is-user .chat-avatar { border-color: var(--st-accent-border); background: var(--st-pill-gradient, var(--st-accent-soft)); color: var(--st-accent-text); }
.chat-user-text { padding: 10px 15px; border: 1px solid var(--st-accent-border); border-radius: 18px 4px 18px 18px; background: var(--st-pill-gradient, var(--st-accent-soft)); color: var(--st-text); box-shadow: none; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 14px; line-height: 1.75; }

.chat-message-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; margin-top: 6px; }
.chat-message.is-user .chat-message-actions { justify-content: flex-end; }
.chat-message-note, .chat-message-error { margin-top: 10px; font-size: 12px; overflow-wrap: anywhere; }
.chat-message-note { color: var(--st-muted); }
.chat-message-error { color: var(--st-danger); }
.chat-stream-dot { width: 7px; height: 7px; border-radius: 50%; background: var(--st-focus); box-shadow: 0 0 10px var(--st-focus); animation: pulse 1s infinite; }
.chat-reasoning { margin-bottom: 12px; border: 1px solid var(--st-border); border-radius: 14px; background: var(--st-panel-soft); backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px); color: var(--st-text-soft); font-size: 12.5px; }
.chat-reasoning[open] { border-color: var(--st-accent-border); }
.chat-reasoning summary { padding: 8px 13px; cursor: pointer; font-weight: 550; }
.chat-reasoning summary span { margin-inline-start: 6px; color: var(--st-accent-text); font-size: 11px; font-weight: 500; }
.chat-reasoning-text { max-height: 14rem; overflow: auto; padding: 0 13px 11px; white-space: pre-wrap; overflow-wrap: anywhere; line-height: 1.65; }
.chat-markdown { font-size: 14px; line-height: 1.85; color: var(--st-text); overflow-wrap: anywhere; }
.chat-markdown :deep(p), .chat-markdown :deep(ul), .chat-markdown :deep(ol), .chat-markdown :deep(blockquote) { margin: 0 0 12px; }
.chat-markdown :deep(ul), .chat-markdown :deep(ol) { padding-left: 22px; list-style: revert; }
.chat-markdown :deep(pre) { position: relative; max-width: 100%; overflow: auto; padding: 14px 40px 14px 14px; margin: 12px 0; background: var(--st-code-bg, var(--st-surface)); border: 1px solid var(--st-border); border-radius: 14px; white-space: pre; font-size: 12px; }
.chat-markdown :deep(pre.is-prompt-card) { padding: 0; border-color: var(--st-accent-border); white-space: pre-wrap; }
.chat-markdown :deep(pre.is-prompt-card code) { display: block; padding: 12px 14px 14px; line-height: 1.65; }
.chat-markdown :deep(.chat-prompt-card-bar) { display: flex; align-items: center; gap: 8px; padding: 7px 10px 7px 14px; border-bottom: 1px solid var(--st-border); background: var(--st-accent-soft); }
.chat-markdown :deep(.chat-prompt-card-tag) { font-size: 11px; font-weight: 700; color: var(--st-accent-text); margin-right: auto; }
.chat-markdown :deep(.chat-prompt-card-send) { display: inline-flex; align-items: center; min-height: 26px; padding: 0 10px; border-radius: 999px; border: 1px solid var(--st-accent-border); background: var(--st-panel-solid); color: var(--st-accent-text); font-size: 11.5px; font-weight: 650; cursor: pointer; transition: background .15s ease, color .15s ease; }
.chat-markdown :deep(.chat-prompt-card-send:hover) { background: var(--st-accent); color: var(--st-accent-on); }
.chat-markdown :deep(.chat-code-copy) { position: absolute; top: 8px; right: 8px; display: inline-grid; place-items: center; width: 26px; height: 26px; border: 1px solid var(--st-border); border-radius: 7px; background: var(--st-panel); color: var(--st-text-soft); opacity: .75; transition: opacity .15s ease, color .15s ease, border-color .15s ease; }
.chat-markdown :deep(.chat-code-copy.is-inline) { position: static; opacity: 1; }
.chat-edit-form { display: flex; flex-direction: column; gap: 8px; width: min(100%, 38rem); }
.chat-edit-actions { display: flex; justify-content: flex-end; gap: 6px; }
.chat-compare-deck { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr)); gap: 10px; margin-top: 12px; }
.chat-compare-card { display: flex; flex-direction: column; min-width: 0; border: 1px solid var(--st-accent-border); border-radius: 14px; background: var(--st-panel-soft); overflow: hidden; }
.chat-compare-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 10px 8px 12px; border-bottom: 1px solid var(--st-border); background: var(--st-accent-soft); }
.chat-compare-model { display: inline-flex; align-items: center; gap: 6px; min-width: 0; font-size: 12px; color: var(--st-accent-text); }
.chat-compare-model strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 700; }
.chat-compare-tools { display: inline-flex; align-items: center; gap: 4px; flex-shrink: 0; }
.chat-compare-body { padding: 12px 14px; max-height: 22rem; overflow-y: auto; font-size: 13.5px; }
.chat-compare-menu { position: absolute; left: 0; bottom: calc(100% + 6px); z-index: 60; min-width: 12rem; max-width: 18rem; max-height: 15rem; overflow-y: auto; padding: 4px; border: 1px solid var(--st-border); border-radius: 14px; background: var(--st-dock-bg, var(--st-panel-solid)); box-shadow: var(--st-dock-shadow); }
.chat-compare-opt { display: block; width: 100%; padding: 7px 10px; border-radius: 10px; text-align: left; font-size: 12px; color: var(--st-text-soft); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; transition: background .14s ease, color .14s ease; }
.chat-compare-opt:hover { background: var(--st-accent-soft); color: var(--st-text); }
.chat-markdown :deep(.chat-code-copy:hover) { opacity: 1; color: var(--st-text); border-color: var(--st-border-strong); }
.chat-markdown :deep(.chat-code-copy.is-copied) { opacity: 1; color: var(--st-accent-text); border-color: var(--st-accent-border); }
.chat-markdown :deep(code) { padding: 2px 4px; background: var(--st-surface); border-radius: 4px; font-size: .9em; }
.chat-markdown :deep(pre code) { padding: 0; }
.chat-markdown :deep(a) { color: var(--st-accent-text); text-decoration: underline; }
.chat-markdown :deep(blockquote) { border-left: 3px solid var(--st-accent-border); padding-left: 12px; color: var(--st-text-soft); }
.chat-markdown :deep(table) { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; margin-bottom: 12px; }
.chat-markdown :deep(td), .chat-markdown :deep(th) { border: 1px solid var(--st-border); padding: 6px 10px; }
.chat-markdown :deep(h1), .chat-markdown :deep(h2), .chat-markdown :deep(h3) { font-weight: 700; margin: 16px 0 8px; }
.chat-html-frame { position: relative; margin-top: 12px; }
.chat-html-preview { display: block; width: 100%; height: clamp(24rem, 63dvh, 42rem); border: 1px solid var(--st-border); border-radius: 12px; background: #fff; }
/* 放大预览:组件内固定定位,不使用原生 Fullscreen API,iframe 不重建 */
.chat-html-frame.is-zoomed { position: fixed; inset: 0; z-index: 220; display: flex; flex-direction: column; gap: 10px; margin: 0; padding: 10px 12px 12px; background: var(--st-panel-solid); }
.chat-html-frame.is-zoomed .chat-html-preview { flex: 1; min-height: 0; height: auto; }
.chat-html-fullscreen-tools { display: flex; justify-content: flex-end; gap: 8px; }
@media (max-width: 640px) { .chat-html-preview { height: clamp(18rem, 58dvh, 34rem); } }

@keyframes pulse { 50% { opacity: .25; } }
.chat-live-text { white-space: pre-wrap; }
@media (prefers-reduced-motion: reduce) { .chat-stream-dot { animation: none; } }
</style>
