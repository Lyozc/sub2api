<template>
  <div class="config-wrap config-root">
    <!-- 默认创作偏好（可编辑、本地按账号持久化） -->
    <section class="studio-panel config-section config-section--wide" :aria-label="t('canvas.prefsTitle')">
      <div class="studio-panel-head">
        <div class="studio-panel-title">
          <span class="studio-title-mark" aria-hidden="true"><Icon name="slidersHorizontal" size="sm" /></span>
          <div class="min-w-0">
            <h2 class="studio-heading">{{ t('canvas.prefsTitle') }}</h2>
            <p class="studio-subheading">{{ t('canvas.prefsSubtitle') }}</p>
          </div>
        </div>
      </div>
      <div class="config-body">
        <div class="config-rows">
          <div class="studio-row pref-row">
            <div class="pref-copy">
              <strong class="pref-title">{{ t('canvas.prefsDefaultMode') }}</strong>
              <span class="pref-hint">{{ t('canvas.prefsDefaultModeHint') }}</span>
            </div>
            <div class="studio-segment" role="group" :aria-label="t('canvas.prefsDefaultMode')">
              <button
                v-for="modeItem in studioModes"
                :key="modeItem.id"
                type="button"
                class="studio-segment-item"
                :class="studioPreferences.defaultMode === modeItem.id ? 'is-active' : ''"
                :aria-pressed="studioPreferences.defaultMode === modeItem.id"
                @click="setStudioDefaultMode(modeItem.id)"
              >
                <Icon :name="modeItem.icon" size="xs" aria-hidden="true" />
                <span>{{ t(modeItem.label) }}</span>
              </button>
            </div>
          </div>

          <div class="studio-row pref-row">
            <div class="pref-copy">
              <strong class="pref-title">{{ t('canvas.prefsSendKey') }}</strong>
              <span class="pref-hint">{{ t(studioPreferences.sendKey === 'enter' ? 'canvas.prefsSendKeyEnter' : 'canvas.prefsSendKeyModEnter') }}</span>
            </div>
            <div class="studio-segment" role="group" :aria-label="t('canvas.prefsSendKey')">
              <button
                type="button"
                class="studio-segment-item"
                :class="studioPreferences.sendKey === 'enter' ? 'is-active' : ''"
                :aria-pressed="studioPreferences.sendKey === 'enter'"
                @click="setStudioSendKey('enter')"
              >Enter</button>
              <button
                type="button"
                class="studio-segment-item"
                :class="studioPreferences.sendKey === 'mod_enter' ? 'is-active' : ''"
                :aria-pressed="studioPreferences.sendKey === 'mod_enter'"
                @click="setStudioSendKey('mod_enter')"
              >Ctrl / ⌘ + Enter</button>
            </div>
          </div>

          <div class="studio-row pref-row">
            <div class="pref-copy">
              <strong class="pref-title">{{ t('canvas.prefsAutoHistory') }}</strong>
              <span class="pref-hint">{{ t('canvas.prefsAutoHistoryHint') }}</span>
            </div>
            <button
              type="button"
              role="switch"
              class="pref-switch"
              :class="{ 'is-on': studioPreferences.autoOpenHistory }"
              :aria-checked="studioPreferences.autoOpenHistory"
              :aria-label="t('canvas.prefsAutoHistory')"
              @click="setStudioAutoOpenHistory(!studioPreferences.autoOpenHistory)"
            >
              <span class="pref-switch-thumb" aria-hidden="true"></span>
            </button>
          </div>

          <div class="studio-row pref-row">
            <div class="pref-copy">
              <strong class="pref-title">{{ t('canvas.prefsDesktopNotify') }}</strong>
              <span class="pref-hint">{{ t('canvas.prefsDesktopNotifyHint') }}</span>
            </div>
            <button
              type="button"
              role="switch"
              class="pref-switch"
              data-testid="config-desktop-notify"
              :class="{ 'is-on': studioPreferences.desktopNotify }"
              :aria-checked="studioPreferences.desktopNotify"
              :aria-label="t('canvas.prefsDesktopNotify')"
              @click="toggleDesktopNotify"
            >
              <span class="pref-switch-thumb" aria-hidden="true"></span>
            </button>
          </div>

          <div class="studio-row pref-row">
            <div class="pref-copy">
              <strong class="pref-title">{{ t('canvas.prefsPolishTitle') }}</strong>
              <span class="pref-hint">{{ t('canvas.prefsPolishHint') }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <button
                v-if="!aiKeys.length && !aiOptionsLoading"
                type="button"
                class="studio-btn studio-btn--primary studio-btn--sm"
                :disabled="creatingStudioKey"
                @click="onQuickCreateKey"
              >{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKeyShort') }}</button>
              <template v-else>
                <ChatDrawToolbarSelect
                  testid="config-polish-key"
                  :menu-min-width="180"
                  :model-value="aiKeyId"
                  :options="aiKeyOptions"
                  :label="t('canvasChat.polishKey')"
                  :disabled="aiOptionsLoading"
                  :empty-text="t('canvas.aiNoKeys')"
                  @change="setPolishKey"
                />
                <ChatDrawToolbarSelect
                  testid="config-polish-model"
                  :menu-min-width="220"
                  :model-value="aiModel"
                  :options="aiModelOptions"
                  :label="t('canvasChat.polishModel')"
                  :disabled="aiOptionsLoading || !aiModels.length"
                  :empty-text="t('canvas.aiNoModels')"
                  @change="setPolishModel"
                />
              </template>
            </div>
          </div>
        </div>
        <p class="studio-note studio-note--muted">{{ t('canvas.prefsShortcutsNote') }}</p>
      </div>
    </section>

    <!-- 本地空间仪表盘与配置备份 -->
    <section class="studio-panel config-section config-section--wide" data-testid="config-storage-section" :aria-label="t('canvas.storageTitle')">
      <div class="studio-panel-head">
        <div class="studio-panel-title">
          <span class="studio-title-mark" aria-hidden="true"><Icon name="inbox" size="sm" /></span>
          <div class="min-w-0">
            <h2 class="studio-heading">{{ t('canvas.storageTitle') }}</h2>
            <p class="studio-subheading">{{ t('canvas.storageSubtitle') }}</p>
          </div>
        </div>
      </div>
      <div class="config-body">
        <div class="storage-meter">
          <div class="storage-meter-head">
            <span class="tabular-nums">{{ storageQuota > 0 ? t('canvas.storageUsedLabel', { used: fmtBytes(storageUsage), quota: fmtBytes(storageQuota) }) : t('canvas.storageUnavailable') }}</span>
            <strong v-if="storageQuota > 0" class="tabular-nums">{{ storagePct.toFixed(1) }}%</strong>
          </div>
          <div class="storage-bar" role="progressbar" :aria-valuenow="Math.round(storagePct)" aria-valuemin="0" aria-valuemax="100">
            <span class="storage-bar-fill" :style="{ width: `${Math.min(100, Math.max(storagePct, storageUsage > 0 ? 1.5 : 0))}%` }"></span>
          </div>
        </div>

        <div class="storage-stats">
          <div class="storage-stat"><span>{{ t('canvas.storageStatsChats') }}</span><strong class="tabular-nums">{{ sortedChats.length }}</strong></div>
          <div class="storage-stat"><span>{{ t('canvas.storageStatsImages') }}</span><strong class="tabular-nums">{{ imageAssets.length }}</strong></div>
          <div class="storage-stat"><span>{{ t('canvas.storageStatsVideos') }}</span><strong class="tabular-nums">{{ videoHistory.length }}</strong></div>
          <div class="storage-stat"><span>{{ t('canvas.storageStatsRoles') }}</span><strong class="tabular-nums">{{ customChatRoles.length }}</strong></div>
          <div class="storage-stat"><span>{{ t('canvas.storageStatsPrompts') }}</span><strong class="tabular-nums">{{ customPromptCount }}</strong></div>
        </div>

        <div class="storage-actions">
          <button
            type="button"
            class="studio-btn studio-btn--ghost studio-btn--sm"
            data-testid="config-clear-unstarred"
            :disabled="clearingCache"
            @click="clearUnstarredMedia"
          >
            <Icon name="trash" size="xs" aria-hidden="true" />
            <span>{{ t('canvas.storageClearUnstarred') }}</span>
          </button>
          <button
            type="button"
            class="studio-btn studio-btn--accent-soft studio-btn--sm"
            data-testid="config-backup-export"
            @click="exportStudioBackup"
          >
            <Icon name="download" size="xs" aria-hidden="true" />
            <span>{{ t('canvas.backupExport') }}</span>
          </button>
          <button
            type="button"
            class="studio-btn studio-btn--ghost studio-btn--sm"
            data-testid="config-backup-import"
            @click="backupInput?.click()"
          >
            <Icon name="upload" size="xs" aria-hidden="true" />
            <span>{{ t('canvas.backupImport') }}</span>
          </button>
          <input ref="backupInput" type="file" accept="application/json,.json" hidden @change="importStudioBackup" />
        </div>
      </div>
    </section>

    <section class="studio-panel config-section" :aria-label="t('canvas.configApi')">
      <div class="studio-panel-head">
        <div class="studio-panel-title">
          <span class="studio-title-mark" aria-hidden="true"><Icon name="server" size="sm" /></span>
          <div class="min-w-0">
            <h2 class="studio-heading">{{ t('canvas.configApi') }}</h2>
            <p class="studio-subheading">{{ t('canvas.configChannelsSubtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          class="studio-btn studio-btn--ghost studio-btn--sm ml-auto"
          :disabled="loading"
          @click="reload"
        ><Icon name="refresh" size="xs" aria-hidden="true" />{{ t('canvas.configRetry') }}</button>
      </div>
      <div class="config-body">
        <p class="studio-note">{{ t('canvas.configApiDesc') }}</p>
        <div class="config-rows">
          <div class="studio-row">
            <span class="studio-row-label">
              <span class="studio-dot" :class="chatDotClass" aria-hidden="true"></span>
              {{ t('canvas.configChatKey') }}
            </span>
            <span class="studio-row-value flex flex-wrap items-center gap-2" :class="chatValueClass">
              <span>{{ chatStatusText }}</span>
              <template v-if="!loading && chatKeyCount === 0">
                <button
                  type="button"
                  class="studio-btn studio-btn--primary studio-btn--sm"
                  :disabled="creatingStudioKey"
                  @click="onQuickCreateKey"
                >{{ t(creatingStudioKey ? 'studioChat.quickCreatingKey' : 'studioChat.quickCreateKeyShort') }}</button>
                <RouterLink to="/keys" class="studio-link-btn">{{ t('studioChat.manageKeys') }}</RouterLink>
              </template>
            </span>
          </div>
          <div class="studio-row">
            <span class="studio-row-label">
              <span class="studio-dot" :class="dotClass(imageError)" aria-hidden="true"></span>
              {{ t('canvas.configImageKey') }}
            </span>
            <span class="studio-row-value" :class="valueClass(imageError)">{{ statusText(imageError) }}</span>
          </div>
          <div class="studio-row">
            <span class="studio-row-label">
              <span class="studio-dot" :class="dotClass(videoError)" aria-hidden="true"></span>
              {{ t('canvas.configVideoKey') }}
            </span>
            <span class="studio-row-value" :class="valueClass(videoError)">{{ statusText(videoError) }}</span>
          </div>
        </div>
        <p v-if="imageError" role="alert" class="studio-alert">
          <Icon name="exclamationCircle" size="sm" class="mt-px shrink-0" aria-hidden="true" /><span>{{ imageError }}</span>
        </p>
        <p v-if="videoError" role="alert" class="studio-alert">
          <Icon name="exclamationCircle" size="sm" class="mt-px shrink-0" aria-hidden="true" /><span>{{ videoError }}</span>
        </p>
        <p class="studio-note studio-note--muted">{{ t('canvas.configNote') }}</p>
      </div>
    </section>

    <section class="studio-panel config-section" :aria-label="t('canvas.configGroups')">
      <div class="studio-panel-head">
        <div class="studio-panel-title">
          <span class="studio-title-mark" aria-hidden="true"><Icon name="database" size="sm" /></span>
          <div class="min-w-0">
            <h2 class="studio-heading">{{ t('canvas.configGroups') }}</h2>
            <p class="studio-subheading">{{ t('canvas.configGroupsSubtitle') }}</p>
          </div>
        </div>
        <span v-if="groups.length" class="studio-count ml-auto">{{ groups.length }}</span>
      </div>
      <div class="config-body">
        <div v-if="groups.length" class="config-rows">
          <div v-for="g in groups" :key="g.id + g.name" class="studio-row">
            <span class="studio-row-label">
              <strong class="config-group-name">{{ g.name }}</strong>
              <span v-if="g.platform" class="studio-tag">{{ g.platform }}</span>
              <span v-if="g.image" class="studio-tag">{{ t('canvas.kindImage') }}</span>
              <span v-if="g.video" class="studio-tag">{{ t('canvas.kindVideo') }}</span>
            </span>
            <span class="studio-row-value studio-value--muted">{{ g.count }} {{ t('canvas.modelsUnit') }}</span>
          </div>
        </div>
        <p v-else-if="loading" class="studio-note">{{ t('canvas.configLoading') }}</p>
        <p v-else class="studio-note">{{ t('canvas.noGroups') }}</p>
      </div>
    </section>

    <section class="studio-panel config-section" :aria-label="t('canvas.configAbout')">
      <div class="studio-panel-head">
        <div class="studio-panel-title">
          <span class="studio-title-mark" aria-hidden="true"><Icon name="infoCircle" size="sm" /></span>
          <h2 class="studio-heading">{{ t('canvas.configAbout') }}</h2>
        </div>
      </div>
      <div class="config-body">
        <p class="studio-note">{{ t('canvas.configAboutDesc') }}</p>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { onActivated, onMounted, onUnmounted, computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ChatDrawToolbarSelect from './chatdraw/ChatDrawToolbarSelect.vue'
import type { ToolbarOption, ToolbarValue } from './chatdraw/format'
import { studioModes } from './studioSections'
import {
  aiKeyId, aiKeys, aiModel, aiModels, aiOptionsLoading,
  createStudioDefaultKey, creatingStudioKey, initAIOptions, listStudioKeys, onAIKeyChange, rememberAIModel
} from '@/composables/useAIPrompt'
import {
  setStudioAutoOpenHistory, setStudioDefaultMode, setStudioDesktopNotify, setStudioSendKey, studioPreferences
} from '@/composables/useStudioPreferences'
import {
  models as imageModels, loadModels as loadImageModels, initError as imageError,
} from '@/composables/useImageStudioEngine'
import {
  deleteHistory as deleteVideoHistory, history as videoHistory, loadHistory as loadVideoHistory,
  models as videoModels, loadModels as loadVideoModels, initError as videoError
} from '@/composables/useVideoStudioEngine'
import { customChatRoles, saveCustomChatRole, type StudioCustomRoleIcon } from '@/composables/studioCustomRoles'
import { sortedChats } from '@/composables/useStudioChat'
import { addPrompt, loadPrompts, prompts } from '@/composables/useInfiniteCanvas'
import { useStudioImageAssets } from '@/composables/useStudioImageAssets'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { useAppStore } from '@/stores/app'
import './studio-shell.css'

const { t } = useI18n()
const appStore = useAppStore()
const { items: imageAssets, reload: reloadImageAssets } = useStudioImageAssets()

const storageUsage = ref(0)
const storageQuota = ref(0)
const clearingCache = ref(false)
const backupInput = ref<HTMLInputElement>()
const storagePct = computed(() => (storageQuota.value > 0 ? Math.min(100, (storageUsage.value / storageQuota.value) * 100) : 0))
const customPromptCount = computed(() => prompts.value.filter(p => !p.builtin).length)

function fmtBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 MB'
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GB`
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`
}
async function refreshStorageEstimate() {
  try {
    if (typeof navigator !== 'undefined' && navigator.storage?.estimate) {
      const est = await navigator.storage.estimate()
      if (!disposed) {
        storageUsage.value = est.usage || 0
        storageQuota.value = est.quota || 0
      }
    }
  } catch { /* ignore estimate errors */ }
}
async function toggleDesktopNotify() {
  if (studioPreferences.desktopNotify) {
    setStudioDesktopNotify(false)
    return
  }
  if (typeof Notification === 'undefined') {
    appStore.showError(t('canvas.prefsNotifyUnsupported'))
    return
  }
  if (Notification.permission === 'granted') {
    setStudioDesktopNotify(true)
    return
  }
  if (Notification.permission === 'denied') {
    appStore.showError(t('canvas.prefsNotifyDenied'))
    return
  }
  try {
    const result = await Notification.requestPermission()
    if (result === 'granted') setStudioDesktopNotify(true)
    else appStore.showError(t('canvas.prefsNotifyDenied'))
  } catch {
    appStore.showError(t('canvas.prefsNotifyUnsupported'))
  }
}
async function clearUnstarredMedia() {
  if (clearingCache.value) return
  const unstarredImages = imageAssets.value.filter(item => !item.starred)
  const unstarredVideos = videoHistory.value.filter(item => !item.starred)
  const total = unstarredImages.length + unstarredVideos.length
  if (!total) {
    appStore.showInfo(t('canvas.storageClearNone'))
    return
  }
  if (!(await confirmStudio({ message: t('canvas.storageClearConfirm', { n: total }), danger: true }))) return
  clearingCache.value = true
  try {
    for (const img of unstarredImages) await img.remove()
    for (const vid of unstarredVideos) await deleteVideoHistory(vid.id)
    await Promise.all([reloadImageAssets(), loadVideoHistory(), refreshStorageEstimate()])
    appStore.showSuccess(t('canvas.storageCleared', { n: total }))
  } finally {
    clearingCache.value = false
  }
}
function exportStudioBackup() {
  const payload = {
    version: 1,
    exportedAt: new Date().toISOString(),
    preferences: {
      defaultMode: studioPreferences.defaultMode,
      sendKey: studioPreferences.sendKey,
      autoOpenHistory: studioPreferences.autoOpenHistory
    },
    customRoles: customChatRoles.value.map(r => ({
      name: r.name,
      description: r.description,
      icon: r.icon,
      system: r.system,
      skills: r.skills
    })),
    prompts: prompts.value
      .filter(p => !p.builtin)
      .map(p => ({ name: p.name, category: p.category, content: p.content }))
  }
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `studio-backup-${new Date().toISOString().slice(0, 10)}.json`
  a.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 5000)
  appStore.showSuccess(t('canvas.backupExported'))
}
async function importStudioBackup(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const raw = await file.text()
    const parsed = JSON.parse(raw) as {
      version?: number
      preferences?: { defaultMode?: 'conversation' | 'chat' | 'video'; sendKey?: 'enter' | 'mod_enter'; autoOpenHistory?: boolean }
      customRoles?: Array<{ name?: string; description?: string; icon?: string; system?: string; skills?: string[] }>
      prompts?: Array<{ name?: string; category?: string; content?: string }>
    }
    if (!parsed || typeof parsed !== 'object') throw new Error('invalid')
    if (parsed.preferences) {
      if (parsed.preferences.defaultMode) setStudioDefaultMode(parsed.preferences.defaultMode)
      if (parsed.preferences.sendKey) setStudioSendKey(parsed.preferences.sendKey)
      if (typeof parsed.preferences.autoOpenHistory === 'boolean') setStudioAutoOpenHistory(parsed.preferences.autoOpenHistory)
    }
    let importedRoles = 0
    if (Array.isArray(parsed.customRoles)) {
      const existingNames = new Set(customChatRoles.value.map(r => r.name))
      for (const role of parsed.customRoles) {
        if (!role?.name || !role?.system || existingNames.has(role.name.trim())) continue
        const saved = saveCustomChatRole({
          name: role.name,
          description: role.description,
          icon: role.icon as StudioCustomRoleIcon | undefined,
          system: role.system,
          skills: Array.isArray(role.skills) ? role.skills : []
        })
        if (saved) {
          existingNames.add(saved.name)
          importedRoles++
        }
      }
    }
    let importedPrompts = 0
    if (Array.isArray(parsed.prompts)) {
      await loadPrompts()
      const existingContents = new Set(prompts.value.map(p => p.content.trim()))
      for (const p of parsed.prompts) {
        if (!p?.name || !p?.content || existingContents.has(p.content.trim())) continue
        await addPrompt(p.name, p.category || '', p.content)
        existingContents.add(p.content.trim())
        importedPrompts++
      }
    }
    appStore.showSuccess(t('canvas.backupImported', { roles: importedRoles, prompts: importedPrompts }))
  } catch {
    appStore.showError(t('canvas.backupInvalid'))
  }
}

const loading = ref(true)
const chatKeyCount = ref(0)
let disposed = false
const aiKeyOptions = computed<ToolbarOption[]>(() => aiKeys.value.map(k => ({ value: k.id, label: k.name })))
const aiModelOptions = computed<ToolbarOption[]>(() => aiModels.value.map(m => ({ value: m, label: m })))
function setPolishKey(value: ToolbarValue) {
  aiKeyId.value = value === null || value === '' ? null : Number(value)
  void onAIKeyChange()
}
function setPolishModel(value: ToolbarValue) {
  if (typeof value === 'string') {
    aiModel.value = value
    rememberAIModel()
  }
}
const groups = computed(() => {
  const map = new Map<number, { id: number; name: string; platform: string; count: number; image: boolean; video: boolean }>()
  const seen = new Set<string>()
  const collect = (options: Array<{ id: string; group_id: number; group_name: string; platform?: string }>, kind: 'image' | 'video') => {
    for (const model of options) {
      if (!model.group_id) continue
      const row = map.get(model.group_id) || { id: model.group_id, name: model.group_name || String(model.group_id), platform: model.platform || '', count: 0, image: false, video: false }
      row[kind] = true
      if (!seen.has(`${model.group_id}:${model.id}`)) {
        seen.add(`${model.group_id}:${model.id}`)
        row.count++
      }
      map.set(model.group_id, row)
    }
  }
  if (!imageError.value) collect(imageModels.value, 'image')
  if (!videoError.value) collect(videoModels.value, 'video')
  return [...map.values()]
})
const chatStatusText = computed(() => {
  if (loading.value) return t('canvas.configLoading')
  return chatKeyCount.value > 0 ? t('canvas.configChatKeysReady', { n: chatKeyCount.value }) : t('canvas.configChatKeysMissing')
})
const chatDotClass = computed(() => {
  if (loading.value) return ''
  return chatKeyCount.value > 0 ? 'studio-dot--ok' : ''
})
const chatValueClass = computed(() => {
  if (loading.value || chatKeyCount.value === 0) return 'studio-value--muted'
  return 'studio-value--ok'
})
/** 状态文案只反映真实加载结果:加载中 / 不可用 / 已就绪 */
function statusText(error: string) {
  return t(loading.value ? 'canvas.configLoading' : error ? 'canvas.configUnavailable' : 'canvas.configReady')
}
function dotClass(error: string) {
  if (loading.value) return ''
  return error ? 'studio-dot--error' : 'studio-dot--ok'
}
function valueClass(error: string) {
  if (loading.value) return 'studio-value--muted'
  return error ? 'studio-value--error' : 'studio-value--ok'
}
async function reload() {
  loading.value = true
  try {
    const [keys] = await Promise.all([
      listStudioKeys().catch(() => []),
      initAIOptions().catch(() => undefined),
      loadImageModels(),
      loadVideoModels(),
      loadVideoHistory().catch(() => undefined),
      loadPrompts().catch(() => undefined),
      refreshStorageEstimate()
    ])
    if (!disposed) chatKeyCount.value = keys.length
  }
  finally { if (!disposed) loading.value = false }
}
async function onQuickCreateKey() {
  const created = await createStudioDefaultKey()
  if (created) await reload()
}
function onStudioKeyCreated() {
  void reload()
}
onMounted(() => {
  window.addEventListener('studio-key-created', onStudioKeyCreated)
  void reload()
})
onActivated(reload)
onUnmounted(() => {
  disposed = true
  window.removeEventListener('studio-key-created', onStudioKeyCreated)
})
</script>

<style scoped>
.config-wrap {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
  align-content: start;
  gap: 14px;
  max-width: 62rem;
  margin: 0 auto;
}
.config-section {
  min-width: 0;
}
.config-section--wide {
  position: relative;
  z-index: 2;
}
.config-section--wide,
.config-section:last-child {
  grid-column: 1 / -1;
}
.pref-row {
  flex-wrap: wrap;
  gap: 10px 14px;
  padding-block: 10px;
}
.pref-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1 1 14rem;
}
.pref-title {
  font-size: 13px;
  font-weight: 650;
  color: var(--st-text);
}
.pref-hint {
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--st-muted);
}
.pref-switch {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 44px;
  height: 26px;
  padding: 2px;
  border: 1px solid var(--st-border);
  border-radius: 999px;
  background: var(--st-surface);
  transition: background-color 0.16s ease, border-color 0.16s ease;
}
.pref-switch.is-on {
  border-color: var(--st-accent-border);
  background: var(--st-accent);
}
.pref-switch-thumb {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.28);
  transform: translateX(0);
  transition: transform 0.16s ease;
}
.pref-switch.is-on .pref-switch-thumb {
  transform: translateX(18px);
}
.pref-switch:focus-visible {
  outline: 2px solid var(--st-focus);
  outline-offset: 2px;
}
.config-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px 16px;
}
.config-rows {
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.config-group-name {
  min-width: 0;
  color: var(--st-text);
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.storage-meter {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.storage-meter-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: var(--st-text-soft);
}
.storage-bar {
  height: 8px;
  border-radius: 999px;
  overflow: hidden;
  background: var(--st-surface);
  border: 1px solid var(--st-border);
}
.storage-bar-fill {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--st-accent);
  transition: width 0.25s ease;
}
.storage-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(6.5rem, 1fr));
  gap: 8px;
}
.storage-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 9px 11px;
  border-radius: 11px;
  border: 1px solid var(--st-border);
  background: var(--st-panel-soft);
}
.storage-stat span {
  font-size: 11px;
  color: var(--st-muted);
}
.storage-stat strong {
  font-size: 16px;
  font-weight: 700;
  color: var(--st-text);
}
.storage-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
</style>
