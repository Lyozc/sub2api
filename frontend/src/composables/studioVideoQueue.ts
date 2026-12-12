import { ref } from 'vue'
import { studioId } from './studioIdentity'

export interface VideoStoryboardQueueItem {
  id: string
  prompt: string
  included: boolean
}

export const videoStoryboardQueue = ref<VideoStoryboardQueueItem[]>([])

export function enqueueVideoStoryboardShots(shots: readonly string[]): number {
  const cleaned = shots.map((s) => s.trim()).filter(Boolean)
  if (!cleaned.length) return 0
  const additions = cleaned.map<VideoStoryboardQueueItem>((prompt) => ({
    id: studioId(),
    prompt,
    included: true
  }))
  videoStoryboardQueue.value = [...videoStoryboardQueue.value, ...additions]
  return additions.length
}

export function removeVideoQueueItem(id: string) {
  videoStoryboardQueue.value = videoStoryboardQueue.value.filter((item) => item.id !== id)
}

export function updateVideoQueueItem(id: string, prompt: string) {
  const item = videoStoryboardQueue.value.find((entry) => entry.id === id)
  if (item) item.prompt = prompt
}

export function toggleVideoQueueItem(id: string) {
  const item = videoStoryboardQueue.value.find((entry) => entry.id === id)
  if (item) item.included = !item.included
}

export function clearVideoStoryboardQueue() {
  videoStoryboardQueue.value = []
}

if (typeof window !== 'undefined') {
  window.addEventListener('studio-session-ended', clearVideoStoryboardQueue)
}
