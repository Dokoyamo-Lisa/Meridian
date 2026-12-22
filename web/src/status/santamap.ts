// The Silent Night look's world: the servers as presents on a map under snow, and Santa on his round
// between them. The status page (silent.ts) and the panel's overview (pages/SantaMap.tsx) both show it.
import './santamap.css'
import { t } from '../i18n.ts'
import { dayLevel } from './avail'
import { h } from './dom'
import { availText, dur } from './fmt'
import { type FwMap, fwMap, type MapKeep } from './fwmap'
import { drawSnow } from './fwpost'
import { WORLD } from './fwroads'
import { santaRoads } from './santa'
import type { StatusServer } from './types'

// a server's last 30 days as a row of windows, lit where nothing was down
export function nights(sv: StatusServer): HTMLElement {
  const av = sv.availability
  const row = h('div.sn-nights', { role: 'img', 'aria-label': t('{name}: {pct} available over 30 days', { name: sv.name, pct: availText(av?.d30) }) })
  av?.days.forEach((v, d) => {
    const mins = av.down?.[d]
    const lv = av.down ? dayLevel(av.down[d]) : v == null ? 'none' : v >= 99.9 ? 'good' : v >= 99 ? 'warn' : 'crit'
    row.append(h('i', { 'data-level': lv, title: mins ? t('Offline for {dur}', { dur: dur(mins * 60) }) : null }))
  })
  return row
}

export function santaMap(o: { number: (sv: StatusServer) => number; keep?: MapKeep | null; more?: { label: string; go: (id: number) => void } }): FwMap {
  const day = document.documentElement.dataset.face !== 'night'
  const m = fwMap({
    ...o,
    day,
    still: () => window.matchMedia('(prefers-reduced-motion: reduce)').matches,
    colour: () => (day ? '#1f5bb8' : '#9cc6ff'),
    track: nights,
    skin: { frame: WORLD, land: drawSnow, roads: santaRoads, sheet: true },
  })
  m.el.classList.add('sn-map')
  return m
}
