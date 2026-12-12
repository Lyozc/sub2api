import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN, BILLING_MODE_VIDEO } from '@/constants/channel'

/** 分组生效倍率：管理员给当前用户配了专属倍率时优先使用，否则取分组倍率。 */
export function groupEffectiveRate(group: ModelPlazaGroup): number {
  return group.user_rate_multiplier ?? group.rate_multiplier
}

/** 模型在分组内的实付倍率：图片/视频计费且分组开启独立倍率时取独立倍率。 */
export function modelEffectiveRate(group: ModelPlazaGroup, model: PlazaModel): number {
  const mode = model.pricing?.billing_mode ?? BILLING_MODE_TOKEN
  if (mode === BILLING_MODE_VIDEO && group.video_rate_independent) {
    return Math.max(0, group.video_rate_multiplier ?? 1)
  }
  if (mode === BILLING_MODE_IMAGE && group.image_rate_independent) {
    return group.image_rate_multiplier ?? 1
  }
  return groupEffectiveRate(group)
}

/** 按模型名去重，取每个模型在所有分组里的最低实付倍率，按倍率升序返回前 limit 个。 */
export function cheapestPlazaModels(groups: ModelPlazaGroup[], limit: number): Array<{ name: string; rate: number }> {
  const best = new Map<string, number>()
  for (const group of groups) {
    for (const model of group.models) {
      const rate = modelEffectiveRate(group, model)
      const current = best.get(model.name)
      if (current === undefined || rate < current) best.set(model.name, rate)
    }
  }
  return [...best.entries()]
    .map(([name, rate]) => ({ name, rate }))
    .sort((a, b) => a.rate - b.rate || a.name.localeCompare(b.name))
    .slice(0, Math.max(0, limit))
}
