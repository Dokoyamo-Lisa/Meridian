// A ping monitor's latest from one server, as the Ping page shows it: the last round decides
// whether there is an answer now; the hour's loss is said as the hour's.

import { currentLang, t } from './i18n.ts'

export interface Latest {
  avg_ms: number
  last_loss: number
  loss: number
}

export function latestText(l: Latest): { text: string; cls: 'good' | 'warn' | 'crit' } {
  const now = l.last_loss >= 0.999 ? t('no answer') : t('{ms} ms', { ms: l.avg_ms.toFixed(1) })
  const hour = l.loss > 0 && l.loss < 0.999 ? ' · ' + t('{pct}% lost in the last hour', { pct: Math.round(l.loss * 100) }) : ''
  const cls = l.last_loss >= 0.999 || l.loss >= 0.5 ? 'crit' : l.loss > 0 ? 'warn' : 'good'
  return { text: now + hour, cls }
}

// How often a monitor measures: the usual choices; the API takes any 10..3600 seconds.
export const EVERY: [number, string][] = [
  [10, '10 s'],
  [30, '30 s'],
  [60, '1 min'],
  [300, '5 min'],
  [900, '15 min'],
  [3600, '1 h'],
]

export const everyText = (s: number) =>
  s === 3600 ? t('1 h') : s % 60 ? t('{n} s', { n: s }) : t('{n} min', { n: s / 60 })

// everyOptions are the choices the edit dialog offers: the usual ones and, for a monitor set to
// another interval (through the API), that one too - selected as it is, never shown as another.
export function everyOptions(own: number | undefined): [number, string][] {
  const base: [number, string][] = currentLang() === 'en' ? EVERY : EVERY.map(([s]) => [s, everyText(s)])
  if (!own || base.some((e) => e[0] === own)) return base
  return [...base, [own, everyText(own)] as [number, string]].sort((a, b) => a[0] - b[0])
}
