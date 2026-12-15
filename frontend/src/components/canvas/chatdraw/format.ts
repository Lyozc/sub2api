/** 对话画图视图的纯展示工具函数 */
import type { ChatQuality } from '@/composables/useChatDrawEngine'

type Tr = (key: string, named?: Record<string, unknown>) => string

export type ToolbarValue = string | number | null
export interface ToolbarOption { value: ToolbarValue; label: string; hint?: string }
export interface LightboxItem {
  url: string
  caption: string
  downloadable?: boolean
  beforeUrl?: string
  beforeLabel?: string
  starred?: boolean
  starrable?: boolean
}

export function qualityLabelOf(t: Tr, q: ChatQuality): string {
  return q === 'auto' ? t('canvasChat.qualityAuto') : q === 'high' ? t('canvasChat.qualityHigh') : q === 'medium' ? t('canvasChat.qualityMedium') : t('canvasChat.qualityLow')
}

/** '16:9' → '16 / 9'(CSS aspect-ratio) */
export function aspectOf(ratio: string): string {
  const [w, h] = ratio.split(':').map(Number)
  return w && h ? `${w} / ${h}` : '1 / 1'
}

/** 竖图时收窄单图宽度(参照:横图/方图定宽,竖图按比例收窄并设下限) */
export function singleImageWidth(ratio: string): string {
  const [w, h] = ratio.split(':').map(Number)
  if (!w || !h || w >= h) return 'min(100%, 24rem)'
  return `min(100%, clamp(14rem, calc(24rem * ${w} / ${h}), 24rem))`
}

function ratioParts(ratio: string): [number, number] {
  const [w, h] = ratio.split(':').map(Number)
  return w && h ? [w, h] : [1, 1]
}

/** 生成流单图宽度:按比例让图片高度约束在 30rem 以内,横图最宽 34rem */
export function streamSingleWidth(ratio: string): string {
  const [w, h] = ratioParts(ratio)
  return `min(100%, clamp(14rem, calc(30rem * ${w} / ${h}), 34rem))`
}

/** 生成流多图网格在桌面端的列数 */
export function streamColumns(count: number): number {
  if (count <= 1) return 1
  if (count === 2) return 2
  if (count === 3) return 3
  return 4
}

/** 生成流多图网格的响应式列数(手机两列,宽屏横向铺开) */
export function streamGridClass(count: number): string {
  if (count <= 1) return ''
  if (count === 2) return 'grid-cols-2'
  if (count === 3) return 'grid-cols-2 sm:grid-cols-3'
  return 'grid-cols-2 md:grid-cols-4'
}

/** 生成流多图网格最大宽度:竖图列更窄,避免单行过高 */
export function streamGridWidth(ratio: string, count: number): string {
  const [w, h] = ratioParts(ratio)
  const cols = streamColumns(count)
  const col = Math.min(24, Math.max(12, (20 * w) / h))
  return `min(100%, ${(cols * col + (cols - 1) * 0.625).toFixed(2)}rem)`
}

export function dayKey(ts: number): string {
  const d = new Date(ts)
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
}

/** 日期分隔条文字:今天 / 昨天 / 本地化日期 */
export function dayLabel(t: Tr, locale: string, ts: number): string {
  const d = new Date(ts)
  const today = new Date()
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1)
  if (dayKey(ts) === dayKey(today.getTime())) return t('canvasChat.today')
  if (dayKey(ts) === dayKey(yesterday.getTime())) return t('canvasChat.yesterday')
  return new Intl.DateTimeFormat(locale, d.getFullYear() === today.getFullYear()
    ? { month: 'long', day: 'numeric', weekday: 'short' }
    : { year: 'numeric', month: 'long', day: 'numeric' }).format(d)
}
