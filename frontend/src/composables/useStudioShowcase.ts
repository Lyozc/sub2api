import { ref } from 'vue'
import type { IconName } from '@/components/icons/Icon.vue'
import {
  createDefaultStudioShowcaseConfig,
  getPublicStudioShowcaseConfig,
  normalizeStudioShowcaseConfig,
  type StudioChatShowcaseItem,
  type StudioMediaShowcaseCard,
  type StudioQuickChipItem,
  type StudioShowcaseConfig
} from '@/api/studioShowcase'
import { studioChatRoles } from '@/composables/studioChatRoles'
import dawn from '@/assets/studio/dawn.webp'
import forest from '@/assets/studio/forest.webp'
import aurora from '@/assets/studio/aurora.webp'
import product from '@/assets/studio/perfume.webp'
import portrait from '@/assets/studio/portrait.webp'
import poster from '@/assets/studio/poster.webp'
import storyboardArt from '@/assets/dashboard/video.webp'
import photographerArt from '@/assets/dashboard/image.webp'
import scriptwriterArt from '@/assets/dashboard/chat.webp'

const LS_SHOWCASE_SYNC = 'sub2api_studio_showcase_sync'

export const STUDIO_MEDIA_FALLBACK_COVERS = [dawn, forest, aurora] as const
export const STUDIO_IMAGE_COVERS = [product, portrait, poster] as const
export function studioMediaCover(kind: 'image' | 'video', index: number) {
  const covers = kind === 'image' ? STUDIO_IMAGE_COVERS : STUDIO_MEDIA_FALLBACK_COVERS
  return covers[index % covers.length]
}
export const STUDIO_CHAT_ROLE_ARTS = {
  storyboard: storyboardArt,
  photographer: photographerArt,
  scriptwriter: scriptwriterArt
} as const

export const STUDIO_CHIP_ICONS: readonly IconName[] = [
  'sparkles',
  'grid',
  'eye',
  'cube',
  'play',
  'refresh',
  'clock',
  'arrowsUpDown',
  'edit',
  'bolt'
]

export function isAllowedChipIcon(name?: string): name is IconName {
  return Boolean(name && (STUDIO_CHIP_ICONS as readonly string[]).includes(name))
}

export const studioShowcaseConfig = ref<StudioShowcaseConfig>(createDefaultStudioShowcaseConfig())
export const studioShowcaseLoaded = ref(false)
export const studioShowcaseLoading = ref(false)

let inflight: Promise<StudioShowcaseConfig> | null = null
let fetchSeq = 0

export async function ensureStudioShowcaseLoaded(force = false): Promise<StudioShowcaseConfig> {
  if (studioShowcaseLoaded.value && !force) return studioShowcaseConfig.value
  if (inflight && !force) return inflight
  studioShowcaseLoading.value = true
  const seq = ++fetchSeq
  const task = (async () => {
    try {
      const next = await getPublicStudioShowcaseConfig()
      studioShowcaseConfig.value = next
      studioShowcaseLoaded.value = true
      return next
    } catch {
      // Fall back gracefully to built-in defaults if network/endpoint is unavailable.
      return studioShowcaseConfig.value
    } finally {
      if (fetchSeq === seq) {
        studioShowcaseLoading.value = false
        inflight = null
      }
    }
  })()
  inflight = task
  return task
}

export function applyStudioShowcaseConfig(next: StudioShowcaseConfig) {
  studioShowcaseConfig.value = normalizeStudioShowcaseConfig(next)
  studioShowcaseLoaded.value = true
  try {
    localStorage.setItem(LS_SHOWCASE_SYNC, String(Date.now()))
  } catch {
    // Ignore storage quota / privacy mode errors
  }
}

export function resetStudioShowcaseStateForTests() {
  studioShowcaseConfig.value = createDefaultStudioShowcaseConfig()
  studioShowcaseLoaded.value = false
  studioShowcaseLoading.value = false
  inflight = null
}

if (typeof window !== 'undefined') {
  window.addEventListener('storage', (ev) => {
    if (ev.key === LS_SHOWCASE_SYNC) {
      void ensureStudioShowcaseLoaded(true)
    }
  })
}

export function buildBuiltinChatShowcaseItems(t: (key: string) => string): StudioChatShowcaseItem[] {
  return studioChatRoles.flatMap(role =>
    role.skills.map(skill => ({
      id: `${role.id}-${skill.id}`,
      role_id: role.id,
      title: t(skill.labelKey),
      prompt: t(skill.promptKey),
      image_url: ''
    }))
  )
}

export function buildBuiltinImageChips(t: (key: string) => string): StudioQuickChipItem[] {
  return [
    { id: 'product', icon: 'sparkles', label: t('canvas.pollo.imageChipProduct'), prompt: t('canvas.pollo.imageChipProductPrompt') },
    { id: 'poster', icon: 'grid', label: t('canvas.pollo.imageChipPoster'), prompt: t('canvas.pollo.imageChipPosterPrompt') },
    { id: 'portrait', icon: 'eye', label: t('canvas.pollo.imageChipPortrait'), prompt: t('canvas.pollo.imageChipPortraitPrompt') },
    { id: 'illust', icon: 'cube', label: t('canvas.pollo.imageChipIllust'), prompt: t('canvas.pollo.imageChipIllustPrompt') }
  ]
}

export function buildBuiltinVideoChips(t: (key: string) => string): StudioQuickChipItem[] {
  return [
    { id: 'narrative', icon: 'play', label: t('canvas.pollo.videoChipNarrative'), prompt: t('canvas.pollo.videoChipNarrativePrompt') },
    { id: 'orbit', icon: 'refresh', label: t('canvas.pollo.videoChipOrbit'), prompt: t('canvas.pollo.videoChipOrbitPrompt') },
    { id: 'timelapse', icon: 'clock', label: t('canvas.pollo.videoChipTimelapse'), prompt: t('canvas.pollo.videoChipTimelapsePrompt') },
    { id: 'action', icon: 'arrowsUpDown', label: t('canvas.pollo.videoChipAction'), prompt: t('canvas.pollo.videoChipActionPrompt') }
  ]
}

export function buildBuiltinImageCards(t: (key: string) => string): StudioMediaShowcaseCard[] {
  return [
    {
      id: 'commercial',
      tag: t('canvas.pollo.imageCard1Tag'),
      title: t('canvas.pollo.imageCard1Title'),
      subtitle: t('canvas.pollo.imageCard1Sub'),
      prompt: t('canvas.pollo.imageCard1Prompt'),
      image_url: ''
    },
    {
      id: 'realism',
      tag: t('canvas.pollo.imageCard2Tag'),
      title: t('canvas.pollo.imageCard2Title'),
      subtitle: t('canvas.pollo.imageCard2Sub'),
      prompt: t('canvas.pollo.imageCard2Prompt'),
      image_url: ''
    },
    {
      id: 'poster',
      tag: t('canvas.pollo.imageCard3Tag'),
      title: t('canvas.pollo.imageCard3Title'),
      subtitle: t('canvas.pollo.imageCard3Sub'),
      prompt: t('canvas.pollo.imageCard3Prompt'),
      image_url: ''
    }
  ]
}

export function buildBuiltinVideoCards(t: (key: string) => string): StudioMediaShowcaseCard[] {
  return [
    {
      id: 'dolly',
      tag: t('canvas.pollo.videoCard1Tag'),
      title: t('canvas.pollo.videoCard1Title'),
      subtitle: t('canvas.pollo.videoCard1Sub'),
      prompt: t('canvas.pollo.videoCard1Prompt'),
      image_url: '',
      video_url: ''
    },
    {
      id: 'living',
      tag: t('canvas.pollo.videoCard2Tag'),
      title: t('canvas.pollo.videoCard2Title'),
      subtitle: t('canvas.pollo.videoCard2Sub'),
      prompt: t('canvas.pollo.videoCard2Prompt'),
      image_url: '',
      video_url: ''
    },
    {
      id: 'timelapse',
      tag: t('canvas.pollo.videoCard3Tag'),
      title: t('canvas.pollo.videoCard3Title'),
      subtitle: t('canvas.pollo.videoCard3Sub'),
      prompt: t('canvas.pollo.videoCard3Prompt'),
      image_url: '',
      video_url: ''
    }
  ]
}
