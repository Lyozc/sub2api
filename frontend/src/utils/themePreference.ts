/**
 * Resolves whether dark mode should be active:
 * 1. Explicit user preference in localStorage ('theme' === 'dark' | 'light') wins.
 * 2. Otherwise follows the OS/browser `prefers-color-scheme: dark` media query.
 * 3. Falls back to `fallbackDark` (default false) in headless/test environments without matchMedia.
 */
export function resolvePreferredDarkMode(fallbackDark = false): boolean {
  try {
    const savedTheme = localStorage.getItem('theme')
    if (savedTheme === 'dark') return true
    if (savedTheme === 'light') return false
  } catch {
    /* Ignore storage access errors */
  }
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    const mql = window.matchMedia('(prefers-color-scheme: dark)')
    if (typeof mql?.matches === 'boolean') return mql.matches
  }
  return fallbackDark
}

/**
 * Subscribes to live OS `prefers-color-scheme: dark` changes and invokes `onChange`
 * only while the user has not locked an explicit `'dark' | 'light'` choice in `localStorage`.
 */
export function subscribeSystemThemeChange(onChange: (isDark: boolean) => void): () => void {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return () => {}
  }
  const mql = window.matchMedia('(prefers-color-scheme: dark)')
  if (!mql) return () => {}
  const handler = (event: MediaQueryListEvent) => {
    try {
      const saved = localStorage.getItem('theme')
      if (saved === 'dark' || saved === 'light') return
    } catch {
      /* Ignore storage access errors */
    }
    onChange(event.matches)
  }
  if (typeof mql.addEventListener === 'function') {
    mql.addEventListener('change', handler)
    return () => mql.removeEventListener('change', handler)
  }
  if (typeof mql.addListener === 'function') {
    mql.addListener(handler)
    return () => mql.removeListener(handler)
  }
  return () => {}
}
