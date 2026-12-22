// Actions a server's agent carries out for the panel, and what they found.

import { get, post } from './api'
import { t } from './i18n.ts'

/** Polls a queued server action until the agent reports back. */
export async function waitAction(id: number, timeoutMs = 90000): Promise<{ status: string; output: string }> {
  const end = Date.now() + timeoutMs
  while (Date.now() < end) {
    const r = await get<{ status: string; output: string }>(`/api/actions/${id}`)
    if (r.status !== 'pending') return r
    await new Promise((res) => setTimeout(res, 1500))
  }
  return { status: 'timeout', output: t('The agent has not answered yet - check again in a minute.') }
}

interface HopView {
  from: string
  to: string
  action: number
  why?: string
}

/** What a check of one way found: every hop reached and how long they took together, or what is wrong. */
export interface WayResult {
  state: 'ok' | 'bad' | 'unknown'
  ms: number
  text: string
}

/** Tries every hop of a protocol's main way (0) and its backups (1, 2, …) from the servers themselves. */
export async function checkLine(node: number): Promise<Map<number, WayResult>> {
  const r = await post<{ ways: { rank: number; hops: HopView[]; why?: string }[] }>(`/api/nodes/${node}/check-line`)
  const ids = [...new Set(r.ways.flatMap((w) => w.hops.map((h) => h.action)))].filter(Boolean)
  const found = new Map(
    await Promise.all(
      ids.map(async (id): Promise<[number, { ok: boolean; ms?: number; error?: string; unknown?: boolean }]> => {
        const a = await waitAction(id, 40000)
        if (a.status !== 'done') return [id, { ok: false, unknown: true, error: a.output.includes('unknown action') ? t('its agent is too old for this check') : a.output }]
        return [id, JSON.parse(a.output)]
      }),
    ),
  )
  return new Map(
    r.ways.map((w): [number, WayResult] => {
      if (w.why) return [w.rank, { state: 'bad', ms: 0, text: w.why }]
      const hops = w.hops.map((h) => ({ h, x: found.get(h.action) }))
      const bad = hops.find(({ x }) => x && !x.ok && !x.unknown)
      if (bad) return [w.rank, { state: 'bad', ms: 0, text: `${bad.h.from} → ${bad.h.to}: ${bad.x!.error}` }]
      const open = hops.find(({ x }) => !x || x.unknown)
      if (open) return [w.rank, { state: 'unknown', ms: 0, text: `${open.h.from} → ${open.h.to}: ${open.x?.error || open.h.why}` }]
      const ms = hops.reduce((a, { x }) => a + (x!.ms || 0), 0)
      return [w.rank, { state: 'ok', ms, text: hops.map(({ h, x }) => `${h.from} → ${h.to} ${x!.ms} ms`).join(' · ') }]
    }),
  )
}
