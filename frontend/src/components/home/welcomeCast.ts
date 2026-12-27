type Point = [number, number]
type Part = {
  id: string
  x: number
  y: number
  w: number
  h: number
  pivot: Point
  opacity: number
  uv: [number, number, number, number]
  bitmap: HTMLImageElement
}
interface Actor {
  name: string
  parts: Part[]
  by: Record<string, Part>
  params: Record<string, number>
  gaze: Record<string, number>
  head: Point
  eyes: [Point, Point]
  mouth: Point
  start: number
  u: number
  v: number
  shy: number
}

export type WelcomeFocus = 'email' | 'password' | 'prompt' | null
export const characters = ['Claude', 'GPT', 'Gemini', 'DeepSeek'] as const

// The site artwork is licensed separately and may be absent on other installations.
const bundled = import.meta.glob<string>('./cast/*', {
  eager: true,
  query: '?url&no-inline',
  import: 'default',
})

const actorNames = ['claude', 'astra', 'gemini', 'deepseek']
const files = [
  'layers.json', 'credits.txt', 'sky0.webp', 'sky1.webp',
  'poster.webp', 'phone.webp', 'mid.webp', 'studio-poster.webp',
  ...actorNames.flatMap(name => [name + '.webp', 'icon-' + name + '.webp']),
]

// Keep the path fixed and same-origin. The server checks the persistent pack
// before rendering the document. A partial local build must not enable controls.
export function resolveCastFiles(embedded: Record<string, string>, installed: boolean, revision = ''): Record<string, string> {
  if (installed) {
    const base = '/studio-cast/v1/' + (/^[a-f0-9]{24}$/.test(revision) ? revision + '/' : '')
    return Object.fromEntries(files.map(name => ['./cast/' + name, base + name]))
  }
  return files.every(name => embedded['./cast/' + name]) ? embedded : {}
}

const pack = typeof document !== 'undefined' && document.querySelector<HTMLMetaElement>('meta[name="studio-cast"][content="v1"]')
export const castFiles = resolveCastFiles(bundled, !!pack, pack ? pack.dataset.revision : undefined)

async function loadLayers(signal: AbortSignal): Promise<Actor[]> {
  const response = await fetch(castFiles['./cast/layers.json'], { signal })
  if (!response.ok) throw new Error('Welcome layers unavailable')
  const actors: Actor[] = await response.json()
  if (!Array.isArray(actors) || actors.length !== actorNames.length ||
    actors.some((actor, index) => actor?.name !== actorNames[index] || !Array.isArray(actor.parts) || !actor.parts.length)) {
    throw new Error('Invalid studio artwork')
  }
  return actors
}

export async function loadCast(signal: AbortSignal) {
  if (!castFiles['./cast/layers.json']) throw new Error('No studio artwork installed')
  signal.throwIfAborted()
  // The pack fixes the actor order, so decoding can overlap the manifest request.
  const [actors, images] = await Promise.all([
    loadLayers(signal),
    Promise.all(actorNames.map(async name => {
      const img = new Image()
      img.src = castFiles['./cast/' + name + '.webp']
      await img.decode()
      return img
    })),
  ])
  signal.throwIfAborted()
  actors.forEach((a, index) => {
    for (const part of a.parts) part.bitmap = images[index]
    a.by = Object.fromEntries(a.parts.map((p) => [p.id, p]))
    a.start = -10000
    a.u = 0
    a.v = 0
    a.shy = 0
  })
  return actors
}

// Model indexes keep the same meaning for rig-specific motion and atlas lookups.
export const initialFront = [0, 1]
export function castSide(index: number) {
  return index === 0 || index === 3 ? 0 : 1
}
export function partner(index: number) {
  return 3 - index
}

export function animateCast(
  scene: HTMLCanvasElement,
  actors: Actor[],
  initialFocus: WelcomeFocus,
  targets: HTMLButtonElement[],
  access: HTMLElement,
  portrait?: number,
) {
  const g = scene.getContext('2d')!
  let field = initialFocus
  let mouse: { time: number; x: number; y: number } | null = null
  const sin = Math.sin,
    clamp = (n: number, l = 0, h = 1) => Math.max(l, Math.min(h, n)),
    mod = (a: number, b: number) => ((a % b) + b) % b
  const centerX: number[] = [],
    centerY: number[] = []
  // Clip the gaze layers to the eye whites before applying the blink transform.
  const eye = document.createElement('canvas')
  eye.width = 240
  eye.height = 154
  const eg = eye.getContext('2d')!
  const around = (x: number, y: number, angle: number, sx = 1, sy = 1) => {
    g.translate(x, y)
    if (angle) g.rotate(angle)
    g.scale(sx, sy)
    g.translate(-x, -y)
  }
  function paint(ctx: CanvasRenderingContext2D, part: Part, x = 0, y = 0, opacity = 1) {
    if (!part || opacity < 0.001) return
    ctx.globalAlpha = clamp(opacity * part.opacity)
    ctx.drawImage(part.bitmap, ...part.uv, part.x + x, part.y + y, part.w, part.h)
    ctx.globalAlpha = 1
  }
  function drawEye(a: Actor, side: string, op: number, u: number, v: number, shine: number) {
    const parts = a.by,
      lookup = (s: string) => parts['eye_' + side + '_' + s],
      [ex, ey] = a.eyes[side === 'L' ? 1 : 0]
    const gaze = a.gaze
    const dx = u * gaze.irisX,
      dy = v * (v < 0 ? gaze.irisUpY : gaze.irisDownY)
    if (op > 0.1) {
      eg.setTransform(1, 0, 0, 1, 0, 0)
      eg.clearRect(0, 0, 240, 154)
      eg.setTransform(2, 0, 0, 2, 120 - 2 * ex, 77 - 2 * ey)
      paint(eg, lookup('sclera'))
      eg.globalCompositeOperation = 'source-atop'
      paint(eg, lookup('iris'), dx, dy)
      paint(eg, lookup('highlight_main'), dx, dy)
      paint(eg, lookup('highlight_sub'), dx, dy)
      paint(eg, lookup('starry'), dx, dy, shine)
      eg.globalCompositeOperation = 'source-over'
      g.save()
      around(ex, ey + 6, 0, 1, op)
      g.drawImage(eye, ex - 60, ey - 38.5, 120, 77)
      paint(g, lookup('lashes_lower'))
      paint(g, lookup('crease'))
      paint(g, lookup('lashes_upper'))
      g.restore()
    }
    if (op < 0.28) paint(g, lookup('closed'), 0, 0, clamp(1.55 - op * 6))
  }
  let curtain = initialFocus || portrait !== undefined ? -100 : -0.75
  const ease = (x: number) => {
    x = clamp(x)
    return x * x * (3 - 2 * x)
  }
  const band = (t: number, a: number, b: number, c: number, d: number) =>
    ease((t - a) / (b - a)) * ease((d - t) / (d - c))
  const arc = (t: number, a: number, b: number) => {
    const p = clamp((t - a) / (b - a))
    return 4 * p * (1 - p)
  }
  function cues(t: number) {
    const k = t - curtain
    const focus = band(k, 0, 0.38, 6.9, 7.55)
    const kick = arc(k, 0.48, 1.49),
      catchIt = arc(k, 5.12, 6.05)
    const laugh = band(k, 1.95, 2.68, 4.67, 5.48)
    const look = band(k, 1.03, 1.61, 2.31, 3.17) - band(k, 2.76, 3.29, 4.6, 5.19)
    const sigh = band(k, 3.02, 3.48, 4.31, 4.84)
    const toss = band(k, 3.86, 4.41, 4.86, 5.66)
    const bounce = band(k, 2.04, 2.36, 2.43, 3.05)
    const grin = band(k, 5.22, 5.6, 6.4, 6.97)
    const shake = sigh * sin(10.9 * (k - 3.39))
    return { k, focus, kick, catchIt, laugh, look, sigh, toss, bounce, grin, shake }
  }
  let photo = false,
    zoom = 0
  let W = 1,
    H = 1,
    small = false,
    span = 0,
    layout: ReturnType<typeof place>[] = []
  const ahead = [...initialFront],
    switchAt = [-9, -9]
  const mix = (x: number, y: number, t: number) => x + (y - x) * t
  function place(i: number, t: number) {
    const side = castSide(i),
      dir = side ? -1 : 1
    const progress = ease((t - switchAt[side]) / 0.95)
    const near = ahead[side] === i ? progress : 1 - progress
    const swing = sin(Math.PI * progress)

    const sway = sin(t * 1.45 + i * 2)
    const front = small ? Math.min(W * 0.00078, H * 0.0011) : Math.min(span * 0.00165, H * 0.00103)
    const far = small ? W * 0.000255 : Math.min(span * 0.000635, H * 0.000271)
    const depth = mix(far, front, near)
    const off = small ? W * 0.5 : span
    const farX = small ? off * 0.66 : off * 0.6,
      nearX = small ? off * 0.265 : off * 0.26
    let x = mix(farX, nearX, near)
    let y = mix(H * (small ? 0.29 : 0.225), H * (small ? 0.65 : 0.703), near)
    const intro = paused ? 0 : 1 - ease((t - curtain - 0.08 * i) / 1.2)
    x += off * (0.018 * sin(t * 0.9 + i) - 0.36 * intro) - off * 0.205 * swing * (ahead[side] === i ? 1 : -1)
    y += H * (0.014 * sway * (1 - near * 0.6) + intro * (near - 0.55) * 0.48)
    let scale = depth * (1 - 0.12 * intro)
    let rot = dir * (mix(-0.157, 0.17, near) + 0.027 * sway + 0.12 * intro)
    const mid = H > W
    const camX = W * (mid ? 0.228 : 0.237),
      camY = H * (mid ? 0.275 : 0.235)
    if (zoom > 0) {
      x = mix(x, camX + W * 0.01 * sway, zoom)
      y = mix(y, mix(camY, H - camY, near) + H * 0.012 * sin(i + t), zoom)
      scale = mix(scale, Math.min(W * 0.00091, H * 0.00104), zoom)
      rot = mix(rot, dir * (mix(mid ? 2.65 : 2.21, mid ? 0.48 : 0.76, near) + 0.028 * sway), zoom)
    }
    if (side) x = W - x
    centerX[i] = x
    centerY[i] = y
    const target = targets[i],
      inFront = ahead[side] === i
    const w = Math.min(inFront ? off * 0.66 : off * 0.72, inFront ? front * 630 : far * 1000)
    const h = Math.min(H * 0.46, inFront ? front * 740 : far * 1380)
    const left = inFront ? nearX : farX
    const box = [photo, W, H, inFront, small, span].join()
    if (target.dataset.box !== box && photo) {
      target.dataset.box = box
      Object.assign(target.style, {
        left: (side ? W - camX : camX) + 'px',
        top: (inFront ? H - camY : camY) + 'px',
        width: W * 0.43 + 'px',
        height: H * 0.43 + 'px',
      })
    } else if (target.dataset.box !== box) {
      target.dataset.box = box
      Object.assign(target.style, {
        width: w + 'px',
        height: h + 'px',
        left: (side ? W - left : left) + 'px',
        top: H * (inFront ? 0.71 : 0.29) + 'px',
        zIndex: String(inFront ? 2 : 1),
      })
    }
    return { i, x, y, scale, rot, near, dir }
  }
  function ring(t: number) {
    g.save()
    const x = W / 2,
      y = H * (photo ? 0.5 : small ? 0.75 : 0.51),
      r = small ? W * 0.46 : Math.min(H * 0.488, W * 0.44)
    g.translate(x, y)
    g.rotate(t * 0.035)
    g.strokeStyle = '#fff7d58c'
    for (const rad of [r, r + 6]) {
      g.beginPath()
      g.arc(0, 0, rad, 0, 2 * Math.PI)
      g.lineWidth = 1
      g.stroke()
    }
    for (let j = 0; j < 36; j++) {
      g.rotate(Math.PI / 18)
      const s = j % 6 === 0 ? 10 : j % 3 === 0 ? 5 : 2
      g.save()
      g.translate(r + 3, 0)
      g.beginPath()
      g.moveTo(0, -s * 1.45)
      for (let i = 0; i < 4; i++) {
        g.quadraticCurveTo(0.1 * s, -0.1 * s, s * 1.45, 0)
        g.rotate(Math.PI / 2)
      }
      g.fillStyle = '#fff2c5'
      g.fill()
      g.restore()
    }
    g.restore()
  }
  function drawStarRelay(t: number) {
    const k = t - curtain
    const stars = [layout[partner(ahead[1])], layout[partner(ahead[0])], layout[ahead[0]], layout[ahead[1]]]
    if (k < 1.1 || k > 6.8) return
    const f = clamp((k - 1.1) / 1.9, 0, 2.999),
      j = Math.floor(f),
      p = f - j
    const a = stars[j],
      b = stars[j + 1]
    const startX = a.x + a.dir * 252 * a.scale,
      endX = b.x + b.dir * 252 * b.scale
    const x = mix(startX, endX, p)
    const y = mix(a.y - a.scale * 176, b.y - b.scale * 176, p)
    const dst =
      j === 1
        ? y - H * 0.12 * sin(p * Math.PI)
        : mix(y, H * (small ? 0.205 : 0.049), Math.pow(sin(p * Math.PI), 0.52))
    const s = band(k, 1.1, 1.48, 6.35, 6.8) * Math.min(W / 1180, H / 750, 1.1)
    for (let z = 0; z < 5; z++) {
      g.save()
      g.translate(x + z * 6 * (j === 0 ? 1 : -1), dst + z * 5)
      g.rotate(3 * t)
      g.scale(s / (1 + z * 0.62), s / (1 + z * 0.62))
      g.beginPath()
      for (let i = 0; i < 10; i++) {
        const r = i % 2 ? 11 : 24
        g.lineTo(r * Math.cos(i * 0.628), r * sin(i * 0.628))
      }
      g.closePath()
      g.fillStyle = '#ffdf74'
      g.strokeStyle = '#fff'
      g.lineWidth = 2
      g.globalAlpha = 1 - z * 0.22
      g.stroke()
      g.fill()
      g.restore()
    }
  }
  function stageFrame(now: number, dt: number) {
    g.setTransform(scene.width / W, 0, 0, scene.height / H, 0, 0)
    g.clearRect(0, 0, W, H)
    // The studio shares the same rig and expressions, with a closer single-person framing.
    if (portrait !== undefined) {
      const i = portrait
      const phase = elapsed * 1.3 + i * 1.9
      const x = W * 0.5 + H * (0.01 * sin(phase) - [0.026, 0, 0.024, -0.027][i])
      const y = H * ([0.306, 0.369, 0.404, 0.376][i] + 0.009 * sin(phase + 0.65))
      centerX[i] = x
      centerY[i] = y
      layout[i] = {
        i, x, y, near: 0, dir: -1,
        scale: H * [0.001075, 0.000962, 0.000945, 0.000975][i],
        rot: [0.066, 0.06, 0.093, 0.018][i] + 0.014 * sin(phase),
      }
      drawActor(i, elapsed, now, paused ? 1 : dt)
      return
    }
    zoom = clamp(zoom + (photo ? 1 : -1) * (paused ? 1 : dt * 1.37))
    ring(elapsed)
    layout = [0, 1, 2, 3].map((i) => place(i, elapsed))
    for (const p of [...layout].sort((a, b) => a.near - b.near)) drawActor(p.i, elapsed, now, paused ? 1 : dt)
    if (!photo) drawStarRelay(elapsed)
  }
  function coverSmile(part: Part, f: number, arm: DOMMatrix, mouth: DOMPoint) {
    const ex = 660,
      ey = 1036
    const elbow = new DOMPoint(ex, ey).matrixTransform(arm)
    const dx = mouth.x - elbow.x,
      dy = mouth.y - elbow.y
    const magnitude = Math.hypot(arm.a, arm.b)
    let rotation = Math.atan2(dy, dx) - Math.atan2(385, -150) - Math.atan2(arm.b, arm.a)
    if (rotation > 0) rotation -= 2 * Math.PI
    const len = Math.hypot(dx, dy) / (413 * magnitude)
    g.save()
    g.setTransform(arm)
    g.translate(ex, ey)
    g.rotate(rotation * f)
    g.scale(1, 1 + (len - 1) * f - 0.29 * sin(Math.PI * f))
    g.translate(-ex, -ey)
    g.beginPath()
    g.rect(400, ey - 25, 400, 500)
    g.clip()
    paint(g, part)
    g.restore()
  }
  function drawActor(i: number, t: number, now: number, dt: number) {
    const a = actors[i],
      b = a.by,
      face = a.params
    const seed = i * 1.84 + 0.2,
      time = t * (1 + i * 0.052) + seed
    const idle = mod(t - [1.3, 9.4, 5.6, 14.2][i], 19.4)
    const { k, focus, kick, catchIt, laugh, look, sigh, toss, bounce, grin, shake } = cues(t)
    const manual = t - (a.start ?? -100)
    let arm: DOMMatrix | undefined, mouthPoint: DOMPoint | undefined
    const atRest = (portrait === undefined || (!paused && t > 4 && (!mouse || now - mouse.time > 1500))) && !photo && k > 8.5 && !field && !actors.some((other) => t - other.start < 2.6)
    const excite = manual < 2 ? manual : atRest && idle < 1.92 ? idle : 20
    const hello = clamp(excite * 6) * clamp((1.9 - excite) * 2.6)
    const quiet = field === 'password'
    const goal = quiet ? 1 : 0
    const smooth = 1 - Math.exp(-dt * (7 + i * 0.65))
    a.shy += (goal - a.shy) * smooth
    const shy = a.shy
    const active = mouse && now - mouse.time < 2900 ? mouse : null
    const dx = active ? active.x - centerX[i] : 0,
      dy = active ? active.y - centerY[i] : 0
    const theta = layout[i].rot
    const x = dx * Math.cos(theta) + dy * sin(theta),
      y = dy * Math.cos(theta) - dx * sin(theta)
    let tx = active ? x / Math.hypot(x, portrait === undefined ? 470 : H * 0.54) : sin(0.86 * time) * 0.36
    let ty = active ? y / Math.hypot(y, portrait === undefined ? 390 : H * 0.41) : sin(0.9 * time) * 0.17
    if (focus > 0) {
      const dir = layout[i].dir
      tx += (dir * 0.95 - tx) * focus
      ty += ((layout[i].near > 0.5 ? -0.68 : 0.55) - ty) * focus
    }
    if (field === 'prompt' && (!active || now - active.time > 1500)) {
      tx = -0.82
      ty = H < 270 ? 0.92 : 0.39
    }
    if (field === 'email') {
      tx = layout[i].dir * 0.96
      ty = layout[i].near > 0.5 ? -0.6 : 0.65
    }
    if (quiet) {
      tx = -layout[i].dir
      ty = 0.82
    }
    a.u += (tx - a.u) * smooth
    a.v += (ty - a.v) * smooth
    const u = a.u,
      v = a.v
    const pulse = sin(time * 1.92)
    const angle =
      [
        0.26 * shake + 0.12 * toss,
        0.28 * look - 0.12 * bounce,
        -0.25 * kick + 0.24 * catchIt + 0.14 * grin,
        -0.22 * laugh + 0.05 * sin(16 * k) * laugh,
      ][i] +
      [0.046 * sin(t * 1.05), 0.023 * sin(t * 0.79), 0.082 * sin(t * 1.98), 0.033 * sin(t * 0.7)][i] +
      0.052 * u +
      (i % 2 === 0 ? -1 : 1) * (0.095 * shy + 0.14 * hello)
    const flutter = sin(time * 2.25) + sin(time * 0.8)
    const blink = mod(t + [0.18, 2.08, 1.4, 2.82][i], [3.8, 4.65, 3.28, 4.25][i])
    const closed = clamp(Math.min((0.155 - Math.abs(blink - 0.54)) / 0.085, 1))
    const open =
      (1 - [sigh, 0, 0, laugh][i]) *
      (1 - closed) *
      (1 - clamp(shy * 1.5)) *
      (1 + hello * (face.ParamEyeLOpen - 1))
    const wink = (i === 2 ? grin : 0) + hello * clamp((0.91 - excite) * 7)
    const mouth =
      clamp(
        [0, 0.42 * Math.abs(look), kick * 0.4, laugh * (0.52 + 0.25 * sin(k * 16))][i] +
          hello * (0.55 + 0.29 * sin(17 * excite) + (face.ParamMouthOpenY || 0) * 0.34) +
          (i === 2 ? 0.52 + 0.11 * sin(2 * time) : 0),
      ) *
      (1 - shy)
    const cx = a.head[0],
      cy = a.head[1]
    const progress = clamp(excite / 1.88),
      play = hello * (1 - shy),
      wave = sin(progress * Math.PI)
    const tap = play * wave,
      beat = sin(time * 1.35)
    const bow = i === 3 ? tap * 0.9 + shy * 0.48 + 0.09 * Math.pow(Math.max(0, sin(t * 0.96)), 5) : 0
    const hop =
      i === 2
        ? 158 * kick +
          101 * catchIt +
          (1 - focus) * Math.pow(Math.max(0, sin(1.38 * t + 1.4)), 7) * (portrait === undefined ? 39 : 12) +
          play * Math.abs(sin(Math.PI * progress * 2)) * 106
        : 0
    const squat = arc(k, 0.13, 0.48) * 0.07 + arc(k, 1.49, 1.81) * 0.06 + arc(k, 6.05, 6.36) * 0.048
    const lift = [0, (portrait === undefined ? 24 : 15) * sin(t * 1.65) + (portrait === undefined ? 49 : 18) * tap - 48 * bounce, hop, 0][i]
    const lean =
      [
        0.04 * shake + 0.084 * toss,
        0.155 * look,
        -0.14 * kick - 0.12 * catchIt,
        -0.09 * laugh + 0.022 * laugh * sin(k * 17),
      ][i] +
      [
        0.058 + 0.013 * beat + tap * 0.061,
        -0.036 + 0.012 * beat,
        0.059 + 0.025 * beat + 0.074 * tap,
        -0.076 - 0.018 * beat - 0.095 * bow,
      ][i]
    const { x: px, y: py, scale, rot } = layout[i]
    g.save()
    g.translate(px, py - scale * lift * 0.53 * (1 - zoom * 0.8))
    g.rotate(rot)
    g.scale(scale, scale * (i === 2 ? 1 - squat : 1))
    g.translate(-cx, -560)
    for (const p of a.parts) {
      const id = p.id,
        side = id.endsWith('R') ? 1 : -1
      g.save()
      if (id.startsWith('leg_')) {
        if (i === 2 && side === 1) around(815, 1251, 0.165 + (0.095 * hop) / 100)
        if (i === 1) around(...p.pivot, 0.045 + 0.025 * beat)
        if (i === 3 && side === -1) around(...p.pivot, -0.1)
        paint(g, p)
      } else if (/^(skirt_|apron|waist_|hip_|tail_|body_waist)/.test(id)) {
        if (id.startsWith('tail_')) {
          const root = b.tail_base.pivot
          around(...root, (i === 3 ? 0.17 : 0) + 0.05 * sin(time * 2) + tap * 0.07, i === 3 ? 0.8 : 1, 1)
          if (id === 'tail_tip') around(...p.pivot, 0.12 * sin(2 * time - 0.57) + tap * 0.24)
        } else {
          around(
            cx,
            1040,
            0.008 * sin(1.8 * time) + (i === 2 ? 0.022 * beat : 0.004),
            1 + 0.008 * beat + hop * 0.00045,
            1,
          )
        }
        paint(g, p)
      } else if (/^(arm_|body_|neck_shadow|hair_back|back_hair)/.test(id)) {
        around(cx, 1040, lean, 1, 1 + pulse * 0.009 - bow * 0.15)
        if (id.includes('hair_back') || id === 'back_hair') {
          around(cx, cy, angle * 0.54 + flutter * 0.013)
          g.translate(u * 8, v * 6)
        } else if (id.startsWith('arm_')) {
          const arms = [
            [-0.11 + 0.035 * beat, 0.045 + 0.055 * beat - play * (0.62 + 0.19 * sin(11 * excite))],
            [-0.13 + 0.07 * beat + tap * 0.29, 0.1 - 0.06 * beat - tap * 0.3],
            [0.21 + 0.07 * beat + hop * 0.002, -0.48 - 0.1 * beat - hop * 0.002],
            [-0.29 - 0.026 * beat + bow * 0.53, 0.27 + 0.03 * beat - bow * 0.53],
          ][i]
          const extra = [
            side === 1 ? 0 : -0.71 * toss,
            side === 1 ? 0.12 * Math.max(0, -look) : -0.54 * Math.max(0, look),
            side === 1 ? 0.48 * (kick + catchIt) : -0.13 * kick,
            side === 1 ? 0.05 * laugh : -0.22 * laugh,
          ][i]
          around(...p.pivot, arms[side === 1 ? 0 : 1] + extra)
          if (i === 3 && side === 1 && laugh > 0) {
            arm = g.getTransform()
            g.beginPath()
            g.rect(400, 600, 400, 459)
            g.clip()
          }
        } else if (id.startsWith('body_wing')) {
          around(
            ...p.pivot,
            side *
              (0.23 + 0.39 * bounce + 0.16 * sin(1.65 * t + 0.5) + play * (0.24 + 0.14 * sin(9 * excite))),
            1 + 0.12 * beat,
            1,
          )
        }
        paint(g, p)
      }
      g.restore()
    }
    around(cx, 1040, lean, 1, 1 + pulse * 0.009 - bow * 0.15)
    g.translate(12 * u + focus * 10 * u, 8 * v + bow * 52 + 18 * laugh * (i === 3 ? 1 : 0))
    around(
      cx,
      cy - 4,
      angle + [0.028, -0.08, -0.123, 0.077][i] + bow * 0.092,
      1.04 - 0.018 * u * u,
      1.04 - 0.013 * v * v - bow * 0.11,
    )
    function accessory(p: Part, motion = 0) {
      if (!p) return
      g.save()
      const [x, y] = p.pivot
      around(x, y, motion)
      paint(g, p)
      g.restore()
    }
    for (const p of a.parts) {
      if (/^(dragon_|ear_|roll_|cat_ear_|head_fin_)/.test(p.id)) {
        const twitch = p.id.includes('cat_ear')
          ? 0.1 * Math.pow(Math.max(0, sin(2 * time)), 9) + hello * 0.12
          : 0
        accessory(p, (p.id.endsWith('L') ? 1 : -1) * (twitch + 0.024 * flutter))
      }
    }
    if (i === 0) paint(g, b.face_jaw)
    paint(g, b.face_base)
    g.save()
    g.translate(u * (12 + focus * 9), v * 8)
    if (arm) mouthPoint = new DOMPoint(a.mouth[0], a.mouth[1] - 2).matrixTransform(g.getTransform())
    for (const s of ['L', 'R']) {
      paint(g, b['blush_' + s], 0, 0, 0.25 + hello * (face.ParamCheek + 0.36) + shy * 0.64)
      const brow = b['brow_' + s]
      g.save()
      g.translate(0, shy * 6 - hello * (4 + face.ParamBrowLY * 15))
      accessory(brow, (s === 'R' ? 1 : -1) * hello * face.ParamBrowLAngle)
      g.restore()
      let amount = open
      if ((i === 0 && s === 'L') || (i === 2 && s === 'R')) amount *= 1 - wink
      if (i === 3) amount *= 1 - clamp(bow * 2.2)
      drawEye(a, s, amount, u, v, hello * (face.ParamEyeStarry || 0.2))
    }
    paint(g, b.nose_tip, u * 3, v * 1.6)
    if (mouth < 0.18) {
      g.save()
      around(...a.mouth, 0, 1 + hello * 0.12, 1 + hello * face.ParamMouthForm)
      paint(g, b.mouth_closed)
      g.restore()
    } else {
      g.save()
      around(...a.mouth, 0, 0.93 + hello * 0.18, mouth)
      for (const id of ['mouth_cavity', 'mouth_tongue', 'mouth_teeth', 'mouth_lip_open']) paint(g, b[id])
      g.restore()
    }
    g.restore()
    for (const p of a.parts) {
      if (p.id.startsWith('hair_side_')) accessory(p, 0.023 * flutter - angle * 0.24)
    }
    g.save()
    g.translate(5 * u, 3 * v)
    accessory(b.hair_bangs, 0.009 * flutter)
    for (const p of a.parts) {
      if (/^(headdress_|tassel|knot|bow_head_|spark|comet|ahoge|maid_)/.test(p.id)) {
        const sway = /tassel|earring|spark|ahoge/.test(p.id)
          ? flutter * 0.058 + hello * 0.06 * sin(10 * excite)
          : 0
        accessory(p, sway)
      }
    }
    g.restore()
    g.restore()
    if (arm && mouthPoint) coverSmile(b.arm_R, laugh, arm, mouthPoint)
  }
  let elapsed = 0,
    last = 0,
    raf = 0,
    visible = true,
    paused = false
  function frame(now: number, force = false) {
    const dt = last ? clamp((now - last) * 0.001, 0, 0.09) : 0.04
    if (!force && dt < 0.032) return
    last = now
    if (!paused) elapsed += dt
    stageFrame(now, dt)
  }
  function loop(now: number) {
    frame(now)
    raf = requestAnimationFrame(loop)
  }
  function sync() {
    cancelAnimationFrame(raf)
    if (!paused && visible && !document.hidden) raf = requestAnimationFrame(loop)
  }
  function point(e: PointerEvent) {
    if (!visible || paused) return
    const rect = scene.getBoundingClientRect()
    if (rect.width && rect.height)
      mouse = {
        time: performance.now(),
        x: ((e.clientX - rect.left) / rect.width) * W,
        y: ((e.clientY - rect.top) / rect.height) * H,
      }
  }
  function fit() {
    if (!scene.offsetWidth || !scene.offsetHeight) return
    W = scene.offsetWidth
    H = scene.offsetHeight
    small = getComputedStyle(scene.parentElement!).position === 'relative'
    span = Math.max(1, (W - access.offsetWidth) * 0.5)
    const ratio = Math.min(2, 2400 / W, 1800 / H, Math.max(portrait === undefined ? 1 : 1.6, devicePixelRatio))
    scene.width = Math.round(W * ratio)
    scene.height = Math.round(H * ratio)
    frame(performance.now(), true)
  }
  const size = new ResizeObserver(fit)
  const viewport = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting
    sync()
  })
  fit()
  size.observe(scene)
  size.observe(access)
  viewport.observe(scene)
  document.addEventListener('visibilitychange', sync)
  document.addEventListener('pointermove', point, { passive: true })
  document.addEventListener('pointerdown', point, { passive: true })
  sync()
  return {
    react(index = 3) {
      if (paused) return
      curtain = -100
      actors[index].start = elapsed
    },
    selectPortrait(index: number) {
      if (portrait === undefined || !actors[index]) return
      actors[portrait].start = -100
      portrait = index
      if (!paused) this.react(index)
      frame(performance.now(), true)
    },
    swap(index: number) {
      if (photo) {
        this.react(index)
        return
      }
      const side = castSide(index)
      if (!paused && elapsed - switchAt[side] < 0.96) return
      ahead[side] = partner(ahead[side])
      switchAt[side] = elapsed - (paused ? 0.96 : 0)
      curtain = -100
      if (paused) frame(performance.now(), true)
      else this.react(ahead[side])
    },
    replay() {
      for (const actor of actors) actor.start = -100
      curtain = elapsed
    },
    setPhoto(value: boolean) {
      photo = value
      curtain = -100
      switchAt.fill(-9)
      for (const actor of actors) actor.start = -100
      fit()
    },
    finishPhoto() {
      if (!photo || zoom === 1) return
      zoom = 1
      frame(performance.now(), true)
    },
    setFocus(value: WelcomeFocus) {
      field = value
      if (field === 'prompt') mouse = null
      if (field) {
        curtain = -100
        for (const actor of actors) actor.start = -100
      }
      if (paused) frame(performance.now(), true)
    },
    pause(value: boolean) {
      if (value === paused) return
      paused = value
      if (paused) {
        curtain = -100
        if (portrait !== undefined) {
          elapsed = 0
          mouse = null
          actors[portrait].start = -100
        }
      }
      last = performance.now()
      sync()
      if (value) frame(performance.now(), true)
    },
    dispose() {
      cancelAnimationFrame(raf)
      size.disconnect()
      viewport.disconnect()
      document.removeEventListener('visibilitychange', sync)
      document.removeEventListener('pointermove', point)
      document.removeEventListener('pointerdown', point)
    },
  }
}
