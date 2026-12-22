// The Farewell Letter look's map of the servers (farewell.ts), for both faces: the land (fwpost.ts, and
// the night's picture), a road from the panel to each city with what travels it (fwroads.ts), and over
// them a card for each city - or, once the map is close enough, for each of its servers.
//
// It works in levels, as the Stranding look's map does. Servers close together on the screen - one
// city's, or nearby cities' at this zoom - share one round marker: how many, and how many are online.
// Clicked, nearby cities' marker zooms in until they stand apart; one place's marker (or cities that
// cannot be told apart) zooms there and opens its list - each server with its place and its speeds now.
// A server alone has its own card. A card or a row of a list opens the server's details beside the
// map. Escape closes the details, then the list, then goes back to the whole map. It can also be moved
// freely: dragged, zoomed with its
// buttons, a double click, a pinch, or Ctrl or ⌘ and the wheel (the wheel alone keeps scrolling the
// page), and with + − 0 and the arrows while it has the focus.
//
// By day the cards are postcards and the details an open letter; by night they are lit signs in each
// server's line colour. It shows nothing the page itself may not: the payload is already what the
// visitor may see, and like the rest of this look it leaves addresses out.
import { t, tCount } from '../i18n.ts'
import { clear, h, s, setText } from './dom'
import { availText, bytes, dur, isoLong, localTime, now, nowDate, placeOf, rate, regionName } from './fmt'
import { type Cam, drawLand, type drawSnow, loadCoast, loadLights } from './fwpost'
import { course, type Frame, MAP_H as NIGHT_H, MAP_W as NIGHT_W, onMap, type Pt, type Road, roadMap } from './fwroads'
import type { StatusPayload, StatusServer } from './types'

// what the map was showing, to show again when the page is laid out anew (the face turned)
export interface MapKeep {
  z: number
  cx: number
  cy: number
  moved: boolean
  openId: number | null
  list: number[] | null
}

// another look's map on this engine: its land, its roads, and its own words (silent.ts, santa.ts)
export interface MapSkin {
  frame: Frame // the part of the world it shows
  land: typeof drawSnow
  roads: typeof roadMap
  sheet: true // the details lie along the bottom, not beside the map; and a server's mark stands on its
  // very place, its words on the side where they are clear of everything else
}

export interface MapParts {
  day: boolean
  skin?: MapSkin
  more?: { label: string; go: (id: number) => void } // the details' button; by default the full history
  keep?: MapKeep | null
  still: () => boolean
  number: (sv: StatusServer) => number // its place in the page's list, from 1
  colour: (sv: StatusServer) => string // its line by night
  track: (sv: StatusServer) => HTMLElement // its 30 days, as the list below the map draws them
}

export interface FwMap {
  el: HTMLElement
  // takes the page's data; says how many servers have no place on the map
  update(p: StatusPayload): number
  open(id: number, from: HTMLElement): void
  keep(): MapKeep
  stop(): void
}

interface City {
  key: string
  list: StatusServer[]
  at: Pt
  edge: -1 | 0 | 1
}

// servers that share one marker at this zoom
interface Group {
  key: string
  cities: City[]
  at: Pt
  n: number
}

// what the map shows: a group's marker, or a server's card
interface Item {
  key: string
  group: Group
  city: City
  sv: StatusServer | null
}

interface Dos {
  root: HTMLElement
  state: HTMLElement
  index: HTMLElement
  name: HTMLElement
  place: HTMLElement
  down: HTMLElement
  up: HTMLElement
  a24: HTMLElement
  a30: HTMLElement
  load: HTMLElement
  sys: HTMLElement
  bw: HTMLElement
  days: HTMLElement
  paid: HTMLElement
}

const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))
const sum = (xs: number[]) => xs.reduce((a, x) => a + x, 0)
const ZMAX = 9
const GAP = 58 // places closer than this on the screen share one marker
// how busy a city is, 0 to 1 (as its road: fwroads.ts)
const busy = (bps: number) => clamp(Math.log10(1 + bps / 1000) / 5, 0, 1)
const ease = (f: number) => (f < 0.5 ? 4 * f * f * f : 1 - Math.pow(-2 * f + 2, 3) / 2)

export function fwMap(parts: MapParts): FwMap {
  const { day, skin } = parts
  const MAP_W = skin?.frame.w || NIGHT_W
  const MAP_H = skin?.frame.h || NIGHT_H
  const more = parts.more || { label: t('Full history'), go: (id: number) => (location.hash = `#/s/${id}`) }
  // numbers as the night's boards write them: 03
  const no = (n: number) => (day ? String(n) : String(n).padStart(2, '0'))

  // ---------------------------------------------------------------- the pieces
  const land = h('canvas.fw-land', { 'aria-hidden': 'true' }) as HTMLCanvasElement
  const lit = h('canvas.fw-lit', { 'aria-hidden': 'true' }) as HTMLCanvasElement
  const art = h('div.fw-map-art', land, lit)
  const leads = s('svg', { class: 'fw-leads', 'aria-hidden': 'true' }) as SVGSVGElement
  const layer = h('div.fw-cards')
  const hint = h('p.fw-map-hint', { 'aria-hidden': 'true' }, t('Hold Ctrl or ⌘ and scroll to zoom'))
  const zbtn = (cls: string, label: string, glyph: string, on: () => void) => {
    const b = h(`button.${cls}`, { type: 'button', title: label, 'aria-label': label }, glyph) as HTMLButtonElement
    b.addEventListener('click', (e) => {
      e.stopPropagation()
      on()
    })
    return b
  }
  const zIn = zbtn('fw-z-in', t('Zoom in'), '+', () => zoomBy(1.8))
  const zOut = zbtn('fw-z-out', t('Zoom out'), '−', () => zoomBy(1 / 1.8))
  const zHome = zbtn('fw-z-home', t('Back to the whole map'), '', () => goHome())
  // cities beyond either side, and a way to them
  const moreL = zbtn('fw-more.fw-more-l', '', '', () => toward(-1))
  const moreR = zbtn('fw-more.fw-more-r', '', '', () => toward(1))
  zHome.append(s('svg', { viewBox: '0 0 16 16', 'aria-hidden': 'true' }, s('path', { d: 'M2 6V2h4M10 2h4v4M14 10v4h-4M6 14H2v-4' })))
  const zoomBar = h('div.fw-zoom', zIn, zOut, zHome)
  // where the zoom buttons stand, for the cards to keep clear of (measured when the map is)
  let ctl: [number, number, number, number] = [0, 0, 0, 0]
  const el = h(
    'div.fw-map',
    { tabindex: '0', role: 'region', 'aria-label': t('Map of the servers. Drag to move; zoom with the buttons, a pinch, or Ctrl or ⌘ and scroll.') },
    art,
    leads,
    layer,
    zoomBar,
    moreL,
    moreR,
    hint,
  )
  const lctx = land.getContext('2d')
  const snap = document.createElement('canvas')
  const sctx = snap.getContext('2d')
  let snapCam: Cam | null = null
  const roads = (skin?.roads || roadMap)(el, lit, parts.still, day)
  const paintLand = skin?.land || drawLand

  // ---------------------------------------------------------------- what it shows
  let servers: StatusServer[] = []
  let cities: City[] = []
  let hub: Pt | null = null
  let hubName = ''
  let openId: number | null = null
  let openFrom: HTMLElement | null = null
  let dos: Dos | null = null
  // the list a marker opened: its servers and the place it stands for
  let list: { ids: number[]; at: Pt } | null = null
  let listEl: HTMLElement | null = null
  let listSize: [number, number] = [0, 0]
  const pins = new Map<string, HTMLElement>()
  const hubEl = h(
    'span.fw-hubmark',
    { 'aria-hidden': 'true' },
    s(
      'svg',
      { viewBox: '-12 -12 24 24' },
      s('circle', { class: 'fw-hub-ping', r: 11 }),
      s('circle', { class: 'fw-hub-dot', r: day ? 8.5 : 5 }),
      day ? s('circle', { class: 'fw-hub-in', r: 5.8 }) : null,
      day ? s('path', { class: 'fw-hub-h', d: 'M0 2.6c-3.6-2.6-2-5.4 0-3.6c2-1.8 3.6 1 0 3.6z' }) : null,
    ),
    h('small'),
  )
  layer.append(hubEl)

  // ---------------------------------------------------------------- the view
  // the map is W by H; at zoom 1 the world covers it (k0 pixels a map unit); it can zoom out until the
  // world's width fits (zMin), and in up to ZMAX; (cx, cy) is the map's point at the middle
  let W = 0
  let H = 0
  let k0 = 1
  let zMin = 1
  let z = 1
  let cx = MAP_W / 2
  let cy = MAP_H / 2
  let moved = false // the visitor has moved it: it no longer goes home by itself
  let homed = false
  // the view it had before the page was laid out anew: taken as it is, not sent home
  let restore = parts.keep || null
  if (restore) {
    z = restore.z
    cx = restore.cx
    cy = restore.cy
    moved = restore.moved
    homed = restore.moved
  }
  let sig = '' // the markers and cards on the map now
  const cam = (): Cam => {
    const K = k0 * z
    return { K, ox: W / 2 - cx * K, oy: H / 2 - cy * K }
  }
  const canPan = () => W / (k0 * z) < MAP_W - 0.5 || H / (k0 * z) < MAP_H - 0.5
  function clampView() {
    z = clamp(z, zMin, ZMAX)
    const K = k0 * z
    const hw = W / (2 * K)
    const hh = H / (2 * K)
    cx = hw * 2 >= MAP_W ? MAP_W / 2 : clamp(cx, hw, MAP_W - hw)
    cy = hh * 2 >= MAP_H ? MAP_H / 2 : clamp(cy, hh, MAP_H - hh)
  }
  // home: every city and the panel in sight, as close as they allow
  function homeView(): [number, number, number] {
    const pts = cities.map((c) => c.at)
    if (hub) pts.push(hub)
    if (!pts.length || !W) return [1, MAP_W / 2, MAP_H / 2]
    const xs = pts.map((p) => p[0])
    const ys = pts.map((p) => p[1])
    const x0 = Math.min(...xs) - 90
    const x1 = Math.max(...xs) + 220 // the cards stand to the right
    const y0 = Math.min(...ys) - 60
    const y1 = Math.max(...ys) + 60
    // a narrow window keeps the world as tall as the map, centred where the cities are, and is moved
    // sideways to see the rest
    if (W < 620) return [1, sum(xs) / xs.length, sum(ys) / ys.length]
    if (skin) {
      // the marks and their words need the same room at any scale
      const [ax, bx, ay, by] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)]
      const zs = Math.min((W - 300) / Math.max(1, bx - ax), (H - 150) / Math.max(1, by - ay)) / k0
      return [clamp(zs, zMin, 2.4), (ax + bx) / 2, (ay + by) / 2]
    }
    const zf = Math.min(W / ((x1 - x0) * k0), H / ((y1 - y0) * k0))
    return [clamp(zf, Math.max(zMin, 1), 2.4), (x0 + x1) / 2, (y0 + y1) / 2]
  }

  let raf = 0
  let idle = 0
  let pendingMoving = false
  // a change of view: drawn at the next frame; while it moves the land is the last drawing stretched,
  // and drawn anew once it rests
  function apply(moving: boolean) {
    pendingMoving ||= moving
    if (raf) return
    raf = requestAnimationFrame(() => {
      raf = 0
      const m = pendingMoving
      pendingMoving = false
      paint(m)
    })
  }
  function paint(moving: boolean) {
    if (!W) return
    clampView()
    const c = cam()
    drawBase(!moving)
    roads.view(c.K, c.ox, c.oy, W, H)
    const want = items()
    if (want.map((x) => x.key).join() !== sig) renderCards(want)
    else place()
    zIn.disabled = z >= ZMAX - 1e-3
    zOut.disabled = z <= zMin + 1e-3
    el.classList.toggle('fw-can-pan', canPan())
  }
  // the land: drawn sharp for the view at rest; while the map moves, a copy drawn with a margin round
  // the view is moved and scaled instead, and drawn again at once if the view leaves it
  const MARGIN = 0.35 // of the view, on each side
  function drawBase(full: boolean) {
    if (!lctx || !W || !H) return
    const dpr = Math.min(2, window.devicePixelRatio || 1)
    const c = cam()
    if (land.width !== Math.round(W * dpr) || land.height !== Math.round(H * dpr)) {
      land.width = Math.round(W * dpr)
      land.height = Math.round(H * dpr)
      full = true
    }
    clearTimeout(idle)
    if (!full && snapCam && sctx) {
      const r = c.K / snapCam.K
      // where the copy's corners land now, in CSS pixels
      const mx = W * MARGIN
      const my = H * MARGIN
      const ax = c.ox - (snapCam.ox + mx) * r
      const ay = c.oy - (snapCam.oy + my) * r
      const cw = snap.width * r
      const ch = snap.height * r
      if (r > 0.6 && r < 1.8 && ax <= 0.5 && ay <= 0.5 && ax + cw >= W - 0.5 && ay + ch >= H - 0.5) {
        lctx.setTransform(1, 0, 0, 1, 0, 0)
        lctx.clearRect(0, 0, land.width, land.height)
        lctx.imageSmoothingQuality = 'low'
        lctx.drawImage(snap, dpr * ax, dpr * ay, dpr * cw, dpr * ch)
        idle = window.setTimeout(() => drawBase(true), 120)
        return
      }
    }
    paintLand(lctx, W, H, dpr, c, day, c.K)
    // the copy for moving: the view and a margin round it, at one pixel a CSS pixel
    if (sctx) {
      const mx = W * MARGIN
      const my = H * MARGIN
      const sw = Math.round(W + 2 * mx)
      const sh = Math.round(H + 2 * my)
      if (snap.width !== sw || snap.height !== sh) {
        snap.width = sw
        snap.height = sh
      }
      paintLand(sctx, sw, sh, 1, { K: c.K, ox: c.ox + mx, oy: c.oy + my }, day, c.K)
      snapCam = c
    }
  }

  let anim = 0
  function animateTo(z1: number, x1: number, y1: number, ms = 650) {
    cancelAnimationFrame(anim)
    anim = 0
    const z0 = z
    const x0 = cx
    const y0 = cy
    // where it ends, as it will be held there
    z = z1
    cx = x1
    cy = y1
    clampView()
    const [zt, xt, yt] = [z, cx, cy]
    z = z0
    cx = x0
    cy = y0
    if (parts.still()) {
      z = zt
      cx = xt
      cy = yt
      apply(false)
      return
    }
    const t0 = performance.now()
    const step = (tm: number) => {
      const f = Math.min(1, (tm - t0) / ms)
      const e = ease(f)
      z = z0 * Math.pow(zt / z0, e)
      cx = x0 + (xt - x0) * e
      cy = y0 + (yt - y0) * e
      paint(f < 1)
      anim = f < 1 ? requestAnimationFrame(step) : 0
    }
    anim = requestAnimationFrame(step)
  }
  // zoom by a factor, holding the map's point under (sx, sy) where it is
  function zoomAt(f: number, sx: number, sy: number) {
    const c = cam()
    const px = (sx - c.ox) / c.K
    const py = (sy - c.oy) / c.K
    z = clamp(z * f, zMin, ZMAX)
    const K = k0 * z
    cx = px - (sx - W / 2) / K
    cy = py - (sy - H / 2) / K
    moved = true
    apply(true)
  }
  function zoomBy(f: number) {
    moved = true
    animateTo(z * f, cx, cy, 420)
  }
  function goHome() {
    closeList()
    moved = false
    const [zh, xh, yh] = homeView()
    animateTo(zh, xh, yh)
  }
  // the nearest city beyond that side, brought into view
  function toward(side: -1 | 1) {
    const c = cam()
    const xs = cities.map((x) => c.ox + x.at[0] * c.K).filter((x) => (side < 0 ? x < 0 : x > W))
    if (!xs.length) return
    const x = side < 0 ? Math.max(...xs) : Math.min(...xs)
    moved = true
    animateTo(z, cx + (x - W / 2) / c.K + (side < 0 ? 40 : -40) / c.K, cy, 520)
  }
  // a marker clicked: nearby cities are zoomed apart; one place - or places no zoom tells apart - is
  // zoomed to and its list opened
  function openGroup(g: Group) {
    moved = true
    const c = cam()
    const xs = g.cities.map((x) => x.at[0])
    const ys = g.cities.map((x) => x.at[1])
    let near = Infinity
    for (let i = 0; i < g.cities.length; i++)
      for (let j = i + 1; j < g.cities.length; j++) near = Math.min(near, Math.hypot(xs[i] - xs[j], ys[i] - ys[j]))
    const apart = Number.isFinite(near) && near > 0.01 ? (GAP * 1.25) / near : Infinity // the scale they stand apart at
    if (g.cities.length > 1 && apart <= k0 * ZMAX) {
      closeList()
      const fit = Math.min((W * 0.6) / Math.max(1, Math.max(...xs) - Math.min(...xs)), (H * 0.6) / Math.max(1, Math.max(...ys) - Math.min(...ys)))
      const K1 = Math.max(c.K * 1.6, Math.min(fit, apart * 1.3), apart)
      animateTo(clamp(K1 / k0, zMin, ZMAX), (Math.min(...xs) + Math.max(...xs)) / 2, (Math.min(...ys) + Math.max(...ys)) / 2)
      return
    }
    list = { ids: g.cities.flatMap((ci) => ci.list.map((x) => x.id)), at: g.at }
    renderList()
    // the place a little left of the middle, its list to its right
    const z1 = clamp(Math.max(z, 3.2), zMin, ZMAX)
    const K1 = k0 * z1
    animateTo(z1, g.at[0] + (W < 620 ? 0 : Math.min(160, W * 0.16)) / K1, g.at[1] + (W < 620 ? H * 0.18 : 0) / K1)
  }

  // ---------------------------------------------------------------- a place's list
  function renderList() {
    if (!list) return closeList()
    const ids = list.ids
    const svs = ids.map((id) => servers.find((x) => x.id === id)).filter((x): x is StatusServer => !!x)
    if (!svs.length) return closeList()
    if (!listEl) {
      listEl = h('section.fw-list', { role: 'dialog' })
      listEl.addEventListener('pointerdown', (e) => e.stopPropagation())
      listEl.addEventListener('wheel', (e) => e.stopPropagation())
      layer.append(listEl)
    }
    const live = svs.filter((x) => x.online)
    const cityNames = [...new Set(svs.map((x) => placeOf(x.city, '') || regionName(x.cc)).filter(Boolean))]
    const name = cityNames.length === 1 ? cityNames[0] : cityNames.slice(0, 2).join(' · ') + (cityNames.length > 2 ? ` +${cityNames.length - 2}` : '')
    listEl.setAttribute('aria-label', name)
    const close = h('button.fw-l-x', { type: 'button', title: t('Close'), 'aria-label': t('Close') }, '×')
    close.addEventListener('click', (e) => {
      e.stopPropagation()
      closeList()
    })
    const rows = svs.map((sv) => {
      const b = h(
        'button.fw-l-row',
        { type: 'button', 'data-on': sv.online ? '1' : '0', 'aria-pressed': openId === sv.id ? 'true' : null, style: `--lc:${sv.online ? parts.colour(sv) : '#56637e'}` },
        h('i.fw-l-dot', { 'aria-hidden': 'true' }),
        h('span.fw-l-n', sv.name),
        h('span.fw-l-p', sv.online ? placeOf(sv.city, sv.cc) || t('No location') : stateOf(sv)),
        sv.online ? h('span.fw-l-r', h('span', `↓ ${rate(sv.speed?.down || 0)}`), h('span', `↑ ${rate(sv.speed?.up || 0)}`)) : null,
      ) as HTMLButtonElement
      b.setAttribute('aria-label', t('{name}, {place}: {state}. Show its details.', { name: sv.name, place: placeOf(sv.city, sv.cc) || t('unknown place'), state: stateOf(sv) }))
      b.addEventListener('click', (e) => {
        e.stopPropagation()
        openDetail(sv.id, b)
      })
      return h('li', b)
    })
    const keepScroll = listEl.querySelector('ul')?.scrollTop || 0
    listEl.replaceChildren(
      h('header.fw-l-top', h('div', h('b', name), h('small', t('{on} of {total} online', { on: live.length, total: svs.length }))), close),
      h('ul.fw-l-rows', ...rows),
    )
    const ul = listEl.querySelector('ul')
    if (ul) ul.scrollTop = keepScroll
    listSize = [listEl.offsetWidth, listEl.offsetHeight]
    for (const c of cards.values()) if (!c.item.sv) fillGroup(c.el, c.item.group)
    place()
  }
  function closeList() {
    list = null
    listEl?.remove()
    listEl = null
    for (const c of cards.values()) if (!c.item.sv) c.el.toggleAttribute('data-sel', false)
  }

  // ---------------------------------------------------------------- the markers and cards
  const stateOf = (sv: StatusServer) => (sv.online ? t('Online') : t('Offline for {dur}', { dur: dur(sv.since ? now() - sv.since : 0) }))
  // the places that share one marker at this zoom, the most servers first
  function grouping(): Group[] {
    const c = cam()
    const order = [...cities].sort((a, b) => b.list.length - a.list.length || (a.key < b.key ? -1 : 1))
    const gs: { cities: City[]; x: number; y: number }[] = []
    for (const ci of order) {
      const x = c.ox + ci.at[0] * c.K
      const y = c.oy + ci.at[1] * c.K
      const g = gs.find((q) => Math.hypot(q.x - x, q.y - y) < GAP)
      if (g) g.cities.push(ci)
      else gs.push({ cities: [ci], x, y })
    }
    return gs.map((g) => {
      const n = sum(g.cities.map((ci) => ci.list.length))
      const at: Pt = [sum(g.cities.map((ci) => ci.at[0] * ci.list.length)) / n, sum(g.cities.map((ci) => ci.at[1] * ci.list.length)) / n]
      return { key: g.cities.map((ci) => ci.key).sort().join('|'), cities: g.cities, at, n }
    })
  }
  // a server on its own is a card; several share a marker until a city's own servers, close enough,
  // stand on their own cards
  function items(): Item[] {
    const out: Item[] = []
    for (const g of grouping()) {
      if (g.n === 1) {
        for (const ci of g.cities) for (const sv of ci.list) out.push({ key: `s${sv.id}`, group: g, city: ci, sv })
      } else out.push({ key: `g${g.key}`, group: g, city: g.cities[0], sv: null })
    }
    return out
  }
  // a group's name: its city, its country, or its first places
  function groupName(g: Group) {
    const all = g.cities.flatMap((ci) => ci.list)
    const first = all[0]
    if (g.cities.length === 1) return placeOf(first.city, '') || regionName(first.cc) || first.name
    const ccs = new Set(all.map((x) => x.cc).filter(Boolean))
    if (ccs.size === 1) return regionName(first.cc)
    const names = g.cities.map((ci) => placeOf(ci.list[0].city, '') || regionName(ci.list[0].cc)).filter(Boolean)
    return names.length > 2 ? `${names.slice(0, 2).join(' · ')} +${names.length - 2}` : names.join(' · ')
  }
  const cards = new Map<string, { el: HTMLButtonElement; item: Item; w: number; h: number; row?: [number, number, number] }>()
  let hubW = 0
  let grouped = new Set<string>() // cities under a marker: their own light gives way to it
  function fillGroup(b: HTMLButtonElement, g: Group) {
    const all = g.cities.flatMap((ci) => ci.list)
    const live = all.filter((x) => x.online)
    b.style.setProperty('--lc', live.length ? parts.colour(live[0]) : '#56637e')
    b.style.setProperty('--on', (live.length / all.length).toFixed(3))
    b.dataset.on = live.length === all.length ? '1' : live.length ? 'part' : '0'
    const name = groupName(g)
    const online = t('{on} of {total} online', { on: live.length, total: all.length })
    setText(b.querySelector('.fw-g-ring b'), String(all.length))
    setText(b.querySelector('.fw-g-t b'), name)
    setText(b.querySelector('.fw-g-t small'), online)
    b.setAttribute('aria-label', t('{country}: {servers}. Zoom in to see each.', { country: name, servers: `${tCount(all.length, '{n} server', '{n} servers')}, ${online}` }))
    b.toggleAttribute('data-sel', all.some((x) => x.id === openId || !!list?.ids.includes(x.id)))
  }
  function fillCard(b: HTMLButtonElement, city: City, sv: StatusServer) {
    b.style.setProperty('--lc', sv.online ? parts.colour(sv) : '#56637e')
    b.dataset.on = sv.online ? '1' : '0'
    b.dataset.gift = String(parts.number(sv) % 3)
    const [badge, title, sub, r] = Array.from(b.children) as HTMLElement[]
    const arrow = city.list.length === 1 ? (city.edge === 1 ? ' →' : city.edge === -1 ? ' ←' : '') : ''
    setText(badge, no(parts.number(sv)))
    setText(title, sv.name + arrow)
    setText(sub, sv.online ? placeOf(sv.city, sv.cc) || t('No location') : stateOf(sv))
    b.setAttribute('aria-label', t('{name}, {place}: {state}. Show its details.', { name: sv.name, place: placeOf(sv.city, sv.cc) || t('unknown place'), state: stateOf(sv) }))
    b.toggleAttribute('aria-pressed', openId === sv.id)
    r.hidden = !sv.online
    setText(r.children[0], `↓ ${rate(sv.speed?.down || 0)}`)
    setText(r.children[1], `↑ ${rate(sv.speed?.up || 0)}`)
  }
  function renderCards(want = items()) {
    sig = want.map((x) => x.key).join()
    const keep = new Set(want.map((w) => w.key))
    for (const [k, c] of cards)
      if (!keep.has(k)) {
        c.el.remove()
        cards.delete(k)
      }
    grouped = new Set()
    for (const w of want) {
      let c = cards.get(w.key)
      if (!c) {
        const b = (
          w.sv
            ? h('button.fw-card', { type: 'button' }, h('span.fw-card-no', { 'aria-hidden': 'true' }), h('b.fw-card-n'), h('small.fw-card-s'), h('span.fw-card-r', h('span'), h('span')))
            : h('button.fw-group', { type: 'button' }, h('span.fw-g-ring', { 'aria-hidden': 'true' }, h('b')), h('span.fw-g-t', h('b'), h('small')))
        ) as HTMLButtonElement
        const key = w.key
        b.addEventListener('click', (e) => {
          e.stopPropagation()
          const cur = cards.get(key)
          if (!cur) return
          if (cur.item.sv) openDetail(cur.item.sv.id, b)
          else openGroup(cur.item.group)
        })
        c = { el: b, item: w, w: 0, h: 0 }
        cards.set(w.key, c)
        layer.append(b)
      }
      c.item = w
      if (w.sv) fillCard(c.el, w.city, w.sv)
      else {
        fillGroup(c.el, w.group)
        for (const ci of w.group.cities) grouped.add(ci.key)
      }
    }
    // the cities' own lights
    const cityKeys = new Set(cities.map((c) => c.key))
    for (const [k, p] of pins)
      if (!cityKeys.has(k)) {
        p.remove()
        pins.delete(k)
      }
    for (const c of cities) {
      let p = pins.get(c.key)
      if (!p) {
        // by night a city's light: lit dots, a bright core and contour rings going out (two, in turn)
        p = h('i.fw-pin', { 'aria-hidden': 'true' }, h('b'), h('b'))
        pins.set(c.key, p)
        layer.prepend(p)
      }
      const live = c.list.filter((x) => x.online)
      p.dataset.on = live.length ? '1' : '0'
      p.style.setProperty('--lc', live.length ? parts.colour(live[0]) : '#56637e')
      const lvl = busy(sum(live.map((x) => (x.speed?.down || 0) + (x.speed?.up || 0))))
      p.style.setProperty('--pw', lvl.toFixed(2))
      p.style.setProperty('--rip', `${(4.6 - 2.8 * lvl).toFixed(2)}s`)
      p.toggleAttribute('data-sel', openId != null && c.list.some((x) => x.id === openId))
    }
    hubEl.hidden = !hub
    setText(hubEl.querySelector('small'), [t('Panel'), hubName].filter(Boolean).join(' · '))
    // their sizes, all at once
    if (skin) for (const c of cards.values()) c.el.dataset.side = 'b'
    for (const c of cards.values()) {
      c.w = c.el.offsetWidth
      c.h = c.el.offsetHeight
    }
    if (skin) {
      for (const c of cards.values()) c.el.dataset.side = 'r'
      for (const c of cards.values()) c.row = [c.el.offsetWidth, c.el.offsetHeight, (c.el.firstElementChild as HTMLElement).offsetWidth]
      hubW = (hubEl.lastElementChild as HTMLElement).offsetWidth
    }
    place()
  }
  // the markers stand on their places; every card next to its city, to the right where there is
  // room, moved down from what it would cover, a thread back to the city
  function place() {
    const c = cam()
    const at = (p: Pt): Pt => [c.ox + p[0] * c.K, c.oy + p[1] * c.K]
    const off = (p: Pt) => p[0] < -30 || p[0] > W + 30 || p[1] < -30 || p[1] > H + 30
    for (const city of cities) {
      const p = pins.get(city.key)
      if (!p) continue
      const q = at(city.at)
      p.hidden = !!skin || off(q) || grouped.has(city.key)
      p.style.transform = `translate(${q[0].toFixed(1)}px, ${q[1].toFixed(1)}px)`
    }
    const rects: [number, number, number, number][] = []
    if (hub) {
      const q = at(hub)
      hubEl.style.transform = `translate(${q[0].toFixed(1)}px, ${q[1].toFixed(1)}px)`
      hubEl.classList.toggle('fw-off', off(q))
      // the panel's own label keeps its place
      rects.push([q[0] - 12, q[1] - 12, q[0] + 150, q[1] + 12])
    }
    let nl = 0
    let nr = 0
    for (const city of cities) {
      const x = c.ox + city.at[0] * c.K
      if (x < 0) nl += city.list.length
      else if (x > W) nr += city.list.length
    }
    for (const [b, n, side] of [[moreL, nl, -1], [moreR, nr, 1]] as const) {
      b.hidden = !n
      if (!n) continue
      setText(b, side < 0 ? `‹ ${n}` : `${n} ›`)
      const label = side < 0 ? t('{n} more to the left', { n }) : t('{n} more to the right', { n })
      b.title = label
      b.setAttribute('aria-label', label)
    }
    clear(leads)
    const all = [...cards.values()]
    if (skin) return placeMarks(all, at, off)
    // the markers first, where their places are: the ring on the place, the words beside it
    const R = 19
    for (const x of all) {
      if (x.item.sv) continue
      const a = at(x.item.group.at)
      x.el.hidden = off(a)
      if (x.el.hidden) continue
      const flip = a[0] - R + x.w > W - 6
      x.el.classList.toggle('fw-g-flip', flip)
      const X = flip ? a[0] + R - x.w : a[0] - R
      const Y = a[1] - R
      rects.push([X, Y, X + x.w, Y + x.h])
      x.el.style.transform = `translate(${X.toFixed(1)}px, ${Y.toFixed(1)}px)`
    }
    // a place's list beside its place (on a phone, along the bottom: farewell.css)
    if (listEl && list) {
      const a = at(list.at)
      if (!listSize[0]) listSize = [listEl.offsetWidth, listEl.offsetHeight]
      const [lw, lh] = listSize
      if (W < 620) listEl.style.transform = ''
      else {
        // clear of the details, where they stand beside the map
        const edge = !skin && dos && !dos.root.hidden && W >= 900 ? dos.root.offsetLeft - 10 : W - 8
        const right = a[0] + 30 + lw < edge
        const X = right ? a[0] + 30 : clamp(a[0] - 30 - lw, 6, Math.max(6, edge - lw))
        const Y = clamp(a[1] - 34, 6, Math.max(6, H - lh - 6))
        listEl.style.transform = `translate(${X.toFixed(1)}px, ${Y.toFixed(1)}px)`
        rects.push([X, Y, X + lw, Y + lh])
      }
    }
    const pad = 6
    const placed = all.filter((x) => x.item.sv).map((x) => ({ x, a: at(x.item.city.at) })).sort((m, n) => m.a[1] - n.a[1] || m.a[0] - n.a[0])
    for (const { x, a } of placed) {
      if (off(a)) {
        x.el.hidden = true
        continue
      }
      x.el.hidden = false
      let right = a[0] + 18 + x.w < W - 8
      let X = right ? a[0] + 18 : a[0] - 18 - x.w
      let Y = clamp(a[1] - x.h / 2, 6, Math.max(6, H - x.h - 6))
      for (let n = 0; n < 24; n++) {
        const hit = rects.find((r) => X < r[2] + pad && X + x.w > r[0] - pad && Y < r[3] + pad && Y + x.h > r[1] - pad)
        if (!hit) break
        Y = hit[3] + pad
      }
      if (Y + x.h > H - 6) Y = Math.max(6, H - x.h - 6)
      // not under the zoom buttons: the other side of its city, or above them
      if (X < ctl[2] && X + x.w > ctl[0] && Y < ctl[3] && Y + x.h > ctl[1]) {
        if (right && a[0] - 18 - x.w >= 6) {
          right = false
          X = a[0] - 18 - x.w
        } else Y = Math.max(6, ctl[1] - x.h - pad)
      }
      rects.push([X, Y, X + x.w, Y + x.h])
      x.el.style.transform = `translate(${X.toFixed(1)}px, ${Y.toFixed(1)}px)`
      // the thread from the city to its card
      const ex = right ? X : X + x.w
      const ey = clamp(a[1], Y + 8, Y + x.h - 8)
      if (Math.hypot(ex - a[0], ey - a[1]) > 22) leads.append(s('path', { d: `M${a[0].toFixed(1)} ${a[1].toFixed(1)}L${(ex + (right ? -8 : 8)).toFixed(1)} ${ey.toFixed(1)}H${ex.toFixed(1)}` }))
    }
  }

  // another look's marks: each stands on its place, its foot on the very point, and its words go to the
  // side - right, left, under, over - where they cover the least of the rest
  function placeMarks(all: { el: HTMLButtonElement; item: Item; w: number; h: number; row?: [number, number, number] }[], at: (p: Pt) => Pt, off: (p: Pt) => boolean) {
    type Box = [number, number, number, number]
    const taken: { id: unknown; r: Box }[] = [{ id: zoomBar, r: ctl }]
    const over = (r: Box, id: unknown) => {
      let n = 0
      for (const q of taken) if (q.id !== id) n += Math.max(0, Math.min(r[2], q.r[2]) - Math.max(r[0], q.r[0])) * Math.max(0, Math.min(r[3], q.r[3]) - Math.max(r[1], q.r[1]))
      // words outside the map cannot be read
      return n + 4 * (Math.max(0, 6 - r[0]) + Math.max(0, r[2] - W + 6)) * (r[3] - r[1]) + 4 * (Math.max(0, 2 - r[1]) + Math.max(0, r[3] - H + 2)) * (r[2] - r[0])
    }
    const marks = all.map((x) => ({ x, a: at(x.item.sv ? x.item.city.at : x.item.group.at) }))
    for (const { x, a } of marks) {
      const g = x.row?.[2] || 0
      x.el.hidden = off(a)
      if (!x.el.hidden) taken.push({ id: x, r: [a[0] - g / 2, a[1] - g * 0.8, a[0] + g / 2, a[1] + g * 0.2] })
    }
    const q = hub && at(hub)
    if (q) taken.push({ id: hubEl, r: [q[0] - 10, q[1] - 46, q[0] + 10, q[1]] })
    marks.sort((m, n) => m.a[0] - n.a[0])
    for (const { x, a } of marks) {
      if (x.el.hidden || !x.row) continue
      const [rw, rh, g] = x.row
      const mid = a[1] - g * 0.3 // the middle of the mark
      const sides: [string, Box, Pt][] = [
        ['r', [a[0] + g / 2, mid - rh / 2, a[0] - g / 2 + rw, mid + rh / 2], [a[0] - g / 2, mid - rh / 2]],
        ['l', [a[0] + g / 2 - rw, mid - rh / 2, a[0] - g / 2, mid + rh / 2], [a[0] + g / 2 - rw, mid - rh / 2]],
        ['b', [a[0] - x.w / 2, mid + g / 2, a[0] + x.w / 2, mid - g / 2 + x.h], [a[0] - x.w / 2, mid - g / 2]],
        ['t', [a[0] - x.w / 2, mid + g / 2 - x.h, a[0] + x.w / 2, mid - g / 2], [a[0] - x.w / 2, mid + g / 2 - x.h]],
      ]
      let best = sides[0]
      let least = Infinity
      for (const s of sides) {
        const n = over(s[1], x)
        if (n < least - 0.5) (least = n), (best = s)
      }
      x.el.dataset.side = best[0]
      x.el.style.transform = `translate(${best[2][0].toFixed(1)}px, ${best[2][1].toFixed(1)}px)`
      taken.push({ id: x, r: best[1] })
    }
    if (q) {
      const y = q[1] - 40
      const sides: [string, Box][] = [
        ['l', [q[0] - 16 - hubW, y - 9, q[0] - 14, y + 9]],
        ['r', [q[0] + 14, y - 9, q[0] + 16 + hubW, y + 9]],
        ['t', [q[0] - hubW / 2, y - 32, q[0] + hubW / 2, y - 14]],
      ]
      hubEl.dataset.side = sides.map((s) => [over(s[1], hubEl), s[0]] as const).sort((m, n) => m[0] - n[0])[0][1]
    }
    if (listEl && list) {
      if (!listSize[0]) listSize = [listEl.offsetWidth, listEl.offsetHeight]
      const [lw, lh] = listSize
      const a = at(list.at)
      const X = a[0] + 34 + lw < W - 8 ? a[0] + 34 : clamp(a[0] - 34 - lw, 6, Math.max(6, W - lw - 8))
      listEl.style.transform = W < 620 ? '' : `translate(${X.toFixed(1)}px, ${clamp(a[1] - 34, 6, Math.max(6, H - lh - 6)).toFixed(1)}px)`
    }
  }

  // ---------------------------------------------------------------- the details
  function buildDetail(): Dos {
    const btn = (cls: string, label: string, on: () => void, glyph: string) => {
      const b = h(`button.${cls}`, { type: 'button', title: label, 'aria-label': label }, glyph) as HTMLButtonElement
      b.addEventListener('click', (e) => {
        e.stopPropagation()
        on()
      })
      return b
    }
    const d: Dos = {
      root: h('section.fw-detail', { role: 'dialog', 'aria-labelledby': 'fwDName', hidden: true }),
      state: h('span.fw-d-state'),
      index: h('span.fw-d-idx'),
      name: h('h3#fwDName'),
      place: h('p.fw-d-place'),
      down: h('b'),
      up: h('b'),
      a24: h('b'),
      a30: h('b'),
      load: h('div.fw-d-load'),
      sys: h('p.fw-d-sys'),
      bw: h('div.fw-d-bw'),
      days: h('div.fw-d-days'),
      paid: h('small.fw-d-paid'),
    }
    const cell = (label: string, v: HTMLElement, cls = '') => h(`div.fw-d-cell${cls}`, h('small', label), v)
    d.root.append(
      h('header.fw-d-top', h('i.fw-d-dot', { 'aria-hidden': 'true' }), d.state, d.index, h('span.fw-d-nav', btn('fw-d-prev', t('Previous server'), () => step(-1), '‹'), btn('fw-d-next', t('Next server'), () => step(1), '›'), btn('fw-d-close', t('Close'), () => closeDetail(), '×'))),
      d.name,
      d.place,
      h(
        'div.fw-d-grid',
        cell(`↓ ${t('Receiving')}`, d.down, '.fw-d-dn'),
        cell(`↑ ${t('Sending')}`, d.up, '.fw-d-up'),
        cell(`${t('Available')} · ${t('Last 24 h')}`, d.a24),
        cell(`${t('Available')} · ${t('Last 30 days')}`, d.a30),
      ),
      d.load,
      d.sys,
      d.bw,
      d.days,
      h('footer.fw-d-foot', d.paid, btn('fw-d-more', parts.more ? more.label : t('Open the full history of this server'), () => openId != null && more.go(openId), `${more.label} →`)),
    )
    d.root.addEventListener('pointerdown', (e) => e.stopPropagation())
    d.root.addEventListener('wheel', (e) => e.stopPropagation())
    el.append(d.root)
    return d
  }
  // a thin bar with its figure; warn and crit as the page's meters
  const bar = (label: string, v: number | null | undefined) =>
    h(
      'div.fw-d-bar',
      { 'data-level': v == null ? '' : v >= 90 ? 'crit' : v >= 75 ? 'warn' : '' },
      h('small', label),
      h('b', v == null ? '—' : `${Math.round(v)}%`),
      h('i', { 'aria-hidden': 'true' }, h('i', { style: `width:${clamp(v ?? 0, 0, 100).toFixed(1)}%` })),
    )
  function fillDetail() {
    if (!dos || openId == null) return
    const i = servers.findIndex((x) => x.id === openId)
    const sv = servers[i]
    if (!sv) {
      closeDetail()
      return
    }
    const on = sv.online
    dos.root.dataset.on = on ? '1' : '0'
    dos.root.dataset.gift = String(parts.number(sv) % 3)
    dos.root.style.setProperty('--lc', on ? parts.colour(sv) : '#56637e')
    setText(dos.state, stateOf(sv))
    setText(dos.index, t('{i} of {n}', { i: i + 1, n: servers.length }))
    setText(dos.name, sv.name)
    const local = sv.tz ? localTime(sv.tz, nowDate()) : null
    setText(dos.place, [placeOf(sv.city, sv.cc) || t('No location'), local ? t('{time} there', { time: local }) : ''].filter(Boolean).join(' · '))
    setText(dos.down, on ? rate(sv.speed?.down || 0) : '—')
    setText(dos.up, on ? rate(sv.speed?.up || 0) : '—')
    setText(dos.a24, availText(sv.availability?.h24))
    setText(dos.a30, availText(sv.availability?.d30))
    clear(dos.load).append(bar(t('CPU'), on ? sv.sys?.cpu : null), bar(t('Memory'), on ? sv.sys?.mem : null), bar(t('Disk'), on ? sv.sys?.disk : null))
    const bits = [
      sv.sys?.load ? t('load {v}', { v: sv.sys.load.map((x) => x.toFixed(2)).join(' · ') }) : '',
      sv.sys?.cores ? tCount(sv.sys.cores, '{n} core', '{n} cores') : '',
      sv.sys?.uptime && on ? t('up {dur}', { dur: dur(sv.sys.uptime) }) : '',
    ]
    setText(dos.sys, on ? bits.filter(Boolean).join(' · ') : t('No reading while it is offline'))
    const b = sv.bandwidth
    clear(dos.bw)
    if (b && b.limit > 0) {
      const pct = clamp((b.used / b.limit) * 100, 0, 100)
      const days = b.next_reset ? Math.max(0, Math.round((b.next_reset - now()) / 86400)) : null
      dos.bw.append(
        h('div.fw-d-row', h('small', t('Bandwidth this month')), h('span', t('{used} of {total}', { used: bytes(b.used), total: bytes(b.limit) }))),
        h('i.fw-d-track', { 'aria-hidden': 'true', 'data-level': pct >= 90 ? 'crit' : pct >= 75 ? 'warn' : '' }, h('i', { style: `width:${pct.toFixed(1)}%` })),
      )
      if (days != null) dos.bw.append(h('small.fw-d-note', t('starts over in {n}', { n: tCount(days, '{n} day', '{n} days') })))
    } else {
      const cy = sv.cycle
      dos.bw.append(h('div.fw-d-row', h('small', t('Bandwidth this month')), h('span', cy ? t('{bytes} carried', { bytes: bytes(cy.up + cy.down) }) : t('Not measured'))))
      if (cy) dos.bw.append(h('small.fw-d-note', `↓ ${bytes(cy.down)} · ↑ ${bytes(cy.up)}`))
    }
    clear(dos.days).append(parts.track(sv))
    setText(dos.paid, sv.expires ? `${t('Paid until')} ${isoLong(sv.expires)}` : '')
  }
  function openDetail(id: number, from: HTMLElement, focus = true) {
    dos ||= buildDetail()
    const was = openId
    openId = id
    openFrom = from
    const root = dos.root
    if (root.hidden) {
      root.hidden = false
      root.classList.remove('fw-in')
      void root.offsetWidth
      root.classList.add('fw-in')
    } else if (was !== id) {
      root.scrollTop = 0
      root.classList.remove('fw-swap')
      void root.offsetWidth
      root.classList.add('fw-swap')
    }
    // on a phone the details take the list's place along the bottom
    if (W && W < 620 && list) closeList()
    fillDetail()
    markOpen()
    if (!focus) return
    // a city under the details moves out from under them
    const sv = servers.find((x) => x.id === id)
    const city = cities.find((c) => c.list.some((x) => x.id === id))
    if (sv && city && skin) {
      // the details lie along the bottom: the place moves up, clear of them
      const c = cam()
      const x = c.ox + city.at[0] * c.K
      const y = c.oy + city.at[1] * c.K
      const room = root.offsetTop - 30
      if (canPan() && (y > room || x < 40 || x > W - 40)) animateTo(Math.max(z, Math.min(1.7, ZMAX)), city.at[0], city.at[1] + (H / 2 - room / 2) / (k0 * Math.max(z, 1.7)), 520)
    } else if (sv && city && W >= 700) {
      const c = cam()
      const x = c.ox + city.at[0] * c.K
      const room = W - Math.min(380, W * 0.4) - 40 - (list ? listSize[0] + 40 : 0)
      if (x > room && canPan()) animateTo(z, cx + (x - Math.max(60, room / 2)) / c.K, cy, 480)
    }
    ;(root.querySelector('.fw-d-close') as HTMLElement | null)?.focus({ preventScroll: true })
  }
  // the open server's card, and its city's light
  function markOpen() {
    if (list) renderList()
    for (const c of cards.values()) {
      if (c.item.sv) c.el.toggleAttribute('aria-pressed', openId != null && c.item.sv.id === openId)
      else fillGroup(c.el, c.item.group)
    }
    for (const c of cities) pins.get(c.key)?.toggleAttribute('data-sel', openId != null && c.list.some((x) => x.id === openId))
  }
  function closeDetail() {
    if (!dos || dos.root.hidden) return
    openId = null
    dos.root.hidden = true
    markOpen()
    const from = openFrom
    openFrom = null
    if (from?.isConnected) from.focus({ preventScroll: true })
  }
  function step(d: number) {
    if (openId == null || !servers.length) return
    const i = servers.findIndex((x) => x.id === openId)
    const next = servers[(i + d + servers.length) % servers.length]
    openDetail(next.id, cards.get(`s${next.id}`)?.el || el)
  }

  // ---------------------------------------------------------------- moving it
  const ptrs = new Map<number, Pt>()
  let drag: { last: Pt; moved: number } | null = null
  let pinch: { d: number; z: number; mid: Pt } | null = null
  const local = (e: { clientX: number; clientY: number }): Pt => {
    const r = el.getBoundingClientRect()
    return [e.clientX - r.left, e.clientY - r.top]
  }
  // the card of the city whose light is nearest to a point, within r pixels
  const cardNear = (pt: Pt, r: number): HTMLElement | null => {
    let best: string | null = null
    let bd = r
    for (const city of cities) {
      const p = pins.get(city.key)
      if (!p || (p.hidden && !skin)) continue
      const c = cam()
      const d = Math.hypot(c.ox + city.at[0] * c.K - pt[0], c.oy + city.at[1] * c.K - pt[1])
      if (d <= bd) (bd = d), (best = city.key)
    }
    if (best == null) return null
    for (const c of cards.values()) if (c.item.sv ? c.item.city.key === best : c.item.group.cities.some((x) => x.key === best)) return c.el
    return null
  }
  const ours = (e: Event) => !(e.target as Element | null)?.closest('.fw-card, .fw-group, .fw-more, .fw-zoom, .fw-detail, .fw-list')
  el.addEventListener('pointerdown', (e) => {
    if (!ours(e) || (e.pointerType === 'mouse' && e.button !== 0)) return
    cancelAnimationFrame(anim)
    anim = 0
    ptrs.set(e.pointerId, local(e))
    el.setPointerCapture(e.pointerId)
    if (ptrs.size === 1) drag = { last: local(e), moved: 0 }
    if (ptrs.size === 2) {
      const [a, b] = [...ptrs.values()]
      pinch = { d: Math.hypot(a[0] - b[0], a[1] - b[1]) || 1, z, mid: [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2] }
    }
  })
  el.addEventListener('pointermove', (e) => {
    if (!ptrs.has(e.pointerId)) return
    const p = local(e)
    ptrs.set(e.pointerId, p)
    if (ptrs.size >= 2 && pinch) {
      const [a, b] = [...ptrs.values()]
      const d = Math.hypot(a[0] - b[0], a[1] - b[1]) || 1
      const mid: Pt = [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2]
      zoomAt((pinch.z * (d / pinch.d)) / z, mid[0], mid[1])
      const K = k0 * z
      cx -= (mid[0] - pinch.mid[0]) / K
      cy -= (mid[1] - pinch.mid[1]) / K
      pinch.mid = mid
      if (drag) drag.moved += 10
      apply(true)
      return
    }
    if (!drag) return
    const dx = p[0] - drag.last[0]
    const dy = p[1] - drag.last[1]
    drag.last = p
    drag.moved += Math.abs(dx) + Math.abs(dy)
    if (!canPan() || drag.moved < 3) return
    const K = k0 * z
    cx -= dx / K
    cy -= dy / K
    moved = true
    el.classList.add('fw-dragging')
    apply(true)
  })
  const release = (e: PointerEvent) => {
    if (!ptrs.has(e.pointerId)) return
    ptrs.delete(e.pointerId)
    if (ptrs.size < 2) pinch = null
    if (ptrs.size) return
    // a tap on a city's light opens it, as its card does (on a phone the light is what people tap);
    // a click anywhere else on the map closes the details
    if (drag && drag.moved < 5 && e.type === 'pointerup') {
      const hit = cardNear(local(e), e.pointerType === 'mouse' ? 14 : 24)
      if (hit) hit.click()
      else if (openId != null) closeDetail()
      else closeList()
    }
    drag = null
    el.classList.remove('fw-dragging')
    apply(false)
  }
  el.addEventListener('pointerup', release)
  el.addEventListener('pointercancel', release)
  el.addEventListener('dblclick', (e) => {
    if (!ours(e)) return
    const [sx, sy] = local(e)
    const c = cam()
    const z1 = clamp(z * 2, zMin, ZMAX)
    const K1 = k0 * z1
    moved = true
    animateTo(z1, (sx - c.ox) / c.K - (sx - W / 2) / K1, (sy - c.oy) / c.K - (sy - H / 2) / K1, 420)
  })
  let hintT = 0
  el.addEventListener(
    'wheel',
    (e) => {
      if (!ours(e)) return
      if (!(e.ctrlKey || e.metaKey)) {
        hint.classList.add('fw-show')
        clearTimeout(hintT)
        hintT = window.setTimeout(() => hint.classList.remove('fw-show'), 1400)
        return
      }
      e.preventDefault()
      cancelAnimationFrame(anim)
      anim = 0
      const dy = clamp(e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY, -60, 60)
      const [sx, sy] = local(e)
      zoomAt(Math.exp(-dy * 0.0035), sx, sy)
      clearTimeout(idle)
      idle = window.setTimeout(() => apply(false), 160)
    },
    { passive: false },
  )
  el.addEventListener('keydown', (e) => {
    if (e.target !== el || e.altKey || e.ctrlKey || e.metaKey) return
    const K = k0 * z
    const pan = (dx: number, dy: number) => {
      moved = true
      animateTo(z, cx + dx / K, cy + dy / K, 260)
    }
    if (e.key === '+' || e.key === '=') zoomBy(1.5)
    else if (e.key === '-' || e.key === '_') zoomBy(1 / 1.5)
    else if (e.key === '0') goHome()
    else if (e.key === 'ArrowLeft') pan(-90, 0)
    else if (e.key === 'ArrowRight') pan(90, 0)
    else if (e.key === 'ArrowUp') pan(0, -90)
    else if (e.key === 'ArrowDown') pan(0, 90)
    else return
    e.preventDefault()
  })
  const onKey = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' || document.documentElement.classList.contains('drawer-open')) return
    if (openId != null) closeDetail()
    else if (list) closeList()
    else if (el.contains(document.activeElement) && moved) goHome()
  }
  document.addEventListener('keydown', onKey)

  const ro = new ResizeObserver(() => {
    const w = el.clientWidth
    const hh = el.clientHeight
    if (!w || !hh || (w === W && hh === H)) return
    W = w
    H = hh
    k0 = Math.max(W / MAP_W, H / MAP_H)
    zMin = Math.min(1, W / MAP_W / k0, skin ? H / MAP_H / k0 : 1)
    el.classList.toggle('fw-compact', W < 620)
    ctl = [zoomBar.offsetLeft - 8, zoomBar.offsetTop - 8, zoomBar.offsetLeft + zoomBar.offsetWidth + 8, zoomBar.offsetTop + zoomBar.offsetHeight + 8]
    if (cities.length && !moved) {
      ;[z, cx, cy] = homeView()
      homed = true
    }
    renderCards()
    paint(false)
  })
  ro.observe(el)
  void Promise.all([loadCoast(), day || skin ? null : loadLights()]).then(() => apply(false))

  return {
    el,
    update(p) {
      servers = p.servers
      // servers in one city share a card and a road
      const groups = new Map<string, StatusServer[]>()
      let lost = 0
      for (const sv of p.servers) {
        if (!sv.loc) {
          lost++
          continue
        }
        const k = `${sv.loc[0].toFixed(1)},${sv.loc[1].toFixed(1)}`
        groups.set(k, [...(groups.get(k) || []), sv])
      }
      const hubLoc = p.hub?.loc || null
      hub = hubLoc ? onMap(hubLoc[0], hubLoc[1], skin?.frame)?.at || null : null
      hubName = p.hub?.city || ''
      const roadList: Road[] = []
      cities = []
      for (const [key, grp] of groups) {
        const loc = grp[0].loc!
        const where = onMap(loc[0], loc[1], skin?.frame)
        if (!where) {
          lost += grp.length
          continue
        }
        const live = grp.filter((x) => x.online)
        const pieces = hubLoc ? course(hubLoc, loc, skin?.frame) : []
        // a city in the cut stands where its road leaves the map
        let { at, edge } = where
        const lastPiece = pieces[pieces.length - 1]
        if (edge && lastPiece) {
          const e = lastPiece[lastPiece.length - 1]
          at = [e[0] < MAP_W / 2 ? 14 : MAP_W - 14, e[1]]
          edge = e[0] < MAP_W / 2 ? -1 : 1
        }
        if (pieces.length) roadList.push({ key, pieces, on: live.length > 0, down: sum(live.map((x) => x.speed?.down || 0)), up: sum(live.map((x) => x.speed?.up || 0)), colour: parts.colour(live[0] || grp[0]) })
        cities.push({ key, list: grp, at, edge })
      }
      roads.set(roadList)
      if (W && !homed && cities.length) {
        ;[z, cx, cy] = homeView()
        homed = true
        renderCards()
        paint(false)
      } else renderCards()
      if (list) renderList()
      if (openId != null) fillDetail()
      // what the page showed before it was laid out anew
      if (restore) {
        const r = restore
        restore = null
        if (r.list) {
          const cs = cities.filter((ci) => ci.list.some((x) => r.list!.includes(x.id)))
          if (cs.length) {
            list = { ids: r.list, at: [sum(cs.map((ci) => ci.at[0])) / cs.length, sum(cs.map((ci) => ci.at[1])) / cs.length] }
            renderList()
          }
        }
        if (r.openId != null && servers.some((x) => x.id === r.openId)) openDetail(r.openId, el, false)
      }
      return lost
    },
    open: (id, from) => openDetail(id, from),
    keep() {
      return { z, cx, cy, moved, openId, list: list ? list.ids : null }
    },
    stop() {
      cancelAnimationFrame(raf)
      cancelAnimationFrame(anim)
      clearTimeout(idle)
      clearTimeout(hintT)
      ro.disconnect()
      roads.stop()
      document.removeEventListener('keydown', onKey)
    },
  }
}
