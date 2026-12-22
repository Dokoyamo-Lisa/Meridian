// The moving part of the live view (pages/LiveGraph.tsx): it carries every user's row and every server to
// its place, and draws what runs between them - a band for each user on a server, as wide as what it carries
// now, with light running down to the user and up to the server as fast. The page says where things belong;
// this gets them there. One canvas, as large as what is on the screen, however long the list is.

export interface Sample {
  t: number // ms, performance.now()
  v: number
}
export interface Band {
  key: string
  uid: number
  sid: number
  up: number
  down: number
  width: number
  a: number // the middle of its end at the user, from the row's middle
  b: number // ...and at the server
  color: number
  over: boolean
}
export interface Spot {
  key: string
  y: number
  h: number
  shown: number // 0 to 1
}
export interface Scene {
  x1: number
  x2: number
  users: (Spot & { id: number; quiet: boolean })[]
  servers: (Spot & { id: number; color: number })[]
  bands: Band[]
  lit: (b: Band) => number // 1 pointed at, 0 as usual, -1 not meant
  few: boolean // light runs along every band, not only along those pointed at
  trace: { x: number; w: number; h: number } | null
}

interface Node {
  y: number
  vy: number
  to: number
  h: number
  a: number
  ta: number
  x: number
  wait: number
  seen: boolean // in the scene now
}
interface Line extends Band {
  grow: number // how much of it is there
  gone: boolean
  w: number
  ea: number
  eb: number
  light: number
  run: number
  n: number
}

const near = (v: number, to: number, dt: number, t: number) => to + (v - to) * Math.exp(-dt / t)

/** Moves v towards to without overshooting, starting and ending gently. */
function damp(n: Node, dt: number, t: number) {
  const w = 2 / t
  const x = w * dt
  const e = 1 / (1 + x + 0.48 * x * x + 0.235 * x * x * x)
  const d = n.y - n.to
  const k = (n.vy + w * d) * dt
  n.vy = (n.vy - w * k) * e
  n.y = n.to + (d + k) * e
}

export interface Paint {
  accent: string
  ink: string
  crit: string
  c: string[]
  dark: boolean
}

/** The look's colours as r, g, b. */
export function paintOf(ctx: CanvasRenderingContext2D): Paint {
  const s = getComputedStyle(document.documentElement)
  const rgb = (name: string, or: string) => {
    ctx.fillStyle = or
    ctx.fillStyle = s.getPropertyValue(name).trim() || or
    const h = String(ctx.fillStyle)
    if (h.startsWith('#')) return [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)).join(',')
    return (h.match(/[\d.]+/g) || ['128', '128', '128']).slice(0, 3).join(',')
  }
  const ink = rgb('--ink', '#888')
  return {
    accent: rgb('--accent', '#888'),
    ink,
    crit: rgb('--crit', '#c33'),
    c: [1, 2, 3, 4, 5, 6, 7, 8].map((i) => rgb('--c' + i, '#888')),
    dark: ink.split(',').reduce((a, x) => a + +x, 0) > 380,
  }
}

/** Draws the speed over the last span ms, its right end a little behind now so that it moves evenly. */
export function drawTrace(g: CanvasRenderingContext2D, h: Sample[], x: number, y: number, w: number, high: number, end: number, span: number, top: number, color: string, alpha: number) {
  const from = end - span
  let i = h.length - 1
  while (i > 0 && h[i - 1]!.t > from) i--
  const px = (t: number) => x + w * Math.min(1, Math.max(0, (t - from) / span))
  const py = (v: number) => y + high - (high - 2) * Math.min(1, v / top)
  const pts: [number, number][] = []
  for (; i < h.length; i++) {
    const s = h[i]!
    const p = h[i - 1]
    if (s.t < from) continue
    if (!pts.length && p) pts.push([x, py(p.v + (s.v - p.v) * ((from - p.t) / (s.t - p.t)))])
    if (s.t > end) {
      if (p && p.t < end) pts.push([x + w, py(p.v + (s.v - p.v) * ((end - p.t) / (s.t - p.t)))])
      break
    }
    pts.push([px(s.t), py(s.v)])
  }
  if (!pts.length) return
  const last = pts[pts.length - 1]!
  if (last[0] < x + w) pts.push([x + w, last[1]])
  g.beginPath()
  g.moveTo(pts[0]![0], pts[0]![1])
  for (let k = 1; k < pts.length - 1; k++) {
    const a = pts[k]!
    const b = pts[k + 1]!
    g.quadraticCurveTo(a[0], a[1], (a[0] + b[0]) / 2, (a[1] + b[1]) / 2)
  }
  const e = pts[pts.length - 1]!
  g.lineTo(e[0], e[1])
  const line = g.createLinearGradient(x, 0, x + w, 0)
  line.addColorStop(0, `rgba(${color},0)`)
  line.addColorStop(0.45, `rgba(${color},${0.55 * alpha})`)
  line.addColorStop(1, `rgba(${color},${alpha})`)
  g.strokeStyle = line
  g.lineWidth = 1.4
  g.lineJoin = 'round'
  g.stroke()
  g.lineTo(e[0], y + high)
  g.lineTo(pts[0]![0], y + high)
  g.closePath()
  const fill = g.createLinearGradient(x, 0, x + w, 0)
  fill.addColorStop(0, `rgba(${color},0)`)
  fill.addColorStop(1, `rgba(${color},${0.16 * alpha})`)
  g.fillStyle = fill
  g.fill()
  g.beginPath()
  g.arc(e[0], e[1], 1.9, 0, 7)
  g.fillStyle = `rgba(${color},${alpha})`
  g.fill()
}

/** The highest value of the last span ms. */
export const peak = (h: Sample[], from: number) => {
  let m = 0
  for (let i = h.length - 1; i >= 0; i--) {
    m = Math.max(m, h[i]!.v)
    if (h[i]!.t < from) break
  }
  return m
}

/** The time a trace shows: all there is so far, between a sixth of most and most (ms). */
export const spanOf = (h: Sample[], end: number, most: number) => Math.min(most, Math.max(most / 6, end - (h[0]?.t ?? end)))

const ROW_SPAN = 60_000

export class Stage {
  private g: CanvasRenderingContext2D
  private els = new Map<string, HTMLElement>()
  private nodes = new Map<string, Node>()
  private lines = new Map<string, Line>()
  private tops = new Map<number, number>()
  private scene: Scene | null = null
  private raf = 0
  private last = 0
  private drawn = 0
  private busy = true
  private view = true
  private paint: Paint
  private stop: (() => void)[] = []
  /** How far behind now the traces end: a little more than the time between two reports. */
  lag = 1200

  constructor(
    private cv: HTMLCanvasElement,
    private box: HTMLElement, // what scrolls
    private history: () => Map<number, Sample[]>,
    private still: () => boolean,
  ) {
    this.g = cv.getContext('2d')!
    this.paint = paintOf(this.g)
    const again = () => this.wake()
    box.addEventListener('scroll', again, { passive: true })
    const mo = new MutationObserver(() => {
      this.paint = paintOf(this.g)
      this.wake()
    })
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class', 'style'] })
    const io = new IntersectionObserver((e) => {
      this.view = e[e.length - 1]!.isIntersecting
      if (this.view) this.wake()
    })
    io.observe(box)
    document.addEventListener('visibilitychange', again)
    this.stop = [() => box.removeEventListener('scroll', again), () => mo.disconnect(), () => io.disconnect(), () => document.removeEventListener('visibilitychange', again)]
  }

  destroy() {
    cancelAnimationFrame(this.raf)
    for (const f of this.stop) f()
  }

  el(key: string, el: HTMLElement | null) {
    if (!el) return void this.els.delete(key)
    this.els.set(key, el)
    const n = this.nodes.get(key)
    if (n) this.put(el, n)
    else el.style.opacity = '0'
  }

  set(s: Scene) {
    const first = !this.scene
    this.scene = s
    for (const n of this.nodes.values()) n.seen = false
    const spots: Spot[] = [...s.users, ...s.servers]
    spots.forEach((p) => {
      let n = this.nodes.get(p.key)
      if (!n) {
        const i = s.users.findIndex((u) => u.key === p.key)
        n = { y: p.y, vy: 0, to: p.y, h: p.h, a: 0, ta: p.shown, x: i < 0 ? 12 : -14, wait: first ? Math.min(Math.max(i, 0), 14) * 0.035 : 0, seen: true }
        this.nodes.set(p.key, n)
      }
      Object.assign(n, { to: p.y, h: p.h, ta: p.shown, seen: true })
    })
    const now = new Set<string>()
    for (const b of s.bands) {
      now.add(b.key)
      const l = this.lines.get(b.key)
      if (l) Object.assign(l, b, { gone: false })
      else this.lines.set(b.key, { ...b, grow: 0, gone: false, w: b.width, ea: b.a, eb: b.b, light: 0, run: Math.random(), n: 0 })
    }
    for (const [k, l] of this.lines) if (!now.has(k)) l.gone = true
    this.busy = true
    this.wake()
  }

  wake() {
    this.busy = true
    if (!this.raf) this.raf = requestAnimationFrame(this.tick)
  }

  private tick = (ts: number) => {
    this.raf = 0
    if (!this.view || document.hidden || !this.scene) {
      this.last = 0
      return
    }
    // while nothing changes place, the light and the traces need no more than 30 pictures a second
    if (!this.busy && ts - this.drawn < 30) {
      this.raf = requestAnimationFrame(this.tick)
      return
    }
    const dt = this.last ? Math.min(0.05, (ts - this.last) / 1000) : 0.016
    this.last = this.drawn = ts
    this.busy = this.move(dt)
    this.draw(ts, dt)
    if (!this.still()) this.raf = requestAnimationFrame(this.tick)
    else this.last = 0
  }

  private put(el: HTMLElement, n: Node) {
    el.style.transform = `translate3d(${n.x.toFixed(2)}px,${n.y.toFixed(2)}px,0)`
    el.style.opacity = n.a > 0.995 ? '' : n.a.toFixed(3)
  }

  /** Brings everything nearer to where it belongs; says whether something is still on its way. */
  private move(dt: number): boolean {
    const jump = this.still()
    let on = false
    for (const [key, n] of this.nodes) {
      const el = this.els.get(key)
      if (!n.seen && !el) {
        this.nodes.delete(key)
        continue
      }
      if (n.wait > 0 && !jump) {
        n.wait -= dt
        on = true
        if (el) this.put(el, n)
        continue
      }
      if (jump) Object.assign(n, { y: n.to, vy: 0, a: n.seen ? n.ta : 0, x: 0 })
      else {
        damp(n, dt, 0.34)
        n.a = near(n.a, n.seen ? n.ta : 0, dt, 0.13)
        n.x = near(n.x, 0, dt, 0.14)
        if (Math.abs(n.y - n.to) < 0.05 && Math.abs(n.vy) < 0.5) Object.assign(n, { y: n.to, vy: 0 })
        else on = true
        on = on || Math.abs(n.a - n.ta) > 0.01
      }
      if (!el) continue
      this.put(el, n)
      // one that climbs is lifted above those it passes
      el.classList.toggle('up', n.to - n.y < -6)
    }
    for (const [k, l] of this.lines) {
      if (jump) {
        if (l.gone) this.lines.delete(k)
        Object.assign(l, { grow: 1, w: l.width, ea: l.a, eb: l.b, light: this.scene!.lit(l) })
        continue
      }
      const u = this.nodes.get('u' + l.uid)
      if (!l.gone && u && u.wait <= 0 && l.grow < 1) {
        l.grow = Math.min(1, l.grow + dt / 0.75)
        on = true
      }
      if (l.gone) {
        l.grow -= dt / 0.6
        on = true
        if (l.grow <= 0) this.lines.delete(k)
      }
      l.w = near(l.w, l.width, dt, 0.35)
      l.ea = near(l.ea, l.a, dt, 0.2)
      l.eb = near(l.eb, l.b, dt, 0.2)
      l.light = near(l.light, this.scene!.lit(l), dt, 0.1)
      const v = l.up + l.down
      l.n = near(l.n, v > 0 && !l.gone ? Math.min(4, 1 + Math.log10(1 + v / 4000)) : 0, dt, 0.5)
      l.run += dt * (0.1 + 0.055 * Math.log10(1 + v / 1000))
    }
    return on
  }

  private draw(ts: number, dt: number) {
    const s = this.scene!
    const { cv, g, box } = this
    const dpr = Math.min(2, window.devicePixelRatio || 1)
    const all = cv.parentElement!.clientHeight
    const h = Math.min(all, box.clientHeight)
    if (cv.style.height !== h + 'px') cv.style.height = h + 'px'
    const w = cv.clientWidth
    if (cv.width !== Math.round(w * dpr) || cv.height !== Math.round(h * dpr)) {
      cv.width = Math.round(w * dpr)
      cv.height = Math.round(h * dpr)
    }
    g.setTransform(dpr, 0, 0, dpr, 0, 0)
    g.clearRect(0, 0, w, h)
    // the canvas stays on the screen (sticky) while what it draws scrolls: it is drawn where it was moved to
    const off = Math.max(0, Math.min(box.scrollTop, all - h))
    g.translate(0, -off)
    const calm = this.still()
    const span = s.x2 - s.x1
    const mx = s.x1 + span / 2
    const lines = [...this.lines.values()].sort((a, b) => a.light - b.light)
    for (const l of lines) {
      const u = this.nodes.get('u' + l.uid)
      const v = this.nodes.get('s' + l.sid)
      if (!u || !v || u.wait > 0) continue
      const y1 = u.y + u.h / 2 + l.ea
      const y2 = v.y + v.h / 2 + l.eb
      if (Math.max(y1, y2) < off - 20 || Math.min(y1, y2) > off + h + 20) continue
      const color = l.over ? this.paint.crit : this.paint.c[l.color % 8]!
      const quiet = l.up + l.down <= 0
      // how strong: pointed at, as usual, or stepping back
      const k = (0.36 + (l.light > 0 ? 0.2 : 0.3) * l.light) * Math.max(u.a, l.gone ? 0.7 : 0) * (this.paint.dark ? 1.05 : 0.9)
      const e = l.grow < 1 ? 1 - (1 - l.grow) ** 2 : 1
      const fade = g.createLinearGradient(s.x1, 0, s.x2, 0)
      const at = (x: number) => (0.42 + 0.58 * x) * k
      const stop = (x: number, a: number) => fade.addColorStop(Math.min(1, Math.max(0, x)), `rgba(${color},${a.toFixed(3)})`)
      if (e >= 1) {
        stop(0, at(0))
        stop(1, at(1))
      } else if (l.gone) {
        // it draws back to the server
        stop(0, 0)
        stop(1 - e - 0.12, 0)
        stop(1 - e + 0.12, at(1 - e))
        stop(1, at(1))
      } else {
        stop(0, at(0))
        stop(e * 1.12 - 0.12, at(e))
        stop(e * 1.12, 0)
        stop(1, 0)
      }
      g.beginPath()
      if (quiet) {
        g.moveTo(s.x1, y1)
        g.bezierCurveTo(mx, y1, mx, y2, s.x2, y2)
        g.setLineDash([2, 6])
        g.lineWidth = 1
        g.strokeStyle = fade
        g.stroke()
        g.setLineDash([])
        continue
      }
      const r = l.w / 2
      g.moveTo(s.x1, y1 - r)
      g.bezierCurveTo(mx, y1 - r, mx, y2 - r, s.x2, y2 - r)
      g.lineTo(s.x2, y2 + r)
      g.bezierCurveTo(mx, y2 + r, mx, y1 + r, s.x1, y1 + r)
      g.closePath()
      g.fillStyle = fade
      g.fill()
      if (calm || e < 1 || l.light < -0.5 || (!s.few && l.light < 0.5)) continue
      this.light(l, s, y1, y2, color, u.a)
    }
    // what each server carries, gathered at its edge
    for (const v of s.servers) {
      const n = this.nodes.get(v.key)
      if (!n) continue
      let lo = 0
      let hi = 0
      for (const l of lines) {
        if (l.sid !== v.id || l.grow < 0.6) continue
        lo = Math.min(lo, l.eb - l.w / 2)
        hi = Math.max(hi, l.eb + l.w / 2)
      }
      const mid = n.y + n.h / 2
      lo = Math.min(lo, -3)
      hi = Math.max(hi, 3)
      g.beginPath()
      g.roundRect(s.x2, mid + lo - 1, 3, hi - lo + 2, 1.5)
      g.fillStyle = `rgba(${this.paint.c[v.color % 8]},${(0.9 * n.a).toFixed(3)})`
      g.fill()
    }
    if (s.trace) {
      const hist = this.history()
      const end = performance.now() - this.lag
      for (const u of s.users) {
        const n = this.nodes.get(u.key)
        const v = hist.get(u.id)
        if (!n || !v?.length || n.a < 0.02 || n.y + n.h < off || n.y > off + h) continue
        const span = spanOf(v, end, ROW_SPAN)
        const want = Math.max(400, peak(v, end - span) * 1.2)
        const top = calm ? want : near(this.tops.get(u.id) || want, want, dt, 0.5)
        this.tops.set(u.id, top)
        drawTrace(g, v, s.trace.x + n.x, n.y + (n.h - s.trace.h) / 2, s.trace.w, s.trace.h, end, span, top, this.paint.accent, n.a * (u.quiet ? 0.4 : 0.9))
      }
    }
  }

  /** Light along a band: down from the server to the user, and a little up the other way. */
  private light(l: Line, s: Scene, y1: number, y2: number, color: string, a: number) {
    const { g } = this
    const span = s.x2 - s.x1
    const point = (t: number): [number, number] => {
      const m = 1 - t
      const c = 3 * m * m * t
      const d = 3 * m * t * t
      const e = t * t * t
      return [s.x1 + span * (c * 0.5 + d * 0.5 + e), y1 * (m * m * m + c) + y2 * (d + e)]
    }
    const total = l.up + l.down
    for (let i = 0; i < 4; i++) {
      const part = Math.min(1, l.n - i)
      if (part <= 0) break
      // every fourth goes up, or more when more goes up than down
      const up = l.up > l.down ? i !== 1 : i === 3 && l.up > total * 0.02
      const dir = up ? 1 : -1
      const at = (l.run + i * 0.27) % 1
      const tail = Math.min(0.16, 46 / Math.max(60, span))
      const r = Math.min(2, 0.9 + l.w * 0.1)
      const parts = 9
      let [x0, y0] = point(dir > 0 ? at : 1 - at)
      const edge = Math.min(1, at / 0.08, (1 - at) / 0.06) * part * a
      g.lineCap = 'butt'
      for (let j = 1; j <= parts; j++) {
        const p = at - (j / parts) * tail
        if (p < 0) break
        const [x, y] = point(dir > 0 ? p : 1 - p)
        const k = 1 - (j - 1) / parts
        g.beginPath()
        g.moveTo(x0, y0)
        g.lineTo(x, y)
        g.lineWidth = r * 2 * (0.3 + 0.7 * k)
        g.strokeStyle = `rgba(${color},${(edge * 0.75 * k * k).toFixed(3)})`
        g.stroke()
        if (j === 1) {
          g.beginPath()
          g.arc(x0, y0, r, 0, 7)
          g.fillStyle = `rgba(${color},${(edge * 0.9).toFixed(3)})`
          g.fill()
        }
        x0 = x
        y0 = y
      }
    }
  }
}
