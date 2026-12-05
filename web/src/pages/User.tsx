import { useEffect, useMemo, useState } from 'preact/hooks'
import { Client, CountMode, DayTraffic, DestRow, Endpoint, PanelEvent, IPRow, Server, User, bytes, size, date, dateTime, del, get, patch, pct, plural, post, NodeLimit } from '../api'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { Ago, Code, CopyButton, Crumb, Empty, ErrorBox, Loading, Menu, Meter, Modal, PageHead, QR, Search, Seg, StackChart, Tabs, ask, copyText, run, toast, toastError, topSeries, useAsync, usePoll } from '../ui'
import { BlockIPModal, DestTable, EventList, IPTable, Where } from './Monitor'
import { NewUsers, UserForm, UserStatus } from './Users'
import { ApplyPlan, countName } from './Plans'
import { userURL } from '../session'
import { UserForwards } from './UserForwards'

interface ProtocolUsage {
  node_id: number
  server_id: number
  server: string
  protocol: string
  removed: boolean
  cycle_up: number
  cycle_down: number
  total_up: number
  total_down: number
  last_at: number
}

interface UserDetail {
  user: User
  endpoints: (Endpoint & { node_id?: number })[]
  clients: Client[]
  usage: ProtocolUsage[] | null
}

// UsageByProtocol is the user's traffic per protocol, both ways: this cycle and all time. Each share
// is of the cycle's traffic over all protocols (so they add up to 100%); the quota may count less
// of it (count_mode: downloads only, uploads only or the larger way), which the heading says.
function UsageByProtocol(props: { usage: ProtocolUsage[]; countMode?: CountMode }) {
  const [all, setAll] = useState(false)
  if (props.usage.length === 0) return null
  const shown = all ? props.usage : props.usage.slice(0, 6)
  const total = props.usage.reduce((a, u) => a + u.cycle_up + u.cycle_down, 0)
  const counts = props.countMode && props.countMode !== 'both' ? countName(props.countMode).toLowerCase() : ''
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">01</span>
        <h2 class="h">Usage by protocol</h2>
        <span class="pm">
          traffic both ways, exact as each server counted it{counts ? ` · the quota counts ${counts}` : ''}
        </span>
      </div>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>Protocol</th>
              <th class="right">This cycle</th>
              <th class="right hide-sm" title="Of this cycle's traffic over all protocols">
                Share
              </th>
              <th class="right">All time</th>
              <th class="right hide-sm">Last used</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((u) => {
              const cyc = u.cycle_up + u.cycle_down
              return (
                <tr>
                  <td>
                    <span class="cell-main">{u.protocol}</span>
                    <div class="cell-sub">
                      {u.server_id > 0 && !u.removed ? <a href={`/servers/${u.server_id}`}>{u.server}</a> : u.server}
                      {u.removed && ' · removed'}
                    </div>
                  </td>
                  <td class="right">
                    {bytes(cyc)}
                    <div class="cell-sub">
                      ↓ {bytes(u.cycle_down)} · ↑ {bytes(u.cycle_up)}
                    </div>
                  </td>
                  <td class="right muted hide-sm">{total > 0 ? Math.round((cyc * 100) / total) : 0}%</td>
                  <td class="right">{bytes(u.total_up + u.total_down)}</td>
                  <td class="right muted hide-sm">{u.last_at ? <Ago ts={u.last_at} /> : '—'}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {props.usage.length > 6 && (
        <button type="button" class="linkish" style="margin-top:10px" onClick={() => setAll(!all)}>
          {all ? 'Show the most used only' : `Show all ${props.usage.length} protocols`}
        </button>
      )}
    </section>
  )
}

type Tab = 'online' | 'ips' | 'dests' | 'traffic' | 'endpoints' | 'forwarding' | 'activity' | 'preview'

export function UserPage(props: { id: number }) {
  const loc = useLocation()
  const tab = (loc.query.get('tab') as Tab) || 'online'
  const res = useAsync(() => get<UserDetail>(`/api/users/${props.id}`), [props.id])
  const [editing, setEditing] = useState(false)
  const [applying, setApplying] = useState(false)
  const [shown, setShown] = useState<User | null>(null)
  usePoll(() => void res.reload(), 10000, [props.id])

  if (!res.data) return res.error ? <><Crumb href="/users" label="Users" /><ErrorBox error={res.error} retry={res.reload} /></> : <Loading />
  const sub = res.data.user
  const used = sub.used

  const act = async (action: string, done: string) => {
    if (await run(() => post(`/api/users/${sub.id}/${action}`), done)) void res.reload()
  }
  const pause = async () => {
    const ok = await ask({
      title: `Pause ${sub.name}?`,
      body: (
        <p style="margin-top:0">
          Every device using this user's link is disconnected now and cannot connect until you resume it. The link keeps working but shows that it is paused.
        </p>
      ),
      confirm: 'Pause now',
      danger: true,
    })
    if (ok) await act('pause', `${sub.name} paused`)
  }
  const rotateLink = async () => {
    const ok = await ask({
      title: 'Issue a new link?',
      body: (
        <p style="margin-top:0">
          The current link stops working. Devices that already imported it stay connected, but they cannot refresh until they import the new link. Use this when a link was shared.
        </p>
      ),
      confirm: 'Issue new link',
      danger: true,
    })
    if (ok) await act('rotate-link', 'New link issued')
  }
  const resetKeys = async () => {
    const ok = await ask({
      title: 'Reset the credentials?',
      body: (
        <p style="margin-top:0">
          Every device using this user's link is disconnected and must refresh the subscription to connect again. The link itself stays the same. Use this to kick out devices that copied the
          configuration.
        </p>
      ),
      confirm: 'Reset credentials',
      danger: true,
    })
    if (ok) await act('reset-keys', 'Credentials reset - devices must refresh')
  }
  const resetUsage = async () => {
    const back = sub.status === 'out_of_data' ? ` ${sub.name} can connect again at once.` : ''
    if (await ask({ title: 'Reset this cycle’s usage to zero?', body: <p style="margin-top:0">Total history stays.{back}</p>, confirm: 'Reset usage' })) await act('reset-usage', 'Usage reset')
  }
  const remove = async () => {
    const ok = await ask({
      title: `Delete ${sub.name}?`,
      body: <p style="margin-top:0">Every device using the link is disconnected for good, the link stops working and the user can no longer sign in.</p>,
      confirm: 'Delete user',
      danger: true,
      typed: sub.name,
    })
    if (ok && (await run(() => del(`/api/users/${sub.id}`), `${sub.name} deleted`))) navigate('/users')
  }

  return (
    <>
      <PageHead
        crumb={<Crumb href="/users" label="Users" />}
        title={sub.name}
        sub={
          <span class="row wrap" style="gap:12px">
            <UserStatus user={sub} />
            <span>created {date(sub.created_at)}</span>
            {sub.can_sign_in && <span class="mono">{sub.username}</span>}
          </span>
        }
        actions={
          <>
            {sub.paused ? (
              <button class="btn primary" onClick={() => act('resume', `${sub.name} resumed`)}>
                <Icon name="play" size="sm" />
                Resume
              </button>
            ) : (
              <button class="btn" onClick={pause}>
                <Icon name="pause" size="sm" />
                Pause
              </button>
            )}
            <button class="btn" onClick={() => setEditing(true)}>
              <Icon name="edit" size="sm" />
              Edit
            </button>
            <Menu label="More actions">
              <button onClick={rotateLink}>
                <Icon name="link" size="sm" />
                Issue a new link…
              </button>
              <button onClick={resetKeys}>
                <Icon name="key" size="sm" />
                Reset credentials…
              </button>
              <button onClick={resetUsage}>
                <Icon name="refresh" size="sm" />
                Reset usage…
              </button>
              <button onClick={() => setApplying(true)}>
                <Icon name="clock" size="sm" />
                New period on a plan…
              </button>
              <div class="sep" />
              <button onClick={remove}>
                <Icon name="trash" size="sm" />
                Delete…
              </button>
            </Menu>
          </>
        }
      />
      {sub.paused && (
        <div class="callout warn">
          <Icon name="pause" size="sm" />
          <div>
            Paused <Ago ts={sub.paused_at} />. Devices cannot connect until you resume it.
          </div>
        </div>
      )}
      {sub.status === 'out_of_data' && (
        <div class="callout crit">
          <Icon name="ban" size="sm" />
          <div class="grow">
            Out of data: {sub.name} used all of their {size(sub.quota)}. No server lets them in until{' '}
            {sub.next_reset > 0 ? <b>{date(sub.next_reset)}, when their data starts over</b> : <b>you give them more data</b>} - or at once when you raise their quota or reset their usage. Their link keeps
            working and tells them why.{' '}
            {sub.grace_until ? (
              <>
                What they have open may go on until <b>{dateTime(sub.grace_until)}</b> or {bytes(sub.grace_left || 0)} more, whichever comes first (loose mode) - then it is cut.
              </>
            ) : (
              'Everything they had open was cut.'
            )}
          </div>
          <button class="btn sm" onClick={() => setEditing(true)}>
            Raise quota
          </button>
          <button class="btn sm" onClick={resetUsage}>
            Reset usage…
          </button>
        </div>
      )}
      {sub.note && <p class="muted" style="margin-top:-8px;white-space:pre-wrap">{sub.note}</p>}
      {sub.turned_away && sub.turned_away.length > 0 && (
        <div class="callout warn">
          <Icon name="ban" size="sm" />
          <div>
            {plural(sub.turned_away.length, 'device')} over the limit of{' '}
            {sub.self_ip_limit && (!(sub.device_mode === 'refuse' && sub.ip_limit > 0) || sub.self_ip_limit < sub.ip_limit) ? `${sub.self_ip_limit} (the user’s own choice)` : sub.ip_limit} turned away now: <span class="mono">{sub.turned_away.join(', ')}</span>. They get in once one of the others has been
            offline for two minutes.
          </div>
        </div>
      )}

      <div class="kpis">
        <div class="kpi">
          <div class="v">{bytes(used)}</div>
          <div class="l">
            this cycle{sub.quota > 0 ? ` of ${size(sub.quota)}` : ' · no quota'}
            {sub.count_mode && sub.count_mode !== 'both' ? ` · ${countName(sub.count_mode).toLowerCase()}` : ''}
            {sub.next_reset > 0 ? ` · resets ${date(sub.next_reset)}` : ''}
          </div>
          {sub.quota > 0 && <Meter pct={pct(used, sub.quota)} label="Quota used" />}
        </div>
        <div class="kpi">
          <div class={'v' + (sub.ip_limit > 0 && sub.online_ips > sub.ip_limit ? ' crit-ink' : '')}>
            {sub.online_ips}
            {sub.ip_limit > 0 && <span class="unit">/ {sub.ip_limit}</span>}
          </div>
          <div class="l">
            IPs online now{sub.ip_limit > 0 && sub.device_mode === 'refuse' ? ' · extra devices turned away' : ''}
            {sub.self_ip_limit ? ` · their own limit: ${sub.self_ip_limit}` : ''}
            {sub.speed_limit > 0 ? ` · ${sub.speed_limit >= 1000 && sub.speed_limit % 1000 === 0 ? sub.speed_limit / 1000 + ' Gbps' : sub.speed_limit + ' Mbps'} max` : ''}
          </div>
          <div class="s">{plural(sub.ips_24h, 'different IP')} in 24 h</div>
        </div>
        <div class="kpi">
          <div class="v">{sub.expires_at ? date(sub.expires_at) : '—'}</div>
          <div class="l">{sub.expires_at ? 'valid until' : 'no end date'}</div>
          <div class="s">
            total {bytes(sub.total_up + sub.total_down)} since {date(sub.created_at)}
          </div>
        </div>
        <div class="kpi">
          <div class="v">
            <Ago ts={sub.last_fetch_at} />
          </div>
          <div class="l">last refreshed by an app</div>
          <div class="s ellipsis" title={sub.last_fetch_ua}>
            {sub.last_fetch_ip ? `${sub.last_fetch_ip} · ${uaShort(sub.last_fetch_ua)}` : 'never imported yet'}
          </div>
        </div>
      </div>

      {(sub.node_limits || []).length > 0 && <NodeLimits limits={sub.node_limits!} stop={sub.node_quota_mode === 'stop'} next={sub.next_reset} />}

      <UsageByProtocol usage={res.data.usage || []} countMode={sub.count_mode} />

      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">Link</h2>
          <span class="pm">one link - every app picks its own format</span>
        </div>
        <div class="share">
          <QR text={sub.link} />
          <div class="grow">
            <Code text={sub.link} label="Copy link" />
            <div class="row wrap" style="margin:10px 0 16px">
              <CopyButton text={sub.link} label="Copy link" asButton small />
              <a class="btn sm" href={sub.link + '?client=html'} target="_blank" rel="noopener noreferrer">
                <Icon name="external" size="sm" />
                Open the user page
              </a>
            </div>
            <div class="apps">
              {res.data.clients.map((c) =>
                c.import ? (
                  <a class="app" href={c.import}>
                    <b>{c.name}</b>
                    <span>{c.platform} · open to import</span>
                  </a>
                ) : (
                  <AppCopy client={c} />
                ),
              )}
            </div>
          </div>
        </div>
      </section>

      <SignIn user={sub} onChanged={res.reload} onPassword={setShown} />

      <Tabs<Tab>
        value={tab}
        onChange={(t) => setQuery('tab', t === 'online' ? null : t)}
        tabs={[
          ['online', 'Online now', sub.online_ips || 0], // devices, one per address - as the KPI and the IP limit count
          ['ips', 'IP history'],
          ['dests', 'Destinations'],
          ['traffic', 'Traffic'],
          ['endpoints', 'Endpoints', res.data.endpoints.length],
          ['forwarding', 'Port forwarding'],
          ['activity', 'Activity'],
          ['preview', 'Config preview'],
        ]}
      />
      {tab === 'online' && <OnlineTab sub={sub} />}
      {tab === 'ips' && <SubIPs sub={sub} />}
      {tab === 'dests' && <SubDests sub={sub} />}
      {tab === 'traffic' && <SubTraffic sub={sub} />}
      {tab === 'endpoints' && <Endpoints sub={sub} endpoints={res.data.endpoints} />}
      {tab === 'forwarding' && <UserForwards sub={sub} />}
      {tab === 'activity' && <SubEvents sub={sub} />}
      {tab === 'preview' && <Preview sub={sub} />}

      {shown && <NewUsers users={[shown]} onClose={() => setShown(null)} />}
      {applying && (
        <ApplyPlan
          user={sub}
          onClose={() => setApplying(false)}
          onSaved={() => {
            setApplying(false)
            void res.reload()
          }}
        />
      )}
      {editing && (
        <UserForm
          user={sub}
          onClose={() => setEditing(false)}
          onSaved={(list) => {
            setEditing(false)
            void res.reload()
            if (list[0]?.password) setShown(list[0]) // a sign-in made from the name: its password, once
          }}
        />
      )}
    </>
  )
}

function uaShort(ua: string): string {
  if (!ua) return 'unknown app'
  const first = ua.split(/[\s;(]/)[0]
  return first.length > 40 ? first.slice(0, 40) + '…' : first
}

function AppCopy(props: { client: Client }) {
  return (
    <button
      class="app"
      onClick={async () => {
        if (await copyText(props.client.link)) toast(`Link for ${props.client.name} copied`)
      }}
    >
      <b>{props.client.name}</b>
      <span>{props.client.platform} · copy link</span>
    </button>
  )
}

function OnlineTab(props: { sub: User }) {
  const [block, setBlock] = useState<string | null>(null)
  const list = props.sub.online || []
  if (list.length === 0) return <Empty title="Not connected right now">{props.sub.last_online_at ? <>Last seen online <Ago ts={props.sub.last_online_at} />.</> : 'Never connected yet.'}</Empty>
  return (
    <>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>IP</th>
              <th>From</th>
              <th>Server · protocol</th>
              <th>Connected</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {list.map((o) => (
              <tr>
                <td class="mono">{o.ip}</td>
                <td>
                  <Where country={o.country} city={o.city} org={o.org} asn={o.asn} />
                </td>
                <td>
                  <a href={`/servers/${o.server_id}`}>{o.server}</a> <span class="faint">· {o.protocol}</span>
                </td>
                <td class="muted nowrap">
                  <Ago ts={o.since} />
                </td>
                <td class="actions">
                  <button class="btn sm ghost" onClick={() => setBlock(o.ip)}>
                    <Icon name="ban" size="sm" />
                    Block
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {block && <BlockIPModal ip={block} onClose={() => setBlock(null)} />}
    </>
  )
}

function SubIPs(props: { sub: User }) {
  const [days, setDays] = useState(7)
  const [block, setBlock] = useState<string | null>(null)
  const ips = useAsync(() => get<IPRow[]>(`/api/users/${props.sub.id}/ips?days=${days}`), [days])
  const servers = useAsync(() => get<Server[]>('/api/servers'))
  const srvName = useMemo(() => new Map((servers.data || []).map((s) => [s.id, s.name])), [servers.data])
  const countries = new Set((ips.data || []).map((r) => r.country).filter(Boolean))
  const nets = new Set((ips.data || []).map((r) => r.asn).filter(Boolean))
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg value={days} onChange={setDays} options={[[1, '24 h'], [7, '7 days'], [30, '30 days'], [90, '90 days']]} label="Period" />
        {ips.data && ips.data.length > 0 && (
          <span class="muted">
            {plural(ips.data.length, 'IP')} · {plural(nets.size, 'network')} · {plural(countries.size, 'country', 'countries')}
            {countries.size > 2 && <span class="warn-ink"> · used from several countries</span>}
          </span>
        )}
      </div>
      {!ips.data ? (
        ips.error ? <ErrorBox error={ips.error} retry={ips.reload} /> : <Loading />
      ) : ips.data.length === 0 ? (
        <Empty title="No connections in this period" />
      ) : (
        <IPTable rows={ips.data} srvName={srvName} onBlock={setBlock} />
      )}
      {block && <BlockIPModal ip={block} onClose={() => setBlock(null)} />}
    </>
  )
}

function SubDests(props: { sub: User }) {
  const [days, setDays] = useState(7)
  const [q, setQ] = useState('')
  const [debounced, setDebounced] = useState('')
  useEffect(() => {
    const t = window.setTimeout(() => setDebounced(q.trim()), 300)
    return () => window.clearTimeout(t)
  }, [q])
  const d = useAsync(() => get<DestRow[]>(`/api/users/${props.sub.id}/dests?days=${days}&q=${encodeURIComponent(debounced)}`), [days, debounced])
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg value={days} onChange={setDays} options={[[1, 'Today'], [7, '7 days'], [30, '30 days']]} label="Period" />
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder="Domain or IP" />
      </div>
      {!d.data ? d.error ? <ErrorBox error={d.error} retry={d.reload} /> : <Loading /> : d.data.length === 0 ? <Empty title="No destinations recorded" /> : <DestTable rows={d.data} />}
    </>
  )
}

type TrafficSplit = 'protocol' | 'server' | 'direction'

interface TrafficTotals {
  name: string
  up: number
  down: number
  daily: number[]
}

// NodeLimits shows what is left of each limit on a single protocol, this cycle.
function NodeLimits(props: { limits: NodeLimit[]; stop: boolean; next: number }) {
  return (
    <section class="panel" style="margin-top:6px">
      <div class="ph">
        <h2 class="h">Limits per protocol</h2>
        <span class="pm">{props.stop ? 'a protocol used up stops serving them until the cycle starts over' : 'used up: an alert only'}</span>
      </div>
      <div class="nl-list">
        {props.limits.map((l) => (
          <div class={'nl-row' + (l.used >= l.quota ? ' out' : '')}>
            <div class="nl-name">
              <b class="ellipsis">{l.protocol}</b>
              <span class="faint ellipsis">{l.server}{l.removed ? ' · removed' : ''}</span>
            </div>
            <Meter pct={pct(l.used, l.quota)} label={`${l.server} · ${l.protocol} used`} />
            <div class="nl-left">
              <b>{bytes(l.left)}</b> left of {size(l.quota)}
              {l.stopped ? <span class="badge crit" style="margin-left:8px">stopped{props.next ? ' until ' + date(props.next) : ''}</span> : null}
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}

function SubTraffic(props: { sub: User }) {
  const [days, setDays] = useState(30)
  const [split, setSplit] = useState<TrafficSplit>(() => {
    try {
      return (localStorage.getItem('meridian.traffic.split') as TrafficSplit) || 'protocol'
    } catch {
      return 'protocol'
    }
  })
  const chooseSplit = (v: TrafficSplit) => {
    setSplit(v)
    try {
      localStorage.setItem('meridian.traffic.split', v)
    } catch {
      /* a convenience only */
    }
  }
  const t = useAsync(
    () =>
      get<{
        days: DayTraffic[]
        nodes: (TrafficTotals & { node_id: number; server_id: number })[] | null
        servers: (TrafficTotals & { server_id: number })[] | null
      }>(`/api/users/${props.sub.id}/traffic?days=${days}`),
    [days],
  )
  if (!t.data) return t.error ? <ErrorBox error={t.error} retry={t.reload} /> : <Loading />
  const data = t.data
  const total = data.days.reduce((a, d) => a + d.up + d.down, 0)
  const nodes = data.nodes || []
  const servers = data.servers || []
  const series =
    split === 'direction'
      ? [
          { key: 'down', label: 'Download', values: data.days.map((d) => d.down), color: 'var(--c1)' },
          { key: 'up', label: 'Upload', values: data.days.map((d) => d.up), color: 'var(--c3)' },
        ]
      : split === 'server'
        ? topSeries(servers.map((x) => ({ key: 's' + x.server_id, label: x.name, values: x.daily || [] })), 8, 'Other servers')
        : topSeries(nodes.map((x) => ({ key: 'n' + x.node_id, label: x.name, values: x.daily || [] })), 8, 'Other protocols')
  const colorOf = (key: string) => series.find((x) => x.key === key)?.color
  const table = (rows: (TrafficTotals & { key: string; href?: string })[], head: string) => (
    <div class="table-wrap" style="margin-top:18px">
      <table class="t">
        <thead>
          <tr>
            <th>{head}</th>
            <th class="right">Download</th>
            <th class="right">Upload</th>
            <th class="right">Share</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((n) => {
            // the colour of its layer in the chart; the smaller ones share the grey "other" layer
            const c = colorOf(n.key) || (split !== 'direction' && n.up + n.down > 0 && series.some((x) => x.key === '__other') ? 'var(--ink-4)' : undefined)
            return (
              <tr>
                <td>
                  {c && <i class="dot-c" style={{ background: c }} />}
                  {n.href ? <a href={n.href}>{n.name}</a> : n.name}
                </td>
                <td class="right">{bytes(n.down)}</td>
                <td class="right">{bytes(n.up)}</td>
                <td class="right muted">{total ? Math.round(((n.up + n.down) * 100) / total) : 0}%</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px;gap:10px">
        <Seg value={days} onChange={setDays} options={[[7, '7 days'], [30, '30 days'], [90, '90 days']]} label="Period" />
        <Seg
          value={split}
          onChange={chooseSplit}
          label="Split by"
          options={[
            ['protocol', 'By protocol'],
            ['server', 'By server'],
            ['direction', 'Download / upload'],
          ]}
        />
        <span class="muted">{bytes(total)} in this period</span>
      </div>
      <StackChart days={data.days.map((d) => d.day)} series={series} height={180} label={`${props.sub.name}'s traffic per day`} />
      {split !== 'protocol' && servers.length > 0 &&
        table(
          servers.map((x) => ({ ...x, key: 's' + x.server_id, href: x.server_id > 0 ? `/servers/${x.server_id}` : undefined })),
          'Server',
        )}
      {split !== 'server' && nodes.length > 0 && table(nodes.map((x) => ({ ...x, key: 'n' + x.node_id })), 'Server · protocol')}
    </>
  )
}

function Endpoints(props: { sub: User; endpoints: (Endpoint & { node_id?: number })[] }) {
  const [show, setShow] = useState<(Endpoint & { node_id?: number }) | null>(null)
  if (props.endpoints.length === 0)
    return (
      <Empty title="No endpoints">
        This user's link covers no server with a protocol yet. Add protocols to a server, or include more servers in <b>Edit</b>.
      </Empty>
    )
  return (
    <>
      <p class="muted" style="margin-top:0">
        What the link contains. Most people only need the link above; single entries are for apps without subscription support.
      </p>
      <div class="list">
        {props.endpoints.map((e) => (
          <div class="li">
            <span class="badge accent">{e.kind}</span>
            <span class="grow">
              {e.name}
              <div class="cell-sub mono">
                {e.host}:{e.port}
              </div>
            </span>
            {e.uri && <CopyButton text={e.uri} label="Copy share link" small />}
            {e.wg_config && <CopyButton text={e.wg_config} label="Copy WireGuard config" small />}
            {e.wg_config && e.node_id && (
              <a class="icon-btn sm" href={`${props.sub.link}/wg/${e.node_id}.conf`} download aria-label="Download WireGuard config">
                <Icon name="download" size="sm" />
              </a>
            )}
            <button class="icon-btn sm" aria-label="Show QR code" onClick={() => setShow(e)}>
              <Icon name="qr" size="sm" />
            </button>
          </div>
        ))}
      </div>
      {show && (
        <Modal title={show.name} onClose={() => setShow(null)}>
          <div style="display:grid;place-items:center;gap:12px;padding-bottom:12px">
            <QR text={show.wg_config || show.uri || ''} size={240} />
            <span class="muted" style="text-align:center">
              {show.wg_config ? 'Scan with the WireGuard app: + → Create from QR code.' : 'Scan with any app that reads share links.'}
            </span>
            <Code text={show.wg_config || show.uri || ''} pre={!!show.wg_config} />
          </div>
        </Modal>
      )}
    </>
  )
}

function SubEvents(props: { sub: User }) {
  const ev = useAsync(() => get<PanelEvent[]>(`/api/events?user=${props.sub.id}&limit=50`))
  if (!ev.data) return ev.error ? <ErrorBox error={ev.error} retry={ev.reload} /> : <Loading />
  return ev.data.length ? <EventList events={ev.data} /> : <Empty title="No activity yet" />
}

const formats: [string, string][] = [
  ['clash', 'Clash Verge / FlClash / mihomo'],
  ['singbox', 'sing-box'],
  ['shadowrocket', 'Shadowrocket'],
  ['base64', 'v2rayN / v2rayNG / v2Box'],
  ['hiddify', 'Hiddify / NekoBox / Karing'],
  ['stash', 'Stash'],
  ['loon', 'Loon'],
  ['surge', 'Surge'],
  ['quanx', 'Quantumult X'],
  ['uri', 'Plain links'],
]

function Preview(props: { sub: User }) {
  const [client, setClient] = useState('clash')
  const p = useAsync(() => get<{ content: string; content_type: string; skipped: string[] | null }>(`/api/users/${props.sub.id}/preview?client=${client}`), [client])
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <select class="input" style="width:auto" value={client} onChange={(e) => setClient(e.currentTarget.value)} aria-label="App">
          {formats.map(([v, l]) => (
            <option value={v}>{l}</option>
          ))}
        </select>
        <span class="muted">Exactly what this app receives.</span>
      </div>
      {!p.data ? (
        p.error ? <ErrorBox error={p.error} retry={p.reload} /> : <Loading />
      ) : (
        <>
          {(p.data.skipped || []).length > 0 && (
            <div class="callout">
              <Icon name="info" size="sm" />
              <div>Left out because this app does not support them: {(p.data.skipped || []).join(', ')}.</div>
            </div>
          )}
          <Code text={p.data.content} pre />
        </>
      )}
    </>
  )
}


// SignIn manages the user's sign-in to their own page.
function SignIn(props: { user: User; onChanged: () => void; onPassword: (u: User) => void }) {
  const u = props.user
  const [busy, setBusy] = useState(false)
  const generate = async (confirmFirst: boolean) => {
    if (
      confirmFirst &&
      !(await ask({
        title: `New password for ${u.name}?`,
        body: <p style="margin-top:0">A new password is generated and shown once. The old one stops working and {u.name} is signed out everywhere.</p>,
        confirm: 'Generate password',
      }))
    )
      return
    setBusy(true)
    try {
      props.onPassword(await post<User>(`/api/users/${u.id}/new-password`))
      props.onChanged()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  const remove = async () => {
    if (!(await ask({ title: 'Remove the sign-in?', body: <p style="margin-top:0">{u.name} can no longer sign in. Their link keeps working.</p>, confirm: 'Remove sign-in', danger: true }))) return
    if (await run(() => patch(`/api/users/${u.id}`, { username: '' }), 'Sign-in removed')) props.onChanged()
  }
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">03</span>
        <h2 class="h">Their own page</h2>
        <span class="pm">usage per server, devices and the link</span>
      </div>
      {u.can_sign_in ? (
        <div class="row wrap" style="gap:14px">
          <dl class="kv grow" style="margin:0">
            <dt>Signs in at</dt>
            <dd class="mono">{userURL()}</dd>
            <dt>Username</dt>
            <dd class="mono">{u.username}</dd>
            <dt>Last sign-in</dt>
            <dd>
              {u.last_login_at ? (
                <>
                  <Ago ts={u.last_login_at} /> <span class="faint">from {u.last_login_ip}</span>
                </>
              ) : (
                'never'
              )}
            </dd>
          </dl>
          <div class="row wrap" style="gap:8px">
            <button class="btn" disabled={busy} onClick={() => generate(true)}>
              <Icon name="key" size="sm" />
              New password
            </button>
            <button class="btn ghost" onClick={() => run(() => post(`/api/users/${u.id}/sign-out`), `${u.name} signed out everywhere`)}>
              Sign out everywhere
            </button>
            <button class="btn ghost" onClick={remove}>
              Remove sign-in
            </button>
          </div>
        </div>
      ) : (
        <div class="row wrap" style="gap:14px">
          <p class="muted grow" style="margin:0">
            {u.name} has no sign-in. With one, they see their link, connected devices and usage per server on this site.
          </p>
          <button class="btn primary" disabled={busy} onClick={() => generate(false)}>
            <Icon name="key" size="sm" />
            Give {u.name} a sign-in
          </button>
        </div>
      )}
    </section>
  )
}
