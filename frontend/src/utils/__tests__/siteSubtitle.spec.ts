import { describe, expect, it } from 'vitest'
import { BACKEND_DEFAULT_SITE_SUBTITLE, resolveSiteSubtitle } from '../siteSubtitle'

describe('resolveSiteSubtitle', () => {
  it('keeps a subtitle the admin set', () => {
    expect(resolveSiteSubtitle('  我的网关  ', '默认')).toBe('我的网关')
  })

  it('treats an empty value as unset', () => {
    expect(resolveSiteSubtitle('', '默认')).toBe('默认')
    expect(resolveSiteSubtitle(null, '默认')).toBe('默认')
    expect(resolveSiteSubtitle(undefined, '默认')).toBe('默认')
  })

  it('replaces the backend English default with the localized fallback', () => {
    expect(resolveSiteSubtitle(BACKEND_DEFAULT_SITE_SUBTITLE, '多模型 AI 接口网关')).toBe('多模型 AI 接口网关')
  })
})
