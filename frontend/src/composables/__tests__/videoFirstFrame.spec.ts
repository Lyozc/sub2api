import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { prepareVideoFirstFrame, VideoFrameError } from '../videoFirstFrame'
import { videoCapabilities, videoFrameAcceptsWebp } from '../videoModelCapabilities'

const PNG = [137, 80, 78, 71, 13, 10, 26, 10]
const JPEG = [255, 216, 255, 224]
const WEBP = [...'RIFF'].map(c => c.charCodeAt(0)).concat([0, 0, 0, 0], [...'WEBP'].map(c => c.charCodeAt(0)))

function frame(header: number[], size: number, name: string, type: string) {
  const bytes = new Uint8Array(size)
  bytes.set(header)
  return new File([bytes], name, { type })
}

describe('video first-frame preparation', () => {
  let transparent = false
  let sizes: Record<string, number> = {}
  const encoded: string[] = []
  const context = {
    globalCompositeOperation: 'source-over', fillStyle: '',
    drawImage: vi.fn(), fillRect: vi.fn(),
    getImageData: vi.fn((_x: number, _y: number, w: number, h: number) => {
      const data = new Uint8ClampedArray(w * h * 4).fill(255)
      if (transparent) data[7] = 0
      return { data }
    }),
  }
  const caps = { ...videoCapabilities('kling-v4-5-preview', 'i2v'), image_min_edge: 300, image_max_bytes: 1000 }

  beforeEach(() => {
    transparent = false
    sizes = {}
    encoded.length = 0
    context.fillRect.mockClear()
    context.getImageData.mockClear()
    context.globalCompositeOperation = 'source-over'
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn(() => 'blob:frame')
      static revokeObjectURL = vi.fn()
    })
    vi.stubGlobal('Image', class {
      naturalWidth = 400
      naturalHeight = 300
      onload: (() => void) | null = null
      onerror: (() => void) | null = null
      set src(_value: string) { queueMicrotask(() => this.onload?.()) }
    })
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(context as unknown as CanvasRenderingContext2D)
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((callback: BlobCallback, type?: string, quality?: number) => {
      const kind = type || 'image/png'
      encoded.push(quality === undefined ? kind : `${kind}@${quality}`)
      callback(new Blob([new Uint8Array(sizes[kind] ?? 500)], { type: kind }))
    })
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('converts a WebP frame to JPEG for Kling and keeps it for other providers', async () => {
    expect(videoFrameAcceptsWebp('kling-v4-5-preview')).toBe(false)
    expect(videoFrameAcceptsWebp('grok-imagine-video')).toBe(true)
    const webp = frame(WEBP, 800, 'cat.webp', 'image/webp')
    const kling = await prepareVideoFirstFrame(webp, caps, false)
    expect(kling.type).toBe('image/jpeg')
    expect(kling.name).toBe('first-frame.jpg')
    expect(encoded).toEqual(['image/jpeg@0.9'])
    encoded.length = 0
    const other = await prepareVideoFirstFrame(webp, caps)
    expect(other.type).toBe('image/webp')
    expect(other.name).toBe('cat.webp')
    expect(encoded).toEqual([])
  })

  it('keeps transparency as PNG and never re-encodes to WebP', async () => {
    transparent = true
    const kling = await prepareVideoFirstFrame(frame(WEBP, 800, 'logo.webp', 'image/webp'), caps, false)
    expect(kling.type).toBe('image/png')
    expect(kling.name).toBe('first-frame.png')
    encoded.length = 0
    const oversized = await prepareVideoFirstFrame(frame(PNG, 4000, 'logo.png', 'image/png'), caps)
    expect(oversized.type).toBe('image/png')
    expect(encoded).toEqual(['image/png'])
  })

  it('re-encodes oversized opaque frames as JPEG within the size cap', async () => {
    const png = await prepareVideoFirstFrame(frame(PNG, 4000, 'photo.png', 'image/png'), caps)
    expect(png.type).toBe('image/jpeg')
    expect(png.size).toBeLessThanOrEqual(caps.image_max_bytes)
    encoded.length = 0
    context.getImageData.mockClear()
    sizes = { 'image/jpeg': 2000 }
    await expect(prepareVideoFirstFrame(frame(JPEG, 4000, 'photo.jpg', 'image/jpeg'), caps)).rejects.toBeInstanceOf(VideoFrameError)
    expect(encoded).toEqual(['image/jpeg@0.9', 'image/jpeg@0.75', 'image/jpeg@0.6'])
    // JPEG sources cannot hold transparency, so their pixels are not scanned.
    expect(context.getImageData).not.toHaveBeenCalled()
  })

  it('falls back to JPEG on white when a transparent PNG stays too large', async () => {
    transparent = true
    sizes = { 'image/png': 2000 }
    const result = await prepareVideoFirstFrame(frame(PNG, 4000, 'logo.png', 'image/png'), caps)
    expect(result.type).toBe('image/jpeg')
    expect(encoded).toEqual(['image/png', 'image/jpeg@0.9'])
    expect(context.globalCompositeOperation).toBe('destination-over')
    expect(context.fillRect).toHaveBeenCalledOnce()
  })

  it('passes small PNG and JPEG frames through unchanged', async () => {
    const png = frame(PNG, 800, 'a.png', 'image/png')
    expect((await prepareVideoFirstFrame(png, caps, false)).type).toBe('image/png')
    expect((await prepareVideoFirstFrame(frame(JPEG, 800, 'a.jpg', 'image/jpeg'), caps, false)).type).toBe('image/jpeg')
    expect(encoded).toEqual([])
  })
})
