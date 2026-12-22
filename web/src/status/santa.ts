// Santa's round, on the Silent Night look's map (silent.ts; the map itself is fwmap.ts). A thread of
// gold runs from the panel to every place with servers, with lights going along it, as many and as fast
// as its traffic. Over them one sleigh goes round the places, one after another by the way a
// plane would fly, leaving gold dust behind; where it arrives the dust bursts. Everything is drawn on
// one canvas, only while it is in sight; with reduced motion it stands still.
import { course, type Pt, type Road, type RoadMap, WORLD } from './fwroads'

const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))
const busy = (bps: number) => clamp(Math.log10(1 + bps / 1000) / 5, 0, 1)

interface Line {
  pts: Pt[]
  len: number[] // how far along each point is, in map units
  total: number
}
const measure = (pts: Pt[]): Line => {
  const len = [0]
  for (let i = 1; i < pts.length; i++) len.push(len[i - 1] + Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]))
  return { pts, len, total: len[len.length - 1] || 0 }
}
// the point at a distance along a line, and which way the line goes there
function along(l: Line, d: number): { p: Pt; dir: Pt } {
  let lo = 0
  let hi = l.len.length - 1
  while (hi - lo > 1) {
    const m = (lo + hi) >> 1
    if (l.len[m] <= d) lo = m
    else hi = m
  }
  const a = l.pts[lo]
  const b = l.pts[hi] || a
  const s = l.len[hi] - l.len[lo] || 1
  const f = clamp((d - l.len[lo]) / s, 0, 1)
  return { p: [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f], dir: [(b[0] - a[0]) / s, (b[1] - a[1]) / s] }
}

let sleigh: HTMLImageElement | null = null

export function santaRoads(host: HTMLElement, canvas: HTMLCanvasElement, still: () => boolean, day = false): RoadMap {
  const ctx = canvas.getContext('2d')
  if (!sleigh) {
    sleigh = new Image()
    sleigh.src = '/silent/sleigh.webp'
  }
  const img = sleigh
  let W = 0
  let H = 0
  let k = 1
  let ox = 0
  let oy = 0
  let raf = 0
  let then = 0
  let seen = true
  let gone = false
  let roads: { lines: Line[]; total: number; road: Road }[] = []
  let key = ''
  let legs: Line[] = [] // the round, piece by piece: a way that leaves the map at one edge comes back at the other
  let ends: boolean[] = [] // whether a piece ends at a place
  let leg = 0
  let done = 0
  let clock = 0
  let tilt = 0
  let face = 1
  const dust: { x: number; y: number; vx: number; vy: number; born: number; life: number; r: number }[] = []

  // the round: the places from west to east, and back to the first
  function plan() {
    const k2 = roads.map((r) => r.road.key).sort().join(';')
    if (k2 === key) return
    key = k2
    legs = []
    ends = []
    leg = done = 0
    dust.length = 0
    const at = roads.map((r) => r.road.key.split(',').map(Number) as [number, number]).sort((a, b) => ((a[1] - WORLD.lon0 + 360) % 360) - ((b[1] - WORLD.lon0 + 360) % 360))
    if (at.length < 2) {
      // one place: out from the panel to it, again and again
      for (const r of roads) r.lines.forEach((l, i) => legs.push(l) && ends.push(i === r.lines.length - 1))
      return
    }
    at.forEach((a, i) => {
      const ps = course(a, at[(i + 1) % at.length], WORLD).map(measure).filter((l) => l.total > 1)
      ps.forEach((l, j) => legs.push(l) && ends.push(j === ps.length - 1))
    })
  }

  const X = (p: Pt) => ox + p[0] * k
  const Y = (p: Pt) => oy + p[1] * k

  function draw() {
    if (!ctx || !W) return
    ctx.clearRect(0, 0, W, H)
    ctx.lineCap = 'round'
    for (const r of roads) {
      // a thread of gold; a broken one to a place whose servers are all away
      const trace = () => {
        for (const l of r.lines) {
          ctx.beginPath()
          l.pts.forEach((p, i) => (i ? ctx.lineTo(X(p), Y(p)) : ctx.moveTo(X(p), Y(p))))
          ctx.stroke()
        }
      }
      if (r.road.on) {
        ctx.lineWidth = 4
        ctx.strokeStyle = day ? 'rgba(255, 255, 255, .5)' : 'rgba(255, 205, 135, .1)'
        trace()
      }
      ctx.setLineDash(r.road.on ? [] : [2, 6])
      ctx.lineWidth = 1.1
      ctx.strokeStyle = !r.road.on ? (day ? 'rgba(90, 110, 150, .55)' : 'rgba(150, 170, 215, .4)') : day ? 'rgba(176, 116, 34, .62)' : 'rgba(255, 217, 160, .5)'
      trace()
      ctx.setLineDash([])
      if (!r.road.on || !r.total || still()) continue
      const lvl = busy(r.road.down + r.road.up)
      const n = 1 + Math.round(lvl * 2)
      const tail = (26 + 40 * lvl) / k
      for (let j = 0; j < n; j++) {
        let d = ((clock * (0.05 + 0.11 * lvl) + j / n) % 1) * r.total
        const l = r.lines.find((x) => (d <= x.total ? true : ((d -= x.total), false))) || r.lines[0]
        // a light with its tail, fading behind it
        for (let i = 12; i >= 0; i--) {
          const at = d - (tail * i) / 12
          if (at < 0) continue
          const { p } = along(l, at)
          const a = (1 - i / 13) ** 2
          ctx.fillStyle = day ? `rgba(205, 124, 28, ${(a * 0.9).toFixed(3)})` : `rgba(255, 236, 205, ${a.toFixed(3)})`
          ctx.beginPath()
          ctx.arc(X(p), Y(p), 0.6 + 1.1 * a, 0, 7)
          ctx.fill()
        }
        const { p } = along(l, d)
        ctx.fillStyle = day ? 'rgba(224, 140, 40, .2)' : 'rgba(255, 214, 150, .24)'
        ctx.beginPath()
        ctx.arc(X(p), Y(p), 5, 0, 7)
        ctx.fill()
      }
    }
    for (const d of dust) {
      const f = (clock - d.born) / d.life
      if (f >= 1) continue
      const x = ox + d.x * k + d.vx * (clock - d.born)
      const y = oy + d.y * k + d.vy * (clock - d.born) + 9 * (clock - d.born) ** 2
      ctx.fillStyle = `rgba(${day ? '222, 146, 46' : '255, 221, 160'}, ${((1 - f) * 0.9).toFixed(2)})`
      ctx.beginPath()
      ctx.arc(x, y, d.r * (1 - f * 0.5), 0, 7)
      ctx.fill()
    }
    const l = legs[leg]
    if (!l || !img.complete || !img.naturalWidth) return
    const { p } = along(l, done)
    const w = clamp(W * 0.1, 84, 136)
    const h = (w * img.naturalHeight) / img.naturalWidth
    // out of one edge and in at the other: it fades there
    const edge = Math.min(done, l.total - done) * k
    ctx.save()
    ctx.globalAlpha = (leg > 0 && ends[leg - 1] && ends[leg]) || legs.length === 1 ? 1 : clamp(edge / 40, 0.15, 1)
    ctx.translate(X(p), Y(p) - 40 + (still() ? 0 : Math.sin(clock * 2.1) * 2.5))
    ctx.scale(face, 1)
    ctx.rotate(tilt * face)
    if (!day) {
      const g = ctx.createRadialGradient(0, 0, 4, 0, 0, w * 0.6)
      g.addColorStop(0, 'rgba(255, 214, 150, .26)')
      g.addColorStop(1, 'rgba(255, 214, 150, 0)')
      ctx.fillStyle = g
      ctx.fillRect(-w, -w, w * 2, w * 2)
    }
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(img, -w / 2, -h / 2, w, h)
    ctx.restore()
  }

  function puff(p: Pt, n: number, wide: number, life: number) {
    for (let i = 0; i < n && dust.length < 160; i++) {
      const a = Math.random() * 6.283
      dust.push({ x: p[0], y: p[1], vx: Math.cos(a) * wide * Math.random(), vy: Math.sin(a) * wide * Math.random() - wide * 0.25, born: clock, life: life * (0.6 + Math.random() * 0.6), r: 0.7 + Math.random() * 1.3 })
    }
  }

  let owed = 0
  function frame(tm: number) {
    raf = 0
    if (gone) return
    const dt = then ? Math.min(0.05, (tm - then) / 1000) : 0
    then = tm
    clock += dt
    const l = legs[leg]
    if (l) {
      // easing out of a place and into the next
      const near = Math.min(done, l.total - done) * k
      done += ((26 + 52 * clamp(near / 90, 0, 1)) * dt) / k
      const { p, dir } = along(l, Math.min(done, l.total))
      if (Math.abs(dir[0]) > 0.12) face = dir[0] < 0 ? -1 : 1
      const want = clamp(Math.atan2(dir[1], Math.abs(dir[0])), -0.42, 0.42) * face
      tilt += (want - tilt) * Math.min(1, dt * 2.5)
      owed += dt * 24
      const w = clamp(W * 0.1, 84, 136)
      while (owed > 1) {
        owed--
        puff([p[0] - ((face * w * 0.46) / k), p[1] - (30 - Math.random() * 8) / k], 1, 10, 1.7)
      }
      if (done >= l.total) {
        if (ends[leg]) puff(l.pts[l.pts.length - 1], 26, 46, 1.3)
        leg = (leg + 1) % legs.length
        done = 0
      }
    }
    for (let i = dust.length - 1; i >= 0; i--) if (clock - dust[i].born > dust[i].life) dust.splice(i, 1)
    draw()
    run()
  }
  function run() {
    if (gone || raf || !seen) return
    if (still()) {
      then = 0
      if (legs[leg] && !done) done = legs[leg].total * 0.5
      draw()
      return
    }
    raf = requestAnimationFrame(frame)
  }
  const io = new IntersectionObserver((es) => {
    seen = es[es.length - 1].isIntersecting
    if (!seen) {
      cancelAnimationFrame(raf)
      raf = 0
      then = 0
    } else run()
  })
  io.observe(host)
  img.addEventListener('load', run)

  return {
    set(list) {
      roads = list.map((road) => {
        const lines = road.pieces.map(measure)
        return { road, lines, total: lines.reduce((a, l) => a + l.total, 0) }
      })
      plan()
      run()
    },
    view(K, x, y, w, h) {
      k = K
      ox = x
      oy = y
      const dpr = Math.min(2, window.devicePixelRatio || 1)
      if (w !== W || h !== H || canvas.width !== Math.round(w * dpr)) {
        W = w
        H = h
        canvas.width = Math.round(w * dpr)
        canvas.height = Math.round(h * dpr)
      }
      ctx?.setTransform(dpr, 0, 0, dpr, 0, 0)
      draw()
      run()
    },
    stop() {
      gone = true
      cancelAnimationFrame(raf)
      io.disconnect()
      img.removeEventListener('load', run)
    },
  }
}
