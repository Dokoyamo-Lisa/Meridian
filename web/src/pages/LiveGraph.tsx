// LiveGraph: who is on now, drawn as sessions - users on the left, the busiest first, servers on the
// right, a strand for every user on a server, as thick as what it carries now and with light running
// along it as fast. Finding someone among many: type part of a name, an address, a place or a
// network and the graph keeps only them (Enter opens the first); pointing at a user lights their
// servers, pointing at a server its users; choosing a user opens their card - their speed over the
// last minutes (kept while the page is open), each server and protocol, each address and where it is.
import '../drawbridge.css' // the route map's styles and the chips and tiles that share them: with the pages that use them
import { useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks'
import { mergeByAddress } from '../livegroup'
import { OnlineIP, SpeedView, bits, flag, ServerBrief } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Ago } from '../ui'

export interface LiveRow extends OnlineIP {
  user_id: number
  user: string
  ip_limit: number
  user_ips: number
}

interface UNode {
  id: number
  name: string
  rows: LiveRow[]
  ips: number
  limit: number
  up: number
  down: number
  servers: Map<number, { up: number; down: number; protocols: string[] }>
}
interface SNode {
  id: number
  name: string
  country: string
  users: number
  up: number
  down: number
}

type Order = 'speed' | 'name' | 'ips'

const UW = 250 // the users' column
const SW = 214 // the servers' column
const RH = 40 // a user's row
const PH = 32
const SH = 44 // a server's plate

// strands: as thick as the busiest makes the thickest, on a log scale so a quiet one still shows
const width = (v: number, max: number) => (v > 0 ? 1.2 + 5.3 * (Math.log10(1 + v / 1000) / Math.log10(1 + Math.max(max, 2000) / 1000)) : 1)
const pace = (v: number) => (v > 0 ? Math.max(0.5, 3.2 - Math.log10(1 + v / 1000) * 0.55) : 0)

function Spark(props: { values: number[]; w?: number; h?: number }) {
  const w = props.w || 64
  const h = props.h || 18
  const v = props.values.length > 1 ? props.values : [0, ...props.values, 0]
  const max = Math.max(1, ...v)
  const pts = v.map((x, i) => `${((i / (v.length - 1)) * w).toFixed(1)},${(h - 1 - (x / max) * (h - 2)).toFixed(1)}`).join(' ')
  return (
    <svg class="lg-spark" width={w} height={h} viewBox={`0 0 ${w} ${h}`} aria-hidden="true">
      <polyline points={`0,${h} ${pts} ${w},${h}`} class="fill" />
      <polyline points={pts} class="line" />
    </svg>
  )
}

export function LiveGraph(props: { rows: LiveRow[]; speed?: SpeedView; servers: ServerBrief[]; history: Map<number, number[]>; onBlock: (r: LiveRow) => void }) {
  const [q, setQ] = useState('')
  const [order, setOrder] = useState<Order>('speed')
  const [active, setActive] = useState(false)
  const [limit, setLimit] = useState(24)
  const [hu, setHU] = useState(0) // the user pointed at
  const [hs, setHS] = useState(0) // the server pointed at
  const [sel, setSel] = useState(0)
  const box = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(900)
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    // a frame later: the new width lays the chart out again, which must not run inside the observer
    let raf = 0
    const ro = new ResizeObserver(() => {
      cancelAnimationFrame(raf)
      raf = requestAnimationFrame(() => setW(el.clientWidth))
    })
    ro.observe(el)
    setW(el.clientWidth)
    return () => {
      cancelAnimationFrame(raf)
      ro.disconnect()
    }
  }, [])

  const srvInfo = useMemo(() => new Map(props.servers.map((s) => [s.id, s])), [props.servers])
  const users = useMemo(() => {
    const sp = new Map((props.speed?.users || []).map((u) => [u.user_id, u]))
    const m = new Map<number, UNode>()
    for (const r of props.rows) {
      let u = m.get(r.user_id)
      if (!u) {
        const s = sp.get(r.user_id)
        u = { id: r.user_id, name: r.user, rows: [], ips: r.user_ips, limit: r.ip_limit, up: s?.up || 0, down: s?.down || 0, servers: new Map() }
        m.set(r.user_id, u)
      }
      u.rows.push(r)
      const x = u.servers.get(r.server_id) || { up: 0, down: 0, protocols: [] }
      if (!x.protocols.includes(r.protocol)) x.protocols.push(r.protocol)
      u.servers.set(r.server_id, x)
    }
    for (const u of m.values()) {
      for (const p of sp.get(u.id)?.protocols || []) {
        const x = u.servers.get(p.server_id)
        if (x) {
          x.up += p.up
          x.down += p.down
        }
      }
    }
    return [...m.values()]
  }, [props.rows, props.speed])

  const term = q.trim().toLowerCase()
  const matches = (u: UNode) =>
    !term ||
    u.name.toLowerCase().includes(term) ||
    u.rows.some((r) => [r.ip, r.server, r.protocol, r.country, r.city, r.org, r.asn ? `as${r.asn}` : ''].some((x) => (x || '').toLowerCase().includes(term)))
  const total = (u: UNode) => u.up + u.down
  const shown = users
    .filter((u) => matches(u) && (!active || total(u) > 0))
    .sort((a, b) => (order === 'speed' ? total(b) - total(a) : order === 'ips' ? b.ips - a.ips : 0) || a.name.localeCompare(b.name, intlLocale()))
  const list = shown.slice(0, limit)
  const maxV = Math.max(1, ...list.flatMap((u) => [...u.servers.values()].map((x) => x.up + x.down)))

  // servers: those the users shown are on, in the order of the users they serve (fewer crossings)
  const srv = useMemo(() => {
    const m = new Map<number, SNode & { at: number[] }>()
    list.forEach((u, i) => {
      for (const [id, x] of u.servers) {
        const info = srvInfo.get(id)
        const s = m.get(id) || { id, name: info?.name || u.rows.find((r) => r.server_id === id)?.server || `#${id}`, country: info?.country || '', users: 0, up: 0, down: 0, at: [] }
        s.users++
        s.up += x.up
        s.down += x.down
        s.at.push(i)
        m.set(id, s)
      }
    })
    const avg = (a: number[]) => a.reduce((x, y) => x + y, 0) / a.length
    return [...m.values()].sort((a, b) => avg(a.at) - avg(b.at))
  }, [list.map((u) => u.id + ':' + [...u.servers.keys()].join('.')).join(','), srvInfo])

  const height = Math.max(list.length * RH, srv.length * (SH + 10)) + 24
  const uy = (i: number) => 12 + i * RH
  // the servers spread along the users' column, in the order of the users they serve; one alone sits
  // level with the middle of its users
  const place = useMemo(() => {
    if (srv.length === 1) return [Math.max(12, srv[0].at.reduce((a, i) => a + uy(i), 0) / srv[0].at.length + PH / 2 - SH / 2)]
    const gap = (height - 24 - SH) / Math.max(1, srv.length - 1)
    return srv.map((_, j) => 12 + j * gap)
  }, [srv, height])
  const sy = (j: number) => place[j] ?? 12
  const sIndex = new Map(srv.map((s, j) => [s.id, j]))
  // a narrow screen (a phone, an iPad in split view) shares its width between the columns instead of
  // pushing the servers out of sight
  const compact = w < UW + 200 + SW
  const uw = compact ? Math.max(140, Math.round(w * 0.52)) : UW
  const sw = compact ? Math.max(118, Math.round(w * 0.36)) : SW
  const x1 = uw
  const x2 = compact ? Math.max(uw + 24, w - sw) : Math.max(UW + 200, w - SW)
  // light runs along every strand while there are few; with many, only along the ones pointed at -
  // dozens of moving lines cost a phone more than they tell
  const wires = list.reduce((a, u) => a + u.servers.size, 0)
  const flowing = (on: boolean) => wires <= 60 || (on && !!(focusUser || hs))
  const focusUser = hu || sel
  const lit = (uid: number, sid: number) => (focusUser ? focusUser === uid : hs ? hs === sid : true)
  const chosen = users.find((u) => u.id === sel)

  const formatIpLabel = (ips: number, lim: number) =>
    lim ? t('{ips} of {limit} allowed', { ips: tCount(ips, '{n} address', '{n} addresses'), limit: lim }) : tCount(ips, '{n} address', '{n} addresses')

  return (
    <div class={'lg' + (chosen ? ' with-card' : '') + (compact ? ' compact' : '')}>
      <div class="lg-tools">
        <div class="search lg-find">
          <Icon name="search" size="sm" />
          <input
            class="input"
            type="search"
            value={q}
            placeholder={t('Find a user, address, place or network')}
            aria-label={t('Find a user')}
            onInput={(e) => {
              setQ(e.currentTarget.value)
              setLimit(24)
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && shown[0]) setSel(shown[0].id)
              if (e.key === 'Escape') setQ('')
            }}
          />
          {term && (
            <small>
              {tCount(shown.length, '{n} user', '{n} users')} · {t('Enter opens the first')}
            </small>
          )}
        </div>
        <div class="pm-kinds" role="group" aria-label={t('Order')}>
          <button type="button" class={order === 'speed' ? 'on' : ''} onClick={() => setOrder('speed')}>
            {t('Busiest first')}
          </button>
          <button type="button" class={order === 'ips' ? 'on' : ''} onClick={() => setOrder('ips')}>
            {t('Most addresses')}
          </button>
          <button type="button" class={order === 'name' ? 'on' : ''} onClick={() => setOrder('name')}>
            {t('A–Z')}
          </button>
        </div>
        <label class="pp-off">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.currentTarget.checked)} /> {t('Moving data only')}
        </label>
      </div>
      <div class="lg-body">
        <div class="lg-scroll">
          <div class="lg-chart" ref={box} style={{ height: height + 'px' }}>
            <div class="lg-cols" aria-hidden="true">
              <span style={{ left: '0px' }}>
                {t('Users')} · {shown.length}
              </span>
              <span style={{ left: x2 + 'px' }}>
                {t('Servers')} · {srv.length}
              </span>
            </div>
            <svg class="lg-wires" width={w} height={height} aria-hidden="true">
              {list.flatMap((u, i) =>
                [...u.servers.entries()].map(([sid, x]) => {
                  const j = sIndex.get(sid)
                  if (j == null) return null
                  const a = uy(i) + PH / 2
                  const b = sy(j) + SH / 2
                  const dx = (x2 - x1) * 0.5
                  const d = `M${x1},${a} C${x1 + dx},${a} ${x2 - dx},${b} ${x2},${b}`
                  const v = x.up + x.down
                  const on = lit(u.id, sid)
                  return (
                    <g class={'lg-wire' + (on ? (focusUser || hs ? ' lit' : '') : ' dim') + (v ? '' : ' idle')}>
                      <path d={d} class="strand" style={{ strokeWidth: width(v, maxV) }} />
                      {v > 0 && flowing(on) && <path d={d} class="flow" style={{ animationDuration: pace(v) + 's' }} />}
                    </g>
                  )
                }),
              )}
            </svg>
            {list.map((u, i) => {
              const over = u.limit > 0 && u.ips > u.limit
              return (
                <button
                  type="button"
                  class={'lg-user' + (sel === u.id ? ' sel' : '') + (focusUser && focusUser !== u.id ? ' dim' : '') + (hs && !u.servers.has(hs) ? ' dim' : '') + (over ? ' over' : '')}
                  style={{ top: uy(i) + 'px', width: uw - 14 + 'px', height: PH + 'px' }}
                  onMouseEnter={() => setHU(u.id)}
                  onMouseLeave={() => setHU(0)}
                  onFocus={() => setHU(u.id)}
                  onBlur={() => setHU(0)}
                  onClick={() => setSel(sel === u.id ? 0 : u.id)}
                  title={t('{name}: {ips}', { name: u.name, ips: formatIpLabel(u.ips, u.limit) })}
                >
                  <span class="lg-rank">{order === 'speed' && total(u) > 0 ? i + 1 : ''}</span>
                  <b>{u.name}</b>
                  {!compact && <Spark values={props.history.get(u.id) || [total(u)]} w={42} h={16} />}
                  <span class="lg-v">{total(u) ? bits(u.down) : t('idle')}</span>
                </button>
              )
            })}
            {srv.map((s, j) => (
              <button
                type="button"
                class={'lg-srv' + (hs === s.id ? ' hot' : '') + (focusUser && !users.find((u) => u.id === focusUser)?.servers.has(s.id) ? ' dim' : '')}
                style={{ top: sy(j) + 'px', left: x2 + 'px', width: sw - 6 + 'px', height: SH + 'px' }}
                onMouseEnter={() => setHS(s.id)}
                onMouseLeave={() => setHS(0)}
                onFocus={() => setHS(s.id)}
                onBlur={() => setHS(0)}
                onClick={() => setQ(s.name)}
                title={t('Only the users on {name}', { name: s.name })}
              >
                <i class="lg-dia" />
                <b>
                  {flag(s.country)} {s.name}
                </b>
                <small>
                  {tCount(s.users, '{n} user', '{n} users')} · ↓ {bits(s.down)} ↑ {bits(s.up)}
                </small>
              </button>
            ))}
            {list.length === 0 && <p class="lg-none">{users.length ? t('Nobody matches.') : t('Nobody is connected right now.')}</p>}
          </div>
          {shown.length > list.length && (
            <button type="button" class="btn sm ghost lg-more" onClick={() => setLimit(shown.length)}>
              {order === 'speed'
                ? t('Show all {total} users ({more} more, the quietest)', { total: shown.length, more: shown.length - list.length })
                : t('Show all {total} users ({more} more)', { total: shown.length, more: shown.length - list.length })}
            </button>
          )}
        </div>
        {chosen && <UserCard u={chosen} history={props.history.get(chosen.id) || []} speed={props.speed} srvInfo={srvInfo} onClose={() => setSel(0)} onBlock={props.onBlock} />}
      </div>
    </div>
  )
}

function UserCard(props: { u: UNode; history: number[]; speed?: SpeedView; srvInfo: Map<number, ServerBrief>; onClose: () => void; onBlock: (r: LiveRow) => void }) {
  const { u } = props
  const sp = props.speed?.users.find((x) => x.user_id === u.id)
  const addresses = mergeByAddress(u.rows, sp?.ips || [])
  const over = u.limit > 0 && u.ips > u.limit
  return (
    <aside class="lg-card" aria-label={t('{name} now', { name: u.name })}>
      <header>
        <div>
          <a href={`/users/${u.id}`}>{u.name}</a>
          <small class={over ? 'crit-ink' : ''}>
            {u.limit
              ? t('{ips} of {limit} allowed', { ips: tCount(u.ips, '{n} address', '{n} addresses'), limit: u.limit })
              : tCount(u.ips, '{n} address', '{n} addresses')}
          </small>
        </div>
        <button type="button" class="icon-btn sm" onClick={props.onClose} aria-label={t('Close')}>
          <Icon name="close" size="sm" />
        </button>
      </header>
      <div class="lg-card-now">
        <div>
          <b>↓ {bits(u.down)}</b>
          <span>↑ {bits(u.up)}</span>
        </div>
        <Spark values={props.history.length ? props.history : [u.up + u.down]} w={150} h={34} />
      </div>
      <h5>{t('Servers')}</h5>
      {[...u.servers.entries()].map(([sid, x]) => (
        <div class="lg-card-row">
          <a href={`/servers/${sid}`}>
            {flag(props.srvInfo.get(sid)?.country)} {props.srvInfo.get(sid)?.name || u.rows.find((r) => r.server_id === sid)?.server}
          </a>
          <small>{x.protocols.join(', ')}</small>
          <span class="num">{x.up + x.down ? `↓ ${bits(x.down)} ↑ ${bits(x.up)}` : t('idle')}</span>
        </div>
      ))}
      <h5>{t('Addresses')}</h5>
      {addresses.map((a) => (
        <div class="lg-card-row addr">
          <span class="mono">
            {a.ip}
            {a.shared > 0 && (
              <span class="badge warn" title={tCount(a.shared, '{n} other user is online from this address', '{n} other users are online from this address')}>
                {t('shared')}
              </span>
            )}
          </span>
          <small>
            {[a.first.city, a.first.country].filter(Boolean).join(', ') || t('unknown place')}
            {a.first.org ? ` · ${a.first.org}` : ''} · {t('since')} <Ago ts={a.since} />
          </small>
          <span class="lg-card-act">
            <span class="num">{a.up || a.down ? `↓ ${bits(a.down)}` : ''}</span>
            <button type="button" class="btn sm ghost" onClick={() => props.onBlock(a.first)} title={t('Block {ip}', { ip: a.ip })}>
              <Icon name="ban" size="sm" />
            </button>
          </span>
        </div>
      ))}
    </aside>
  )
}
