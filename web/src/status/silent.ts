// The Silent Night look's status page (silent.css): one night, from the sky down to home; or its morning
// (face.ts; one page, the styles turn it).
//
// Like the Farewell Letter look it hides the page's own overview and builds its own from the same data:
//   the world     fills the first window: the last 30 days as a string of lights over it, a bulb a day,
//                 lit when nothing went down, dark when something did, today a star; the servers as
//                 presents on the map, with Santa on his round (santamap.ts); under it one line that
//                 says how the night is, and three figures
//   the servers   every one on a line of its own, those without a place on the map too
//   home          the village by the frozen lake, two people on the ice, and the latest events in the sky
// It gets nothing the visitor may not see: no data while the overview is private, no events while those
// are, and it never shows addresses.
import { t } from '../i18n.ts'
import { dayLevel } from './avail'
import { clear, h, s, setText } from './dom'
import { availText, bytes, dayLabel, dur, hm, isoMD, localTime, md, now, nowDate, placeOf, rate } from './fmt'
import type { FwMap, MapKeep } from './fwmap'
import { headerParts, playOpening } from './onepage'
import { santaMap } from './santamap'
import type { StatusPayload, StatusServer } from './types'

interface Flags {
  events: boolean
}
type Level = (sv: StatusServer) => string

const on = () => document.documentElement.dataset.theme === 'silentnight'
const sum = (xs: number[]) => xs.reduce((a, x) => a + x, 0)
let app: HTMLElement | null = null
let last: { p: StatusPayload | null; level: Level; flags: Flags } | null = null
let clock = 0
let opened = false // the opening has played; a new language does not play it again

const $id = (id: string) => document.getElementById(id)
const head = headerParts({
  on: () => on() && !!app,
  part: (v) => (v === 'servers' ? $id('snList') : v === 'events' ? $id('snHome') : null),
  name: () => last?.p?.title || '',
})

const numberOf = (sv: StatusServer) => (last?.p?.servers.findIndex((x) => x.id === sv.id) ?? 0) + 1

// ================================================================ the page

function build(): HTMLElement {
  const el = h(
    'div#snApp.sn-app',
    h(
      'section.sn-world',
      { 'aria-labelledby': 'snCount' },
      h('div.sn-heaven', { 'aria-hidden': 'true' }, h('i'), h('i')),
      h('div.sn-lights#snLights', { role: 'group', 'aria-label': t('Last 30 days') }),
      h('div.sn-map-box#snWorld'),
      h('div.sn-words', h('p.sn-date#snDate'), h('h1.sn-count#snCount', { 'aria-live': 'polite' }), h('p.sn-sub#snSub'), h('p.sn-maint#snMaint', { hidden: true })),
      h('div.sn-figs#snFigs', { role: 'group', 'aria-label': t('Summary') }),
    ),
    h(
      'section.sn-list#snList',
      { 'aria-labelledby': 'snListH' },
      h('h2#snListH', t('Servers')),
      h('div.sn-cols', { 'aria-hidden': 'true' }, h('span'), h('span', t('Receiving')), h('span', t('Sending')), h('span', t('Available, 30 days'))),
      h('div#snRows'),
    ),
    h(
      'section.sn-home#snHome',
      { 'aria-label': t('Latest') },
      h('div.sn-view', { 'aria-hidden': 'true' }, h('i.sn-glow')),
      h('div.sn-snow', { 'aria-hidden': 'true' }, h('i'), h('i')),
      h('div.sn-news#snNews', h('h2', t('Latest')), h('ul#snNewsList')),
      h('footer.sn-foot#snFoot'),
    ),
  )
  const foot = document.querySelector('footer.foot') // the page's credits, as they are
  if (foot) el.querySelector('#snFoot')?.append(...Array.from(foot.cloneNode(true).childNodes))
  return el
}

function mount() {
  if (app) return
  app = build()
  if (!opened) {
    opened = true
    playOpening(() => app, 'sn', 3200)
  }
  ;(document.querySelector('nav.mnav') || document.querySelector('header.top'))?.after(app)
  if (!app.isConnected) document.body.append(app)
  mountMap()
  head.mount()
  window.addEventListener('scroll', onScroll, { passive: true })
  onScroll()
  sizes.observe($id('snLights') as HTMLElement)
  clock = window.setInterval(tick, 1000)
  tick()
}

function unmount() {
  if (!app) return
  clearInterval(clock)
  unmountMap()
  window.removeEventListener('scroll', onScroll)
  document.documentElement.classList.remove('sn-under')
  sizes.disconnect()
  rows.clear()
  lightKey = ''
  told = null
  app.remove()
  app = null
  head.unmount()
}

// the header is bare over the first window's sky, and glass once something passes under it
const onScroll = () => document.documentElement.classList.toggle('sn-under', window.scrollY > 24)

function tick() {
  const d = $id('cDate')?.textContent?.trim() || dayLabel(now())
  setText($id('snDate'), `${d} · ${hm(now())}`)
}

function sync() {
  if (!on()) return unmount()
  mount()
  if (last) update(last.p, last.level, last.flags)
}

// the header's Servers and Events are parts of this page
function followView() {
  if (!app) return
  const v = document.body.dataset.view || 'overview'
  if (v === 'servers' || v === 'events') requestAnimationFrame(() => head.goTo(v))
  else head.spy()
}

export function startSilent() {
  new MutationObserver(sync).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  new MutationObserver(followView).observe(document.body, { attributes: true, attributeFilter: ['data-view'] })
  // the map is painted for its face
  new MutationObserver(() => {
    if (!app) return
    unmountMap()
    mountMap()
    if (last?.p) map?.update(last.p)
  }).observe(document.documentElement, { attributes: true, attributeFilter: ['data-face'] })
  sync()
}

// silentUpdate takes the status as the page sends it, on every update and live tick
export function silentUpdate(p: StatusPayload | null, level: Level, flags: Flags) {
  last = { p, level, flags }
  if (on() && app) update(p, level, flags)
}

export function refreshSilentLang() {
  if (!on() || !app) return
  unmount()
  sync()
}

function update(p: StatusPayload | null, level: Level, flags: Flags) {
  if (!app) return
  head.name()
  app.classList.toggle('sn-private', !p)
  renderSky(p, level)
  if (!p) return
  renderFigs(p)
  map?.update(p)
  renderLights(p)
  renderRows(p, level)
  renderNews(p, flags)
}

// ---------------------------------------------------------------- the sky and the figures

function renderSky(p: StatusPayload | null, level: Level) {
  const mt = $id('snMaint') as HTMLElement
  const sub = $id('snSub') as HTMLElement
  if (!p) {
    setText($id('snCount'), document.title.split('·')[0].trim() || t('Status'))
    setText(sub, t('The servers are not shown here. Sign in to see your own.'))
    mt.hidden = true
    return
  }
  const n = p.servers.length
  const down = p.servers.filter((x) => !x.online)
  const warn = p.servers.filter((x) => x.online && level(x) === 'warn')
  setText($id('snCount'), !n ? t('No servers yet') : down.length === n ? t('Every light is out') : down.length > 1 ? t('{n} lights are out', { n: down.length }) : down.length ? t('One light is out') : t('All is calm'))
  let line = ''
  if (down.length === 1 && n > 1) line = t('{name} has been offline for {dur} · the rest are running normally', { name: down[0].name, dur: dur(down[0].since ? now() - down[0].since : 0) })
  else if (down.length > 1 && down.length < n) line = t('{n} offline · the rest are running normally', { n: down.length })
  else if (warn.length === 1) line = t('{name} needs a look', { name: warn[0].name })
  else if (warn.length > 1) line = t('{n} servers need a look', { n: warn.length })
  else if (n && down.length === n) line = t('All offline')
  else if (n && !down.length) line = `${t('{n} online', { n })} · ${t('All running normally')}`
  sub.dataset.level = down.length ? 'crit' : warn.length ? 'warn' : ''
  setText(sub, line)
  mt.hidden = !p.maintenance
  setText(mt, p.maintenance || '')
}

function renderFigs(p: StatusPayload) {
  const up = sum(p.servers.map((x) => x.speed?.up || 0))
  const dn = sum(p.servers.map((x) => x.speed?.down || 0))
  const d30 = p.servers.map((x) => x.availability?.d30).filter((x): x is number => x != null)
  const fig = (label: string, v: string, note = '') => h('div.sn-fig', h('small', label), h('b', v), note ? h('span', note) : null)
  clear($id('snFigs') as HTMLElement).append(
    fig(t('Moving now'), rate(up + dn), `↓ ${rate(dn)} · ↑ ${rate(up)}`),
    fig(t('Carried today'), bytes(p.totals.today || 0)),
    fig(t('Available, 30 days'), d30.length ? availText(sum(d30) / d30.length) : '—'),
  )
}

// ---------------------------------------------------------------- the world

let map: FwMap | null = null
let kept: MapKeep | null = null

function mountMap() {
  map = santaMap({ number: numberOf, keep: kept })
  $id('snWorld')?.append(map.el)
}
function unmountMap() {
  if (map) kept = map.keep()
  map?.stop()
  map?.el.remove()
  map = null
}

// ---------------------------------------------------------------- the servers, a line each

const rows = new Map<number, HTMLElement>()
function renderRows(p: StatusPayload, level: Level) {
  const box = $id('snRows') as HTMLElement
  const ids = new Set(p.servers.map((x) => x.id))
  for (const [id, el] of rows)
    if (!ids.has(id)) {
      el.remove()
      rows.delete(id)
    }
  p.servers.forEach((sv, i) => {
    let el = rows.get(sv.id)
    if (!el) {
      const b = h('button.sn-row', { type: 'button' }, h('i.sn-gift', { 'aria-hidden': 'true' }), h('b'), h('small'), h('span.sn-dn'), h('span.sn-up'), h('span.sn-30'))
      b.addEventListener('click', () => {
        map?.open(sv.id, b)
        window.scrollTo({ top: 0, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
      })
      rows.set(sv.id, (el = b))
    }
    if (box.children[i] !== el) box.insertBefore(el, box.children[i] || null)
    ;(el.firstElementChild as HTMLElement).style.setProperty('--g', String((i + 1) % 3))
    el.dataset.on = sv.online ? '1' : '0'
    el.dataset.level = level(sv)
    setText(el.querySelector('b'), sv.name)
    const local = sv.tz ? localTime(sv.tz, nowDate()) : ''
    setText(el.querySelector('small'), sv.online ? [placeOf(sv.city, sv.cc), local && t('{time} there', { time: local })].filter(Boolean).join(' · ') : t('Offline for {dur}', { dur: dur(sv.since ? now() - sv.since : 0) }))
    setText(el.querySelector('.sn-dn'), sv.online ? rate(sv.speed?.down || 0) : '—')
    setText(el.querySelector('.sn-up'), sv.online ? rate(sv.speed?.up || 0) : '—')
    setText(el.querySelector('.sn-30'), availText(sv.availability?.d30))
  })
}

// ---------------------------------------------------------------- the last 30 days, a string of lights

let lightKey = ''
let told: string | null = null // the day whose bulb was pressed: its words stay

interface Day {
  iso: string
  level: string
  downs: { name: string; mins: number }[]
}

const RANK = ['none', 'good', 'warn', 'crit']
function daysOf(p: StatusPayload): Day[] {
  return p.days.map((iso, i) => {
    let level = 'none'
    const downs: Day['downs'] = []
    for (const sv of p.servers) {
      const av = sv.availability
      const v = av?.days[i]
      const lv = av?.down ? dayLevel(av.down[i]) : v == null ? 'none' : v >= 99.9 ? 'good' : v >= 99 ? 'warn' : 'crit'
      if (RANK.indexOf(lv) > RANK.indexOf(level)) level = lv
      if (av?.down?.[i]) downs.push({ name: sv.name, mins: av.down[i] as number })
    }
    downs.sort((a, b) => b.mins - a.mins)
    return { iso, level, downs }
  })
}

const dayText = (d: Day) =>
  d.level === 'none'
    ? t('Nothing was measured on this day.')
    : d.downs.length
      ? d.downs.slice(0, 3).map((x) => t('{name} was offline for {dur}', { name: x.name, dur: dur(x.mins * 60) })).join(' · ') + (d.downs.length > 3 ? ` · +${d.downs.length - 3}` : '')
      : d.level === 'good'
        ? t('A silent night: nothing went down.')
        : t('A server was away for a while.')

function renderLights(p: StatusPayload) {
  const box = $id('snLights') as HTMLElement
  const days = daysOf(p)
  const key = JSON.stringify(days)
  if (key === lightKey) return
  lightKey = key
  const focus = (document.activeElement as HTMLElement | null)?.dataset.day
  const tag = h('p.sn-told#snTold', { 'aria-live': 'polite', hidden: true })
  const bulbs = days.map((d, i) => {
    const b = h('button.sn-bulb', { type: 'button', 'data-day': d.iso, 'data-level': d.level, 'aria-label': `${isoMD(d.iso)}: ${dayText(d)}`, style: `--i:${i}` }, h('i')) as HTMLButtonElement
    if (i === days.length - 1) b.classList.add('sn-star')
    b.addEventListener('pointerenter', (e) => e.pointerType === 'mouse' && say(d, b))
    b.addEventListener('pointerleave', () => restore(days))
    b.addEventListener('focus', () => say(d, b))
    b.addEventListener('blur', () => restore(days))
    b.addEventListener('click', () => {
      told = told === d.iso ? null : d.iso
      if (told) say(d, b)
      else restore(days)
    })
    return b
  })
  clear(box).append(s('svg', { class: 'sn-wire', 'aria-hidden': 'true' }, s('path')), ...bulbs, tag)
  hang()
  if (focus) (box.querySelector(`[data-day="${focus}"]`) as HTMLElement | null)?.focus({ preventScroll: true })
  restore(days)
}

// the words of a day, under its bulb
function say(d: Day, b: HTMLElement) {
  const tag = $id('snTold') as HTMLElement | null
  const box = $id('snLights')
  if (!tag || !box) return
  tag.hidden = false
  tag.dataset.level = d.level
  clear(tag).append(h('b', isoMD(d.iso)), ` ${dayText(d)}`)
  const x = b.offsetLeft + b.offsetWidth / 2
  const half = tag.offsetWidth / 2
  tag.style.left = `${Math.min(box.clientWidth - half - 14, Math.max(half + 14, x))}px`
  tag.style.top = `${b.offsetTop + b.offsetHeight + 8}px`
}
function restore(days: Day[]) {
  const d = days.find((x) => x.iso === told)
  const b = d && app?.querySelector<HTMLElement>(`.sn-bulb[data-day="${d.iso}"]`)
  if (d && b) return say(d, b)
  const tag = $id('snTold')
  if (tag) tag.hidden = true
}

// the wire hangs in even swags from side to side, and a bulb hangs on it every so far; on a phone the
// 30 days are two strings, one under the other
function hang() {
  const box = $id('snLights')
  const wire = box?.querySelector('.sn-wire')
  const W = box?.clientWidth || 0
  if (!box || !wire || !W) return
  const bulbs = [...box.querySelectorAll<HTMLElement>('.sn-bulb')]
  const lines = W < 620 ? 2 : 1
  const each = Math.ceil(bulbs.length / lines)
  const swags = W < 620 ? 1 : W < 1100 ? 2 : 3
  const sag = W < 620 ? 20 : 34
  const w = W / swags
  let path = ''
  for (let l = 0; l < lines; l++) {
    const y0 = 4 + l * 50
    for (let k = 0; k < swags; k++) path += `M${(k * w).toFixed(1)} ${y0}Q${((k + 0.5) * w).toFixed(1)} ${y0 + sag * 2} ${((k + 1) * w).toFixed(1)} ${y0}`
    bulbs.slice(l * each, (l + 1) * each).forEach((b, i) => {
      const x = ((i + 0.5) / each) * W
      const f = (x % w) / w
      b.style.left = `${x.toFixed(1)}px`
      b.style.top = `${(y0 + sag * 4 * f * (1 - f)).toFixed(1)}px`
    })
  }
  wire.querySelector('path')?.setAttribute('d', path)
}
const sizes = new ResizeObserver(hang)

// ---------------------------------------------------------------- the latest events

function renderNews(p: StatusPayload, flags: Flags) {
  const sec = $id('snNews') as HTMLElement
  sec.hidden = !flags.events
  if (!flags.events) return
  const names = new Map(p.servers.map((x) => [x.id, x.name]))
  const evs = (p.events || []).slice().sort((a, b) => b.t - a.t).slice(0, 5)
  clear($id('snNewsList') as HTMLElement).append(
    ...(evs.length
      ? evs.map((e) => h('li', { 'data-kind': e.kind }, h('b', names.get(e.server_id) || t('A server')), h('span', e.kind === 'offline' ? t('Offline') : t('Back online')), h('time', `${md(e.t)} ${hm(e.t)}`)))
      : [h('li.sn-quiet', t('Nothing has gone down in the last 30 days.'))]),
  )
}
