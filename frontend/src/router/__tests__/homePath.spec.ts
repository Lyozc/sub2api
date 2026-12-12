import { describe, expect, it } from 'vitest'
import { hasExplicitRedirectTarget, isPostAuthSource, resolveUserHomePath, USER_HOME_PATH } from '../homePath'

describe('resolveUserHomePath', () => {
  it('lands regular users in the creation studio', () => {
    expect(resolveUserHomePath(false, false)).toBe(USER_HOME_PATH)
    expect(USER_HOME_PATH).toBe('/studio')
  })

  it('keeps simple-mode users on the dashboard because the studio is hidden there', () => {
    expect(resolveUserHomePath(false, true)).toBe('/dashboard')
  })

  it('keeps administrators on the admin dashboard', () => {
    expect(resolveUserHomePath(true, false)).toBe('/admin/dashboard')
    expect(resolveUserHomePath(true, true)).toBe('/admin/dashboard')
  })
})

describe('isPostAuthSource', () => {
  it.each(['/login', '/register', '/home', '/email-verify', '/auth/callback', '/auth/linuxdo/callback', '/auth/oidc/callback'])(
    'treats %s as a sign-in step',
    (path) => {
      expect(isPostAuthSource(path)).toBe(true)
    }
  )

  it.each(['', '/', '/keys', '/usage', '/vault', '/studio', '/dashboard', '/profile'])(
    'does not redirect a deliberate visit from %s',
    (path) => {
      expect(isPostAuthSource(path)).toBe(false)
    }
  )
})

describe('hasExplicitRedirectTarget', () => {
  it('returns true for explicit redirect query values and false when omitted or empty', () => {
    expect(hasExplicitRedirectTarget('/dashboard')).toBe(true)
    expect(hasExplicitRedirectTarget(['/dashboard'])).toBe(true)
    expect(hasExplicitRedirectTarget('')).toBe(false)
    expect(hasExplicitRedirectTarget('   ')).toBe(false)
    expect(hasExplicitRedirectTarget(undefined)).toBe(false)
    expect(hasExplicitRedirectTarget(null)).toBe(false)
  })
})
