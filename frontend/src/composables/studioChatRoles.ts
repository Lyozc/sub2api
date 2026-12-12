import type { IconName } from '@/components/icons/Icon.vue'

export type StudioChatRoleId = 'storyboard' | 'photographer' | 'scriptwriter'

function defineRole(id: StudioChatRoleId, icon: IconName, skillIds: string[]) {
  const prefix = `studioChatRoles.catalog.${id}`
  return {
    id, icon,
    nameKey: `${prefix}.name`,
    descriptionKey: `${prefix}.description`,
    systemKey: `${prefix}.system`,
    skills: skillIds.map(skillId => ({
      id: skillId,
      labelKey: `${prefix}.skills.${skillId}.label`,
      promptKey: `${prefix}.skills.${skillId}.prompt`
    }))
  }
}

export const studioChatRoles = [
  defineRole('storyboard', 'play', ['sixShots', 'cameraMoves', 'matchCut']),
  defineRole('photographer', 'cube', ['heroShots', 'lighting', 'detailShot']),
  defineRole('scriptwriter', 'edit', ['voiceover', 'hooks', 'rewrite'])
]

export function getStudioChatRole(id: unknown) {
  return studioChatRoles.find(role => role.id === id)
}
