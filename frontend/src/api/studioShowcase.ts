import { apiClient } from './client'
import type { StudioChatRoleId } from '@/composables/studioChatRoles'

export type StudioShowcaseRoleId = '' | StudioChatRoleId

export interface StudioChatShowcaseItem {
  id: string
  role_id: StudioShowcaseRoleId
  title: string
  prompt: string
  image_url?: string
}

export interface StudioShowcaseChatConfig {
  enabled: boolean
  use_custom: boolean
  items: StudioChatShowcaseItem[]
}

export interface StudioQuickChipItem {
  id: string
  label: string
  prompt: string
  icon?: string
}

export interface StudioMediaShowcaseCard {
  id: string
  tag: string
  title: string
  subtitle: string
  prompt: string
  image_url?: string
  video_url?: string
}

export interface StudioShowcaseMediaConfig {
  enabled: boolean
  use_custom_chips: boolean
  chips: StudioQuickChipItem[]
  use_custom_cards: boolean
  cards: StudioMediaShowcaseCard[]
}

export interface StudioShowcaseConfig {
  chat: StudioShowcaseChatConfig
  image: StudioShowcaseMediaConfig
  video: StudioShowcaseMediaConfig
}

export function createDefaultStudioShowcaseConfig(): StudioShowcaseConfig {
  return {
    chat: {
      enabled: true,
      use_custom: false,
      items: []
    },
    image: {
      enabled: true,
      use_custom_chips: false,
      chips: [],
      use_custom_cards: false,
      cards: []
    },
    video: {
      enabled: true,
      use_custom_chips: false,
      chips: [],
      use_custom_cards: false,
      cards: []
    }
  }
}

export function normalizeStudioShowcaseConfig(input?: Partial<StudioShowcaseConfig> | null): StudioShowcaseConfig {
  const def = createDefaultStudioShowcaseConfig()
  if (!input || typeof input !== 'object') return def
  const chat = input.chat
  const image = input.image
  const video = input.video
  return {
    chat: {
      enabled: typeof chat?.enabled === 'boolean' ? chat.enabled : true,
      use_custom: Boolean(chat?.use_custom),
      items: Array.isArray(chat?.items)
        ? chat.items.map((item, idx) => ({
            id: typeof item?.id === 'string' && item.id.trim() ? item.id.trim() : `chat-${idx + 1}`,
            role_id: (item?.role_id === 'storyboard' || item?.role_id === 'photographer' || item?.role_id === 'scriptwriter') ? item.role_id : '',
            title: typeof item?.title === 'string' ? item.title : '',
            prompt: typeof item?.prompt === 'string' ? item.prompt : '',
            image_url: typeof item?.image_url === 'string' ? item.image_url : ''
          }))
        : []
    },
    image: normalizeMediaSection(image, false),
    video: normalizeMediaSection(video, true)
  }
}

function normalizeMediaSection(
  section: Partial<StudioShowcaseMediaConfig> | undefined,
  allowVideo: boolean
): StudioShowcaseMediaConfig {
  return {
    enabled: typeof section?.enabled === 'boolean' ? section.enabled : true,
    use_custom_chips: Boolean(section?.use_custom_chips),
    chips: Array.isArray(section?.chips)
      ? section.chips.map((chip, idx) => ({
          id: typeof chip?.id === 'string' && chip.id.trim() ? chip.id.trim() : `chip-${idx + 1}`,
          label: typeof chip?.label === 'string' ? chip.label : '',
          prompt: typeof chip?.prompt === 'string' ? chip.prompt : '',
          icon: typeof chip?.icon === 'string' ? chip.icon : 'sparkles'
        }))
      : [],
    use_custom_cards: Boolean(section?.use_custom_cards),
    cards: Array.isArray(section?.cards)
      ? section.cards.map((card, idx) => ({
          id: typeof card?.id === 'string' && card.id.trim() ? card.id.trim() : `card-${idx + 1}`,
          tag: typeof card?.tag === 'string' ? card.tag : '',
          title: typeof card?.title === 'string' ? card.title : '',
          subtitle: typeof card?.subtitle === 'string' ? card.subtitle : '',
          prompt: typeof card?.prompt === 'string' ? card.prompt : '',
          image_url: typeof card?.image_url === 'string' ? card.image_url : '',
          video_url: allowVideo && typeof card?.video_url === 'string' ? card.video_url : ''
        }))
      : []
  }
}

export async function getPublicStudioShowcaseConfig(): Promise<StudioShowcaseConfig> {
  const { data } = await apiClient.get<StudioShowcaseConfig>('/settings/studio-showcase')
  return normalizeStudioShowcaseConfig(data)
}
