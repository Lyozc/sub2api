export interface VideoCameraMotionPreset {
  id: string
  labelKey: string
  promptKey: string
}

export const VIDEO_CAMERA_MOTIONS: readonly VideoCameraMotionPreset[] = [
  { id: '', labelKey: 'videoStudio.cameraNone', promptKey: '' },
  { id: 'dolly_in', labelKey: 'videoStudio.cameraDollyIn', promptKey: 'videoStudio.cameraDollyInPrompt' },
  { id: 'orbit', labelKey: 'videoStudio.cameraOrbit', promptKey: 'videoStudio.cameraOrbitPrompt' },
  { id: 'track', labelKey: 'videoStudio.cameraTrack', promptKey: 'videoStudio.cameraTrackPrompt' },
  { id: 'crane_up', labelKey: 'videoStudio.cameraCraneUp', promptKey: 'videoStudio.cameraCraneUpPrompt' },
  { id: 'static', labelKey: 'videoStudio.cameraStatic', promptKey: 'videoStudio.cameraStaticPrompt' },
  { id: 'dolly_zoom', labelKey: 'videoStudio.cameraDollyZoom', promptKey: 'videoStudio.cameraDollyZoomPrompt' }
] as const

export function applyCameraMotionToPrompt(basePrompt: string, motionText: string, maxLength: number): string {
  const base = basePrompt.trim()
  const motion = motionText.trim()
  if (!motion) return base.slice(0, maxLength)
  if (!base) return motion.slice(0, maxLength)
  if (base.includes(motion)) return base.slice(0, maxLength)
  const sep = /[\u4e00-\u9fff]/.test(base + motion) ? '，' : ', '
  const combined = `${base}${sep}${motion}`
  if (combined.length <= maxLength) return combined
  return base.slice(0, maxLength)
}

export function waitForVideoEvent(
  target: HTMLVideoElement,
  eventName: string,
  timeoutMs: number,
  options: { signal?: AbortSignal; allowTimeout?: boolean } = {}
): Promise<void> {
  const { signal } = options
  return new Promise((resolve, reject) => {
    signal?.throwIfAborted()
    const timer = window.setTimeout(() => {
      cleanup()
      if (options.allowTimeout) resolve()
      else reject(new Error('video-load-timeout'))
    }, timeoutMs)
    const onAbort = () => {
      cleanup()
      reject(signal?.reason)
    }
    const onDone = () => {
      cleanup()
      resolve()
    }
    const onErr = () => {
      cleanup()
      reject(new Error('video-load-error'))
    }
    const cleanup = () => {
      signal?.removeEventListener('abort', onAbort)
      window.clearTimeout(timer)
      target.removeEventListener(eventName, onDone)
      target.removeEventListener('error', onErr)
    }
    signal?.addEventListener('abort', onAbort, { once: true })
    target.addEventListener(eventName, onDone, { once: true })
    target.addEventListener('error', onErr, { once: true })
  })
}

/**
 * Capture either the current frame or the final frame of a loaded HTMLVideoElement
 * into a PNG Blob without mutating the user's playback position permanently.
 */
export async function captureVideoElementFrame(
  video: HTMLVideoElement,
  mode: 'current' | 'last'
): Promise<Blob> {
  if (video.readyState < 2) {
    const waiting = waitForVideoEvent(video, 'loadeddata', 5000, { allowTimeout: true })
    try {
      video.load()
    } catch {
      /* Ignore load call errors on mocked/detached video elements */
    }
    await waiting
  }

  const wasPaused = video.paused
  const originalTime = Number.isFinite(video.currentTime) ? video.currentTime : 0
  let didSeek = false

  if (!wasPaused) {
    try {
      video.pause()
    } catch {
      /* Ignore pause errors */
    }
  }

  try {
    if (mode === 'last' && Number.isFinite(video.duration) && video.duration > 0.15) {
      const target = Math.max(0, video.duration - 0.12)
      if (Math.abs(video.currentTime - target) > 0.05) {
        const seeked = waitForVideoEvent(video, 'seeked', 4000, { allowTimeout: true })
        video.currentTime = target
        didSeek = true
        await seeked
      }
    }

    const width = video.videoWidth
    const height = video.videoHeight
    if (!width || !height) {
      throw new Error('video-frame-unavailable')
    }

    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      throw new Error('canvas-context-unavailable')
    }
    ctx.drawImage(video, 0, 0, width, height)

    const blob = await new Promise<Blob | null>((resolve) => {
      try {
        canvas.toBlob((result) => resolve(result), 'image/png')
      } catch {
        resolve(null)
      }
    })
    if (!blob || blob.size === 0) {
      throw new Error('video-frame-encode-failed')
    }
    return blob
  } finally {
    if (didSeek) {
      try {
        video.currentTime = originalTime
      } catch {
        /* Ignore restore errors */
      }
    }
    if (!wasPaused) {
      void video.play().catch(() => {})
    }
  }
}
