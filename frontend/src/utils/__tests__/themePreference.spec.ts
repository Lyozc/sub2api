import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resolvePreferredDarkMode, subscribeSystemThemeChange } from '../themePreference'

describe('themePreference', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('follows system prefers-color-scheme when no explicit theme is saved', () => {
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
      matches: query === '(prefers-color-scheme: dark)',
      addEventListener: vi.fn(),
      removeEventListener: vi.fn()
    }) as unknown as MediaQueryList)
    expect(resolvePreferredDarkMode()).toBe(true)

    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn()
    } as unknown as MediaQueryList)
    expect(resolvePreferredDarkMode()).toBe(false)
  })

  it('honors saved user theme over system preference and reacts to live OS changes until overridden', () => {
    let changeHandler: ((event: MediaQueryListEvent) => void) | undefined
    vi.spyOn(window, 'matchMedia').mockReturnValue({
      matches: false,
      addEventListener: (_type: string, cb: (event: MediaQueryListEvent) => void) => {
        changeHandler = cb
      },
      removeEventListener: vi.fn()
    } as unknown as MediaQueryList)

    const observed: boolean[] = []
    const stop = subscribeSystemThemeChange((dark) => observed.push(dark))
    changeHandler?.({ matches: true } as MediaQueryListEvent)
    expect(observed).toEqual([true])

    localStorage.setItem('theme', 'light')
    expect(resolvePreferredDarkMode()).toBe(false)
    changeHandler?.({ matches: false } as MediaQueryListEvent)
    expect(observed).toEqual([true])
    stop()
  })
})
