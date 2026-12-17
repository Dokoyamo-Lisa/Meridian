// The Farewell Letter look's land (fwmap.ts draws it for the view it shows). By day the world is an old
// postal map, printed in Prussian blue on the page's paper - a faint graticule, the land washed and
// hatched, the coasts inked with a ripple of water round them. By night the picture of the world at
// night does the work until the map is zoomed past what it holds; then its lights are drawn again as
// sharp dots, as many as the zoom allows and as bright as the picture is there, and the coasts come
// up over them, faintly - so the night never blurs. It is the same world, cut and projected as
// the night's picture (fwroads.ts). The coasts come from the status page's own coastline file
// (Natural Earth, public domain); without it the graticule is drawn alone.
import { LON0, LON1, MAP_H, MAP_W, mapXY } from './fwroads'

// what the map shows: a point p of the map lands on the screen at o + p * K (in CSS pixels)
export interface Cam {
  K: number
  ox: number
  oy: number
}

interface Ring {
  path: Path2D
  box: [number, number, number, number] // x0, y0, x1, y1 in map units
}
let rings: Ring[] | null = null
let asked: Promise<void> | null = null

// each coastline a start and then steps, in hundredths of a degree; a ring that crosses the place where
// the map is cut is drawn once more a world to the side, and the frame keeps what shows
export function loadCoast() {
  asked ||= (async () => {
    try {
      const r = await fetch('/status/coast.json')
      if (!r.ok) return
      const d = (await r.json()) as { kind?: string; q: number; lines: number[][] }
      if (d.kind !== 'coast' || !Array.isArray(d.lines)) return
      const out: Ring[] = []
      for (const l of d.lines) {
        const pts: [number, number][] = []
        let x = 0
        let y = 0
        let prev = 0
        let shift = 0
        for (let i = 0; i + 1 < l.length; i += 2) {
          x += l[i]
          y += l[i + 1]
          let lon = x / d.q
          // the same ring carried on across 180°
          if (pts.length) {
            while (lon + shift - prev > 180) shift -= 360
            while (prev - (lon + shift) > 180) shift += 360
          }
          lon += shift
          prev = lon
          pts.push([y / d.q, lon])
        }
        if (pts.length < 3 || Math.max(...pts.map((p) => p[0])) < -56) continue
        const mean = pts.reduce((a, p) => a + p[1], 0) / pts.length
        const base = Math.floor((mean - LON0) / 360) * 360
        for (const off of [-360, 0, 360]) {
          const lo = pts.map((p) => p[1] - base + off)
          if (Math.max(...lo) < LON0 || Math.min(...lo) > LON1) continue
          const path = new Path2D()
          const box: Ring['box'] = [Infinity, Infinity, -Infinity, -Infinity]
          pts.forEach((p, i) => {
            const [px, py] = mapXY(p[0], lo[i])
            if (i) path.lineTo(px, py)
            else path.moveTo(px, py)
            box[0] = Math.min(box[0], px)
            box[1] = Math.min(box[1], py)
            box[2] = Math.max(box[2], px)
            box[3] = Math.max(box[3], py)
          })
          path.closePath()
          out.push({ path, box })
        }
      }
      rings = out
    } catch {
      /* the graticule alone */
    }
  })()
  return asked
}

// the night's picture as brightness, 0 to 255, two cells a map unit (night-map.webp is 2880 by 1228)
let lights: { w: number; h: number; v: Uint8Array } | null = null
let picture: HTMLImageElement | null = null
let lightsAsked: Promise<void> | null = null
export function loadLights() {
  lightsAsked ||= new Promise<void>((done) => {
    const img = new Image()
    img.decoding = 'async'
    img.onload = () => {
      picture = img
      try {
        const w = img.naturalWidth
        const h = img.naturalHeight
        const c = document.createElement('canvas')
        c.width = w
        c.height = h
        const x = c.getContext('2d', { willReadFrequently: true })
        if (x) {
          x.drawImage(img, 0, 0)
          const d = x.getImageData(0, 0, w, h).data
          const v = new Uint8Array(w * h)
          for (let i = 0, j = 0; j < v.length; i += 4, j++) v[j] = Math.max(d[i], d[i + 1], d[i + 2])
          lights = { w, h, v }
        }
      } catch {
        /* the picture alone */
      }
      done()
    }
    img.onerror = () => done()
    img.src = '/farewell/night-map.webp'
  })
  return lightsAsked
}
// how much the night's picture is drawn as dots at this scale (screen pixels a map unit): none while
// the picture is sharp, all of it once it would blur
export const dotsAt = (K: number) => (lights ? Math.min(1, Math.max(0, (K - 1.7) / 0.9)) : 0)

// the lights in view as dots: a grid in map units, finer the further in, so the dots stay where they
// are while the map moves; each as bright as the picture there (bilinear), in eight shades at most
function drawLights(ctx: CanvasRenderingContext2D, K: number, vx0: number, vy0: number, vx1: number, vy1: number, a: number) {
  if (!lights) return
  const L = lights
  const sx = L.w / MAP_W
  const sy = L.h / MAP_H
  const g = Math.pow(2, Math.round(Math.log2(5 / K))) // map units between dots: about 5 pixels
  const val = (x: number, y: number) => {
    const fx = Math.min(L.w - 1.001, Math.max(0, x * sx - 0.5))
    const fy = Math.min(L.h - 1.001, Math.max(0, y * sy - 0.5))
    const ix = fx | 0
    const iy = fy | 0
    const tx = fx - ix
    const ty = fy - iy
    const i = iy * L.w + ix
    const top = L.v[i] * (1 - tx) + L.v[i + 1] * tx
    const bot = L.v[i + L.w] * (1 - tx) + L.v[i + L.w + 1] * tx
    return (top * (1 - ty) + bot * ty) / 255
  }
  const shades = 8
  const paths = Array.from({ length: shades }, () => new Path2D())
  const glow = new Path2D()
  const r0 = g * 0.36
  const x0 = Math.max(0, Math.floor(vx0 / g) * g)
  const y0 = Math.max(0, Math.floor(vy0 / g) * g)
  const x1 = Math.min(MAP_W, vx1)
  const y1 = Math.min(MAP_H, vy1)
  for (let y = y0; y <= y1; y += g)
    for (let x = x0; x <= x1; x += g) {
      const v = val(x, y)
      if (v < 0.09) continue
      const n = Math.min(shades - 1, Math.floor(((v - 0.09) / 0.91) * shades))
      const r = r0 * (0.45 + 0.55 * Math.sqrt(v))
      paths[n].moveTo(x + r, y)
      paths[n].arc(x, y, r, 0, Math.PI * 2)
      if (v > 0.62) {
        glow.moveTo(x + r * 2.6, y)
        glow.arc(x, y, r * 2.6, 0, Math.PI * 2)
      }
    }
  ctx.fillStyle = `rgba(150, 190, 255, ${(0.06 * a).toFixed(3)})`
  ctx.fill(glow)
  for (let n = 0; n < shades; n++) {
    const f = (n + 0.5) / shades
    // dim lights blue, bright ones near white
    const rr = Math.round(52 + (236 - 52) * f)
    const gg = Math.round(86 + (243 - 86) * f)
    const bb = Math.round(160 + (255 - 160) * f)
    ctx.fillStyle = `rgba(${rr}, ${gg}, ${bb}, ${(a * (0.55 + 0.45 * f)).toFixed(3)})`
    ctx.fill(paths[n])
  }
}

// draws the land for a view on a canvas of W by H CSS pixels; zoom is how far in the view is
export function drawLand(ctx: CanvasRenderingContext2D, W: number, H: number, dpr: number, cam: Cam, day: boolean, zoom: number) {
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.clearRect(0, 0, ctx.canvas.width, ctx.canvas.height)
  const K = cam.K
  // by night the picture, then - as it is zoomed past what it holds - its lights as dots and the coasts
  const dots = day ? 0 : dotsAt(K)
  const nightA = day ? 0 : Math.max(dots, Math.min(1, Math.max(0, (zoom - 1.4) / 1.6)))
  ctx.setTransform(dpr * K, 0, 0, dpr * K, dpr * cam.ox, dpr * cam.oy)
  if (!day && picture && dots < 1) {
    ctx.globalAlpha = 0.92 * (1 - dots)
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(picture, 0, 0, MAP_W, MAP_H)
    ctx.globalAlpha = 1
  }
  if (!day && !nightA) return
  const px = (n: number) => n / K // a width in screen pixels, in map units
  // what is on the screen, in map units
  const vx0 = -cam.ox / K
  const vy0 = -cam.oy / K
  const vx1 = (W - cam.ox) / K
  const vy1 = (H - cam.oy) / K
  const seen = (r: Ring) => r.box[2] >= vx0 && r.box[0] <= vx1 && r.box[3] >= vy0 && r.box[1] <= vy1
  ctx.save()
  ctx.beginPath()
  ctx.rect(0, 0, MAP_W, MAP_H)
  ctx.clip()
  const shown = rings ? rings.filter(seen) : []

  if (!day) {
    if (dots) drawLights(ctx, K, vx0, vy0, vx1, vy1, dots)
    ctx.lineJoin = 'round'
    ctx.strokeStyle = `rgba(140, 180, 255, ${(0.08 * nightA).toFixed(3)})`
    ctx.lineWidth = px(5)
    for (const r of shown) ctx.stroke(r.path)
    ctx.strokeStyle = `rgba(169, 200, 255, ${(0.42 * nightA).toFixed(3)})`
    ctx.lineWidth = px(0.8)
    for (const r of shown) ctx.stroke(r.path)
    ctx.restore()
    return
  }

  // the graticule: every 20° of longitude, every 20° of latitude (every 10° once zoomed in), the
  // equator a little firmer
  const step = zoom >= 3 ? 10 : 20
  ctx.lineWidth = px(0.8)
  ctx.setLineDash([px(2), px(5)])
  for (let lon = Math.ceil(LON0 / step) * step; lon <= LON0 + 360; lon += step) {
    const [x] = mapXY(0, lon)
    if (x < vx0 || x > vx1) continue
    ctx.strokeStyle = 'rgba(23, 58, 120, .13)'
    ctx.beginPath()
    ctx.moveTo(x, 0)
    ctx.lineTo(x, MAP_H)
    ctx.stroke()
  }
  for (let lat = -40; lat <= 60; lat += step) {
    const [, y] = mapXY(lat, 0)
    ctx.strokeStyle = lat === 0 ? 'rgba(23, 58, 120, .26)' : 'rgba(23, 58, 120, .13)'
    ctx.beginPath()
    ctx.moveTo(0, y)
    ctx.lineTo(MAP_W, y)
    ctx.stroke()
  }
  ctx.setLineDash([])

  if (shown.length) {
    // the water round the coasts: the ink run out a little, twice
    ctx.lineJoin = 'round'
    for (const [w, a] of [
      [9, 0.035],
      [4.5, 0.06],
    ] as const) {
      ctx.strokeStyle = `rgba(23, 58, 120, ${a})`
      ctx.lineWidth = px(w)
      for (const r of shown) ctx.stroke(r.path)
    }
    // the land: a wash, and the engraver's hatching over it
    ctx.fillStyle = 'rgba(23, 58, 120, .07)'
    for (const r of shown) ctx.fill(r.path, 'evenodd')
    const tile = document.createElement('canvas')
    tile.width = tile.height = Math.round(5 * dpr)
    const tc = tile.getContext('2d')
    if (tc) {
      tc.strokeStyle = 'rgba(23, 58, 120, .28)'
      tc.lineWidth = 0.7 * dpr
      tc.beginPath()
      tc.moveTo(0, tile.height)
      tc.lineTo(tile.width, 0)
      tc.stroke()
      const pat = ctx.createPattern(tile, 'repeat')
      if (pat) {
        pat.setTransform(new DOMMatrix().scale(1 / (dpr * K)))
        ctx.fillStyle = pat
        for (const r of shown) ctx.fill(r.path, 'evenodd')
      }
    }
    // the coasts in ink
    ctx.strokeStyle = 'rgba(23, 58, 120, .62)'
    ctx.lineWidth = px(0.85)
    for (const r of shown) ctx.stroke(r.path)
  }
  ctx.restore()
}
