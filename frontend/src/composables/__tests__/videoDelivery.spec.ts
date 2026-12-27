import { describe, it, expect } from 'vitest'
import { verifiedVideo, videoPhase } from '../videoDelivery'

const mp4 = '\0\0\0\x14ftypisom\0\0\x02\0isom\0\0\0\x0cmdatdata'

describe('video result validation', () => {
  it.each(['canceled', 'cancelled', 'rejected', 'denied', 'blocked', 'ABORTED ', 'error', 'expired'])('recognizes %s as a failure', status => {
    expect(videoPhase(status)).toBe('failed')
  })

  it('distinguishes invalid status from a queued job', () => {
    for (const value of [null, '', {}, 'mystery', '<html>']) expect(videoPhase(value)).toBeUndefined()
    expect(videoPhase('queued')).toBe('pending')
    expect(videoPhase(' in_progress ')).toBe('processing')
    expect(videoPhase('succeeded')).toBe('done')
  })

  it.each([
    ['video/mp4', ''],
    ['video/mp4', '<!DOCTYPE html>gateway error'],
    ['video/mp4', '{"message":"try later"}'],
    ['text/html', mp4],
    ['image/jpeg', mp4],
    ['video/mp4', mp4.slice(0, 16)],
    ['video/mp4', mp4.replace('isom', 'avif')]
  ])('rejects invalid %s content', async (type, data) => {
    expect(await verifiedVideo(new Blob([data], { type }))).toBeNull()
  })

  it('checks actual bytes and length while accepting a generic download MIME', async () => {
    const blob = new Blob([mp4], { type: 'application/octet-stream' })
    expect(await verifiedVideo(blob, new Headers({ 'Content-Length': '400' }))).toBeNull()
    expect((await verifiedVideo(blob))?.type).toBe('video/mp4')
    const webm = new Uint8Array([26, 69, 223, 163, 159, 66, 134, 129, 1, 66, 130, 132, 119, 101, 98, 109])
    expect((await verifiedVideo(new Blob([webm], { type: 'video/webm' })))?.type).toBe('video/webm')
  })
})
