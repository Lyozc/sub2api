import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { IDBFactory, IDBKeyRange } from 'fake-indexeddb'

vi.mock('@/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }))
vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() })
}))

describe('studio legacy asset atomic bulk delete', () => {
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
    localStorage.setItem('auth_user', JSON.stringify({ id: 42 }))
    localStorage.setItem('auth_token', 'tok-42')
    vi.stubGlobal('indexedDB', new IDBFactory())
    vi.stubGlobal('IDBKeyRange', IDBKeyRange)
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = vi.fn().mockReturnValue('blob:asset')
      static revokeObjectURL = vi.fn()
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('removes multiple selected indices in the same legacy history record without shifting unselected siblings', async () => {
    const engine = await import('../useImageStudioEngine')
    const b0 = new Blob(['img-0'], { type: 'image/png' })
    const b1 = new Blob(['img-1'], { type: 'image/png' })
    const b2 = new Blob(['img-2'], { type: 'image/png' })
    const b3 = new Blob(['img-3'], { type: 'image/png' })
    engine.history.value = [{
      id: 1001,
      ts: 1700000000000,
      model: 'gpt-image-2',
      quality: 'auto',
      format: 'png',
      size: '1024x1024',
      prompt: 'four variants',
      mode: 't2i',
      starred: false,
      images: [
        { blob: b0, failed: false },
        { blob: b1, failed: false },
        { blob: b2, failed: false },
        { blob: b3, failed: false }
      ]
    }]

    // Deleting indices 0 and 2 must keep exactly b1 and b3 intact (never shift-delete b2/b3)
    const ok = await engine.deleteHistoryImages(1001, [0, 2])
    expect(ok).toBe(true)
    expect(engine.history.value).toHaveLength(1)
    expect(engine.history.value[0].images.map(i => i.blob)).toEqual([b1, b3])
  })

  it('returns false and preserves in-memory history when IndexedDB write fails', async () => {
    const engine = await import('../useImageStudioEngine')
    const b0 = new Blob(['keep-0'], { type: 'image/png' })
    const b1 = new Blob(['keep-1'], { type: 'image/png' })
    engine.history.value = [{
      id: 2002,
      ts: 1700000000001,
      model: 'gpt-image-2',
      quality: 'auto',
      format: 'png',
      size: '1024x1024',
      prompt: 'two variants',
      mode: 't2i',
      starred: false,
      images: [
        { blob: b0, failed: false },
        { blob: b1, failed: false }
      ]
    }]

    vi.stubGlobal('indexedDB', {
      open: () => {
        const req = { error: new Error('disk full') } as unknown as IDBOpenDBRequest
        queueMicrotask(() => req.onerror?.(new Event('error')))
        return req
      }
    })

    const ok = await engine.deleteHistoryImages(2002, [0])
    expect(ok).toBe(false)
    expect(engine.history.value[0].images).toHaveLength(2)
  })
})
