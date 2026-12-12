<template>
  <div class="chat-roles">
    <button
      ref="trigger"
      type="button"
      class="role-trigger"
      :class="{ 'is-selected': role }"
      data-testid="chat-role-picker"
      :disabled="disabled"
      aria-haspopup="dialog"
      :aria-expanded="open"
      :aria-label="role ? t('studioChatRoles.current', { name: role.name }) : t('studioChatRoles.choose')"
      @click="showPicker"
    >
      <Icon :name="role?.icon ?? 'user'" size="sm" aria-hidden="true" />
      <span class="max-w-[9rem] truncate">{{ role ? role.name : t('studioChatRoles.roles') }}</span>
      <Icon name="chevronDown" size="xs" aria-hidden="true" />
    </button>

    <div v-if="role && role.skills.length && !hideSkills" class="role-skills" role="group" :aria-label="t('studioChatRoles.skills')">
      <button
        v-for="skill in role.skills"
        :key="skill.id"
        type="button"
        class="role-skill"
        :disabled="disabled"
        :data-testid="`chat-skill-${skill.id}`"
        @click="emit('example', skill.prompt)"
      >{{ skill.label }}</button>
    </div>
  </div>

  <Teleport to="body">
    <div v-if="open" class="studio-shell role-backdrop" :data-studio-theme="studioTheme" @click.self="closeModal">
      <section ref="dialog" class="role-picker" role="dialog" aria-modal="true" :aria-labelledby="headingId" tabindex="-1">
        <header class="role-header">
          <h2 :id="headingId">{{ editingCustom ? t(editingId ? 'studioChatRoles.editCustom' : 'studioChatRoles.createCustom') : t('studioChatRoles.choose') }}</h2>
          <button type="button" class="role-icon-button" :aria-label="t('studioChatRoles.close')" @click="closeModal">
            <Icon name="x" size="sm" aria-hidden="true" />
          </button>
        </header>

        <!-- 自定义角色新建/编辑表单 -->
        <form v-if="editingCustom" class="role-custom-form" @submit.prevent="submitCustomRole">
          <label class="studio-label">
            {{ t('studioChatRoles.customName') }}
            <input
              v-model="formName"
              type="text"
              maxlength="40"
              class="studio-input--boxed"
              data-testid="custom-role-name"
              :placeholder="t('studioChatRoles.customNamePlaceholder')"
              required
            />
          </label>
          <label class="studio-label">
            {{ t('studioChatRoles.customDesc') }}
            <input
              v-model="formDesc"
              type="text"
              maxlength="140"
              class="studio-input--boxed"
              :placeholder="t('studioChatRoles.customDescPlaceholder')"
            />
          </label>
          <div class="studio-label">
            <span>{{ t('studioChatRoles.customIcon') }}</span>
            <div class="role-icon-grid" role="radiogroup" :aria-label="t('studioChatRoles.customIcon')">
              <button
                v-for="ic in STUDIO_CUSTOM_ROLE_ICONS"
                :key="ic"
                type="button"
                role="radio"
                class="role-icon-opt"
                :aria-checked="formIcon === ic"
                :class="{ 'is-active': formIcon === ic }"
                :aria-label="ic"
                @click="formIcon = ic"
              >
                <Icon :name="ic" size="sm" aria-hidden="true" />
              </button>
            </div>
          </div>
          <label class="studio-label">
            {{ t('studioChatRoles.customSystem') }}
            <textarea
              v-model="formSystem"
              rows="5"
              maxlength="4000"
              class="studio-textarea"
              data-testid="custom-role-system"
              :placeholder="t('studioChatRoles.customSystemPlaceholder')"
              required
            ></textarea>
          </label>
          <label class="studio-label">
            {{ t('studioChatRoles.customSkillLabel') }}
            <textarea
              v-model="formSkills"
              rows="3"
              class="studio-textarea"
              :placeholder="t('studioChatRoles.customSkillPlaceholder')"
            ></textarea>
          </label>
          <footer class="role-footer">
            <button type="button" class="studio-btn studio-btn--ghost studio-btn--sm" @click="cancelCustomEditor">{{ t('common.cancel') }}</button>
            <button
              type="submit"
              class="studio-btn studio-btn--primary studio-btn--sm"
              data-testid="custom-role-save"
              :disabled="!formName.trim() || !formSystem.trim()"
            >{{ t('common.save') }}</button>
          </footer>
        </form>

        <!-- 角色浏览列表 -->
        <template v-else>
          <div class="role-toolbar">
            <div class="role-filters" role="group" :aria-label="t('studioChatRoles.roles')">
              <button type="button" :aria-pressed="!mine" @click="mine = false">{{ t('studioChatRoles.all') }}</button>
              <button ref="mineButton" type="button" :aria-pressed="mine" @click="mine = true">{{ t('studioChatRoles.mine') }}</button>
            </div>
            <button
              type="button"
              class="role-new-btn"
              data-testid="chat-role-create"
              @click="openCreateCustom"
            >
              <Icon name="plus" size="xs" aria-hidden="true" />
              <span>{{ t('studioChatRoles.createCustom') }}</span>
            </button>
          </div>
          <ul v-if="visibleRoles.length" class="role-list">
            <li v-for="item in visibleRoles" :key="item.id">
              <div class="role-card-identity">
                <span class="role-icon"><Icon :name="item.icon" size="md" aria-hidden="true" /></span>
                <div class="min-w-0">
                  <div class="flex items-center gap-1.5">
                    <h3>{{ item.name }}</h3>
                    <span v-if="!item.builtin" class="role-custom-badge">{{ t('studioChatRoles.customTag') }}</span>
                  </div>
                  <p>{{ item.description || item.system }}</p>
                </div>
              </div>
              <div class="role-card-actions">
                <button
                  type="button"
                  class="role-use"
                  :data-testid="`chat-role-use-${item.id}`"
                  :aria-label="item.id === roleId ? t('studioChatRoles.selected', { name: item.name }) : `${t('studioChatRoles.use')} · ${item.name}`"
                  :aria-pressed="item.id === roleId"
                  @click="choose(item.id)"
                >
                  <Icon v-if="item.id === roleId" name="check" size="xs" aria-hidden="true" />
                  {{ t(item.id === roleId ? 'studioChatRoles.selected' : 'studioChatRoles.use', { name: item.name }) }}
                </button>
                <button
                  type="button"
                  class="role-save"
                  :data-testid="`chat-role-save-${item.id}`"
                  :aria-pressed="savedIds.includes(item.id)"
                  :aria-label="`${item.name} · ${t(savedIds.includes(item.id) ? 'studioChatRoles.unsave' : 'studioChatRoles.save')}`"
                  @click="toggleSaved(item.id)"
                >
                  <Icon :name="savedIds.includes(item.id) ? 'check' : 'plus'" size="xs" aria-hidden="true" />
                  {{ t(savedIds.includes(item.id) ? 'studioChatRoles.unsave' : 'studioChatRoles.save') }}
                </button>
                <template v-if="!item.builtin">
                  <button
                    type="button"
                    class="role-save"
                    :aria-label="`${item.name} · ${t('studioChatRoles.editCustom')}`"
                    @click="openEditCustom(item.id)"
                  ><Icon name="edit" size="xs" aria-hidden="true" /></button>
                  <button
                    type="button"
                    class="role-save role-del"
                    :aria-label="`${item.name} · ${t('studioChatRoles.deleteCustom')}`"
                    @click="removeCustom(item.id, item.name)"
                  ><Icon name="trash" size="xs" aria-hidden="true" /></button>
                </template>
              </div>
            </li>
          </ul>
          <p v-else class="role-empty">{{ t('studioChatRoles.emptySaved') }}</p>
          <footer v-if="role" class="role-footer">
            <span>{{ t('studioChatRoles.current', { name: role.name }) }}</span>
            <button type="button" data-testid="chat-role-clear" @click="choose(null)">{{ t('studioChatRoles.clear') }}</button>
          </footer>
        </template>
      </section>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { studioTheme } from '@/composables/useInfiniteCanvas'
import { confirmStudio } from '@/composables/useStudioConfirm'
import { useStudioDialog } from '@/composables/useStudioDialog'
import { studioChatRoles } from '@/composables/studioChatRoles'
import {
  customChatRoles,
  deleteCustomChatRole,
  getCustomChatRole,
  resolveStudioChatRole,
  saveCustomChatRole,
  STUDIO_CUSTOM_ROLE_ICONS,
  type ResolvedStudioRole,
  type StudioCustomRoleIcon
} from '@/composables/studioCustomRoles'

const props = defineProps<{
  roleId?: string
  savedIds: readonly string[]
  disabled: boolean
  /** 首页把技能放在下方卡片里，输入框里只留角色按钮。 */
  hideSkills?: boolean
}>()
const emit = defineEmits<{
  select: [id: string | null]
  toggleSaved: [id: string]
  example: [text: string]
}>()
const { t } = useI18n()
const app = useAppStore()
const role = computed(() => resolveStudioChatRole(props.roleId, t))
const open = ref(false)
const mine = ref(false)
const dialog = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const mineButton = ref<HTMLButtonElement>()
const headingId = useId()

const editingCustom = ref(false)
const editingId = ref('')
const formName = ref('')
const formDesc = ref('')
const formIcon = ref<StudioCustomRoleIcon>('sparkles')
const formSystem = ref('')
const formSkills = ref('')

const allRoles = computed<ResolvedStudioRole[]>(() => [
  ...studioChatRoles.map(item => resolveStudioChatRole(item.id, t)!).filter(Boolean),
  ...customChatRoles.value.map(item => resolveStudioChatRole(item.id, t)!).filter(Boolean)
])
const visibleRoles = computed(() => (mine.value
  ? allRoles.value.filter(item => props.savedIds.includes(item.id))
  : allRoles.value))

function closeModal() {
  open.value = false
  editingCustom.value = false
}

useStudioDialog(dialog, closeModal, open)
watch(() => props.disabled, disabled => { if (disabled) closeModal() })

function showPicker() {
  mine.value = false
  editingCustom.value = false
  trigger.value?.focus()
  open.value = true
}

function choose(id: string | null) {
  if (props.disabled) return
  if (id !== (props.roleId ?? null)) emit('select', id)
  closeModal()
}

async function toggleSaved(id: string) {
  emit('toggleSaved', id)
  if (mine.value) {
    await nextTick()
    if (open.value && !props.savedIds.includes(id)) mineButton.value?.focus()
  }
}

function openCreateCustom() {
  editingId.value = ''
  formName.value = ''
  formDesc.value = ''
  formIcon.value = 'sparkles'
  formSystem.value = ''
  formSkills.value = ''
  editingCustom.value = true
}

function openEditCustom(id: string) {
  const existing = getCustomChatRole(id)
  if (!existing) return
  editingId.value = existing.id
  formName.value = existing.name
  formDesc.value = existing.description
  formIcon.value = existing.icon
  formSystem.value = existing.system
  formSkills.value = existing.skills.join('\n')
  editingCustom.value = true
}

function cancelCustomEditor() {
  editingCustom.value = false
}

function submitCustomRole() {
  const saved = saveCustomChatRole({
    id: editingId.value || undefined,
    name: formName.value,
    description: formDesc.value,
    icon: formIcon.value,
    system: formSystem.value,
    skills: formSkills.value.split('\n').map(line => line.trim()).filter(Boolean)
  })
  if (!saved) return
  app.showSuccess(t('studioChatRoles.customSaved'))
  editingCustom.value = false
  emit('select', saved.id)
  closeModal()
}

async function removeCustom(id: string, name: string) {
  if (!(await confirmStudio({ message: t('studioChatRoles.deleteCustomConfirm', { name }), danger: true }))) return
  if (props.roleId === id) emit('select', null)
  deleteCustomChatRole(id)
}
</script>

<style scoped>
.chat-roles {
  display: flex; flex-wrap: wrap; gap: 4px 8px; align-items: center;
  min-width: 0; margin: 0 0 6px;
}
.role-trigger, .role-skill, .role-filters button, .role-card-actions button, .role-footer button, .role-icon-button, .role-new-btn {
  display: inline-flex; align-items: center; justify-content: center; gap: 6px;
  min-height: 34px; border-radius: 8px; font-size: 12px; line-height: 1.35; font-weight: 600;
}
.role-trigger {
  flex: none; max-width: 100%; padding: 5px 9px; border: 1px solid var(--st-border);
  background: var(--st-panel-solid); color: var(--st-text);
}
.role-trigger.is-selected, .role-filters button[aria-pressed='true'] {
  border-color: var(--st-accent-border); color: var(--st-accent-text); background: var(--st-accent-soft);
}
.role-skills { display: flex; flex: 1 1 20rem; min-width: 0; gap: 5px; flex-wrap: wrap; }
.role-skill {
  padding: 4px 9px; background: var(--st-panel-solid); color: var(--st-text-soft);
  border: 1px solid var(--st-border);
}
.role-trigger:hover:not(:disabled), .role-skill:hover:not(:disabled), .role-save:hover, .role-icon-button:hover, .role-new-btn:hover {
  color: var(--st-accent-text); border-color: var(--st-accent-border);
}
.role-del:hover { color: var(--st-danger) !important; border-color: var(--st-danger-border) !important; }
.chat-roles button:disabled { opacity: .6; cursor: not-allowed; }
.chat-roles button:focus-visible, .role-picker button:focus-visible { outline: 2px solid var(--st-focus); outline-offset: -2px; }
.role-backdrop {
  position: fixed; inset: 0; z-index: 270; display: grid; place-items: center;
  padding: 16px; background: rgb(2 8 20 / 55%); backdrop-filter: blur(4px);
}
.role-picker {
  display: flex; flex-direction: column; width: min(100%, 36rem); min-height: 0;
  max-height: calc(100dvh - 32px); overflow: auto; overscroll-behavior: contain;
  padding: 18px 20px 14px; border: 1px solid var(--st-border); border-radius: 18px;
  background: var(--st-panel-solid); color: var(--st-text); box-shadow: var(--st-shadow-lg);
}
.role-header, .role-footer, .role-card-actions, .role-toolbar { display: flex; align-items: center; gap: 8px; }
.role-header, .role-footer, .role-toolbar { justify-content: space-between; }
.role-toolbar { flex-wrap: wrap; margin: 10px 0; }
.role-header h2 { margin: 0; font-size: 17px; font-weight: 680; line-height: 1.35; }
.role-icon-button { width: 34px; height: 34px; color: var(--st-text-soft); }
.role-filters { display: flex; flex-wrap: wrap; gap: 4px; }
.role-filters button { padding: 5px 12px; border: 1px solid var(--st-border); color: var(--st-text-soft); }
.role-new-btn {
  padding: 5px 12px; border: 1px solid var(--st-accent-border); border-radius: 999px;
  background: var(--st-accent-soft); color: var(--st-accent-text);
}
.role-custom-badge {
  display: inline-flex; padding: 1px 6px; border-radius: 999px;
  background: var(--st-accent-soft); color: var(--st-accent-text); font-size: 10px; font-weight: 650;
}
.role-custom-form { display: flex; flex-direction: column; gap: 12px; margin-top: 12px; }
.role-icon-grid { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 4px; }
.role-icon-opt {
  display: grid; place-items: center; width: 34px; height: 34px;
  border: 1px solid var(--st-border); border-radius: 10px; background: var(--st-surface); color: var(--st-text-soft);
}
.role-icon-opt.is-active {
  border-color: var(--st-accent-border); background: var(--st-accent-soft); color: var(--st-accent-text);
}
.role-list { margin: 0; padding: 0; list-style: none; }
.role-list li { display: grid; gap: 10px; padding: 12px 0; border-top: 1px solid var(--st-border); }
.role-card-identity { display: grid; grid-template-columns: 34px minmax(0, 1fr); align-items: start; gap: 10px; }
.role-icon { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 9px; background: var(--st-accent-soft); color: var(--st-accent-text); }
.role-card-identity h3 { margin: 0; font-size: 14px; line-height: 1.4; font-weight: 650; }
.role-card-identity p, .role-empty, .role-footer { font-size: 12px; line-height: 1.5; color: var(--st-text-soft); }
.role-card-identity p {
  margin: 3px 0 0; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
}
.role-card-actions { margin-inline-start: 44px; flex-wrap: wrap; }
.role-card-actions button { padding: 5px 10px; }
.role-use { border: 1px solid var(--st-accent-border); background: var(--st-accent-soft); color: var(--st-accent-text); }
.role-use:hover { border-color: var(--st-accent-text); }
.role-save { border: 1px solid var(--st-border); color: var(--st-text-soft); }
.role-footer { flex-wrap: wrap; border-top: 1px solid var(--st-border); padding-top: 10px; margin-top: 4px; }
.role-footer button:not(.studio-btn--primary) { color: var(--st-accent-text); padding: 5px 10px; }
.role-footer .studio-btn--primary { color: var(--st-accent-on); padding: 5px 14px; }
.role-empty { padding: 20px 0; }
@media (max-width: 639px) {
  .role-skills { flex-basis: 100%; flex-wrap: nowrap; min-width: 0; overflow-x: auto; }
  .role-skill { flex-shrink: 0; white-space: nowrap; }
  .role-backdrop { align-items: end; padding: 0; }
  .role-picker { width: 100%; max-height: 90dvh; padding: 12px 16px max(12px, env(safe-area-inset-bottom)); border-radius: 16px 16px 0 0; }
}
</style>
