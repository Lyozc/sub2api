import { describe, expect, it } from 'vitest'
import type { ModelPlazaGroup, PlazaModel } from '@/api/modelPlaza'
import { cheapestPlazaModels, groupEffectiveRate, modelEffectiveRate } from '../modelPlazaRate'

function model(name: string, billingMode: string = 'token'): PlazaModel {
  return {
    name,
    platform: 'anthropic',
    pricing: { billing_mode: billingMode } as PlazaModel['pricing'],
    official_pricing: null
  } as PlazaModel
}

function group(over: Partial<ModelPlazaGroup>, models: PlazaModel[]): ModelPlazaGroup {
  return {
    id: 1,
    name: 'default',
    platform: 'anthropic',
    rate_multiplier: 1,
    image_rate_independent: false,
    video_rate_independent: false,
    models,
    ...over
  } as ModelPlazaGroup
}

describe('modelPlazaRate', () => {
  it('prefers the per-user rate over the group rate', () => {
    expect(groupEffectiveRate(group({ rate_multiplier: 0.8, user_rate_multiplier: 0.5 }, []))).toBe(0.5)
    expect(groupEffectiveRate(group({ rate_multiplier: 0.8 }, []))).toBe(0.8)
  })

  it('uses independent image and video rates only for matching billing modes', () => {
    const g = group({ rate_multiplier: 0.9, image_rate_independent: true, image_rate_multiplier: 0.3 }, [])
    expect(modelEffectiveRate(g, model('flux', 'image'))).toBe(0.3)
    expect(modelEffectiveRate(g, model('claude', 'token'))).toBe(0.9)
  })

  it('returns the cheapest rate per model, sorted ascending', () => {
    const groups = [
      group({ id: 1, rate_multiplier: 0.7 }, [model('claude-opus'), model('gpt-5')]),
      group({ id: 2, rate_multiplier: 0.4 }, [model('claude-opus')]),
      group({ id: 3, rate_multiplier: 1.2 }, [model('gemini')])
    ]
    expect(cheapestPlazaModels(groups, 2)).toEqual([
      { name: 'claude-opus', rate: 0.4 },
      { name: 'gpt-5', rate: 0.7 }
    ])
    expect(cheapestPlazaModels([], 4)).toEqual([])
  })
})
