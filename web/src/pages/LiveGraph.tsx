// LiveGraph: who is on now, as a picture that moves - users on the left, the busiest first, servers on
// the right, a band for every user on a server, as wide as what it carries now, with light running
// down to the user and up to the server. A user who comes online slides in and their band grows; one
// who leaves says so for a moment while it draws back; rows glide past each other when the order
// changes (livestage.ts moves and draws it all, liveorder.ts keeps the order calm). Finding someone
// among many: type part of a name, an address, a place or a network (Enter opens the first); pointing
// at a user lights their servers, pointing at a server its users; choosing a user opens their card.
import '../drawbridge.css' // the route map's styles and the chips and tiles that share them: with the pages that use them
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks'
import { mergeByAddress } from '../livegroup'
import { settle, spread } from '../liveorder.ts'
import { Band, Sample, Stage, drawTrace, paintOf, peak, spanOf } from '../livestage.ts'
import { Rolling, still, useBusiest, useStay } from '../motion'
import { OnlineIP, SpeedView, bits, flag, ServerBrief } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Ago, Seg } from '../ui'

export type History = Map<number, Sample[]>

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
  mid: number // the middle of its users' places
  h: number
}

type Order = 'speed' | 'name' | 'ips'

const FIRST = 24

/** How wide a band is: on a log scale, so a quiet one still shows beside the busiest. */
const width = (v: number, max: number, most: number) => (v > 0 ? 1.6 + (most - 1.6) * (Math.log10(1 + v / 2000) / Math.log10(1 + Math.max(max, 20000) / 2000)) : 1)

const total = (u: { up: number; down: number }) => u.up + u.down
const quiet = (v: number) => (v < 1 ? t('idle') : bits(v))
const place = (r: LiveRow) => [flag(r.country), r.city || r.country].filter(Boolean).join(' ')

interface News {
  id: number
  on: boolean
  name: string
  where: string
  at: number
}

/** Who came and who left, the latest first, for a minute each. */
function useNews(users: UNode[], srvName: (id: number) => string): News[] {
  const was = useRef<Map<number, UNode> | null>(null)
  const [news, setNews] = useState<News[]>([])
  useEffect(() => {
    const now = new Map(users.map((u) => [u.id, u]))
    const old = was.current
    was.current = now
    if (!old) return
    const at = Date.now()
    const tell = (u: UNode, on: boolean): News => ({ id: u.id, on, name: u.name, where: srvName([...u.servers.keys()][0]!), at })
    const add = [...[...now.values()].filter((u) => !old.has(u.id)).map((u) => tell(u, true)), ...[...old.values()].filter((u) => !now.has(u.id)).map((u) => tell(u, false))]
    setNews((n) => {
      const keep = n.filter((x) => at - x.at < 60_000 && !add.some((a) => a.id === x.id))
      return add.length || keep.length !== n.length ? [...add, ...keep].slice(0, 3) : n
    })
  }, [users])
  return news
}

export function LiveGraph(props: { rows: LiveRow[]; speed?: SpeedView; servers: ServerBrief[]; history: History; pace: number; onBlock: (r: LiveRow) => void }) {
  const [q, setQ] = useState('')
  const [order, setOrder] = useState<Order>('speed')
  const [active, setActive] = useState(false)
  const [limit, setLimit] = useState(FIRST)
  const [hu, setHU] = useState(0) // the user pointed at
  const [hs, setHS] = useState(0) // the server pointed at
  const [sel, setSel] = useState<UNode | null>(null)
  const chart = useRef<HTMLDivElement>(null)
  const scroll = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const stage = useRef<Stage | null>(null)
  const hist = useRef(props.history)
  hist.current = props.history
  const [w, setW] = useState(0)
  useLayoutEffect(() => {
    const el = chart.current!
    // a frame later: the new width lays the chart out again, which must not run inside the observer
    let raf = 0
    const ro = new ResizeObserver(() => {
      cancelAnimationFrame(raf)
      raf = requestAnimationFrame(() => setW(el.clientWidth))
    })
    ro.observe(el)
    setW(el.clientWidth)
    const s = new Stage(canvas.current!, scroll.current!, () => hist.current, still)
    stage.current = s
    // rows drawn before there was a stage
    for (const x of el.querySelectorAll<HTMLElement>('[data-node]')) s.el(x.dataset.node!, x)
    return () => {
      cancelAnimationFrame(raf)
      ro.disconnect()
      s.destroy()
      stage.current = null
    }
  }, [])
  // one function per row, or every render would take the element away and give it back
  const refs = useRef(new Map<string, (el: HTMLElement | null) => void>())
  const node = (key: string) => {
    let f = refs.current.get(key)
    if (!f) refs.current.set(key, (f = (el) => stage.current?.el(key, el)))
    return f
  }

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
  const byId = useMemo(() => new Map(users.map((u) => [u.id, u])), [users])
  const nameOf = (id: number) => srvInfo.get(id)?.name || props.rows.find((r) => r.server_id === id)?.server || ''
  const news = useNews(users, nameOf)

  const term = q.trim().toLowerCase()
  const matches = (u: UNode) =>
    !term ||
    u.name.toLowerCase().includes(term) ||
    u.rows.some((r) => [r.ip, r.server, r.protocol, r.country, r.city, r.org, r.asn ? `as${r.asn}` : ''].some((x) => (x || '').toLowerCase().includes(term)))
  const found = users.filter((u) => matches(u) && (!active || total(u) > 0))

  const key = [order, term, active].join('|')
  const holding = order === 'speed' && hu > 0
  const busiest = useBusiest(found, props.speed, key, holding)
  const ids =
    order === 'speed'
      ? busiest
      : [...found].sort((a, b) => (order === 'ips' ? b.ips - a.ips : 0) || a.name.localeCompare(b.name, intlLocale())).map((u) => u.id)
  const shown = ids.map((id) => byId.get(id)!)
  const list = shown.slice(0, limit)
  const rows = useStay(list, (id) => !byId.has(id))
  const slots = rows.filter((r) => r.state !== 'fade')

  // a narrow screen (a phone, an iPad in split view) shares its width between the columns instead of
  // pushing the servers out of sight
  const compact = w < 720
  const roomy = w >= 940
  const RH = compact ? 50 : 54
  const uw = compact ? Math.max(138, Math.round(w * 0.5)) : roomy ? 400 : 290
  const sw = compact ? Math.max(104, Math.round(w * 0.34)) : 212
  const x1 = uw
  const x2 = Math.max(uw + 24, w - sw)

  // servers: those the users shown are on, near the users they serve (fewer crossings); they change places
  // as seldom as the users do
  const srvOrder = useRef<{ key: string; ids: number[] }>({ key: '', ids: [] })
  const most = compact ? 8 : 13
  const maxV = Math.max(1, ...list.flatMap((u) => [...u.servers.values()].map(total)))
  const srv = (() => {
    const m = new Map<number, SNode & { n: number; load: number }>()
    slots.forEach(({ item: u, state }, i) => {
      if (state !== 'on') return
      for (const [id, x] of u.servers) {
        const info = srvInfo.get(id)
        const s = m.get(id) || { id, name: info?.name || nameOf(id) || `#${id}`, country: info?.country || '', users: 0, up: 0, down: 0, mid: 0, h: 0, n: 0, load: 0 }
        s.users++
        s.up += x.up
        s.down += x.down
        s.mid += i
        s.n++
        s.load += width(total(x), maxV, most) + 1.5
        m.set(id, s)
      }
    })
    for (const s of m.values()) {
      s.mid /= s.n
      s.h = Math.max(compact ? 40 : 44, Math.min(s.load, 160) + 10)
    }
    const near = [...m.keys()].sort((a, b) => m.get(a)!.mid - m.get(b)!.mid)
    const o = srvOrder.current
    // a server is "ahead" when its users are clearly higher up
    o.ids = o.key === key ? settle(o.ids, near, (id) => 1 / (1.5 + m.get(id)!.mid), 1.5) : near
    o.key = key
    return o.ids.map((id) => m.get(id)!)
  })()
  const gap = compact ? 8 : 12
  const height = Math.max(slots.length * RH, srv.reduce((a, s) => a + s.h + gap, 0), list.length ? 0 : 120) + 8
  const srvRows = useStay(srv, () => false)
  const tops = spread(srv.map((s) => s.h), slots.length * RH, gap)
  const srvAt = new Map(srv.map((s, i) => [s.id, tops[i]!]))
  // colours belong to servers, whatever is shown
  const colors = useMemo(() => new Map([...props.servers].sort((a, b) => a.id - b.id).map((s, i) => [s.id, i])), [props.servers])

  const focusUser = hu || sel?.id || 0
  const lost = useRef(new Map<number, number>()) // where rows and servers that go were
  useLayoutEffect(() => {
    const s = stage.current
    if (!s || !w) return
    const y = new Map<number, number>()
    slots.forEach((r, i) => y.set(r.item.id, i * RH))
    const bands: Band[] = []
    const at = new Map<number, number>()
    for (const v of srv) at.set(v.id, 0)
    for (const { item: u, state } of slots) {
      if (state !== 'on') continue
      const mine = [...u.servers.entries()].filter(([id]) => srvAt.has(id)).sort((a, b) => srvAt.get(a[0])! - srvAt.get(b[0])!)
      let ws = mine.map(([, x]) => width(total(x), maxV, most))
      const sum = ws.reduce((a, b) => a + b + 1.5, -1.5)
      const fit = Math.min(1, (RH - 16) / sum)
      ws = ws.map((x) => x * fit)
      let a = (-sum * fit) / 2
      mine.forEach(([sid, x], i) => {
        const wide = ws[i]!
        const v = srv.find((z) => z.id === sid)!
        const squeeze = Math.min(1, (v.h - 10) / v.load)
        const share = (width(total(x), maxV, most) + 1.5) * squeeze
        const b = at.get(sid)!
        at.set(sid, b + share)
        bands.push({
          key: u.id + ':' + sid,
          uid: u.id,
          sid,
          up: x.up,
          down: x.down,
          width: Math.min(wide, share),
          a: a + wide / 2,
          b: b + share / 2 - (v.load * squeeze) / 2,
          color: colors.get(sid) || 0,
          over: u.limit > 0 && u.ips > u.limit,
        })
        a += wide + 1.5 * fit
      })
    }
    for (const [id, v] of y) lost.current.set(id, v)
    for (const [id, v] of srvAt) lost.current.set(-id, v)
    s.lag = Math.max(700, props.pace * 1.25)
    s.set({
      x1,
      x2,
      users: rows.map((r) => ({
        key: 'u' + r.item.id,
        id: r.item.id,
        y: y.get(r.item.id) ?? lost.current.get(r.item.id) ?? 0,
        h: RH,
        shown: r.state === 'fade' ? 0 : r.state === 'left' ? 0.5 : focusUser ? (focusUser === r.item.id ? 1 : 0.4) : hs && !r.item.servers.has(hs) ? 0.35 : 1,
        quiet: r.state !== 'on' || total(r.item) < 1,
      })),
      servers: srvRows.map((r) => ({
        key: 's' + r.item.id,
        id: r.item.id,
        y: srvAt.get(r.item.id) ?? lost.current.get(-r.item.id) ?? 0,
        h: r.item.h,
        shown: r.state !== 'on' ? 0 : (focusUser ? !byId.get(focusUser)?.servers.has(r.item.id) : hs && hs !== r.item.id) ? 0.35 : 1,
        color: colors.get(r.item.id) || 0,
      })),
      bands,
      lit: (b) => (focusUser ? (focusUser === b.uid ? 1 : -1) : hs ? (hs === b.sid ? 1 : -1) : 0),
      few: bands.length <= 60,
      trace: roomy ? { x: uw - 92 - 118, w: 104, h: 26 } : compact ? null : { x: uw - 92 - 62, w: 52, h: 22 },
    })
  })

  // the card follows its user; one who left stays readable until it is closed
  const chosen = sel && (byId.get(sel.id) || sel)
  const open = (u: UNode) => setSel(sel?.id === u.id ? null : u)
  const orders: [Order, string][] = [
    ['speed', t('Busiest first')],
    ['ips', t('Most addresses')],
    ['name', t('A–Z')],
  ]
  return (
    <div class={'lg' + (chosen ? ' with-card' : '') + (compact ? ' compact' : roomy ? ' roomy' : '')}>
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
              setLimit(FIRST)
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && shown[0]) setSel(shown[0])
              if (e.key === 'Escape') setQ('')
            }}
          />
          {term && (
            <small>
              {tCount(shown.length, '{n} user', '{n} users')} · {t('Enter opens the first')}
            </small>
          )}
        </div>
        <Seg value={order} onChange={setOrder} options={orders} label={t('Order')} />
        <label class="pp-off">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.currentTarget.checked)} /> {t('Moving data only')}
        </label>
      </div>
      <div class="lg-body">
        <div class="lg-frame">
          <div class="lg-head">
            <span style={{ width: compact ? 'auto' : uw + 'px' }}>
              {t('Users')} · {shown.length}
              {holding && !compact && <i>{t('order held while you point')}</i>}
            </span>
            <ul class="lg-news" aria-live="polite">
              {news.slice(0, roomy ? 2 : 1).map((n) => (
                <li key={n.id + ':' + n.at} class={n.on ? 'on' : ''}>
                  <i />
                  {n.on ? t('{name} came online', { name: n.name }) : t('{name} went offline', { name: n.name })}
                  {n.on && n.where && roomy && <small>{n.where}</small>}
                </li>
              ))}
            </ul>
            <span class="lg-head-s" style={{ width: compact ? 'auto' : sw - 14 + 'px' }}>
              {t('Servers')} · {srv.length}
            </span>
          </div>
          <div class="lg-scroll" ref={scroll}>
            <div class="lg-stage" ref={chart} style={{ height: height + 'px' }}>
              <canvas ref={canvas} aria-hidden="true" />
              {rows.map(({ item: u, state }, i) => {
                const over = u.limit > 0 && u.ips > u.limit
                const ips = u.limit ? t('{ips} of {limit} allowed', { ips: tCount(u.ips, '{n} address', '{n} addresses'), limit: u.limit }) : tCount(u.ips, '{n} address', '{n} addresses')
                return (
                  <button
                    type="button"
                    key={'u' + u.id}
                    ref={node('u' + u.id)}
                    data-node={'u' + u.id}
                    class={'lg-user' + (sel?.id === u.id ? ' sel' : '') + (state !== 'on' ? ' off' : '')}
                    style={{ width: uw - 10 + 'px', height: RH + 'px' }}
                    onMouseEnter={() => setHU(u.id)}
                    onMouseLeave={() => setHU(0)}
                    onFocus={() => setHU(u.id)}
                    onBlur={() => setHU(0)}
                    onClick={() => open(u)}
                    title={t('{name}: {ips}', { name: u.name, ips })}
                  >
                    {!compact && <span class="lg-rank">{order === 'speed' && state === 'on' && total(u) > 0 ? i + 1 : ''}</span>}
                    <span class="lg-who">
                      <b>{u.name}</b>
                      <small class={over ? 'crit-ink' : ''}>{over ? ips : [place(u.rows[0]!), u.limit ? t('{n}/{limit} addresses', { n: u.ips, limit: u.limit }) : ips].filter(Boolean).join(' · ')}</small>
                    </span>
                    <span class="lg-v">
                      {state === 'on' ? (
                        <>
                          <Rolling value={u.down} say={(v) => (total(u) < 1 && v < 1 ? t('idle') : '↓ ' + bits(v))} />
                          <small>
                            <Rolling value={u.up} say={(v) => (v < 1 ? '' : '↑ ' + bits(v))} />
                          </small>
                        </>
                      ) : (
                        <small>{t('offline')}</small>
                      )}
                    </span>
                  </button>
                )
              })}
              {srvRows.map(({ item: s, state }) => (
                <button
                  type="button"
                  key={'s' + s.id}
                  ref={node('s' + s.id)}
                  data-node={'s' + s.id}
                  class={'lg-srv' + (hs === s.id ? ' hot' : '')}
                  style={{ left: x2 + 12 + 'px', width: sw - 14 + 'px', height: s.h + 'px' }}
                  disabled={state !== 'on'}
                  onMouseEnter={() => setHS(s.id)}
                  onMouseLeave={() => setHS(0)}
                  onFocus={() => setHS(s.id)}
                  onBlur={() => setHS(0)}
                  onClick={() => setQ(q === s.name ? '' : s.name)}
                  title={t('Only the users on {name}', { name: s.name })}
                >
                  <b>
                    {flag(s.country)} {s.name}
                  </b>
                  <small>
                    {tCount(s.users, '{n} user', '{n} users')}
                    {!compact && (
                      <>
                        {' · '}
                        <Rolling value={s.down} say={(v) => '↓ ' + quiet(v)} />
                      </>
                    )}
                  </small>
                </button>
              ))}
            </div>
            {list.length === 0 && <p class="lg-none">{users.length ? t('Nobody matches.') : t('Nobody is connected right now.')}</p>}
            {shown.length > list.length && (
              <button type="button" class="btn sm ghost lg-more" onClick={() => setLimit(shown.length)}>
                {order === 'speed'
                  ? t('Show all {total} users ({more} more, the quietest)', { total: shown.length, more: shown.length - list.length })
                  : t('Show all {total} users ({more} more)', { total: shown.length, more: shown.length - list.length })}
              </button>
            )}
          </div>
        </div>
        {chosen && (
          <UserCard
            key={chosen.id}
            u={chosen}
            here={byId.has(chosen.id)}
            history={props.history.get(chosen.id) || []}
            lag={Math.max(700, props.pace * 1.25)}
            speed={props.speed}
            srvInfo={srvInfo}
            onClose={() => setSel(null)}
            onBlock={props.onBlock}
          />
        )}
      </div>
    </div>
  )
}

/** One user's speed over the last three minutes, moving on by itself. */
function Trace(props: { history: Sample[]; lag: number }) {
  const cv = useRef<HTMLCanvasElement>(null)
  const p = useRef(props)
  p.current = props
  const paint = useRef<(() => void) | null>(null)
  useEffect(() => {
    const el = cv.current!
    const g = el.getContext('2d')!
    let raf = 0
    let last = 0
    let top = 0
    let color = paintOf(g).accent
    paint.current = () => {
      const dpr = Math.min(2, window.devicePixelRatio || 1)
      const w = el.clientWidth
      const h = el.clientHeight
      if (el.width !== Math.round(w * dpr)) Object.assign(el, { width: Math.round(w * dpr), height: Math.round(h * dpr) })
      g.setTransform(dpr, 0, 0, dpr, 0, 0)
      g.clearRect(0, 0, w, h)
      const v = p.current.history
      if (!v.length) return
      const end = performance.now() - p.current.lag
      const span = spanOf(v, end, 180_000)
      const want = Math.max(400, peak(v, end - span) * 1.15)
      top = top && !still() ? top + (want - top) * 0.12 : want
      drawTrace(g, v, 0, 2, w - 3, h - 3, end, span, top, color, 0.95)
    }
    const mo = new MutationObserver(() => (color = paintOf(g).accent))
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    const tick = (ts: number) => {
      raf = requestAnimationFrame(tick)
      if (ts - last < 45) return
      last = ts
      paint.current!()
    }
    if (still()) paint.current()
    else raf = requestAnimationFrame(tick)
    return () => {
      cancelAnimationFrame(raf)
      mo.disconnect()
    }
  }, [])
  useEffect(() => {
    if (still()) paint.current?.()
  })
  return <canvas ref={cv} class="lg-trace" aria-hidden="true" />
}

function UserCard(props: {
  u: UNode
  here: boolean
  history: Sample[]
  lag: number
  speed?: SpeedView
  srvInfo: Map<number, ServerBrief>
  onClose: () => void
  onBlock: (r: LiveRow) => void
}) {
  const { u, here } = props
  const sp = here ? props.speed?.users.find((x) => x.user_id === u.id) : undefined
  const addresses = mergeByAddress(u.rows, sp?.ips || [])
  const over = u.limit > 0 && u.ips > u.limit
  return (
    <aside class={'lg-card' + (here ? '' : ' off')} aria-label={t('{name} now', { name: u.name })}>
      <header>
        <div>
          <a href={`/users/${u.id}`}>{u.name}</a>
          <small class={over && here ? 'crit-ink' : ''}>
            {!here
              ? t('offline')
              : u.limit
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
          <b>
            <Rolling value={here ? u.down : 0} say={(v) => '↓ ' + bits(v)} />
          </b>
          <Rolling value={here ? u.up : 0} say={(v) => '↑ ' + bits(v)} />
        </div>
        <Trace history={props.history} lag={props.lag} />
      </div>
      <h5>{t('Servers')}</h5>
      {[...u.servers.entries()].map(([sid, x]) => (
        <div class="lg-card-row" key={sid}>
          <a href={`/servers/${sid}`}>
            {flag(props.srvInfo.get(sid)?.country)} {props.srvInfo.get(sid)?.name || u.rows.find((r) => r.server_id === sid)?.server}
          </a>
          <small>{x.protocols.join(', ')}</small>
          <span class="num">{x.up + x.down ? `↓ ${bits(x.down)} ↑ ${bits(x.up)}` : t('idle')}</span>
        </div>
      ))}
      <h5>{t('Addresses online')}</h5>
      {addresses.map((a) => (
        <div class="lg-card-row addr" key={a.ip}>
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
