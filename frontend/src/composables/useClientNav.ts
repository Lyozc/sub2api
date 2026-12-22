import { computed } from 'vue'
import { useRoute, type RouteLocationRaw } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

export type ClientNavIcon = 'grid' | 'sparkles' | 'beaker' | 'key' | 'chart' | 'creditCard' | 'server' | 'chartBar' | 'chat' | 'play' | 'book'

export interface ClientNavLink {
  key: string
  label: string
  icon: ClientNavIcon
  /** 展示用路径（不含 query）。 */
  path: string
  to: RouteLocationRaw
  active: boolean
}

export interface ClientHub extends ClientNavLink {
  shortLabel: string
}

export interface ClientCustomPage {
  id: string
  label: string
  iconSvg: string
  to: string
  active: boolean
}

const VAULT_PREFIXES = ['/vault', '/purchase', '/subscriptions', '/redeem', '/orders', '/affiliate']

/**
 * 用户端外框（侧栏、手机底栏、⌘K）共用的导航数据。
 * 可见性与旧侧边栏保持一致：功能开关决定页面是否出现；简易模式隐藏创作中心、使用记录、可用渠道和钱包，
 * 但保留模型广场、渠道状态和管理员配置的自定义页面。
 */
export function useClientNav() {
  const { t } = useI18n()
  const route = useRoute()
  const appStore = useAppStore()
  const authStore = useAuthStore()

  const matrixLinks = computed<ClientNavLink[]>(() => {
    const p = route.path
    const links: ClientNavLink[] = []
    if (isFeatureFlagEnabled(FeatureFlags.modelPlaza)) {
      links.push({
        key: 'plaza',
        label: t('nav.modelPlaza'),
        icon: 'grid',
        path: '/model-plaza',
        to: { path: '/model-plaza', query: { embedded: '1' } },
        active: p.startsWith('/model-plaza')
      })
    }
    if (isFeatureFlagEnabled(FeatureFlags.channelMonitor)) {
      links.push({
        key: 'monitor',
        label: t('nav.channelStatus'),
        icon: 'chartBar',
        path: '/monitor',
        to: '/monitor',
        active: p.startsWith('/monitor')
      })
    }
    if (!authStore.isSimpleMode && isFeatureFlagEnabled(FeatureFlags.availableChannels)) {
      links.push({
        key: 'channels',
        label: t('nav.availableChannels'),
        icon: 'server',
        path: '/available-channels',
        to: '/available-channels',
        active: p.startsWith('/available-channels')
      })
    }
    return links
  })

  const hubs = computed<ClientHub[]>(() => {
    const p = route.path
    const list: ClientHub[] = []

    // 创作中心是普通用户的首页，排在最前；简易模式下隐藏。
    if (!authStore.isSimpleMode) {
      list.push({
        key: 'studio',
        shortLabel: t('cyberOs.rail.studio'),
        label: t('nav.creationStudio'),
        icon: 'sparkles',
        path: '/studio',
        to: '/studio',
        active: p.startsWith('/studio') || p.startsWith('/batch-image')
      })
    }

    list.push({
      key: 'dashboard',
      shortLabel: t('cyberOs.rail.dashboard'),
      label: t('nav.dashboard'),
      icon: 'grid',
      path: '/dashboard',
      to: '/dashboard',
      active: p === '/dashboard' || (authStore.isSimpleMode && p.startsWith('/usage'))
    })

    const matrix = matrixLinks.value
    if (matrix.length > 0) {
      list.push({
        key: 'plaza',
        // 模型广场、可用渠道、渠道状态共用一个入口；名称跟随实际落地页
        shortLabel: matrix[0].key === 'plaza' ? t('cyberOs.rail.plaza') : matrix[0].label,
        label: matrix[0].label,
        icon: 'beaker',
        path: matrix[0].path,
        to: matrix[0].to,
        active: matrix.some((link) => link.active)
      })
    }

    list.push({
      key: 'keys',
      shortLabel: t('cyberOs.rail.keys'),
      label: t('nav.apiKeys'),
      icon: 'key',
      path: '/keys',
      to: '/keys',
      active: p.startsWith('/keys') || p.startsWith('/settings/mcp')
    })

    if (!authStore.isSimpleMode) {
      list.push({
        key: 'usage',
        shortLabel: t('cyberOs.rail.usage'),
        label: t('nav.usage'),
        icon: 'chart',
        path: '/usage',
        to: '/usage',
        active: p.startsWith('/usage')
      })

      list.push({
        key: 'wallet',
        shortLabel: t('cyberOs.rail.wallet'),
        label: t('cyberOs.rail.wallet'),
        icon: 'creditCard',
        path: '/vault',
        to: '/vault',
        active: VAULT_PREFIXES.some((prefix) => p.startsWith(prefix))
      })
    }

    if (!authStore.isSimpleMode) {
      list.push({
        key: 'apiDocs', shortLabel: t('videoDocs.nav'), label: t('videoDocs.nav'),
        icon: 'book', path: '/docs', to: '/docs', active: p === '/docs' || p === '/docs/video'
      })
    }
    return list
  })

  // Prefer the status view for the single channel entry. Other enabled views
  // remain available through the channel tabs and the command palette.
  const railHubs = computed(() => {
    const status = matrixLinks.value.find(link => link.key === 'monitor')
    if (!status || authStore.isSimpleMode) return hubs.value
    return hubs.value.map(item => item.key !== 'plaza' ? item : {
      ...item, label: status.label, shortLabel: status.label, path: status.path, to: status.to
    })
  })

  // 手机顶栏已有钱包和文档入口，底栏最多保留五项。
  const dockHubs = computed(() => railHubs.value
    .filter(item => item.key !== 'wallet' && item.key !== 'apiDocs')
    .map(item => {
      if (item.path === '/monitor') return { ...item, shortLabel: t('cyberOs.rail.status') }
      if (item.path === '/available-channels') return { ...item, shortLabel: t('nav.channels') }
      return item
    })
  )

  const studioActions = computed<ClientNavLink[]>(() => {
    if (authStore.isSimpleMode) return []
    const isStudio = route.path.startsWith('/studio')
    return [
      {
        key: 'studio-new-chat',
        label: t('cyberOs.cmdk.actionNewChat'),
        icon: 'chat',
        path: '/studio?tab=conversation&new=1',
        to: { path: '/studio', query: { tab: 'conversation', new: '1' } },
        active: false
      },
      {
        key: 'studio-generate-image',
        label: t('cyberOs.cmdk.actionGenerateImage'),
        icon: 'sparkles',
        path: '/studio?tab=chat',
        to: { path: '/studio', query: { tab: 'chat' } },
        active: isStudio
      },
      {
        key: 'studio-generate-video',
        label: t('cyberOs.cmdk.actionGenerateVideo'),
        icon: 'play',
        path: '/studio?tab=video',
        to: { path: '/studio', query: { tab: 'video' } },
        active: isStudio
      }
    ]
  })

  const customPages = computed<ClientCustomPage[]>(() =>
    (appStore.cachedPublicSettings?.custom_menu_items ?? [])
      .filter((item) => item.visibility === 'user')
      .sort((a, b) => a.sort_order - b.sort_order)
      .map((item) => ({
        id: item.id,
        label: item.label,
        iconSvg: item.icon_svg,
        to: `/custom/${item.id}`,
        active: route.path === `/custom/${item.id}`
      }))
  )

  return { hubs, railHubs, dockHubs, matrixLinks, studioActions, customPages }
}
