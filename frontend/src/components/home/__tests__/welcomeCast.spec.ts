import { afterEach, describe, expect, it, vi } from 'vitest'
import { castFiles, loadCast, resolveCastFiles } from '../welcomeCast'

const revision = '0123456789abcdef01234567'
const files = resolveCastFiles({}, true, revision)
const original = { ...castFiles }

afterEach(() => {
  vi.unstubAllGlobals()
  for (const key of Object.keys(files)) delete castFiles[key]
  Object.assign(castFiles, original)
})

describe('welcome pack', () => {
  it('keeps the revision local and falls back to legacy paths for malformed markers', () => {
    expect(files['./cast/phone.webp']).toBe('/studio-cast/v1/' + revision + '/phone.webp')
    expect(resolveCastFiles({}, true, '../bad/')['./cast/phone.webp']).toBe('/studio-cast/v1/phone.webp')
  })

  it('starts all four image decodes before the manifest resolves and binds in pack order', async () => {
    Object.assign(castFiles, files)
    const names = ['claude', 'astra', 'gemini', 'deepseek']
    const decodes: string[] = []
    vi.stubGlobal('Image', class {
      src = ''
      async decode() { decodes.push(this.src) }
    })
    let finish!: (value: Response) => void
    vi.stubGlobal('fetch', () => new Promise<Response>(resolve => { finish = resolve }))
    const loading = loadCast(new AbortController().signal)
    expect(decodes).toEqual(names.map(name => files['./cast/' + name + '.webp']))
    finish(new Response(JSON.stringify(names.map(name => ({ name, parts: [{ id: 'face' }] })))))
    const actors = await loading
    expect(actors.map(actor => actor.by.face.bitmap.src)).toEqual(decodes)
  })
})
