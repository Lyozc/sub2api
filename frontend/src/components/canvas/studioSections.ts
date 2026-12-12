import type { activeTab } from '@/composables/useInfiniteCanvas'

export type StudioTab = typeof activeTab.value

export const studioSections = [
  { id: 'conversation', label: 'canvas.tabConversation', short: 'canvas.compactChat', icon: 'chat', tool: false },
  { id: 'chat', label: 'canvas.tabChat', short: 'canvas.compactImage', icon: 'sparkles', tool: false },
  { id: 'video', label: 'canvas.tabVideo', short: 'canvas.compactVideo', icon: 'play', tool: false },
  { id: 'batch', label: 'cyberOs.studioBatch.tabLabel', short: 'cyberOs.studioBatch.shortLabel', icon: 'bolt', tool: false },
  { id: 'prompts', label: 'canvas.tabPrompts', short: 'canvas.compactPrompts', icon: 'lightbulb', tool: true },
  { id: 'assets', label: 'canvas.tabAssets', short: 'canvas.compactAssets', icon: 'grid', tool: true },
  { id: 'config', label: 'canvas.tabConfig', short: 'canvas.compactConfig', icon: 'cog', tool: true }
] as const

/** 创作中心顶部的三种主要创作方式，随时一键切换。 */
export const studioModes = [
  { id: 'conversation', label: 'canvas.modeConversation', title: 'canvas.tabConversation', hint: 'dashboard.studioChatHint', icon: 'chat' },
  { id: 'chat', label: 'canvas.modeImage', title: 'canvas.tabChat', hint: 'dashboard.studioImageHint', icon: 'sparkles' },
  { id: 'video', label: 'canvas.modeVideo', title: 'canvas.tabVideo', hint: 'dashboard.studioVideoHint', icon: 'play' }
] as const

export type StudioMode = (typeof studioModes)[number]['id']

/** 次要工具：批量工坊（有权限才显示）、提示词库、我的作品、配置。 */
export const studioTools = studioSections.filter(section => section.id === 'batch' || section.tool)
