import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { catalogFailure, downloadedImage, finishImageTask, imageRequestFailure, recoverImageDelivery } from '../imageDelivery'
import { confirmStudio } from '../useStudioConfirm'

vi.mock('@/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }))
vi.mock('../useStudioConfirm', () => ({ confirmStudio: vi.fn() }))

const auth = () => ({ Authorization: 'Bearer test-only' })
const id = 'dreamina:12345678-4321-4321-4321-123456789abc'
const quote = { id, status: 'awaiting_approval', price_estimate: 1.5, max_credits: 35 }
const reply = (body: object, status = 200) => ({ ok: status === 200, status, json: async () => body })
const image = () => ({ ok: true, status: 200, blob: async () => new Blob(['GIF89atest'], { type: 'image/gif' }) })

describe('image delivery and quote handling', () => {
  beforeEach(() => { vi.resetAllMocks() })
  afterEach(() => { vi.unstubAllGlobals() })

  it('never approves a missing price or a declined quote', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(reply({ ...quote, price_estimate: undefined })).mockResolvedValueOnce(reply(quote))
    vi.stubGlobal('fetch', fetcher)
    vi.mocked(confirmStudio).mockResolvedValue(false)
    expect((await finishImageTask(id, auth)).deliveryUnknown).toBe(true)
    expect((await finishImageTask(id, auth)).error).toBe('imageStudio.quoteDeclined')
    expect(confirmStudio).toHaveBeenCalledTimes(1)
    expect(fetcher.mock.calls.every(([, input]) => !input.method)).toBe(true)
  })

  it('submits exactly the shown ceiling once and fetches the original image', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(reply(quote)).mockResolvedValueOnce(reply({ id, status: 'queued' }))
      .mockResolvedValueOnce(reply({ id, status: 'completed' })).mockResolvedValueOnce(image())
    vi.stubGlobal('fetch', fetcher)
    vi.mocked(confirmStudio).mockResolvedValue(true)
    expect((await finishImageTask(id, auth)).blob?.type).toBe('image/gif')
    const writes = fetcher.mock.calls.filter(([, input]) => input.method === 'POST')
    expect(writes).toHaveLength(1)
    expect(writes[0][0]).toContain('/approve')
    expect(JSON.parse(writes[0][1].body)).toEqual({ approved_credit_ceiling: 35 })
    expect(fetcher.mock.calls[3][0]).toContain('/content')
  })

  it('does not auto-approve when a new quote is returned after confirmation', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(reply(quote)).mockResolvedValueOnce(reply({ id }, 409))
    vi.stubGlobal('fetch', fetcher)
    vi.mocked(confirmStudio).mockResolvedValue(true)
    expect((await finishImageTask(id, auth)).deliveryUnknown).toBe(true)
    expect(fetcher).toHaveBeenCalledTimes(2)
    expect(confirmStudio).toHaveBeenCalledTimes(1)
  })

  it('never approves a receipt from a different task or an expired session', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(reply({ ...quote, id: 'dreamina:other' })).mockResolvedValueOnce(reply(quote))
    vi.stubGlobal('fetch', fetcher)
    let active = true
    vi.mocked(confirmStudio).mockImplementation(async () => { active = false; return true })
    await finishImageTask(id, auth)
    expect(confirmStudio).not.toHaveBeenCalled()
    await finishImageTask(id, () => { if (!active) throw new Error('logged out'); return auth() })
    expect(fetcher).toHaveBeenCalledTimes(2)
  })

  it('retrieves the original async receipt using GET only', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(reply({ id })).mockResolvedValueOnce(reply({ status: 'processing' }, 202))
    vi.stubGlobal('fetch', fetcher)
    expect(await recoverImageDelivery('test', auth)).toEqual({ id })
    expect(await recoverImageDelivery('test', auth)).toBeUndefined()
    expect(fetcher.mock.calls.every(([, init]) => init.method === 'GET')).toBe(true)
  })

  it('rejects HTML, even if served as an image', async () => {
    const response = { ok: true, blob: async () => new Blob(['<!doctype html>'], { type: 'image/png' }) }
    expect(await downloadedImage(response as Response)).toBeUndefined()
    expect(await finishImageTask('bad/path', auth)).toMatchObject({ error: 'imageStudio.invalidImage' })
  })

  it('distinguishes moderation, input, temporary failures and model access', () => {
    expect(imageRequestFailure(400, { error: { code: 'content_policy_violation' } })).toBe('imageStudio.safetyRefusal')
    expect(imageRequestFailure(200, { error: { type: 'invalid_request_error', param: 'size' } })).toBe('imageStudio.invalidField')
    expect(imageRequestFailure(503, null)).toBe('imageStudio.upstreamUnavailable')
    expect(catalogFailure(403, { code: 'QUOTA_EXHAUSTED' })).toBe('imageStudio.modelQuota')
    expect(catalogFailure(403, {})).toBe('imageStudio.modelAccess')
    expect(catalogFailure(401, {})).toBe('imageStudio.sessionExpired')
  })
})
