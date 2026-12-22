// The Farewell Letter look's map at night (farewell.ts). The panel is joined to every city with servers by
// the course a plane would fly - a great circle - drawn as a line of the metro map: in its server's own
// colour over a dark bed, thicker the busier it is, with a current of light always running along it
// from the panel, faster with more traffic. Over it, as in a long exposure, white headlights come in for
// what the city's servers send down and red taillights go away for what goes up, as many as their
// traffic now. A city whose servers are all away has a dark, dotted line.
// By day the same roads are post routes on a printed map (fwpost.ts), dashed in Prussian blue, and what
// travels them are letters: blue envelopes coming in for what comes down, envelopes sealed in crimson
// going out for what goes up.
//
// The world on the map (night-map.webp) is cut in the Atlantic: a road that crosses the cut leaves at
// one edge and comes back at the other, as on a flight map, instead of crossing the whole world.

export const MAP_W = 1440
export const MAP_H = 614
export type Pt = [number, number]

// the map's picture: the world cut at 14°W, from 68°N to 47°S, in Miller's projection
export const LON0 = -14
export const LON1 = 296
const miller = (la: number) => 1.25 * Math.log(Math.tan(Math.PI / 4 + 0.4 * ((la * Math.PI) / 180)))
const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))

// which part of the world a map shows, and how large it is in map units
export interface Frame {
  lon0: number
  lon1: number
  w: number
  h: number
  yt: number // Miller's projection at its top and at its foot
  yb: number
}
const NIGHT: Frame = { lon0: LON0, lon1: LON1, w: MAP_W, h: MAP_H, yt: miller(68), yb: miller(-47) }
// the whole world with nothing left out, Europe in the middle, cut in the Bering Strait (Silent Night)
const world = { yt: miller(77), yb: miller(-56) }
export const WORLD: Frame = { lon0: -169, lon1: 191, w: 1440, h: ((world.yt - world.yb) * 1440) / (2 * Math.PI), ...world }

// where a place falls; x beyond MAP_W is in the cut, where the map shows nothing
function project(lat: number, lon: number, f: Frame): Pt {
  return mapXY(lat, ((((lon - f.lon0) % 360) + 360) % 360) + f.lon0, f)
}
// a place by a longitude that is not wrapped round, for drawing the land (fwpost.ts)
export const mapXY = (lat: number, lon: number, f: Frame = NIGHT): Pt => [((lon - f.lon0) / (f.lon1 - f.lon0)) * f.w, ((f.yt - miller(clamp(lat, -85, 85))) / (f.yt - f.yb)) * f.h]

// a place on the map; one in the cut stands at the nearer edge
export function onMap(lat: number, lon: number, f: Frame = NIGHT): { at: Pt; edge: -1 | 0 | 1 } | null {
  const [x, y] = project(lat, lon, f)
  if (y < -40 || y > f.h + 40) return null
  if (x <= f.w) return { at: [x, y], edge: 0 }
  const edge = x - f.w < (360 / (f.lon1 - f.lon0)) * f.w - x ? 1 : -1
  return { at: [edge === 1 ? f.w - 14 : 14, y], edge }
}

// roads that go far north or south bend in before the map's faded edges instead of leaving it
function soft(y: number, h: number) {
  const top = 56
  const bottom = h - 46
  if (y < top) return top - 36 * (1 - Math.exp((y - top) / 36))
  if (y > bottom) return bottom + 30 * (1 - Math.exp((bottom - y) / 30))
  return y
}

const vec = (lat: number, lon: number): [number, number, number] => {
  const a = (lat * Math.PI) / 180
  const b = (lon * Math.PI) / 180
  return [Math.cos(a) * Math.cos(b), Math.cos(a) * Math.sin(b), Math.sin(a)]
}

// the great circle from a to b ([lat, lon]), as the pieces of it the map shows, in map units
export function course(a: [number, number], b: [number, number], fr: Frame = NIGHT): Pt[][] {
  const inside = (x: number) => x <= fr.w
  const va = vec(a[0], a[1])
  const vb = vec(b[0], b[1])
  const om = Math.acos(clamp(va[0] * vb[0] + va[1] * vb[1] + va[2] * vb[2], -1, 1))
  const n = Math.max(2, Math.ceil((om * 180) / Math.PI / 0.5))
  const pieces: Pt[][] = []
  let cur: Pt[] = []
  let prev: Pt | null = null
  for (let i = 0; i <= n; i++) {
    const f = i / n
    let lat = a[0]
    let lon = a[1]
    if (om > 1e-6) {
      const ka = Math.sin((1 - f) * om) / Math.sin(om)
      const kb = Math.sin(f * om) / Math.sin(om)
      const x = ka * va[0] + kb * vb[0]
      const y = ka * va[1] + kb * vb[1]
      const z = ka * va[2] + kb * vb[2]
      lat = (Math.asin(clamp(z, -1, 1)) * 180) / Math.PI
      lon = (Math.atan2(y, x) * 180) / Math.PI
    }
    const [x, y0] = project(lat, lon, fr)
    const q: Pt = [x, soft(y0, fr.h)]
    // over the line where a whole world is cut: out at one edge, in at the other
    if (cur.length && inside(x) && Math.abs(x - cur[cur.length - 1][0]) > fr.w / 2) {
      const out = cur[cur.length - 1][0] > fr.w / 2 ? fr.w : 0
      cur.push([out, q[1]])
      pieces.push(cur)
      cur = [[fr.w - out, q[1]]]
    }
    if (inside(x)) {
      // coming out of the cut: from the edge it comes from
      if (prev && !inside(prev[0]) && !cur.length) cur.push([q[0] < fr.w / 2 ? 0 : fr.w, q[1]])
      cur.push(q)
    } else if (cur.length) {
      // into the cut: to the edge it goes out by
      const l = cur[cur.length - 1]
      cur.push([l[0] < fr.w / 2 ? 0 : fr.w, l[1]])
      pieces.push(cur)
      cur = []
    }
    prev = q
  }
  if (cur.length > 1) pieces.push(cur)
  return pieces
}

export interface Road {
  key: string
  pieces: Pt[][] // from the panel to the city
  down: number // bytes per second the city's servers send down now
  up: number
  on: boolean
  colour?: string // the line's colour (#rrggbb), by night
}

// how busy a road is, 0 to 1: a kilobyte a second is a glimmer, a hundred megabytes a full road
const busy = (bps: number) => clamp(Math.log10(1 + bps / 1000) / 5, 0, 1)

interface Car {
  f: number // where it is, 0 at the panel, 1 at the city
  v: number // how much of the road it covers in a second
  a: number // how bright
}
interface Lane {
  dir: 1 | -1 // 1 going away from the panel (taillights), -1 coming in (headlights)
  lvl: number
  cars: Car[]
  // on screen
  pts: Pt[][]
  lens: number[][] // each point's distance from its piece's start
  total: number
  starts: number[] // each piece's start along the whole lane
}
interface Lit {
  road: Road
  mapLen: number
  phase?: number // how far the current has run, in screen pixels at this zoom
  lanes: [Lane, Lane] // down, up
}

const HEAD = '234, 242, 255' // headlights: what comes down
const TAIL = '255, 93, 115' // taillights: what goes up

export interface RoadMap {
  set(roads: Road[]): void
  // the view: a point p of the map is on the screen at o + p * K, on a box of W by H CSS pixels
  view(K: number, ox: number, oy: number, W: number, H: number): void
  stop(): void
}

export function roadMap(host: HTMLElement, canvas: HTMLCanvasElement, still: () => boolean, day = false): RoadMap {
  const ctx = canvas.getContext('2d')
  const lit = new Map<string, Lit>()
  let W = 0
  let H = 0
  let k = 1
  let ox = 0
  let oy = 0
  let raf = 0
  let then = 0
  let seen = true
  let gone = false

  const lane = (dir: 1 | -1): Lane => ({ dir, lvl: 0, cars: [], pts: [], lens: [], total: 0, starts: [] })
  const mapLen = (pieces: Pt[][]) => pieces.reduce((n, p) => n + p.slice(1).reduce((m, q, i) => m + Math.hypot(q[0] - p[i][0], q[1] - p[i][1]), 0), 0)

  // a lane on screen: the road's line moved aside, headlights on one side and taillights on the other
  function layout(l: Lit) {
    const off = day ? clamp(6 * k, 2.2, 7) : clamp(2.6 * k, 1.5, 3.4)
    l.lanes.forEach((ln, side) => {
      const o = side === 0 ? off : -off
      ln.pts = l.road.pieces.map((piece) => {
        const sc: Pt[] = piece.map((p) => [ox + p[0] * k, oy + p[1] * k])
        return sc.map((p, i) => {
          const a = sc[Math.max(0, i - 1)]
          const b = sc[Math.min(sc.length - 1, i + 1)]
          const d = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1
          return [p[0] - ((b[1] - a[1]) / d) * o, p[1] + ((b[0] - a[0]) / d) * o] as Pt
        })
      })
      ln.lens = ln.pts.map((p) => {
        const out = [0]
        for (let i = 1; i < p.length; i++) out.push(out[i - 1] + Math.hypot(p[i][0] - p[i - 1][0], p[i][1] - p[i - 1][1]))
        return out
      })
      ln.starts = []
      let at = 0
      for (const ls of ln.lens) {
        ln.starts.push(at)
        at += ls[ls.length - 1]
      }
      ln.total = at
    })
  }

  function view(K: number, x: number, y: number, w: number, hh: number) {
    if (w !== W || hh !== H) {
      W = w
      H = hh
      const dpr = Math.min(2, window.devicePixelRatio || 1)
      canvas.width = Math.round(W * dpr)
      canvas.height = Math.round(H * dpr)
      ctx?.setTransform(dpr, 0, 0, dpr, 0, 0)
    }
    k = K
    ox = x
    oy = y
    for (const l of lit.values()) layout(l)
    draw()
  }

  // cars a lane has at any moment, as many as it would have had running all along
  const rate = (ln: Lane, on: boolean) => (!on ? 0 : day ? 0.05 + 1.1 * ln.lvl : 0.08 + 0.9 * ln.lvl)
  const pace = day ? 34 : 75 // map units a second, about
  const speed = (len: number) => ((day ? 28 : 60) + Math.random() * (day ? 14 : 30)) / Math.max(len, 1)
  const car = (len: number, f: number): Car => ({ f, v: speed(len), a: 0.45 + Math.random() * 0.5 })
  function fill(l: Lit) {
    for (const ln of l.lanes) {
      const n = Math.min(60, Math.round((rate(ln, l.road.on) * l.mapLen) / pace))
      ln.cars = Array.from({ length: n }, () => car(l.mapLen, Math.random()))
    }
  }

  // where along a piece a distance falls
  function at(ln: Lane, d: number): { pi: number; i: number; p: Pt } | null {
    let pi = ln.starts.length - 1
    while (pi > 0 && ln.starts[pi] > d) pi--
    const ls = ln.lens[pi]
    const pts = ln.pts[pi]
    if (!ls || !pts) return null
    const x = d - ln.starts[pi]
    let i = 1
    while (i < ls.length - 1 && ls[i] < x) i++
    const seg = ls[i] - ls[i - 1] || 1
    const f = clamp((x - ls[i - 1]) / seg, 0, 1)
    return { pi, i, p: [pts[i - 1][0] + (pts[i][0] - pts[i - 1][0]) * f, pts[i - 1][1] + (pts[i][1] - pts[i - 1][1]) * f] }
  }

  function streak(ln: Lane, c: Car, rgb: string, lw: number) {
    if (!ctx) return
    const head = c.f * ln.total
    const len = clamp(c.v * ln.total * 0.6, 6, 140)
    const tail = head - ln.dir * len
    const h = at(ln, head)
    if (!h) return
    // the trail stays on the head's piece: it never draws across the cut
    const base = ln.starts[h.pi]
    const end = base + ln.lens[h.pi][ln.lens[h.pi].length - 1]
    const t = at(ln, clamp(tail, base, end))
    if (!t || t.pi !== h.pi) return
    const pts = ln.pts[h.pi]
    const g = ctx.createLinearGradient(t.p[0], t.p[1], h.p[0], h.p[1])
    g.addColorStop(0, `rgba(${rgb}, 0)`)
    const a = day ? c.a : c.a * 0.55 // by night soft, under the pulse
    g.addColorStop(1, `rgba(${rgb}, ${a.toFixed(3)})`)
    ctx.strokeStyle = g
    ctx.lineWidth = lw
    ctx.beginPath()
    ctx.moveTo(t.p[0], t.p[1])
    if (ln.dir === 1) for (let i = t.i; i < h.i; i++) ctx.lineTo(pts[i][0], pts[i][1])
    else for (let i = t.i - 1; i >= h.i; i--) ctx.lineTo(pts[i][0], pts[i][1])
    ctx.lineTo(h.p[0], h.p[1])
    ctx.stroke()
    if (!day) return
    ctx.fillStyle = `rgba(${rgb}, ${Math.min(1, c.a + 0.2)})`
    ctx.beginPath()
    ctx.arc(h.p[0], h.p[1], lw * 0.9, 0, Math.PI * 2)
    ctx.fill()
  }

  // a letter where a car is, turned along the road and never upside down
  function letter(ln: Lane, c: Car, sealed: boolean, w: number) {
    if (!ctx) return
    const h = at(ln, c.f * ln.total)
    if (!h) return
    const pts = ln.pts[h.pi]
    const a = pts[h.i - 1]
    const b = pts[h.i]
    let ang = Math.atan2(b[1] - a[1], b[0] - a[0])
    if (ang > Math.PI / 2) ang -= Math.PI
    else if (ang < -Math.PI / 2) ang += Math.PI
    const hh = w * 0.64
    ctx.save()
    ctx.translate(h.p[0], h.p[1])
    ctx.rotate(ang)
    ctx.shadowColor = 'rgba(10, 24, 52, .22)'
    ctx.shadowBlur = 3
    ctx.shadowOffsetY = 1
    ctx.fillStyle = sealed ? '#fbf9f4' : '#173a78'
    ctx.fillRect(-w / 2, -hh / 2, w, hh)
    ctx.shadowColor = 'transparent'
    ctx.strokeStyle = sealed ? '#173a78' : 'rgba(244, 241, 234, .85)'
    ctx.lineWidth = Math.max(0.7, w / 14)
    ctx.strokeRect(-w / 2, -hh / 2, w, hh)
    ctx.beginPath()
    ctx.moveTo(-w / 2, -hh / 2)
    ctx.lineTo(0, hh * 0.08)
    ctx.lineTo(w / 2, -hh / 2)
    ctx.stroke()
    if (sealed) {
      ctx.fillStyle = '#b0263f'
      ctx.beginPath()
      ctx.arc(0, hh * 0.08, Math.max(1.4, hh * 0.2), 0, Math.PI * 2)
      ctx.fill()
    }
    ctx.restore()
  }

  function drawDay() {
    if (!ctx) return
    ctx.clearRect(0, 0, W, H)
    const w = clamp(12 * k, 5, 13)
    for (const l of lit.values()) {
      const glow = (l.lanes[0].lvl + l.lanes[1].lvl) / 2
      for (const piece of l.road.pieces) {
        ctx.beginPath()
        piece.forEach((p, i) => (i ? ctx.lineTo(ox + p[0] * k, oy + p[1] * k) : ctx.moveTo(ox + p[0] * k, oy + p[1] * k)))
        if (l.road.on) {
          ctx.setLineDash([])
          ctx.strokeStyle = `rgba(23, 58, 120, ${(0.04 + 0.06 * glow).toFixed(3)})`
          ctx.lineWidth = clamp(7 * k, 3, 8)
          ctx.stroke()
          ctx.setLineDash([clamp(7 * k, 3, 7), clamp(5 * k, 2.5, 5)])
          ctx.strokeStyle = `rgba(23, 58, 120, ${(0.5 + 0.3 * glow).toFixed(3)})`
          ctx.lineWidth = clamp(1.4 * k, 0.8, 1.5)
          ctx.stroke()
        } else {
          ctx.setLineDash([1, clamp(5 * k, 3, 5)])
          ctx.lineCap = 'round'
          ctx.strokeStyle = 'rgba(86, 98, 124, .55)'
          ctx.lineWidth = clamp(1.6 * k, 1, 1.8)
          ctx.stroke()
          ctx.lineCap = 'butt'
        }
        ctx.setLineDash([])
      }
      for (const c of l.lanes[0].cars) letter(l.lanes[0], c, false, w)
      for (const c of l.lanes[1].cars) letter(l.lanes[1], c, true, w)
    }
  }

  // a line's colour as "r, g, b"
  const rgbOf = (hex: string | undefined) => {
    const m = /^#([0-9a-f]{6})$/i.exec(hex || '')
    if (!m) return '169, 200, 255'
    const n = parseInt(m[1], 16)
    return `${n >> 16}, ${(n >> 8) & 255}, ${n & 255}`
  }
  function trace(piece: Pt[]) {
    if (!ctx) return
    ctx.beginPath()
    piece.forEach((p, i) => (i ? ctx.lineTo(ox + p[0] * k, oy + p[1] * k) : ctx.moveTo(ox + p[0] * k, oy + p[1] * k)))
  }

  const DASH = 22 // the current's pulses
  const GAP = 5 // and the gaps between them, so many times as long
  function draw() {
    if (day) return drawDay()
    if (!ctx) return
    ctx.clearRect(0, 0, W, H)
    const zs = clamp(Math.sqrt(k), 0.8, 2.2) // lines grow a little as the map is zoomed
    const lw = clamp(1.2 * k, 0.8, 1.8)
    ctx.lineCap = 'round'
    ctx.lineJoin = 'round'
    // the beds first, so no line is drawn under another's bed
    ctx.globalCompositeOperation = 'source-over'
    for (const l of lit.values()) {
      const glow = Math.max(l.lanes[0].lvl, l.lanes[1].lvl)
      ctx.strokeStyle = 'rgba(3, 5, 10, .7)'
      ctx.lineWidth = (l.road.on ? 1.3 + 1.2 * glow : 1.6) * zs + 3
      for (const piece of l.road.pieces) {
        trace(piece)
        ctx.stroke()
      }
    }
    for (const l of lit.values()) {
      const glow = Math.max(l.lanes[0].lvl, l.lanes[1].lvl)
      const rgb = rgbOf(l.road.colour)
      for (const piece of l.road.pieces) {
        trace(piece)
        if (l.road.on) {
          // the line, in its colour; then its current, running from the panel
          ctx.setLineDash([])
          ctx.strokeStyle = `rgba(${rgb}, ${(0.32 + 0.25 * glow).toFixed(3)})`
          ctx.lineWidth = (1.3 + 1.2 * glow) * zs
          ctx.stroke()
          // one thin pulse at a time, soft
          ctx.setLineDash([DASH * zs, DASH * GAP * zs])
          ctx.lineDashOffset = -(l.phase || 0) * zs
          ctx.strokeStyle = `rgba(235, 242, 255, ${(0.72 + 0.2 * glow).toFixed(3)})`
          ctx.lineWidth = Math.max(1.2, (1.3 + 0.6 * glow) * zs)
          ctx.stroke()
          ctx.setLineDash([])
        } else {
          ctx.setLineDash([0.1, 7 * zs])
          ctx.strokeStyle = 'rgba(128, 142, 172, .5)'
          ctx.lineWidth = 2 * zs
          ctx.stroke()
          ctx.setLineDash([])
        }
      }
    }
    ctx.globalCompositeOperation = 'lighter'
    for (const l of lit.values()) {
      for (const c of l.lanes[0].cars) streak(l.lanes[0], c, HEAD, lw)
      for (const c of l.lanes[1].cars) streak(l.lanes[1], c, TAIL, lw)
    }
    ctx.globalCompositeOperation = 'source-over'
    ctx.lineCap = 'butt'
  }

  function frame(tm: number) {
    raf = 0
    if (gone) return
    const dt = then ? Math.min(0.1, (tm - then) / 1000) : 0
    then = tm
    for (const l of lit.values()) {
      // the current runs faster the busier the line is
      l.phase = ((l.phase || 0) + dt * (44 + 120 * Math.max(l.lanes[0].lvl, l.lanes[1].lvl))) % (DASH * (1 + GAP))
      for (const ln of l.lanes) {
        for (const c of ln.cars) c.f += ln.dir * c.v * dt
        ln.cars = ln.cars.filter((c) => (day ? c.f >= 0 && c.f <= 1 : c.f >= -0.15 && c.f <= 1.15))
        if (ln.cars.length < 60 && Math.random() < rate(ln, l.road.on) * dt) ln.cars.push(car(l.mapLen, ln.dir === 1 ? 0 : 1))
      }
    }
    draw()
    // the next frame goes on from this one's time (run() starts over, from no time passed)
    if (running()) raf = requestAnimationFrame(frame)
  }
  const running = () => !gone && !still() && seen && !document.hidden && lit.size > 0
  function run() {
    if (raf || !running()) return
    then = 0
    raf = requestAnimationFrame(frame)
  }

  const io = new IntersectionObserver((es) => {
    seen = es.some((e) => e.isIntersecting)
    run()
  })
  io.observe(host)
  const vis = () => run()
  document.addEventListener('visibilitychange', vis)

  return {
    set(roads) {
      const keep = new Set(roads.map((r) => r.key))
      for (const key of lit.keys()) if (!keep.has(key)) lit.delete(key)
      for (const r of roads) {
        let l = lit.get(r.key)
        const moved = !l || JSON.stringify(l.road.pieces) !== JSON.stringify(r.pieces)
        const woke = !!l && !l.road.on && r.on
        if (!l) {
          l = { road: r, mapLen: mapLen(r.pieces), lanes: [lane(-1), lane(1)] }
          lit.set(r.key, l)
        }
        l.road = r
        l.lanes[0].lvl = busy(r.down)
        l.lanes[1].lvl = busy(r.up)
        if (moved) {
          l.mapLen = mapLen(r.pieces)
          layout(l)
        }
        if (moved || woke || still()) fill(l)
        if (!r.on) for (const ln of l.lanes) ln.cars = []
      }
      draw()
      run()
    },
    view,
    stop() {
      gone = true
      cancelAnimationFrame(raf)
      io.disconnect()
      document.removeEventListener('visibilitychange', vis)
    },
  }
}
