// The Farewell Letter look's status page (farewell.css). Everything is blue, except love: the page has
// two faces, as the device is set - by day a cyanotype on paper in Prussian blue, by night the city with
// its lit windows - and crimson only for what matters most (now, a heartbeat, a server that is away).
//
// Like the Stranding look it hides the page's own overview and builds its own from the same data, under
// the page's own header:
// Both faces are laid out alike - the count, four figures, the world with a road from the panel to each
// city, the servers with their 30 days, and two panels of events - and tell it differently:
//   day    letters: a cyanotype band, a postal map printed in blue (fwpost.ts) with letters going to and
//          fro on its post routes (fwroads.ts), each server a strip of 30 stamps, one a day, cancelled
//          in crimson where it went down, and two letters on ruled paper for the events
//   night  the city: the count on a sign, the world at night with roads of light (fwroads.ts), each
//          server a line of 30 stations, one a day, and two departure boards
// It gets nothing the visitor may not see: no data while the overview is private, no events while
// those are, and it never shows addresses.
import { type Face, faceNow } from '../face.ts'
import { t } from '../i18n.ts'
import { dayLevel } from './avail'
import { brand, logoSrc, markPieces } from '../mark'
import { clear, h, s, setText } from './dom'
import { availText, bytes, dayLabel, dur, hm, md, now, placeOf, rate } from './fmt'
import { type FwMap, type MapKeep, fwMap } from './fwmap'
import type { Availability, StatusPayload, StatusServer } from './types'

export interface FarewellFlags {
  events: boolean
}
type Level = (sv: StatusServer) => string

const on = () => document.documentElement.dataset.theme === 'farewell'
const still = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches
const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))
const sum = (xs: number[]) => xs.reduce((a, x) => a + x, 0)

// the metro lines' colours at night, one per server in the order the page lists them; a server that is
// away runs grey
const LINES = ['#6fa8ff', '#46d0e4', '#8e8bff', '#d3e3ff', '#7fd8c0', '#a9c8ff', '#b7a6ff', '#5fb8e8']
const AWAY = '#56637e'
const lineOf = (i: number) => LINES[i % LINES.length]

let app: HTMLElement | null = null
let face: Face = 'day'
let last: { p: StatusPayload | null; level: Level; flags: FarewellFlags } | null = null
let clockTimer = 0

// value and unit apart, as the figures set them ("312 MB/s" -> ["312", "MB/s"])
function vu(x: string): [string, string] {
  const i = x.lastIndexOf(' ')
  return i < 0 ? [x, ''] : [x.slice(0, i), x.slice(i + 1)]
}

// a day's level on a server's 30 days: by its minutes down where the panel sends them
function dayOf(av: Availability | null, i: number): string {
  if (!av) return 'none'
  if (av.down) return dayLevel(av.down[i])
  const v = av.days[i]
  return v == null ? 'none' : v >= 99.9 ? 'good' : v >= 99 ? 'warn' : 'crit'
}

// outages over the last 30 days, from the events: how many, and the longest (a server away now counts
// until now)
function outages(p: StatusPayload) {
  const evs = (p.events || []).slice().sort((a, b) => a.t - b.t)
  const since = now() - 30 * 86400
  const open = new Map<number, number>()
  let count = 0
  let longest = 0
  const back = new Map<number, number>() // the last outage's length, by server
  for (const e of evs) {
    if (e.kind === 'offline') {
      open.set(e.server_id, e.t)
      if (e.t >= since) count++
    } else {
      const from = open.get(e.server_id)
      if (from != null) {
        longest = Math.max(longest, e.t - from)
        back.set(e.server_id, e.t - from)
        open.delete(e.server_id)
      }
    }
  }
  for (const sv of p.servers) if (!sv.online && sv.since) longest = Math.max(longest, now() - sv.since)
  return { count, longest, back }
}

// ================================================================ the page

function sectionHead(id: string, title: string, tag: string, extra?: Node) {
  return h('div.fw-sh', h('div.fw-sh-l', h('h2', { id }, title), tag ? h('span.fw-tag', tag) : null), extra || null)
}

function build(): HTMLElement {
  const night = face === 'night'
  const el = h(
    'div#fwApp.fw-app',
    { 'data-face': face },
    h(
      'section.fw-hero',
      { 'aria-labelledby': 'fwCount' },
      h('div.fw-hero-in', h('p.fw-date#fwDate'), h('h1.fw-count#fwCount', { 'aria-live': 'polite' }), h('p.fw-sub#fwSub'), h('p.fw-maint#fwMaint', { hidden: true })),
    ),
    h(
      'div.fw-body',
      h('section.fw-figs#fwFigs', { 'aria-label': t('Summary') }),
      h(
        'section.fw-net#fwNet',
        { 'aria-labelledby': 'fwNetH' },
        sectionHead('fwNetH', t('The network'), '', h('div.fw-legend', h('span.k-dn', t('Download')), h('span.k-up', t('Upload')))),
        h('div#fwMapHost'),
        h('p.fw-nowhere#fwNowhere', { hidden: true }),
      ),
      h(
        'section.fw-servers#fwServers',
        { 'aria-labelledby': 'fwSvH' },
        night ? null : h('img.fw-petal', { src: '/farewell/petal.webp', alt: '', 'aria-hidden': 'true' }),
        sectionHead('fwSvH', t('Servers'), t('Last 30 days')),
        h('div#fwSvList'),
      ),
      h('section.fw-events#fwEvents', { 'aria-labelledby': 'fwEvH' }, sectionHead('fwEvH', t('Events'), ''), h('div#fwEvList')),
    ),
    h('footer.fw-foot#fwFoot'),
  )
  // the page's credits, as they are
  const foot = document.querySelector('footer.foot')
  if (foot) el.querySelector('#fwFoot')?.append(...Array.from(foot.cloneNode(true).childNodes))
  return el
}

let opened = false // the page has played its opening once; a new face or language does not again

function mount() {
  if (app) return
  face = faceNow()
  app = build()
  if (!opened) opening()
  ;(document.querySelector('nav.mnav') || document.querySelector('header.top'))?.after(app)
  if (!app.isConnected) document.body.append(app)
  mountBrand()
  clockTimer = window.setInterval(tick, 1000)
  tick()
  window.addEventListener('scroll', spySoon, { passive: true })
  spy()
}

function unmount() {
  if (!app) return
  clearInterval(clockTimer)
  fmap?.stop()
  fmap = null
  app.remove()
  app = null
  document.querySelector('.fw-brand')?.remove()
  window.removeEventListener('scroll', spySoon)
  document.querySelectorAll('.nav a[data-fw], .mnav a[data-fw]').forEach((a) => a.removeAttribute('data-fw'))
}

// the opening, played once as the loading screen leaves: by day the print develops and the page is laid
// down under it, line by line; by night the city's lights come on, then its sign (farewell.css)
function opening() {
  opened = true
  if (still() || !app) return
  const play = () => {
    if (!app) return
    app.classList.remove('fw-wait')
    app.classList.add('fw-open')
    window.setTimeout(() => app?.classList.remove('fw-open'), 3400)
  }
  const boot = document.getElementById('boot')
  if (!boot) return play()
  // under the loading screen the page waits, unseen, for it to go
  app.classList.add('fw-wait')
  const gone = () => !boot.isConnected || boot.classList.contains('fading')
  const mo = new MutationObserver(() => {
    if (!gone()) return
    mo.disconnect()
    play()
  })
  mo.observe(boot, { attributes: true, attributeFilter: ['class'] })
  mo.observe(document.body, { childList: true })
  window.setTimeout(() => {
    mo.disconnect()
    if (app?.classList.contains('fw-wait')) play()
  }, 15000)
}

// ---------------------------------------------------------------- the header

// the panel's mark and name at the left of the header, as the page's own title
function mountBrand() {
  const left = document.querySelector('header.top .top-l')
  if (!left || left.querySelector('.fw-brand')) return
  let mark: Element
  if (brand.custom) mark = h('img.fw-brand-m', { src: logoSrc(), alt: '', 'aria-hidden': 'true', draggable: 'false' })
  else {
    mark = s('svg', { class: 'fw-brand-m umb-mark', viewBox: '0 0 24 24', 'aria-hidden': 'true', focusable: 'false' })
    markPieces().forEach((w) => mark.append(s('path', { d: w.d, fill: w.fill })))
  }
  const a = h('a.fw-brand', { href: '#/' }, mark, h('span.fw-brand-t'))
  a.addEventListener('click', (e) => {
    if (!sameView()) return
    e.preventDefault()
    goTo('overview')
  })
  left.prepend(a)
  nameBrand()
}
function nameBrand() {
  const el = document.querySelector('.fw-brand-t')
  if (!el) return
  const name = last?.p?.title || document.title.split('·')[0].trim() || 'Rosélune'
  setText(el as HTMLElement, name)
  document.querySelector('.fw-brand')?.setAttribute('aria-label', name)
}

// the overview, the servers and the events are one page here: the header's links go to their part of
// it, and the link of the part in view is marked as the reader scrolls
const PARTS = ['overview', 'servers', 'events'] as const
type Part = (typeof PARTS)[number]
const sameView = () => (PARTS as readonly string[]).includes(document.body.dataset.view || '')
const partEl = (v: Part) => (v === 'servers' ? document.getElementById('fwServers') : v === 'events' ? document.getElementById('fwEvents') : null)
function headerH() {
  const top = document.querySelector('header.top') as HTMLElement | null
  const mnav = document.querySelector('nav.mnav') as HTMLElement | null
  return (top?.offsetHeight || 0) + (mnav && getComputedStyle(mnav).display !== 'none' ? mnav.offsetHeight : 0)
}
function goTo(v: Part) {
  const el = partEl(v)
  const y = el && !el.hidden ? el.getBoundingClientRect().top + window.scrollY - headerH() - 8 : 0
  window.scrollTo({ top: Math.max(0, y), behavior: still() ? 'auto' : 'smooth' })
  // the address follows without the panel's router laying the page out again
  history.replaceState(history.state, '', v === 'overview' ? '#/' : `#/${v}`)
  mark(v)
}
function mark(v: Part) {
  document.querySelectorAll<HTMLAnchorElement>('.nav a[data-view], .mnav a[data-view]').forEach((a) => {
    if (!(PARTS as readonly string[]).includes(a.dataset.view || '')) return
    a.dataset.fw = '1'
    if (a.dataset.view === v) a.setAttribute('aria-current', 'page')
    else a.removeAttribute('aria-current')
  })
}
let spyRaf = 0
function spySoon() {
  if (!spyRaf) spyRaf = requestAnimationFrame(spy)
}
function spy() {
  spyRaf = 0
  if (!app || !sameView()) return
  const line = headerH() + window.innerHeight * 0.3
  let v: Part = 'overview'
  for (const p of ['servers', 'events'] as const) {
    const el = partEl(p)
    if (el && !el.hidden && el.offsetParent && el.getBoundingClientRect().top < line) v = p
  }
  // the page's foot reached: the last part is the one in view
  if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) {
    const ev = partEl('events')
    if (ev && !ev.hidden && ev.offsetParent) v = 'events'
  }
  mark(v)
}
document.addEventListener('click', (e) => {
  if (!app || !on() || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
  const a = (e.target as Element | null)?.closest<HTMLAnchorElement>('.nav a[data-view], .mnav a[data-view]')
  const v = a?.dataset.view as Part | undefined
  if (!a || !v || !(PARTS as readonly string[]).includes(v) || !sameView()) return
  e.preventDefault()
  goTo(v)
})

function tick() {
  const d = document.getElementById('cDate')?.textContent?.trim() || dayLabel(now())
  setText(app?.querySelector('#fwDate') || null, `${d} — ${hm(now())}`)
}

// the panel's router picks a view; the page's sections stand for the servers and the events
function followView() {
  if (!app) return
  const v = document.body.dataset.view || 'overview'
  if (v === 'servers' || v === 'events') requestAnimationFrame(() => goTo(v))
  else spy()
}

function sync() {
  if (on()) {
    // a new face is a new page in the same place
    const y = window.scrollY
    const turned = !!app && face !== faceNow()
    // the map keeps its view, its list and its details across the turn
    if (turned) mapKeep = fmap?.keep() || null
    if (turned) unmount()
    mount()
    if (last) update(last.p, last.level, last.flags)
    if (turned) window.scrollTo(0, y)
  } else unmount()
}

export function startFarewell() {
  new MutationObserver(sync).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-face'] })
  new MutationObserver(followView).observe(document.body, { attributes: true, attributeFilter: ['data-view'] })
  sync()
}

// farewellUpdate takes the status as the page sends it, on every update and live tick
export function farewellUpdate(p: StatusPayload | null, level: Level, flags: FarewellFlags) {
  last = { p, level, flags }
  if (!on() || !app) return
  update(p, level, flags)
}

export function refreshFarewellLang() {
  if (!on() || !app) return
  mapKeep = fmap?.keep() || null
  unmount()
  sync()
}

function update(p: StatusPayload | null, level: Level, flags: FarewellFlags) {
  if (!app) return
  nameBrand()
  app.classList.toggle('fw-private', !p)
  renderHero(p, level)
  if (!p) return
  renderFigs(p, flags)
  renderMap(p)
  renderLines(p)
  renderEvents(p, flags)
}

// ---------------------------------------------------------------- the hero and the figures

function renderHero(p: StatusPayload | null, level: Level) {
  if (!app) return
  const count = app.querySelector('#fwCount') as HTMLElement
  const sub = app.querySelector('#fwSub') as HTMLElement
  const mt = app.querySelector('#fwMaint') as HTMLElement
  if (!p) {
    setText(count, document.title.split('·')[0].trim() || t('Status'))
    setText(sub, t('The servers are not shown here. Sign in to see your own.'))
    mt.hidden = true
    return
  }
  const n = p.servers.length
  const down = p.servers.filter((x) => !x.online)
  const warn = p.servers.filter((x) => x.online && level(x) === 'warn')
  setText(count, !n ? t('No servers yet') : down.length === n ? t('All offline') : t('{n} online', { n: n - down.length }))
  let line = ''
  if (!n) line = ''
  else if (down.length === 1) line = t('{name} has been offline for {dur} · the rest are running normally', { name: down[0].name, dur: dur(down[0].since ? now() - down[0].since : 0) })
  else if (down.length > 1 && down.length < n) line = t('{n} offline · the rest are running normally', { n: down.length })
  else if (warn.length === 1) line = t('{name} needs a look', { name: warn[0].name })
  else if (warn.length > 1) line = t('{n} servers need a look', { n: warn.length })
  else if (!down.length) line = t('All running normally')
  sub.dataset.level = down.length ? 'crit' : warn.length ? 'warn' : ''
  setText(sub, line)
  mt.hidden = !p.maintenance
  setText(mt, p.maintenance || '')
}

function renderFigs(p: StatusPayload, flags: FarewellFlags) {
  const box = app?.querySelector('#fwFigs') as HTMLElement | null
  if (!box) return
  const n = p.servers.length
  const down = p.servers.filter((x) => !x.online)
  const up = sum(p.servers.map((x) => x.speed?.up || 0))
  const dn = sum(p.servers.map((x) => x.speed?.down || 0))
  const d30s = p.servers.map((x) => x.availability?.d30).filter((x): x is number => x != null)
  const d30 = d30s.length ? sum(d30s) / d30s.length : null
  const out = outages(p)
  const fig = (label: string, v: string, unit: string, note: string, lv = '') =>
    h('div.fw-fig', { 'data-level': lv }, h('div.fw-fig-l', label), h('div.fw-fig-v', v, unit ? h('span.fw-u', unit) : null), h('div.fw-fig-s', note))
  const [rv, ru] = vu(rate(up + dn))
  const [tv, tu] = vu(bytes(p.totals.today || 0))
  const [av, au] = d30 == null ? ['—', ''] : vu(availText(d30).replace('%', ' %'))
  clear(box).append(
    fig(t('Servers online'), String(n - down.length), `/ ${n}`, down.length ? t('{names} offline', { names: down.map((x) => x.name).join(', ') }) : '', down.length ? 'crit' : ''),
    fig(t('Moving now'), rv, ru, t('Down {dn} · Up {up}', { dn: rate(dn), up: rate(up) })),
    fig(t('Carried today'), tv, tu, ''),
    fig(
      t('Last 30 days'),
      av,
      au,
      !flags.events ? t('Available') : out.count ? t('{n} outages, the longest {dur}', { n: out.count, dur: dur(out.longest) }) : t('No outages'),
    ),
  )
}

// ---------------------------------------------------------------- the map (fwmap.ts)

let fmap: FwMap | null = null
let mapKeep: MapKeep | null = null
let listed = new Map<number, number>() // each server's place in the page's list
let peakNow = 1

function renderMap(p: StatusPayload) {
  const host = app?.querySelector('#fwMapHost') as HTMLElement | null
  const nowhere = app?.querySelector('#fwNowhere') as HTMLElement | null
  if (!host || !nowhere) return
  listed = new Map(p.servers.map((x, i) => [x.id, i]))
  peakNow = Math.max(1, ...p.servers.map(speedOf))
  if (!fmap) {
    fmap = fwMap({
      day: face === 'day',
      keep: mapKeep,
      still,
      number: (sv) => (listed.get(sv.id) ?? 0) + 1,
      colour: (sv) => lineOf(listed.get(sv.id) ?? 0),
      track: daysTrack,
    })
    host.replaceChildren(fmap.el)
    mapKeep = null
  }
  const lost = fmap.update(p)
  nowhere.hidden = !lost
  setText(nowhere, lost === 1 ? t('One server has no place on the map yet.') : t('{n} servers have no place on the map yet.', { n: lost }))
}

// ---------------------------------------------------------------- each server: a line of stations by night, a strip of stamps by day

// a share of 100 in ten cells; a share of the busiest server's traffic (plain) is never a warning
function meter(label: string, v: number | undefined | null, text?: string, plain = false) {
  const lit = v == null ? 0 : Math.round(clamp(v, 0, 100) / 10)
  const lv = v == null || plain ? '' : v >= 90 ? 'crit' : v >= 75 ? 'warn' : ''
  const cells = h('span.fw-cells', { 'aria-hidden': 'true' })
  for (let i = 0; i < 10; i++) cells.append(h('i', { class: i < lit ? 'on' : '' }))
  return h('div.fw-meter', { 'data-level': lv }, h('span.fw-ml', label), cells, h('span.fw-mv', text ?? (v == null ? '—' : `${Math.round(v)}%`)))
}

const speedOf = (sv: StatusServer) => (sv.online ? (sv.speed?.up || 0) + (sv.speed?.down || 0) : 0)

// a server's 30 days: a line of stations by night, a strip of stamps by day, with the longest of its
// recent outages written over them
function daysTrack(sv: StatusServer) {
  const av = sv.availability
  const n = av?.days.length || 0
  const sp = speedOf(sv)
  const peak = peakNow
  const stops = h('div.fw-stops')
  for (let d = 0; d < n; d++) {
    const lv = dayOf(av, d)
    const today = d === n - 1
    const cls = today ? (sv.online ? 'now' : 'lost') : lv
    const mins = av?.down?.[d]
    stops.append(h('i', { class: 'fw-stop', 'data-level': cls, title: mins ? t('Offline for {dur}', { dur: dur(mins * 60) }) : null }))
  }
  // the first day it was there: the line starts faint before it
  let first = 0
  while (first < n && dayOf(av, first) === 'none') first++
  const rail = h(
    'div.fw-rail',
    { style: `--th:${(2 + 5 * Math.sqrt(sp / peak)).toFixed(1)}px;--from:${n ? (first / n) * 100 : 0}%` },
    stops,
    sv.online && sp > 0 && !still() ? h('i.fw-train', { style: `--dur:${clamp(18 - Math.log2(1 + sp / 50000) * 1.6, 3.5, 18).toFixed(1)}s` }) : null,
  )
  return h('div.fw-track-r', { role: 'img', 'aria-label': t('{name}: {pct} available over 30 days', { name: sv.name, pct: availText(av?.d30) }) }, rail)
}

function renderLines(p: StatusPayload) {
  const box = app?.querySelector('#fwSvList') as HTMLElement | null
  if (!box) return
  if (!p.servers.length) {
    clear(box).append(h('p.fw-quiet', t('No servers yet')))
    return
  }
  peakNow = Math.max(1, ...p.servers.map(speedOf))
  const peak = peakNow
  const rows = p.servers.map((sv, i) => {
    const sp = speedOf(sv)
    const col = sv.online ? lineOf(i) : AWAY
    const bw = sv.bandwidth?.limit ? (sv.bandwidth.used / sv.bandwidth.limit) * 100 : null
    return h(
      'div.fw-line',
      // by day today's stamp beats as fast as its traffic
      { style: `--lc:${col};--beat:${clamp(4.4 - Math.log2(1 + sp / 50000) * 0.36, 1.1, 4.4).toFixed(2)}s`, 'data-on': sv.online ? '1' : '0' },
      h('a.fw-ln', { href: `#/s/${sv.id}` }, h('span.fw-roundel', { 'aria-hidden': 'true' }, String(i + 1)), h('span', h('b', sv.name), h('small', sv.online ? placeOf(sv.city, sv.cc) : t('Offline for {dur}', { dur: dur(sv.since ? now() - sv.since : 0) })))),
      daysTrack(sv),
      h(
        'div.fw-meters',
        meter(t('CPU'), sv.online ? sv.sys?.cpu : null),
        meter(t('Memory'), sv.online ? sv.sys?.mem : null),
        meter(t('Disk'), sv.online ? sv.sys?.disk : null),
        bw != null ? meter(t('Data'), bw) : meter(t('Now'), sv.online ? (sp / peak) * 100 : null, sv.online ? rate(sp) : '—', true),
      ),
    )
  })
  clear(box).append(...rows)
}

// ---------------------------------------------------------------- the events

function renderEvents(p: StatusPayload, flags: FarewellFlags) {
  const box = app?.querySelector('#fwEvList') as HTMLElement | null
  const sec = app?.querySelector('#fwEvents') as HTMLElement | null
  if (!box || !sec) return
  const names = new Map(p.servers.map((x) => [x.id, x.name]))
  const evs = flags.events ? (p.events || []).slice().sort((a, b) => b.t - a.t).slice(0, 12) : []
  const out = outages(p)
  clear(box)
  // two boards by night, two letters by day: the latest, and this month
  sec.hidden = false
  const d30s = p.servers.map((x) => x.availability?.d30).filter((x): x is number => x != null)
  const carried = sum(Object.values(p.history || {}).map((xs) => sum(xs)))
  const row = (k: string, v: string, lv = '') => h('div.fw-br', { 'data-level': lv }, h('span', k), h('b.fw-led', v))
  const latest = flags.events
    ? h(
        'div.fw-board',
        h('h3', t('Latest')),
        evs.length
          ? evs.slice(0, 8).map((e) =>
              h(
                'div.fw-br.fw-ev',
                { 'data-level': e.kind === 'offline' ? 'crit' : '' },
                h('time.fw-led', `${md(e.t)} ${hm(e.t)}`),
                h('span', names.get(e.server_id) || t('A server')),
                h('b.fw-led', e.kind === 'offline' ? t('Offline') : t('Back online')),
              ),
            )
          : h('p.fw-quiet', t('Nothing has gone down in the last 30 days.')),
      )
    : null
  const month = h(
    'div.fw-board',
    h('h3', t('Last 30 days')),
    row(t('Available'), d30s.length ? availText(sum(d30s) / d30s.length) : '—'),
    flags.events ? row(t('Outages'), String(out.count), out.count ? 'crit' : '') : null,
    flags.events && out.longest ? row(t('The longest'), dur(out.longest)) : null,
    row(t('Carried'), bytes(carried)),
  )
  box.append(h('div.fw-boards', latest, month))
}
