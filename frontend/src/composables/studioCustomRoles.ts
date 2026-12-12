import { ref } from 'vue'
import type { IconName } from '@/components/icons/Icon.vue'
import { sessionOwnerKey } from './studioSession'
import { studioId } from './studioIdentity'
import { getStudioChatRole, type StudioChatRoleId } from './studioChatRoles'

export const STUDIO_CUSTOM_ROLE_ICONS = ['sparkles', 'edit', 'play', 'cube', 'brain', 'lightbulb', 'chat', 'camera'] as const
export type StudioCustomRoleIcon = (typeof STUDIO_CUSTOM_ROLE_ICONS)[number]

export interface StudioCustomRole {
  id: string
  name: string
  description: string
  icon: StudioCustomRoleIcon
  system: string
  skills: string[]
  updatedAt: number
}

export interface ResolvedStudioRole {
  id: string
  builtin: boolean
  icon: IconName
  name: string
  description: string
  system: string
  skills: Array<{ id: string; label: string; prompt: string }>
}

const MAX_CUSTOM_ROLES = 24
function storageKey(owner = sessionOwnerKey()) {
  return `studio_custom_roles:${owner}`
}

function sanitizeIcon(icon: unknown): StudioCustomRoleIcon {
  return (STUDIO_CUSTOM_ROLE_ICONS as readonly string[]).includes(String(icon))
    ? (icon as StudioCustomRoleIcon)
    : 'sparkles'
}

function readStored(owner = sessionOwnerKey()): StudioCustomRole[] {
  try {
    const raw = localStorage.getItem(storageKey(owner))
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter((item): item is Partial<StudioCustomRole> => Boolean(item && typeof item === 'object'))
      .filter(item => typeof item.id === 'string' && typeof item.name === 'string' && typeof item.system === 'string')
      .map(item => ({
        id: item.id!,
        name: item.name!.trim().slice(0, 40),
        description: typeof item.description === 'string' ? item.description.trim().slice(0, 140) : '',
        icon: sanitizeIcon(item.icon),
        system: item.system!.trim().slice(0, 4000),
        skills: Array.isArray(item.skills)
          ? item.skills.filter((s): s is string => typeof s === 'string' && Boolean(s.trim())).map(s => s.trim().slice(0, 500)).slice(0, 6)
          : [],
        updatedAt: typeof item.updatedAt === 'number' ? item.updatedAt : Date.now()
      }))
      .filter(item => Boolean(item.name && item.system))
      .slice(0, MAX_CUSTOM_ROLES)
  } catch {
    return []
  }
}

export const customChatRoles = ref<StudioCustomRole[]>(readStored())

function persist(owner = sessionOwnerKey()) {
  try {
    localStorage.setItem(storageKey(owner), JSON.stringify(customChatRoles.value))
  } catch {
    /* Storage failure must not crash the chat UI. */
  }
}

export function reloadCustomChatRoles() {
  customChatRoles.value = readStored()
}

export function getCustomChatRole(id: unknown): StudioCustomRole | undefined {
  if (typeof id !== 'string') return undefined
  return customChatRoles.value.find(role => role.id === id)
}

export function saveCustomChatRole(input: {
  id?: string
  name: string
  description?: string
  icon?: StudioCustomRoleIcon
  system: string
  skills?: string[]
}): StudioCustomRole | null {
  const name = input.name.trim().slice(0, 40)
  const system = input.system.trim().slice(0, 4000)
  if (!name || !system) return null
  const description = (input.description || '').trim().slice(0, 140)
  const icon = sanitizeIcon(input.icon)
  const skills = (input.skills || []).map(s => s.trim().slice(0, 500)).filter(Boolean).slice(0, 6)
  const now = Date.now()
  const existingIdx = input.id ? customChatRoles.value.findIndex(r => r.id === input.id) : -1
  if (existingIdx >= 0) {
    const updated: StudioCustomRole = { ...customChatRoles.value[existingIdx], name, description, icon, system, skills, updatedAt: now }
    customChatRoles.value = customChatRoles.value.map((r, i) => (i === existingIdx ? updated : r))
    persist()
    return updated
  }
  const created: StudioCustomRole = {
    id: `custom:${studioId()}`,
    name,
    description,
    icon,
    system,
    skills,
    updatedAt: now
  }
  customChatRoles.value = [created, ...customChatRoles.value].slice(0, MAX_CUSTOM_ROLES)
  persist()
  return created
}

export function deleteCustomChatRole(id: string): boolean {
  const before = customChatRoles.value.length
  customChatRoles.value = customChatRoles.value.filter(role => role.id !== id)
  if (customChatRoles.value.length === before) return false
  persist()
  return true
}

export function resolveStudioChatRole(id: unknown, t: (key: string) => string): ResolvedStudioRole | undefined {
  const builtin = getStudioChatRole(id as StudioChatRoleId)
  if (builtin) {
    return {
      id: builtin.id,
      builtin: true,
      icon: builtin.icon,
      name: t(builtin.nameKey),
      description: t(builtin.descriptionKey),
      system: t(builtin.systemKey),
      skills: builtin.skills.map(skill => ({
        id: skill.id,
        label: t(skill.labelKey),
        prompt: t(skill.promptKey)
      }))
    }
  }
  const custom = getCustomChatRole(id)
  if (!custom) return undefined
  return {
    id: custom.id,
    builtin: false,
    icon: custom.icon,
    name: custom.name,
    description: custom.description,
    system: custom.system,
    skills: custom.skills.map((prompt, index) => ({
      id: `custom-skill-${index}`,
      label: prompt.length > 18 ? `${prompt.slice(0, 18)}…` : prompt,
      prompt
    }))
  }
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', reloadCustomChatRoles)
  window.addEventListener('storage', (event) => {
    if (event.key === storageKey()) reloadCustomChatRoles()
  })
}
