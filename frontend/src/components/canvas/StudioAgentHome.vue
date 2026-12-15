<template>
  <div v-if="chatShowcase.enabled && visibleItems.length" class="agent-home">
    <section class="agent-skills" :aria-labelledby="headingId">
      <h2 :id="headingId" class="sr-only">{{ t('studioChatRoles.skills') }}</h2>
      <div v-if="showRoleFilterBar" class="agent-pills-bar">
        <div class="agent-pills" role="group" :aria-label="t('studioChatRoles.roles')">
          <button type="button" class="agent-pill" :aria-pressed="filter === 'all'" @click="chooseFilter('all')">{{ t('studioAgentHome.all') }}</button>
          <button
            v-for="role in filterRoles"
            :key="role.id"
            type="button"
            class="agent-pill"
            :aria-pressed="filter === role.id"
            @click="chooseFilter(role.id)"
          >{{ t(role.nameKey) }}</button>
        </div>
        <span class="agent-pills-hint">{{ t('studioAgentHome.roleFilterHint') }}</span>
      </div>

      <ul class="agent-skill-grid">
        <li v-for="skill in visibleItems" :key="skill.key" class="agent-skill">
          <img
            v-if="skill.art && !broken[skill.art]"
            class="agent-skill-art"
            :class="{ 'is-custom': skill.customArt }"
            :src="skill.art"
            @error="broken[skill.art] = true"
            alt=""
            width="84"
            height="84"
            loading="lazy"
            decoding="async"
          />
          <span v-else class="agent-skill-art agent-skill-icon" :class="skill.roleId" aria-hidden="true">
            <Icon :name="skill.icon" size="lg" />
          </span>
          <h3 :title="skill.label">{{ skill.label }}</h3>
          <button type="button" class="agent-description" :aria-expanded="expanded === skill.key" :title="skill.prompt" @click="expanded = expanded === skill.key ? '' : skill.key">
            <span>{{ skill.prompt }}</span>
            <Icon :name="expanded === skill.key ? 'chevronUp' : 'chevronDown'" size="xs" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="agent-skill-use"
            :disabled="disabled"
            :data-testid="`agent-skill-${skill.id}`"
            :aria-label="t('studioAgentHome.useSkill', { name: skill.label })"
            @click="emit('use', skill.roleId, skill.prompt)"
          >{{ t('studioAgentHome.use') }}</button>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId, watch } from 'vue'
import Icon, { type IconName } from '@/components/icons/Icon.vue'
import { useI18n } from 'vue-i18n'
import { studioChatRoles, type StudioChatRoleId } from '@/composables/studioChatRoles'
import {
  ensureStudioShowcaseLoaded,
  studioShowcaseConfig
} from '@/composables/useStudioShowcase'

const props = defineProps<{
  /** 当前对话已选的角色：默认筛到这个角色的技能。 */
  roleId?: string
  disabled: boolean
}>()
const emit = defineEmits<{
  use: [roleId: StudioChatRoleId | null, prompt: string]
  selectRole: [roleId: StudioChatRoleId | null]
}>()
const { t } = useI18n()
const headingId = useId()
const expanded = ref('')
const broken = reactive<Record<string, boolean>>({})
const skillIcons: Record<StudioChatRoleId, IconName[]> = {
  storyboard: ['film', 'camera', 'split'],
  photographer: ['cube', 'sun', 'search'],
  scriptwriter: ['chat', 'bolt', 'edit']
}

const isBuiltinRole = (id?: string): id is StudioChatRoleId =>
  id === 'storyboard' || id === 'photographer' || id === 'scriptwriter'

const filter = ref<'all' | StudioChatRoleId>(isBuiltinRole(props.roleId) ? props.roleId : 'all')
watch(() => props.roleId, (id) => { filter.value = isBuiltinRole(id) ? id : 'all' })
function chooseFilter(next: 'all' | StudioChatRoleId) {
  filter.value = next
  emit('selectRole', next === 'all' ? null : next)
}

const chatShowcase = computed(() => studioShowcaseConfig.value.chat)

interface ResolvedChatSkill {
  key: string
  id: string
  roleId: StudioChatRoleId | null
  label: string
  prompt: string
  art: string
  customArt: boolean
  icon: IconName
}

const allItems = computed<ResolvedChatSkill[]>(() => {
  if (chatShowcase.value.use_custom) {
    return chatShowcase.value.items
      .filter(item => item.title.trim() && item.prompt.trim())
      .map((item, index) => {
        const roleId = isBuiltinRole(item.role_id) ? item.role_id : null
        const customImg = (item.image_url || '').trim()
        return {
          key: `custom-${item.id}`,
          id: item.id,
          roleId,
          label: item.title,
          prompt: item.prompt,
          art: customImg,
          icon: skillIcons[roleId || 'scriptwriter'][index % 3],
          customArt: Boolean(customImg)
        }
      })
  }
  return studioChatRoles.flatMap(role =>
    role.skills.map((skill, index) => ({
      key: `${role.id}-${skill.id}`,
      id: skill.id,
      roleId: role.id,
      label: t(skill.labelKey),
      prompt: t(skill.promptKey),
      art: '',
      icon: skillIcons[role.id][index % 3],
      customArt: false
    }))
  )
})

const filterRoles = computed(() => {
  if (!chatShowcase.value.use_custom) return studioChatRoles
  const used = new Set(allItems.value.map(item => item.roleId).filter((r): r is StudioChatRoleId => Boolean(r)))
  return studioChatRoles.filter(role => used.has(role.id))
})

const showRoleFilterBar = computed(() => filterRoles.value.length > 0)

const visibleItems = computed(() => {
  if (!showRoleFilterBar.value || filter.value === 'all') return allItems.value
  const matched = allItems.value.filter(skill => skill.roleId === filter.value)
  return matched.length ? matched : allItems.value
})

onMounted(() => {
  void ensureStudioShowcaseLoaded()
})
</script>

<style scoped>
.agent-home {
  display: flex;
  flex-direction: column;
  gap: 30px;
  padding: 14px 16px 36px;
}

.agent-skills { width: 100%; max-width: 1120px; margin: 0 auto; }
.agent-pills-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 14px;
  margin-bottom: 16px;
}
.agent-pills { display: flex; flex-wrap: wrap; gap: 8px; }
.agent-pills-hint {
  font-size: 12px;
  color: var(--st-muted);
}
.agent-pill {
  min-height: 36px;
  padding: 0 16px;
  border: 1px solid var(--st-border);
  border-radius: 999px;
  color: var(--st-text-soft);
  font-size: 13px;
  font-weight: 650;
  transition: border-color .16s ease, color .16s ease, background .16s ease;
}
.agent-pill:hover { border-color: color-mix(in srgb, var(--st-text) 24%, transparent); color: var(--st-text); }
.agent-pill[aria-pressed='true'] {
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
}

.agent-skill-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
@media (max-width: 1023px) {
  .agent-skill-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 639px) {
  .agent-skill-grid { grid-template-columns: 1fr; }
  .agent-pills-hint { display: none; }
}
.agent-skill {
  display: grid;
  grid-template-columns: 48px minmax(0, 1fr) auto;
  grid-template-areas:
    'art title use'
    'art desc desc';
  grid-template-rows: auto 1fr;
  align-items: start;
  column-gap: 10px;
  row-gap: 6px;
  padding: 12px;
  border: 1px solid var(--st-border);
  border-radius: 14px;
  background: var(--st-panel-solid);
  transition: border-color .16s ease;
}
.agent-skill:hover { border-color: color-mix(in srgb, var(--st-accent) 36%, var(--st-border)); }
.agent-skill-art {
  grid-area: art;
  width: 48px;
  height: 48px;
  border-radius: 10px;
  background: #0c0c0e;
  object-fit: cover;
}
.agent-skill-icon { display: grid; place-items: center; color: var(--st-accent-text); background: var(--st-accent-soft); }
.agent-skill-icon.storyboard { color: var(--client-signal, var(--st-text-soft)); background: var(--st-panel-soft); }
.agent-skill-icon.photographer { color: var(--st-warn); background: var(--st-warn-soft); }
.agent-skill h3 {
  grid-area: title;
  align-self: center;
  margin: 0;
  overflow: hidden;
  color: var(--st-text);
  font-size: 14.5px;
  font-weight: 720;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-description {
  grid-area: desc;
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  text-align: left;
  overflow-wrap: anywhere;
}
.agent-description svg { flex-shrink: 0; color: var(--st-muted); }
.agent-description span {
  display: -webkit-box;
  margin: 0;
  overflow: hidden;
  color: var(--st-text-soft);
  font-size: 12.5px;
  line-height: 1.6;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.agent-description[aria-expanded="true"] span { display: block; }
.agent-skill-use {
  grid-area: use;
  min-height: 34px;
  padding: 0 14px;
  border: 1px solid var(--st-border);
  border-radius: 999px;
  color: var(--st-text);
  font-size: 12px;
  font-weight: 650;
  transition: border-color .16s ease, background .16s ease, color .16s ease;
}
.agent-skill-use:hover:enabled {
  border-color: var(--st-accent-border);
  background: var(--st-accent-soft);
  color: var(--st-accent-text);
}
.agent-skill-use:disabled { cursor: not-allowed; opacity: .55; }

.agent-home button:focus-visible { outline: 2px solid var(--st-focus); outline-offset: 2px; }

@media (max-width: 639px) {
  .agent-home { gap: 22px; padding: 10px 12px 28px; }
  .agent-skill { grid-template-columns: 42px minmax(0, 1fr) auto; }
  .agent-skill-art { width: 42px; height: 42px; }
  .agent-pills { flex-wrap: nowrap; overflow-x: auto; margin-inline: -12px; padding-inline: 12px; scrollbar-width: none; }
  .agent-pill { flex-shrink: 0; }
  .agent-skill-use { min-height: 34px; }
}

</style>
