/**
 * 用户登录后的「首页」。
 *
 * 普通用户的首页是创作中心，打开站点或登录后直接就能对话、生图、做视频；
 * 简易模式隐藏了创作中心，仍回到仪表盘；管理员回到管理后台。
 */
export const USER_HOME_PATH = '/studio'

export function resolveUserHomePath(isAdmin: boolean, isSimpleMode: boolean): string {
  if (isAdmin) return '/admin/dashboard'
  return isSimpleMode ? '/dashboard' : USER_HOME_PATH
}

/**
 * 登录、注册、第三方登录回调、邮箱验证这些页面在完成登录后会默认跳到 /dashboard。
 * 从这些页面落地到仪表盘时，改去用户首页；用户自己点开仪表盘不受影响。
 */
const POST_AUTH_SOURCES = ['/login', '/register', '/email-verify', '/home', '/forgot-password', '/reset-password']

export function isPostAuthSource(fromPath: string): boolean {
  if (!fromPath) return false
  if (fromPath.startsWith('/auth/')) return true
  return POST_AUTH_SOURCES.includes(fromPath)
}

/**
 * 若来源认证页带有显式 `?redirect=...` 参数，说明用户明确要求回到原目标页，不应被改写到默认首页。
 */
export function hasExplicitRedirectTarget(redirectQuery: unknown): boolean {
  const raw = Array.isArray(redirectQuery) ? redirectQuery[0] : redirectQuery
  return typeof raw === 'string' && raw.trim().length > 0
}
