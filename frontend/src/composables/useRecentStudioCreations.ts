import { onMounted, onUnmounted, ref } from 'vue'
import { listChatAssetTurns } from './useChatDrawEngine'
import { loadStudioChatHistory } from './studioChatStorage'
import { openStudioHistoryDb } from './studioHistory'
import { sessionOwnerKey } from './studioSession'
import type { StudioTab } from '@/components/canvas/studioSections'

export interface RecentStudioCreation {
  id: string
  kind: 'conversation' | 'image' | 'video'
  tab: StudioTab
  title: string
  subtitle: string
  ts: number
  thumbUrl?: string
  videoUrl?: string
}

interface RawLegacyImageItem {
  id: number
  ts: number
  model: string
  prompt: string
  images?: Array<{ blob?: Blob; failed?: boolean }>
}

interface RawVideoHistoryItem {
  id: number
  ts: number
  model: string
  prompt: string
  seconds?: number
  blob?: Blob
}

async function readHistoryStore<T>(kind: 'image' | 'video', owner: string): Promise<T[]> {
  if (typeof indexedDB === 'undefined') return []
  const db = await openStudioHistoryDb(kind, owner)
  try {
    return await new Promise<T[]>((resolve, reject) => {
      const req = db.transaction('history', 'readonly').objectStore('history').getAll()
      req.onsuccess = () => resolve((req.result as T[]) || [])
      req.onerror = () => reject(req.error)
    })
  } finally {
    db.close()
  }
}

export function useRecentStudioCreations(limit = 4) {
  const items = ref<RecentStudioCreation[]>([])
  const loading = ref(false)
  const objectUrls: string[] = []
  let disposed = false
  let requestSeq = 0

  function revokeUrls() {
    while (objectUrls.length) {
      const url = objectUrls.pop()
      if (url && typeof URL.revokeObjectURL === 'function') {
        URL.revokeObjectURL(url)
      }
    }
  }

  function trackBlobUrl(blob: Blob): string {
    if (typeof URL.createObjectURL !== 'function') return ''
    const url = URL.createObjectURL(blob)
    objectUrls.push(url)
    return url
  }

  async function reload() {
    if (typeof indexedDB === 'undefined') {
      items.value = []
      return
    }
    const seq = ++requestSeq
    const owner = sessionOwnerKey()
    loading.value = true
    try {
      const [chats, chatImageTurns, legacyImages, videos] = await Promise.all([
        loadStudioChatHistory(owner, () => !disposed && seq === requestSeq && owner === sessionOwnerKey()).catch(() => []),
        listChatAssetTurns().catch(() => []),
        readHistoryStore<RawLegacyImageItem>('image', owner).catch(() => []),
        readHistoryStore<RawVideoHistoryItem>('video', owner).catch(() => [])
      ])
      if (disposed || seq !== requestSeq || owner !== sessionOwnerKey()) return

      revokeUrls()
      const candidates: Array<{
        id: string
        kind: RecentStudioCreation['kind']
        tab: StudioTab
        title: string
        subtitle: string
        ts: number
        imageBlob?: Blob
        videoBlob?: Blob
      }> = []

      for (const chat of chats) {
        if (!chat.messages?.length) continue
        const firstUserMsg = chat.messages.find((m) => m.role === 'user')?.content || ''
        const lastModel = [...chat.messages].reverse().find((m) => m.model)?.model || ''
        const title = (chat.title || firstUserMsg).trim()
        if (!title) continue
        candidates.push({
          id: `conv:${chat.id}`,
          kind: 'conversation',
          tab: 'conversation',
          title,
          subtitle: lastModel,
          ts: chat.updatedAt || chat.createdAt
        })
      }

      for (const turn of chatImageTurns) {
        const doneImg = turn.images?.find((img) => img.status === 'done' && img.blob instanceof Blob)
        if (!doneImg?.blob) continue
        candidates.push({
          id: `img-turn:${turn.id}`,
          kind: 'image',
          tab: 'chat',
          title: turn.prompt.trim(),
          subtitle: turn.model,
          ts: turn.ts,
          imageBlob: doneImg.blob
        })
      }

      for (const item of legacyImages) {
        const valid = item.images?.find((img) => !img.failed && img.blob instanceof Blob)
        if (!valid?.blob) continue
        candidates.push({
          id: `img-legacy:${item.id}`,
          kind: 'image',
          tab: 'chat',
          title: (item.prompt || '').trim(),
          subtitle: item.model || '',
          ts: item.ts,
          imageBlob: valid.blob
        })
      }

      for (const video of videos) {
        if (!(video.blob instanceof Blob)) continue
        candidates.push({
          id: `vid:${video.id}`,
          kind: 'video',
          tab: 'video',
          title: (video.prompt || '').trim(),
          subtitle: [video.model, video.seconds ? `${video.seconds}s` : ''].filter(Boolean).join(' · '),
          ts: video.ts,
          videoBlob: video.blob
        })
      }

      candidates.sort((a, b) => b.ts - a.ts)
      items.value = candidates.slice(0, Math.max(1, limit)).map((entry) => ({
        id: entry.id,
        kind: entry.kind,
        tab: entry.tab,
        title: entry.title,
        subtitle: entry.subtitle,
        ts: entry.ts,
        thumbUrl: entry.imageBlob ? trackBlobUrl(entry.imageBlob) : undefined,
        videoUrl: entry.videoBlob ? trackBlobUrl(entry.videoBlob) : undefined
      }))
    } finally {
      if (!disposed && seq === requestSeq) loading.value = false
    }
  }

  onMounted(() => {
    void reload()
  })

  onUnmounted(() => {
    disposed = true
    revokeUrls()
  })

  return {
    recentCreations: items,
    loadingCreations: loading,
    reloadCreations: reload
  }
}
