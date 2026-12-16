import { useEffect, useMemo, useRef, useState } from 'preact/hooks'
import { mergeByAddress } from '../livegroup'
import { DestRow, PanelEvent, IPRow, SpeedView, User, bits, dateTime, del, flag, get, post, ServerBrief, SERVERS_BRIEF } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { Ago, Empty, ErrorBox, Field, Loading, Modal, More, PAGE, PageHead, Search, Seg, Tabs, ask, errText, run, toast, useAsync, usePaged, usePoll, useShown, EVENTS, useResource } from '../ui'
import { useLivePace } from '../session'
import { HealthTab } from './Health'
import { PingTab } from './Ping'
import { LiveGraph, LiveRow } from './LiveGraph'
import { AlertsTab, NetworkTab, RecordingsTab } from './Network'
import { SitesView } from './Sites'

// ---------------------------------------------------------------- shared pieces

import { EventList } from './events'
export { EventList }

export function Where(props: { country?: string; city?: string; org?: string; asn?: number }) {
  const place = [props.city, props.country].filter(Boolean).join(', ')
  return (
    <div>
      <div class="nowrap">
        {props.country ? flag(props.country) + ' ' : ''}
        {place || <span class="faint">{t('unknown')}</span>}
      </div>
      {!!(props.org || props.asn) && (
        <div class="cell-sub ellipsis" style="max-width:240px" title={props.org}>
          {props.asn ? `AS${props.asn} ` : ''}
          {props.org}
        </div>
      )}
    </div>
  )
}

export function BlockIPModal(props: { ip?: string; onClose: () => void; onSaved?: () => void }) {
  const [ip, setIp] = useState(props.ip || '')
  const [reason, setReason] = useState('')
  const [hours, setHours] = useState(24)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const body: Record<string, unknown> = { ip: ip.trim(), reason: reason.trim(), hours }
      await post('/api/blocks', body)
      toast(t('{ip} blocked', { ip: ip.trim() }))
      props.onSaved?.()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Block an IP')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn danger" form="block-form" disabled={busy || !ip.trim()}>
            {busy ? <span class="spin" /> : t('Block')}
          </button>
        </>
      }
    >
      <form id="block-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <p class="muted" style="margin-top:0">
          {t('The address can no longer reach any protocol on your servers, and its open connections are dropped. SSH and other services on the servers are not affected.')}
        </p>
        <Field label={t('IP address or range')} hint={t('e.g. 203.0.113.7 or 203.0.113.0/24')}>
          <input class="input mono" value={ip} onInput={(e) => setIp(e.currentTarget.value)} autoComplete="off" spellcheck={false} required />
        </Field>
        <Field label={t('For')}>
          <Seg
            value={hours}
            onChange={setHours}
            options={[
              [1, t('1 hour')],
              [24, t('1 day')],
              [168, t('7 days')],
              [0, t('Until removed')],
            ]}
          />
        </Field>
        <Field label={t('Reason')} hint={t('Optional - for your records.')}>
          <input class="input" value={reason} maxLength={200} onInput={(e) => setReason(e.currentTarget.value)} />
        </Field>
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- page

// What people do first: the sites users visit (the default), the people on the servers (Users: online,
// addresses, blocked), Events, Health and Ping. The packet-level tools come last - Network (now,
// connections, history, read from packet headers), its Alerts and Recordings - and are off until the
// supervisor turns the network monitor on. Old links (?tab=live, speed, history, ips, dests, blocks,
// network) land where those went.
type Tab = 'sites' | 'users' | 'events' | 'health' | 'ping' | 'network' | 'alerts' | 'recordings'
type View = 'live' | 'ips' | 'blocks'

const oldTabs: Record<string, View> = { live: 'live', speed: 'live', history: 'ips', ips: 'ips', blocks: 'blocks' }
const tabNames: Tab[] = ['sites', 'users', 'events', 'health', 'ping', 'network', 'alerts', 'recordings']

export function Monitor() {
  const loc = useLocation()
  const raw = loc.query.get('tab') || 'sites'
  const qview = loc.query.get('view')
  const old = oldTabs[raw]
  // destinations moved to Sites: ?tab=dests, and ?tab=users or ?tab=history with ?view=dests
  const dests = raw === 'dests' || (qview === 'dests' && (raw === 'users' || raw === 'history'))
  const tab: Tab = dests ? 'sites' : old ? 'users' : tabNames.includes(raw as Tab) ? (raw as Tab) : 'sites'
  const view = (raw === 'history' ? qview || 'ips' : old || qview || 'live') as View
  const subs = useAsync(() => get<User[]>('/api/users'))
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
  const subName = useMemo(() => new Map((subs.data || []).map((s) => [s.id, s])), [subs.data])
  const srvName = useMemo(() => new Map((servers.data || []).map((s) => [s.id, s.name])), [servers.data])
  const go = (next: Tab, v?: View) => {
    const q = new URLSearchParams()
    if (next !== 'sites') q.set('tab', next)
    if (v && v !== 'live') q.set('view', v)
    const s = q.toString()
    navigate(location.pathname + (s ? `?${s}` : ''), { replace: true })
  }
  return (
    <>
      <PageHead title={t('Monitor')} sub={t('The sites people visit, who is online, and how the servers are.')} />
      <Tabs<Tab>
        value={tab}
        onChange={(next) => go(next)}
        tabs={[
          ['sites', t('Visited sites')],
          ['users', t('Users')],
          ['events', t('Events')],
          ['health', t('Health')],
          ['ping', t('Ping')],
          ['network', t('Network')],
          ['alerts', t('Alerts')],
          ['recordings', t('Recordings')],
        ]}
      />
      <div class="tab-pane" key={tab + (tab === 'users' ? ':' + view : '')}>
        {tab === 'sites' && <SitesView subs={subs.data || []} servers={servers.data || []} />}
        {tab === 'network' && <NetworkTab servers={servers.data || []} />}
        {tab === 'users' && (
          <>
            <div class="row wrap" style="margin-bottom:14px">
              <Seg<View>
                value={view}
                onChange={(v) => go('users', v)}
                options={[
                  ['live', t('Online now')],
                  ['ips', t('Addresses')],
                  ['blocks', t('Blocked')],
                ]}
                label={t('Show')}
              />
            </div>
            {view === 'live' && <LiveTab servers={servers.data || []} />}
            {view === 'ips' && <IPsTab subName={subName} srvName={srvName} servers={servers.data || []} />}
            {view === 'blocks' && <BlocksTab />}
          </>
        )}
        {tab === 'alerts' && <AlertsTab servers={servers.data || []} />}
        {tab === 'recordings' && <RecordingsTab servers={servers.data || []} />}
        {tab === 'events' && <EventsTab servers={servers.data || []} />}
        {tab === 'health' && <HealthTab servers={servers.data || []} />}
        {tab === 'ping' && <PingTab servers={servers.data || []} />}
      </div>
    </>
  )
}

// LiveNow is the part of /api/overview the Live tab shows: what all servers' network carries now.
interface LiveNow {
  rx: number
  tx: number
}

const updown = (d: number, u: number) => (
  <>
    <span title={t('Download')}>↓ {bits(d)}</span>{' '}
    <span class="faint" title={t('Upload')}>
      ↑ {bits(u)}
    </span>
  </>
)

const VIEW_KEY = 'meridian.live.view'

// LiveTab: everyone connected now. Sessions (LiveGraph) draws users and the servers they are on, the
// busiest first, to find someone among many; the list groups by user - each user's speed (all servers
// and protocols, counted once), and under them each address once, with its protocols and speeds.
function LiveTab(props: { servers: ServerBrief[] }) {
  const live = useAsync(() => get<LiveRow[]>('/api/live'))
  // live=1: while this tab is open, the servers report every second (livespeed.go)
  const speed = useAsync(() => get<SpeedView>('/api/live/speed?live=1'))
  const now = useAsync(() => get<LiveNow>('/api/overview'))
  const [q, setQ] = useState('')
  const [block, setBlock] = useState<LiveRow | null>(null)
  const [shown, showMore] = useShown([q])
  const [view, setViewState] = useState<'sessions' | 'list'>(() => (localStorage.getItem(VIEW_KEY) === 'list' ? 'list' : 'sessions'))
  const setView = (v: 'sessions' | 'list') => {
    setViewState(v)
    try {
      localStorage.setItem(VIEW_KEY, v)
    } catch {
      /* private mode */
    }
  }
  const pace = useLivePace(5000)
  // the speeds: every second while the servers report that often for this tab, else at the usual pace
  const speedPace = speed.data?.live_ms ? Math.min(pace, Math.max(500, speed.data.live_ms)) : pace
  // each user's speed over the last three minutes, while the page is open (the sparklines)
  const keep = Math.ceil(180000 / speedPace)
  const history = useRef(new Map<number, number[]>())
  useEffect(() => {
    const users = speed.data?.users || []
    const seen = new Set<number>()
    for (const u of users) {
      const h = history.current.get(u.user_id) || []
      h.push(u.up + u.down)
      history.current.set(u.user_id, h.slice(-keep))
      seen.add(u.user_id)
    }
    for (const [id, h] of history.current) if (!seen.has(id)) history.current.set(id, [...h, 0].slice(-keep))
  }, [speed.data])
  usePoll(() => {
    void live.reload()
    void now.reload()
  }, pace)
  usePoll(() => void speed.reload(), speedPace)
  if (!live.data) return live.error ? <ErrorBox error={live.error} retry={live.reload} /> : <Loading />
  const sp = speed.data
  const userSpeed = new Map((sp?.users || []).map((u) => [u.user_id, u]))
  const term = q.trim().toLowerCase()
  const rows = live.data.filter((r) => !term || [r.ip, r.user, r.server, r.protocol, r.country, r.city, r.org].some((x) => (x || '').toLowerCase().includes(term)))
  const groups = new Map<number, LiveRow[]>()
  for (const r of rows) groups.set(r.user_id, [...(groups.get(r.user_id) || []), r])
  const total = (id: number) => {
    const u = userSpeed.get(id)
    return u ? u.up + u.down : 0
  }
  const order = [...groups.keys()].sort((a, b) => total(b) - total(a) || groups.get(a)![0].user.localeCompare(groups.get(b)![0].user, intlLocale()))
  const usersOnline = new Set(live.data.map((r) => r.user_id)).size
  const over = new Set(live.data.filter((r) => r.ip_limit > 0 && r.user_ips > r.ip_limit).map((r) => r.user_id)).size
  return (
    <>
      <div class="kpis">
        <div class="kpi">
          <div class="v num">{usersOnline}</div>
          <div class="l">{t('Users online')}</div>
          <div class="s">{over > 0 ? <span class="crit-ink">{t('{n} over their IP limit', { n: over })}</span> : t('with at least one connection')}</div>
        </div>
        <div class="kpi">
          <div class="v num">{new Set(live.data.map((r) => r.ip)).size}</div>
          <div class="l">{t('Addresses online')}</div>
          <div class="s">{t('one per address, as IP limits count')}</div>
        </div>
        <div class="kpi">
          <div class="v num">{sp ? bits(sp.down) : '—'}</div>
          <div class="l">{t('Users downloading')}</div>
          <div class="s">{t('all users, each counted once')}</div>
        </div>
        <div class="kpi">
          <div class="v num">{sp ? bits(sp.up) : '—'}</div>
          <div class="l">{t('Users uploading')}</div>
          <div class="s">{t('all users, each counted once')}</div>
        </div>
      </div>
      {sp && sp.unmeasured.length > 0 && (
        <div class="callout warn" style="margin-bottom:12px">
          {t('Speed is not measured on {servers}: their agent is older. Upgrade it (server page › More actions › Upgrade agent - nobody is disconnected).', {
            servers: sp.unmeasured.join(', '),
          })}
        </div>
      )}
      <div class="row wrap" style="margin-bottom:12px">
        <span class="muted grow" style="font-size:12.5px">
          {speedPace < pace ? t('Speeds update every {n} s while this page is open', { n: speedPace / 1000 }) : t('Updates every {n} s', { n: pace / 1000 })}
          {sp ? ` · ${t("speed over each server's last {n} s", { n: sp.interval })}` : ''}
          {now.data && (
            <span title={t("What every server's network carries now. A proxy pass counts on both its servers - the users' speed above counts each user once.")}>
              {' '}
              · {t("servers' network")} {updown(now.data.rx, now.data.tx)}
            </span>
          )}
        </span>
        <Seg
          value={view}
          onChange={setView}
          options={[
            ['sessions', t('Sessions')],
            ['list', t('List')],
          ]}
          label={t('Show')}
        />
        {view === 'list' && <Search value={q} onInput={setQ} placeholder={t('User, IP, server, place…')} />}
      </div>
      {view === 'sessions' ? (
        <LiveGraph rows={live.data} speed={sp} servers={props.servers} history={history.current} onBlock={setBlock} />
      ) : order.length === 0 ? (
        <Empty title={live.data.length ? t('Nothing matches') : t('Nobody is connected right now')} />
      ) : (
        <div class="table-wrap">
          <table class="t live-t">
            <thead>
              <tr>
                <th>{t('User · address')}</th>
                <th>{t('From')}</th>
                <th class="hide-sm">{t('Server · protocol')}</th>
                <th class="right">{t('Speed now')}</th>
                <th class="hide-sm">{t('Connected')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {order.slice(0, shown).map((id) => {
                const list = groups.get(id)!
                const r0 = list[0]
                const u = userSpeed.get(id)
                const overLimit = r0.ip_limit > 0 && r0.user_ips > r0.ip_limit
                const addresses = mergeByAddress(list, u?.ips || [])
                const ipText = tCount(r0.user_ips, '{n} IP', '{n} IPs')
                return [
                  <tr class="group">
                    <td colSpan={3}>
                      <a class="cell-main" href={`/users/${id}`}>
                        {r0.user}
                      </a>
                      <span class={'cell-sub' + (overLimit ? ' crit-ink' : '')} style="margin-left:8px">
                        {r0.ip_limit > 0 ? t('{ips} of {limit} allowed', { ips: ipText, limit: r0.ip_limit }) : ipText}
                      </span>
                    </td>
                    <td class="right nowrap num live-total" title={t('This user now: all their servers and protocols, counted once')}>
                      {u ? (
                        <>
                          <span title={t('Download')}>↓ {bits(u.down)}</span>
                          <span class="lt-up" title={t('Upload')}>
                            ↑ {bits(u.up)}
                          </span>
                        </>
                      ) : (
                        <span class="faint">{t('idle')}</span>
                      )}
                    </td>
                    <td class="hide-sm" />
                    <td />
                  </tr>,
                  ...addresses.map((a) => {
                    const r = a.first
                    return (
                      <tr>
                        <td class="mono" style="padding-left:24px">
                          {a.ip}
                          {a.shared > 0 && (
                            <span
                              class="badge warn"
                              style="margin-left:6px"
                              title={tCount(
                                a.shared,
                                '{n} other user is online from this address: its speed is theirs too',
                                '{n} other users are online from this address: its speed is theirs too',
                              )}
                            >
                              {t('shared')}
                            </span>
                          )}
                        </td>
                        <td>
                          <Where country={r.country} city={r.city} org={r.org} asn={r.asn} />
                        </td>
                        <td class="hide-sm">
                          <div class="live-conns">
                            {a.conns.map((c) => {
                              const n = u?.protocols.find((x) => x.node_id === c.node_id && x.server_id === c.server_id)
                              return (
                                <span class="live-conn">
                                  <a href={`/servers/${c.server_id}`}>{c.server}</a> <span class="faint">· {c.protocol}</span>
                                  {n && (
                                    <span class="num lc-speed" title={t('This user on this protocol, all their addresses')}>
                                      ↓ {bits(n.down)} ↑ {bits(n.up)}
                                    </span>
                                  )}
                                </span>
                              )
                            })}
                          </div>
                        </td>
                        <td class="right nowrap num" title={t('This address, every protocol, all that crossed the network')}>
                          {a.up || a.down ? updown(a.down, a.up) : <span class="faint">—</span>}
                        </td>
                        <td class="hide-sm nowrap muted">
                          <Ago ts={a.since} />
                        </td>
                        <td class="actions">
                          <button class="btn sm ghost" onClick={() => setBlock(r)} title={t('Block {ip}', { ip: a.ip })}>
                            <Icon name="ban" size="sm" />
                            <span class="hide-sm">{t('Block')}</span>
                          </button>
                        </td>
                      </tr>
                    )
                  }),
                ]
              })}
            </tbody>
          </table>
          <More onMore={showMore} done={shown >= order.length} at={shown} />
        </div>
      )}
      {block && <BlockIPModal ip={block.ip} onClose={() => setBlock(null)} onSaved={live.reload} />}
    </>
  )
}

export function IPTable(props: { rows: IPRow[]; subName?: Map<number, User>; srvName: Map<number, string>; onBlock: (ip: string) => void; showSubs?: boolean }) {
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{t('IP')}</th>
            <th>{t('From')}</th>
            {props.showSubs && <th>{t('Users')}</th>}
            <th class="hide-sm">{t('Servers')}</th>
            <th class="right hide-sm">{t('Connections')}</th>
            <th class="right hide-sm">{t('Days')}</th>
            <th>{t('Last seen')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {props.rows.map((r) => (
            <tr>
              <td class="mono nowrap">
                {r.online && <span class="dot good live" style="margin-right:8px" title={t('online now')} />}
                {r.ip}
              </td>
              <td>
                <Where country={r.country} city={r.city} org={r.org} asn={r.asn} />
              </td>
              {props.showSubs && (
                <td>
                  <div class="row wrap" style="gap:4px">
                    {(r.users || []).map((id) => (
                      <a class="chip" href={`/users/${id}`}>
                        {props.subName?.get(id)?.name || `#${id}`}
                      </a>
                    ))}
                    {(r.users || []).length > 1 && (
                      <span class="badge warn" title={t('More than one user connected from this IP')}>
                        {t('shared')}
                      </span>
                    )}
                  </div>
                </td>
              )}
              <td class="hide-sm muted">{r.servers.map((id) => props.srvName.get(id) || `#${id}`).join(', ')}</td>
              <td class="right hide-sm">{r.conns.toLocaleString(intlLocale())}</td>
              <td class="right hide-sm">{r.days}</td>
              <td class="nowrap muted" title={t('first seen {time}', { time: dateTime(r.first) })}>
                <Ago ts={r.last} />
              </td>
              <td class="actions">
                <button class="btn sm ghost" onClick={() => props.onBlock(r.ip)}>
                  <Icon name="ban" size="sm" />
                  {t('Block')}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function IPsTab(props: { subName: Map<number, User>; srvName: Map<number, string>; servers: ServerBrief[] }) {
  const [days, setDays] = useState(7)
  const [q, setQ] = useState('')
  const [server, setServer] = useState(0)
  const [debounced, setDebounced] = useState('')
  const [block, setBlock] = useState<string | null>(null)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(q.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [q])
  const ips = usePaged(
    (offset, limit) => get<IPRow[]>(`/api/ips?days=${days}&q=${encodeURIComponent(debounced)}${server ? `&server=${server}` : ''}&offset=${offset}&limit=${limit}`),
    [days, debounced, server],
  )
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg value={days} onChange={setDays} options={[[1, t('24 h')], [7, t('7 days')], [30, t('30 days')], [90, t('90 days')]]} label={t('Period')} />
        {props.servers.length > 1 && (
          <select class="input" style="width:auto" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))} aria-label={t('Server')}>
            <option value={0}>{t('All servers')}</option>
            {props.servers.map((s) => (
              <option value={s.id}>{s.name}</option>
            ))}
          </select>
        )}
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder={t('IP, network, city, country code')} />
      </div>
      {ips.error && <ErrorBox error={ips.error} retry={ips.rows ? ips.more : ips.reload} />}
      {!ips.rows ? (
        !ips.error && <Loading />
      ) : ips.rows.length === 0 ? (
        <Empty title={t('No connections in this period')} />
      ) : (
        <>
          <IPTable rows={ips.rows} subName={props.subName} srvName={props.srvName} onBlock={setBlock} showSubs />
          <More onMore={ips.more} done={ips.done} loading={ips.loading} at={ips.rows.length} />
        </>
      )}
      {block && <BlockIPModal ip={block} onClose={() => setBlock(null)} />}
    </>
  )
}

// DestTable lists destinations by visits (connections): every protocol counts those, while bytes per
// destination are measured for WireGuard only - a traffic column would leave the rest blank.
export function DestTable(props: { rows: DestRow[]; subName?: Map<number, User>; showSubs?: boolean }) {
  const max = Math.max(1, ...props.rows.map((r) => r.conns))
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{t('Destination')}</th>
            <th class="right">{t('Visits')}</th>
            {props.showSubs && <th class="hide-sm">{t('Users')}</th>}
            <th class="hide-sm">{t('Last')}</th>
          </tr>
        </thead>
        <tbody>
          {props.rows.map((r) => (
            <tr>
              <td>
                <span class="mono">{r.host}</span>
                <span class="faint">
                  :{r.port} {r.network !== 'tcp' ? r.network : ''}
                </span>
                <div class="meter" style="margin-top:5px;max-width:220px">
                  <i style={{ width: (r.conns * 100) / max + '%' }} />
                </div>
              </td>
              <td class="right nowrap num">{r.conns.toLocaleString(intlLocale())}</td>
              {props.showSubs && (
                <td class="hide-sm">
                  <div class="row wrap" style="gap:4px">
                    {(r.users || []).slice(0, 4).map((id) => (
                      <a class="chip" href={`/users/${id}`}>
                        {props.subName?.get(id)?.name || `#${id}`}
                      </a>
                    ))}
                    {(r.users || []).length > 4 && <span class="faint">+{(r.users || []).length - 4}</span>}
                  </div>
                </td>
              )}
              <td class="hide-sm nowrap muted">
                <Ago ts={r.last} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function EventsTab(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  const [level, setLevel] = useState<'all' | 'warn'>('all')
  const server = Number(loc.query.get('server') || 0)
  const base = `/api/events?${level === 'warn' ? 'level=warn&' : ''}${server ? `server=${server}&` : ''}`
  const ev = usePaged<PanelEvent>((_, limit, last) => get<PanelEvent[]>(`${base}limit=${limit}${last ? `&before=${last.id}` : ''}`), [base])
  // new events go on top; the pages already loaded stay
  usePoll(
    () =>
      void get<PanelEvent[]>(`${base}limit=${PAGE}`).then((fresh) => {
        const have = ev.rows || []
        const top = have[0]?.id || 0
        const add = fresh.filter((x) => x.id > top)
        if (add.length) ev.set([...add, ...have])
      }, () => {}),
    EVENTS,
    [base],
  )
  const all = ev.rows || []
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg
          value={level}
          onChange={setLevel}
          options={[
            ['all', t('Everything')],
            ['warn', t('Warnings')],
          ]}
        />
        {props.servers.length > 1 && (
          <select class="input" style="width:auto" value={server} onChange={(e) => setQuery('server', e.currentTarget.value === '0' ? null : e.currentTarget.value)} aria-label={t('Server')}>
            <option value={0}>{t('All servers')}</option>
            {props.servers.map((s) => (
              <option value={s.id}>{s.name}</option>
            ))}
          </select>
        )}
      </div>
      {ev.error && <ErrorBox error={ev.error} retry={ev.rows ? ev.more : ev.reload} />}
      {!ev.rows ? (
        !ev.error && <Loading />
      ) : all.length === 0 ? (
        <Empty title={t('No events')} />
      ) : (
        <>
          <EventList events={all} />
          <More onMore={ev.more} done={ev.done} loading={ev.loading} at={all.length} />
        </>
      )}
    </>
  )
}

interface Block {
  id: number
  ip: string
  reason: string
  created_at: number
  expires_at: number
}

function BlocksTab() {
  const list = useAsync(() => get<Block[]>('/api/blocks'))
  const [adding, setAdding] = useState(false)
  const remove = async (b: Block) => {
    if (await ask({ title: t('Unblock {ip}?', { ip: b.ip }), body: <p style="margin-top:0">{t('It can connect again right away.')}</p>, confirm: t('Unblock') }))
      await run(() => del(`/api/blocks/${b.id}`), t('{ip} unblocked', { ip: b.ip })).then(list.reload)
  }
  return (
    <>
      <div class="row" style="margin-bottom:12px">
        <span class="muted grow">
          {t('Blocked addresses cannot reach any protocol or forward on your servers. Use it against abuse; to stop a person, pause the user instead. Whole countries are blocked on the Access page.')}
        </span>
        <button class="btn" onClick={() => setAdding(true)}>
          <Icon name="ban" size="sm" />
          {t('Block an IP')}
        </button>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No blocked IPs')} />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('IP')}</th>
                <th>{t('Reason')}</th>
                <th>{t('Since')}</th>
                <th>{t('Until')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.data.map((b) => (
                <tr>
                  <td class="mono">{b.ip}</td>
                  <td class="muted">{b.reason || '—'}</td>
                  <td class="nowrap muted">
                    <Ago ts={b.created_at} />
                  </td>
                  <td class="nowrap">{b.expires_at ? dateTime(b.expires_at) : t('removed by hand')}</td>
                  <td class="actions">
                    <button class="btn sm ghost" onClick={() => remove(b)}>
                      {t('Unblock')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && <BlockIPModal onClose={() => setAdding(false)} onSaved={list.reload} />}
    </>
  )
}

