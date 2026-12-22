import { videoCapabilities } from '@/composables/videoModelCapabilities'
import type { ModelAllowlistState } from './groupModelAllowlist'

export const grokVideoPriceResolutions = [
  { key: '480p', label: '480p' },
  { key: '720p', label: '720p' },
  { key: '1080p', label: '1080p' }
] as const

export const grokVideoPriceFamilies = [
  { key: 'grok-imagine-video', label: 'grok-imagine-video' },
  { key: 'grok-imagine-video-1.5', label: 'grok-imagine-video-1.5' }
] as const

export const klingVideoPriceFamilies = [
  { key: 'kling-v4-5-preview', label: 'Kling 4.5 Preview · kling-v4-5-preview' },
  { key: 'kling-v3-turbo', label: 'Kling 3.0 Turbo · kling-v3-turbo' },
  { key: 'kling-v2-5-turbo', label: 'Kling 2.5 Turbo · kling-v2-5-turbo' },
  { key: 'kling-v4', label: 'Kling 4.0 · kling-v4' },
  { key: 'kling-v4-flash', label: 'Kling 4.0 Flash · kling-v4-flash' },
  { key: 'kling-v3', label: 'Kling 3.0 · kling-v3' },
  { key: 'kling-v3-omni', label: 'Kling 3.0 Omni · kling-v3-omni' },
  { key: 'kling-o1', label: 'Kling O1 · kling-o1' },
  { key: 'kling-v2-6', label: 'Kling 2.6 · kling-v2-6' },
] as const

const dreaminaVideoResolutions: Record<string, string[]> = {
  'wan_3.0_prime': ['720p', '1080p'],
  'wan_3.0': ['720p', '1080p'],
  'veo_3.1_lite': ['720p', '1080p'],
  'veo_3.1_fast': ['720p', '1080p', '4k'],
  'veo_3.1': ['720p', '1080p', '4k'],
  'pixverse_v7': ['480p', '720p', '1080p', '2k'],
  'pixverse_v5.6': ['360p', '720p', '1080p'],
  'pixverse_v5.5': ['360p', '720p', '1080p'],
  'pixverse_v5': ['360p', '720p', '1080p'],
  'luma_ray_3.2': ['720p', '1080p'],
  'ltx_2.5_pro': ['720p', '1080p'],
  'ltx_2.5_fast': ['720p', '1080p', '4k'],
  'happyhorse_1.1': ['720p', '1080p'],
  'grok_imagine_1.5_lite': ['720p', '1080p'],
  'grok_imagine_1.5': ['720p', '1080p'],
  'gemini_omni_1.1_flash': ['360p', '720p', '1080p', '4k'],
  'dreamina_happywan_prime': ['480p', '720p', '1080p'],
  'dreamina_happywan': ['480p', '720p', '1080p'],
  'seedance_2.0': ['720p', '1080p', '4k'],
  'seedance_2.0_fast': ['720p'],
  'seedance_2.0_mini': ['720p'],
  'seedance_2.5': ['480p', '720p', '1080p', '4k'],
  'seedance_2.5_draft': ['480p'],
  'seedance_2.5_flash': ['480p', '720p'],
  'seedance_pro_fast': ['720p', '1080p'],
}

export function videoPriceResolutions(platform = 'grok') {
  if (platform === 'flow') return ['360p','720p'].map(key => ({ key, label: key }))
  return platform === 'kling'
    ? [{ key: '360p', label: '360p' }, ...grokVideoPriceResolutions, { key: '2k', label: '2K' }, { key: '4k', label: '4K' }]
    : [...grokVideoPriceResolutions]
}

export function videoModelSupportsResolution(model: string, resolution: string, platform = 'grok') {
  if (platform === 'flow') return resolution === '720p' || (model === 'omni-1.2-flash' && resolution === '360p')
  // Keep pre-existing custom models editable. Only disable verified unsupported tiers.
  const dreamina = dreaminaVideoResolutions[model]
  if (platform === 'kling' && dreamina) return dreamina.includes(resolution)
  const known = klingVideoPriceFamilies.some(family => family.key === model)
  return platform !== 'kling' || !known || videoCapabilities(model).resolutions.includes(resolution)
}

function knownFamilies(platform: string) {
  if (platform === 'flow') return ['omni-1.2-flash', 'veo-3.1-lite', 'veo-3.1-fast', 'veo-3.1-quality'].map(key => ({ key, label: key }))
  return platform === 'kling'
    ? [...klingVideoPriceFamilies, ...Object.keys(dreaminaVideoResolutions).map(key => ({ key, label: key }))]
    : grokVideoPriceFamilies
}

export type VideoModelPrices = Record<string, Record<string, number>>
export type VideoModelPricesForm = Record<string, Record<string, number | string | null>>

function normalizeFamily(value: string): string {
  const raw = value.trim().toLowerCase()
  if (!raw.startsWith('kling-')) return raw
  const pro = raw.endsWith('-pro') ? '-pro' : ''
  let id = pro ? raw.slice(0,-4) : raw
  id = id.replace(/_/g,'-').replace(/^kling-(?:video-)?v?/, '').replace(/\./g,'-')
  const aliases: Record<string,string> = { '4-5-preview':'kling-v4-5-preview','3-0-turbo':'kling-v3-turbo','3-turbo':'kling-v3-turbo','4':'kling-v4','4-0':'kling-v4','4-flash':'kling-v4-flash','4-0-flash':'kling-v4-flash','3':'kling-v3','3-0':'kling-v3','3-omni':'kling-v3-omni','3-0-omni':'kling-v3-omni','2-6':'kling-v2-6','2-5':'kling-v2-5-turbo','2-5-turbo':'kling-v2-5-turbo','o1':'kling-o1' }
  return aliases[id] ? aliases[id]+pro : raw
}

function normalizePrice(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null
  const price = Number(value)
  return Number.isFinite(price) && price >= 0 ? price : null
}

function emptyTiers(platform = 'grok'): Record<string, number | string | null> {
  return Object.fromEntries(videoPriceResolutions(platform).map(({ key }) => [key, null]))
}

// Keep unknown families from an existing group so a future backend catalog is
// not silently discarded when an operator edits another group setting.
export function createVideoModelPricesForm(
  prices?: VideoModelPrices | VideoModelPricesForm | null, platform = 'grok'
): VideoModelPricesForm {
  const form: VideoModelPricesForm = {}

  for (const [rawFamily, rawTiers] of Object.entries(prices ?? {})) {
    const family = normalizeFamily(rawFamily)
    if (!family || !rawTiers || typeof rawTiers !== 'object') continue
    form[family] ??= emptyTiers(platform)
    for (const [rawResolution, rawPrice] of Object.entries(rawTiers)) {
      const price = normalizePrice(rawPrice)
      if (price !== null) form[family][rawResolution.trim().toLowerCase()] = price
    }
  }

  for (const { key } of knownFamilies(platform)) {
    form[key] ??= emptyTiers(platform)
  }
  return form
}

export function serializeVideoModelPrices(form: VideoModelPricesForm): VideoModelPrices {
  const result: VideoModelPrices = {}
  for (const [rawFamily, tiers] of Object.entries(form)) {
    const family = normalizeFamily(rawFamily)
    if (!family || !tiers || typeof tiers !== 'object') continue

    const normalizedTiers: Record<string, number> = {}
    for (const [rawResolution, rawPrice] of Object.entries(tiers)) {
      const resolution = rawResolution.trim().toLowerCase()
      const price = normalizePrice(rawPrice)
      if (resolution && price !== null) normalizedTiers[resolution] = price
    }
    if (Object.keys(normalizedTiers).length > 0) result[family] = normalizedTiers
  }
  return result
}

export function videoModelPriceFamilyRows(form: VideoModelPricesForm, platform = 'grok') {
  const known = new Set<string>(knownFamilies(platform).map(({ key }) => key))
  const extra = Object.keys(form)
    .map(normalizeFamily)
    .filter((family) => family && !known.has(family) && Object.values(form[family] || {}).some(value => normalizePrice(value) !== null))
    .sort()
    .map((key) => ({ key, label: key }))
  return [...knownFamilies(platform), ...extra]
}

// The relay also exposes Dreamina models that aren't in the native Kling catalog.
export function klingModelCandidates(models: string[], form: VideoModelPricesForm) {
  const ids = new Set(models)
  for (const { key } of videoModelPriceFamilyRows(form, 'kling')) {
    if (!models.some(id => normalizeFamily(id) === key)) ids.add(key)
  }
  return [...ids]
}

function matchesFamily(id: string, family: string) {
  if (!id.includes('*')) return normalizeFamily(id) === family
  const parts = id.toLowerCase().split('*')
  const first = parts.shift()!
  const last = parts.pop()!
  if (!family.startsWith(first) || !family.endsWith(last)) return false
  let offset = first.length
  for (const part of parts) {
    const index = family.indexOf(part, offset)
    if (index < 0) return false
    offset = index + part.length
  }
  return offset <= family.length - last.length
}

export function visibleVideoPriceRows(form: VideoModelPricesForm, platform: string, state: ModelAllowlistState, showAll: boolean) {
  const rows = videoModelPriceFamilyRows(form, platform)
  if (platform !== 'kling') return rows
  if (!state.enabled) {
    // Cleared fields are '' until save; keep the editor mounted while retyping a price.
    return showAll ? rows : rows.filter(({ key }) => Object.values(form[key] ?? {}).some(value => value != null))
  }
  const selected = state.items.length ? state.items.filter(item => item.selected).map(item => item.id) : state.savedModels
  return rows.filter(({ key }) => selected.some(id => matchesFamily(id, key)))
}

export function klingFamilyUsesWildcard(state: ModelAllowlistState, family: string) {
  return state.enabled && state.items.some(item =>
    item.selected && item.id.includes('*') && matchesFamily(item.id, family))
}

// Removing a model changes admission only. Keep its saved prices for re-enabling.
export function removeKlingFamily(state: ModelAllowlistState, family: string) {
  if (!state.items.length || klingFamilyUsesWildcard(state, family)) return
  for (const item of state.items) {
    if (!state.enabled) item.selected = !item.id.includes('*')
    if (matchesFamily(item.id, family)) item.selected = false
  }
  state.enabled = true
}
