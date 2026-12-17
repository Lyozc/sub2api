import { afterEach, describe, expect, it, vi } from 'vitest'
import { analyzeFrames, parseReverseResult, reverseMessages, sampleTimes, sampleVideo } from '../videoReverse'
import { waitForVideoEvent } from '../videoFrameCapture'

const shot = {
  start: 0, end: 2, description: 'Street', camera: 'Pan', videoPrompt: 'Pan right', imagePrompt: 'A still'
}
const result = { summary: 'Two shots', style: 'Film', shots: [shot, { ...shot, start: 2, end: 4 }] }
const frames = sampleTimes(30, 12).map((time, i) => ({ time, data: btoa('jpeg' + i) }))

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('video reverse', () => {
  it('samples midpoints, caps density and avoids the end of the clip', () => {
    expect(sampleTimes(0.1, 8)).toEqual([0.05])
    expect(sampleTimes(2, 12)).toEqual([0.25, 0.75, 1.25, 1.75])
    expect(sampleTimes(300, 20)).toHaveLength(12)
    expect(() => sampleTimes(Infinity, 4)).toThrow()
  })

  it('sends timestamped JPEGs in order within the per-message limit', () => {
    const messages = reverseMessages(frames, 30, 'zh')
    expect(messages[0].content).toContain('Simplified Chinese')
    expect(messages.slice(1).map(m => 'attachments' in m && m.attachments.length)).toEqual([5, 5, 2])
    expect(messages[1].content).toContain('1.250')
    expect(messages.slice(1).flatMap(m => 'attachments' in m ? m.attachments.map(a => a.data) : []))
      .toEqual(frames.map(f => f.data))
  })

  it('parses fenced JSON and accommodates small rounding differences', () => {
    expect(parseReverseResult('```json\n' + JSON.stringify(result) + '\n```', 4, 4)).toEqual(result)
    expect(parseReverseResult(JSON.stringify(result), 3.99, 4).shots[1].end).toBe(3.99)
  })

  it.each([
    [], [shot, shot], [{ ...shot, start: -1 }], [{ ...shot, end: 5 }],
    [{ ...shot, end: '2' }], [{ ...shot, camera: null }], [{ ...shot, videoPrompt: ' ' }],
    [{ ...shot, imagePrompt: 'x'.repeat(4001) }]
  ].map(shots => ({ shots })))('rejects invalid shots %#', ({ shots }) => {
    expect(() => parseReverseResult(JSON.stringify({ ...result, shots }), 4, 4)).toThrow()
  })

  it('stops sampling on cancellation and rejects a hung seek', async () => {
    vi.useFakeTimers()
    const video = document.createElement('video')
    const controller = new AbortController()
    const waiting = waitForVideoEvent(video, 'seeked', 500, { signal: controller.signal })
    controller.abort()
    await expect(waiting).rejects.toMatchObject({ name: 'AbortError' })
    await expect(sampleVideo('blob:test', [0.5], controller.signal, vi.fn())).rejects.toMatchObject({ name: 'AbortError' })
    const hung = waitForVideoEvent(video, 'seeked', 500)
    vi.advanceTimersByTime(501)
    await expect(hung).rejects.toThrow('video-load-timeout')
    expect(vi.getTimerCount()).toBe(0)
  })

  it('retains best-effort timeouts for existing frame captures', async () => {
    vi.useFakeTimers()
    const pending = waitForVideoEvent(document.createElement('video'), 'seeked', 500, { allowTimeout: true })
    vi.advanceTimersByTime(501)
    await expect(pending).resolves.toBeUndefined()
  })

  it('uses one chat call, handles streamed chunks and never retries a paid request', async () => {
    const raw = JSON.stringify(result)
    const body = [raw.slice(0, 20), raw.slice(20)].map(content =>
      'data: ' + JSON.stringify({ choices: [{ delta: { content } }] }) + '\n\n'
    ).join('') + 'data: [DONE]\n\n'
    const fetcher = vi.fn().mockResolvedValueOnce(new Response(body, { headers: { 'content-type': 'text/event-stream' } }))
      .mockResolvedValueOnce(new Response('{"message":"quota"}', { status: 429 }))
    vi.stubGlobal('fetch', fetcher)
    const signal = new AbortController().signal
    expect(await analyzeFrames(frames, 4, 'en', 17, 'vision', signal)).toEqual(result)
    expect(fetcher).toHaveBeenCalledTimes(1)
    expect(fetcher.mock.calls[0][0]).toBe('/api/v1/studio/chat')
    expect(JSON.parse(fetcher.mock.calls[0][1].body)).toMatchObject({ key_id: 17, model: 'vision' })
    await expect(analyzeFrames(frames, 4, 'en', 17, 'vision', signal)).rejects.toThrow('quota')
    expect(fetcher).toHaveBeenCalledTimes(2)
  })
})
