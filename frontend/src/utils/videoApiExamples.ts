import { videoCapabilities, type VideoCapabilitySet } from '@/composables/videoModelCapabilities'

export type VideoLanguage = 'curl' | 'Python' | 'JavaScript'
export type VideoProvider = 'kling' | 'dreamina' | 'muse' | 'flow'

export const videoExamples = {
  kling: 'kling-v3',
  dreamina: 'seedance_2.0',
  muse: 'muse-video',
  flow: 'veo-3.1-fast'
}

export function videoProvider(platform: string, model: string): VideoProvider | null {
  if (platform === 'flow') return 'flow'
  if (platform === 'muse' || /^muse-video/.test(model)) return 'muse'
  if (/^kling-/.test(model)) return 'kling'
  if (platform === 'kling' || platform === 'dreamina' || /^seedance_/.test(model)) return 'dreamina'
  return null
}

export function videoPayload(provider: VideoProvider, model: string, prompt: string, image = false, supplied?: VideoCapabilitySet) {
  const caps = videoCapabilities(model, image ? 'i2v' : 't2v', supplied)
  const duration = provider === 'flow' && !supplied ? 4 : caps.durations.includes(5) ? 5 : caps.durations[0]
  const resolution = caps.resolutions.includes('720p') ? '720p' : caps.default_resolution || caps.resolutions.find(Boolean)
  const ratio = caps.ratios.includes('16:9') ? '16:9' : caps.ratios.find(r => r !== 'auto')
  return {
    model, prompt, duration, resolution,
    ...(ratio && !(image && provider === 'dreamina') ? { aspect_ratio: ratio } : {}),
    ...(image && provider === 'dreamina' ? {
      mode: 'first_last_frame', references: [{ id: 'ASSET_ID', mediaType: 'image' }]
    } : {}),
    ...(image && provider !== 'dreamina' ? { image: { url: 'data:image/png;base64,BASE64_DATA' } } : {})
  }
}

const shellQuote = (s: string) => "'" + s.split("'").join("'\\''") + "'"

export function videoSnippet(host: string, language: VideoLanguage, payload: object, key = '$SUB2API_KEY') {
  return mediaSubmissionSnippet(host, language, payload, key, '/videos')
}

export function imageTaskSnippet(host: string, language: VideoLanguage, model: string, prompt: string, key = '$SUB2API_KEY') {
  return mediaSubmissionSnippet(host, language, { model, prompt, n: 1 }, key, '/images/generations')
}

function mediaSubmissionSnippet(host: string, language: VideoLanguage, payload: object, key: string, path: '/videos' | '/images/generations') {
  const endpoint = host.replace(/\/+$/, '').replace(/\/v1$/, '') + '/v1' + path
  const body = JSON.stringify(payload, null, 2)
  const env = key === '$SUB2API_KEY'
  if (language === 'curl') return [
    'curl -sS --fail-with-body ' + shellQuote(endpoint),
    '  -H ' + (env ? '"Authorization: Bearer $SUB2API_KEY"' : shellQuote('Authorization: Bearer ' + key)),
    '  -H "Content-Type: application/json"',
    '  -H "Idempotency-Key: $(uuidgen)"',
    '  --data-binary ' + shellQuote(body)
  ].join(' ' + String.fromCharCode(92) + '\n')

  if (language === 'Python') return `import os, uuid, requests

url = ${JSON.stringify(endpoint)}
key = ${env ? 'os.environ["SUB2API_KEY"]' : JSON.stringify(key)}
headers = {"Authorization": "Bearer " + key}
payload = ${body}
r = requests.post(url, json=payload, headers={
    **headers, "Idempotency-Key": str(uuid.uuid4())
}, timeout=210)
r.raise_for_status()
task = r.json()
print(task)`

  return `const url = ${JSON.stringify(endpoint)}
const key = ${env ? 'process.env.SUB2API_KEY' : JSON.stringify(key)}
const headers = { Authorization: "Bearer " + key }
const res = await fetch(url, {
  method: "POST",
  headers: { ...headers, "Content-Type": "application/json",
    "Idempotency-Key": crypto.randomUUID() },
  body: JSON.stringify(${body})
})
if (!res.ok) throw new Error(await res.text())
const task = await res.json()
console.log(task)`
}

export function videoFollowup(host: string, language: VideoLanguage, action: 'approve' | 'status' | 'download') {
  const suffix = action === 'approve' ? '/approve' : action === 'download' ? '/content' : ''
  if (language === 'curl') {
    const path = host.replace(/\/+$/, '').replace(/\/v1$/, '') + '/v1/videos/'
    return 'curl -sS --fail ' + shellQuote(path) + '"$TASK_ID"' + suffix +
      ' -H "Authorization: Bearer $SUB2API_KEY"' +
      (action === 'approve' ? ' -H "Content-Type: application/json" -d "{\\"approved_credit_ceiling\\":$MAX_CREDITS}"' : '') +
      (action === 'download' ? ' -o video.mp4' : '')
  }
  if (language === 'Python') {
    const call = action === 'approve'
      ? 'requests.post(path, headers=headers, json={"approved_credit_ceiling": int(os.environ["MAX_CREDITS"])}, timeout=210)'
      : 'requests.get(path, headers=headers, timeout=210)'
    return `path = url + "/" + task["id"] + "${suffix}"
r = ${call}
r.raise_for_status()
${action === 'download' ? 'with open("video.mp4", "wb") as f:\n    f.write(r.content)' : 'task = r.json()\nprint(task)'}`
  }
  return `{
  const path = url + "/" + encodeURIComponent(task.id) + "${suffix}"
  const r = await fetch(path, ${action === 'approve'
    ? `{ method: "POST", headers: { ...headers, "Content-Type": "application/json" },
    body: JSON.stringify({ approved_credit_ceiling: Number(process.env.MAX_CREDITS) }) }` : '{ headers }'})
  if (!r.ok) throw new Error(await r.text())
  ${action === 'download' ? 'const fs = await import("node:fs/promises")\n  await fs.writeFile("video.mp4", new Uint8Array(await r.arrayBuffer()))' : 'Object.assign(task, await r.json())\n  console.log(task)'}
}`
}
