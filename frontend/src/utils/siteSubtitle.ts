/**
 * 管理员没设置站点副标题时，后端返回这句英文默认值（见 backend setting_public.go）。
 * 前端把它当作「未设置」，改用当前界面语言的默认文案，避免中文界面出现英文副标题。
 */
export const BACKEND_DEFAULT_SITE_SUBTITLE = 'Subscription to API Conversion Platform'

export function resolveSiteSubtitle(raw: string | null | undefined, fallback: string): string {
  const value = (raw ?? '').trim()
  return value && value !== BACKEND_DEFAULT_SITE_SUBTITLE ? value : fallback
}
