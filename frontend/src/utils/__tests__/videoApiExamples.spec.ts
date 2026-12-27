import { describe, expect, it } from 'vitest'
import { imageTaskSnippet, videoExamples, videoFollowup, videoPayload, videoProvider, videoSnippet } from '../videoApiExamples'

describe('unified video docs', () => {
  it('routes by provider without replacing other media protocols', () => {
    expect(videoProvider('kling', 'seedance_2.0')).toBe('dreamina')
    expect(videoProvider('kling', 'kling-v3')).toBe('kling')
    expect(videoProvider('muse', 'muse-video-2.0')).toBe('muse')
    expect(videoProvider('flow', 'omni-1.2-flash')).toBe('flow')
    expect(videoPayload('flow', 'veo-3.1-fast', 'test')).toMatchObject({ duration: 4, resolution: '720p', aspect_ratio: '16:9' })
    expect(videoProvider('grok', 'grok-imagine-video')).toBeNull()
  })

  it('keeps provider-specific references and resolution defaults', () => {
    expect(videoPayload('dreamina', 'seedance_2.0', 'test', true)).toMatchObject({
      mode: 'first_last_frame', references: [{ id: 'ASSET_ID', mediaType: 'image' }]
    })
    expect(videoPayload('dreamina', 'seedance_2.0', 'test', true)).not.toHaveProperty('aspect_ratio')
    expect(videoPayload('kling', 'kling-v4-5-preview', 'test').resolution).toBe('480p')
    expect(videoPayload('muse', 'muse-video', 'test', true)).toHaveProperty('image.url')
  })

  it.each(['curl', 'Python', 'JavaScript'] as const)('generates the full %s workflow with no implicit approval', lang => {
    for (const p of ['kling', 'muse', 'dreamina', 'flow'] as const) {
      const code = videoSnippet('https://test.invalid/v1/', lang, videoPayload(p, videoExamples[p], 'test'))
      expect(code).toContain('https://test.invalid/v1/videos')
      expect(code).toContain('SUB2API_KEY')
      expect(code).toContain('Idempotency-Key')
      expect(code).not.toContain('approved_credit_ceiling')
      expect(videoFollowup('https://test.invalid', lang, 'approve')).toContain('approved_credit_ceiling')
      expect(videoFollowup('https://test.invalid', lang, 'download')).toContain('/content')
    }
  })
  it('shows the shared image endpoint and requires explicit approval outside the sample', () => {
    for (const language of ['curl', 'Python', 'JavaScript'] as const) {
      const code = imageTaskSnippet('https://test.invalid/v1/', language, 'seedream_4.7', 'a red cup')
      expect(code).toContain('https://test.invalid/v1/images/generations')
      expect(code).toContain('Idempotency-Key')
      expect(code).not.toContain('approved_credit_ceiling')
    }
  })
})
