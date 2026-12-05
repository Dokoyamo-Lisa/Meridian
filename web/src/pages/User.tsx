import { useEffect, useMemo, useState } from 'preact/hooks'
import { Client, CountMode, DayTraffic, DestRow, Endpoint, PanelEvent, IPRow, Server, User, bytes, size, date, dateTime, del, get, patch, pct, post, NodeLimit } from '../api'
import { t, tCount } from '../i18n.ts'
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
        <h2 class="h">{t('Usage by protocol')}</h2>
        <span class="pm">
          {counts
            ? t('traffic both ways, exact as each server counted it · the quota counts {counts}', { counts })
            : t('traffic both ways, exact as each server counted it')}
        </span>
      </div>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>{t('Protocol')}</th>
              <th class="right">{t('This cycle')}</th>
              <th class="right hide-sm" title={t("Of this cycle's traffic over all protocols")}>
                {t('Share')}
              </th>
              <th class="right">{t('All time')}</th>
              <th class="right hide-sm">{t('Last used')}</th>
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
                      {u.removed && ` · ${t('removed')}`}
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
          {all ? t('Show the most used only') : t('Show all {n} protocols', { n: props.usage.length })}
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

  if (!res.data) return res.error ? <><Crumb href="/users" label={t('Users')} /><ErrorBox error={res.error} retry={res.reload} /></> : <Loading />
  const sub = res.data.user
  const used = sub.used

  const act = async (action: string, done: string) => {
    if (await run(() => post(`/api/users/${sub.id}/${action}`), done)) void res.reload()
  }
  const pause = async () => {
    const ok = await ask({
      title: t('Pause {name}?', { name: sub.name }),
      body: (
        <p style="margin-top:0">
          {t("Every device using this user's link is disconnected now and cannot connect until you resume it. The link keeps working but shows that it is paused.")}
        </p>
      ),
      confirm: t('Pause now'),
      danger: true,
    })
    if (ok) await act('pause', t('{name} paused', { name: sub.name }))
  }
  const rotateLink = async () => {
    const ok = await ask({
      title: t('Issue a new link?'),
      body: (
        <p style="margin-top:0">
          {t('The current link stops working. Devices that already imported it stay connected, but they cannot refresh until they import the new link. Use this when a link was shared.')}
        </p>
      ),
      confirm: t('Issue new link'),
      danger: true,
    })
    if (ok) await act('rotate-link', t('New link issued'))
  }
  const resetKeys = async () => {
    const ok = await ask({
      title: t('Reset the credentials?'),
      body: (
        <p style="margin-top:0">
          {t("Every device using this user's link is disconnected and must refresh the subscription to connect again. The link itself stays the same. Use this to kick out devices that copied the configuration.")}
        </p>
      ),
      confirm: t('Reset credentials'),
      danger: true,
    })
    if (ok) await act('reset-keys', t('Credentials reset - devices must refresh'))
  }
  const resetUsage = async () => {
    if (
      await ask({
        title: t('Reset this cycle’s usage to zero?'),
        body: (
          <p style="margin-top:0">
            {sub.status === 'out_of_data' ? t('Total history stays. {name} can connect again at once.', { name: sub.name }) : t('Total history stays.')}
          </p>
        ),
        confirm: t('Reset usage'),
      })
    )
      await act('reset-usage', t('Usage reset'))
  }
  const remove = async () => {
    const ok = await ask({
      title: t('Delete {name}?', { name: sub.name }),
      body: <p style="margin-top:0">{t('Every device using the link is disconnected for good, the link stops working and the user can no longer sign in.')}</p>,
      confirm: t('Delete user'),
      danger: true,
      typed: sub.name,
    })
    if (ok && (await run(() => del(`/api/users/${sub.id}`), t('{name} deleted', { name: sub.name })))) navigate('/users')
  }

  return (
    <>
      <PageHead
        crumb={<Crumb href="/users" label={t('Users')} />}
        title={sub.name}
        sub={
          <span class="row wrap" style="gap:12px">
            <UserStatus user={sub} />
            <span>{t('created {date}', { date: date(sub.created_at) })}</span>
            {sub.can_sign_in && <span class="mono">{sub.username}</span>}
          </span>
        }
        actions={
          <>
            {sub.paused ? (
              <button class="btn primary" onClick={() => act('resume', t('{name} resumed', { name: sub.name }))}>
                <Icon name="play" size="sm" />
                {t('Resume')}
              </button>
            ) : (
              <button class="btn" onClick={pause}>
                <Icon name="pause" size="sm" />
                {t('Pause')}
              </button>
            )}
            <button class="btn" onClick={() => setEditing(true)}>
              <Icon name="edit" size="sm" />
              {t('Edit')}
            </button>
            <Menu label={t('More actions')}>
              <button onClick={rotateLink}>
                <Icon name="link" size="sm" />
                {t('Issue a new link…')}
              </button>
              <button onClick={resetKeys}>
                <Icon name="key" size="sm" />
                {t('Reset credentials…')}
              </button>
              <button onClick={resetUsage}>
                <Icon name="refresh" size="sm" />
                {t('Reset usage…')}
              </button>
              <button onClick={() => setApplying(true)}>
                <Icon name="clock" size="sm" />
                {t('New period on a plan…')}
              </button>
              <div class="sep" />
              <button onClick={remove}>
                <Icon name="trash" size="sm" />
                {t('Delete…')}
              </button>
            </Menu>
          </>
        }
      />
      {sub.paused && (
        <div class="callout warn">
          <Icon name="pause" size="sm" />
          <div>
            {(() => {
              const [p1, p2] = t('Paused {ago}. Devices cannot connect until you resume it.').split('{ago}')
              return (
                <>
                  {p1}
                  <Ago ts={sub.paused_at} />
                  {p2}
                </>
              )
            })()}
          </div>
        </div>
      )}
      {sub.status === 'out_of_data' && (
        <div class="callout crit">
          <Icon name="ban" size="sm" />
          <div class="grow">
            {sub.next_reset > 0
              ? (() => {
                  const [o1, o2] = t('Out of data: {name} used all of their {quota}. No server lets them in until {reset} - or at once when you raise their quota or reset their usage. Their link keeps working and tells them why.', {
                    name: sub.name,
                    quota: size(sub.quota),
                    reset: '__RESET__',
                  }).split('__RESET__')
                  return (
                    <>
                      {o1}
                      <b>{t('{date}, when their data starts over', { date: date(sub.next_reset) })}</b>
                      {o2}
                    </>
                  )
                })()
              : (() => {
                  const [o1, o2] = t('Out of data: {name} used all of their {quota}. No server lets them in until {more} - or at once when you raise their quota or reset their usage. Their link keeps working and tells them why.', {
                    name: sub.name,
                    quota: size(sub.quota),
                    more: '__MORE__',
                  }).split('__MORE__')
                  return (
                    <>
                      {o1}
                      <b>{t('you give them more data')}</b>
                      {o2}
                    </>
                  )
                })()}{' '}
            {sub.grace_until
              ? (() => {
                  const [g1, g2] = t('What they have open may go on until {dt} or {left} more, whichever comes first (loose mode) - then it is cut.', {
                    dt: '__DT__',
                    left: bytes(sub.grace_left || 0),
                  }).split('__DT__')
                  return (
                    <>
                      {g1}
                      <b>{dateTime(sub.grace_until)}</b>
                      {g2}
                    </>
                  )
                })()
              : t('Everything they had open was cut.')}
          </div>
          <button class="btn sm" onClick={() => setEditing(true)}>
            {t('Raise quota')}
          </button>
          <button class="btn sm" onClick={resetUsage}>
            {t('Reset usage…')}
          </button>
        </div>
      )}
      {sub.note && <p class="muted" style="margin-top:-8px;white-space:pre-wrap">{sub.note}</p>}
      {sub.turned_away && sub.turned_away.length > 0 && (
        <div class="callout warn">
          <Icon name="ban" size="sm" />
          <div>
            {(() => {
              const limitVal =
                sub.self_ip_limit && (!(sub.device_mode === 'refuse' && sub.ip_limit > 0) || sub.self_ip_limit < sub.ip_limit)
                  ? t('{n} (the user’s own choice)', { n: sub.self_ip_limit })
                  : String(sub.ip_limit)
              const [d1, d2] = t('{devices} over the limit of {limit} turned away now: {ips}. They get in once one of the others has been offline for two minutes.', {
                devices: tCount(sub.turned_away!.length, '{n} device', '{n} devices'),
                limit: limitVal,
                ips: '__IPS__',
              }).split('__IPS__')
              return (
                <>
                  {d1}
                  <span class="mono">{sub.turned_away!.join(', ')}</span>
                  {d2}
                </>
              )
            })()}
          </div>
        </div>
      )}

      <div class="kpis">
        <div class="kpi">
          <div class="v">{bytes(used)}</div>
          <div class="l">
            {[
              sub.quota > 0 ? t('this cycle of {size}', { size: size(sub.quota) }) : t('this cycle · no quota'),
              sub.count_mode && sub.count_mode !== 'both' ? countName(sub.count_mode).toLowerCase() : '',
              sub.next_reset > 0 ? t('resets {date}', { date: date(sub.next_reset) }) : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </div>
          {sub.quota > 0 && <Meter pct={pct(used, sub.quota)} label={t('Quota used')} />}
        </div>
        <div class="kpi">
          <div class={'v' + (sub.ip_limit > 0 && sub.online_ips > sub.ip_limit ? ' crit-ink' : '')}>
            {sub.online_ips}
            {sub.ip_limit > 0 && <span class="unit">/ {sub.ip_limit}</span>}
          </div>
          <div class="l">
            {[
              t('IPs online now'),
              sub.ip_limit > 0 && sub.device_mode === 'refuse' ? t('extra devices turned away') : '',
              sub.self_ip_limit ? t('their own limit: {n}', { n: sub.self_ip_limit }) : '',
              sub.speed_limit > 0
                ? t('{speed} max', {
                    speed: sub.speed_limit >= 1000 && sub.speed_limit % 1000 === 0 ? `${sub.speed_limit / 1000} Gbps` : `${sub.speed_limit} Mbps`,
                  })
                : '',
            ]
              .filter(Boolean)
              .join(' · ')}
          </div>
          <div class="s">{t('{ips} in 24 h', { ips: tCount(sub.ips_24h, '{n} different IP', '{n} different IPs') })}</div>
        </div>
        <div class="kpi">
          <div class="v">{sub.expires_at ? date(sub.expires_at) : '—'}</div>
          <div class="l">{sub.expires_at ? t('valid until') : t('no end date')}</div>
          <div class="s">
            {t('total {total} since {date}', { total: bytes(sub.total_up + sub.total_down), date: date(sub.created_at) })}
          </div>
        </div>
        <div class="kpi">
          <div class="v">
            <Ago ts={sub.last_fetch_at} />
          </div>
          <div class="l">{t('last refreshed by an app')}</div>
          <div class="s ellipsis" title={sub.last_fetch_ua}>
            {sub.last_fetch_ip ? `${sub.last_fetch_ip} · ${uaShort(sub.last_fetch_ua)}` : t('never imported yet')}
          </div>
        </div>
      </div>

      {(sub.node_limits || []).length > 0 && <NodeLimits limits={sub.node_limits!} stop={sub.node_quota_mode === 'stop'} next={sub.next_reset} />}

      <UsageByProtocol usage={res.data.usage || []} countMode={sub.count_mode} />

      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('Link')}</h2>
          <span class="pm">{t('one link - every app picks its own format')}</span>
        </div>
        <div class="share">
          <QR text={sub.link} />
          <div class="grow">
            <Code text={sub.link} label={t('Copy link')} />
            <div class="row wrap" style="margin:10px 0 16px">
              <CopyButton text={sub.link} label={t('Copy link')} asButton small />
              <a class="btn sm" href={sub.link + '?client=html'} target="_blank" rel="noopener noreferrer">
                <Icon name="external" size="sm" />
                {t('Open the user page')}
              </a>
            </div>
            <div class="apps">
              {res.data.clients.map((c) =>
                c.import ? (
                  <a class="app" href={c.import}>
                    <b>{c.name}</b>
                    <span>{t('{platform} · open to import', { platform: c.platform })}</span>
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
        onChange={(nextTab) => setQuery('tab', nextTab === 'online' ? null : nextTab)}
        tabs={[
          ['online', t('Online now'), sub.online_ips || 0], // devices, one per address - as the KPI and the IP limit count
          ['ips', t('IP history')],
          ['dests', t('Destinations')],
          ['traffic', t('Traffic')],
          ['endpoints', t('Endpoints'), res.data.endpoints.length],
          ['forwarding', t('Port forwarding')],
          ['activity', t('Activity')],
          ['preview', t('Config preview')],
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
  if (!ua) return t('unknown app')
  const first = ua.split(/[\s;(]/)[0]
  return first.length > 40 ? first.slice(0, 40) + '…' : first
}

function AppCopy(props: { client: Client }) {
  return (
    <button
      class="app"
      onClick={async () => {
        if (await copyText(props.client.link)) toast(t('Link for {name} copied', { name: props.client.name }))
      }}
    >
      <b>{props.client.name}</b>
      <span>{t('{platform} · copy link', { platform: props.client.platform })}</span>
    </button>
  )
}

function OnlineTab(props: { sub: User }) {
  const [block, setBlock] = useState<string | null>(null)
  const list = props.sub.online || []
  if (list.length === 0) {
    const [o1, o2] = t('Last seen online {ago}.').split('{ago}')
    return (
      <Empty title={t('Not connected right now')}>
        {props.sub.last_online_at ? (
          <>
            {o1}
            <Ago ts={props.sub.last_online_at} />
            {o2}
          </>
        ) : (
          t('Never connected yet.')
        )}
      </Empty>
    )
  }
  return (
    <>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>{t('IP')}</th>
              <th>{t('From')}</th>
              <th>{t('Server · protocol')}</th>
              <th>{t('Connected')}</th>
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
                    {t('Block')}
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
        <Seg value={days} onChange={setDays} options={[[1, t('24 h')], [7, t('7 days')], [30, t('30 days')], [90, t('90 days')]]} label={t('Period')} />
        {ips.data && ips.data.length > 0 && (
          <span class="muted">
            {tCount(ips.data.length, '{n} IP', '{n} IPs')} · {tCount(nets.size, '{n} network', '{n} networks')} · {tCount(countries.size, '{n} country', '{n} countries')}
            {countries.size > 2 && <span class="warn-ink"> · {t('used from several countries')}</span>}
          </span>
        )}
      </div>
      {!ips.data ? (
        ips.error ? <ErrorBox error={ips.error} retry={ips.reload} /> : <Loading />
      ) : ips.data.length === 0 ? (
        <Empty title={t('No connections in this period')} />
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
    const timer = window.setTimeout(() => setDebounced(q.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [q])
  const d = useAsync(() => get<DestRow[]>(`/api/users/${props.sub.id}/dests?days=${days}&q=${encodeURIComponent(debounced)}`), [days, debounced])
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg value={days} onChange={setDays} options={[[1, t('Today')], [7, t('7 days')], [30, t('30 days')]]} label={t('Period')} />
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder={t('Domain or IP')} />
      </div>
      {!d.data ? d.error ? <ErrorBox error={d.error} retry={d.reload} /> : <Loading /> : d.data.length === 0 ? <Empty title={t('No destinations recorded')} /> : <DestTable rows={d.data} />}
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
        <h2 class="h">{t('Limits per protocol')}</h2>
        <span class="pm">{props.stop ? t('a protocol used up stops serving them until the cycle starts over') : t('used up: an alert only')}</span>
      </div>
      <div class="nl-list">
        {props.limits.map((l) => {
          const [l1, l2] = t('{left} left of {quota}', { left: '__LEFT__', quota: size(l.quota) }).split('__LEFT__')
          return (
            <div class={'nl-row' + (l.used >= l.quota ? ' out' : '')}>
              <div class="nl-name">
                <b class="ellipsis">{l.protocol}</b>
                <span class="faint ellipsis">{l.server}{l.removed ? ` · ${t('removed')}` : ''}</span>
              </div>
              <Meter pct={pct(l.used, l.quota)} label={t('{server} · {protocol} used', { server: l.server, protocol: l.protocol })} />
              <div class="nl-left">
                {l1}
                <b>{bytes(l.left)}</b>
                {l2}
                {l.stopped ? <span class="badge crit" style="margin-left:8px">{props.next ? t('stopped until {date}', { date: date(props.next) }) : t('stopped')}</span> : null}
              </div>
            </div>
          )
        })}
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
  const tr = useAsync(
    () =>
      get<{
        days: DayTraffic[]
        nodes: (TrafficTotals & { node_id: number; server_id: number })[] | null
        servers: (TrafficTotals & { server_id: number })[] | null
      }>(`/api/users/${props.sub.id}/traffic?days=${days}`),
    [days],
  )
  if (!tr.data) return tr.error ? <ErrorBox error={tr.error} retry={tr.reload} /> : <Loading />
  const data = tr.data
  const total = data.days.reduce((a, d) => a + d.up + d.down, 0)
  const nodes = data.nodes || []
  const servers = data.servers || []
  const series =
    split === 'direction'
      ? [
          { key: 'down', label: t('Download'), values: data.days.map((d) => d.down), color: 'var(--c1)' },
          { key: 'up', label: t('Upload'), values: data.days.map((d) => d.up), color: 'var(--c3)' },
        ]
      : split === 'server'
        ? topSeries(servers.map((x) => ({ key: 's' + x.server_id, label: x.name, values: x.daily || [] })), 8, t('Other servers'))
        : topSeries(nodes.map((x) => ({ key: 'n' + x.node_id, label: x.name, values: x.daily || [] })), 8, t('Other protocols'))
  const colorOf = (key: string) => series.find((x) => x.key === key)?.color
  const table = (rows: (TrafficTotals & { key: string; href?: string })[], head: string) => (
    <div class="table-wrap" style="margin-top:18px">
      <table class="t">
        <thead>
          <tr>
            <th>{head}</th>
            <th class="right">{t('Download')}</th>
            <th class="right">{t('Upload')}</th>
            <th class="right">{t('Share')}</th>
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
        <Seg value={days} onChange={setDays} options={[[7, t('7 days')], [30, t('30 days')], [90, t('90 days')]]} label={t('Period')} />
        <Seg
          value={split}
          onChange={chooseSplit}
          label={t('Split by')}
          options={[
            ['protocol', t('By protocol')],
            ['server', t('By server')],
            ['direction', t('Download / upload')],
          ]}
        />
        <span class="muted">{t('{bytes} in this period', { bytes: bytes(total) })}</span>
      </div>
      <StackChart days={data.days.map((d) => d.day)} series={series} height={180} label={t("{name}'s traffic per day", { name: props.sub.name })} />
      {split !== 'protocol' && servers.length > 0 &&
        table(
          servers.map((x) => ({ ...x, key: 's' + x.server_id, href: x.server_id > 0 ? `/servers/${x.server_id}` : undefined })),
          t('Server'),
        )}
      {split !== 'server' && nodes.length > 0 && table(nodes.map((x) => ({ ...x, key: 'n' + x.node_id })), t('Server · protocol'))}
    </>
  )
}

function Endpoints(props: { sub: User; endpoints: (Endpoint & { node_id?: number })[] }) {
  const [show, setShow] = useState<(Endpoint & { node_id?: number }) | null>(null)
  if (props.endpoints.length === 0) {
    const [e1, e2] = t("This user's link covers no server with a protocol yet. Add protocols to a server, or include more servers in {edit}.").split('{edit}')
    return (
      <Empty title={t('No endpoints')}>
        {e1}
        <b>{t('Edit')}</b>
        {e2}
      </Empty>
    )
  }
  return (
    <>
      <p class="muted" style="margin-top:0">
        {t('What the link contains. Most people only need the link above; single entries are for apps without subscription support.')}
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
            {e.uri && <CopyButton text={e.uri} label={t('Copy share link')} small />}
            {e.wg_config && <CopyButton text={e.wg_config} label={t('Copy WireGuard config')} small />}
            {e.wg_config && e.node_id && (
              <a class="icon-btn sm" href={`${props.sub.link}/wg/${e.node_id}.conf`} download aria-label={t('Download WireGuard config')}>
                <Icon name="download" size="sm" />
              </a>
            )}
            <button class="icon-btn sm" aria-label={t('Show QR code')} onClick={() => setShow(e)}>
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
              {show.wg_config ? t('Scan with the WireGuard app: + → Create from QR code.') : t('Scan with any app that reads share links.')}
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
  return ev.data.length ? <EventList events={ev.data} /> : <Empty title={t('No activity yet')} />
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
        <select class="input" style="width:auto" value={client} onChange={(e) => setClient(e.currentTarget.value)} aria-label={t('App')}>
          {formats.map(([v, l]) => (
            <option value={v}>{v === 'uri' ? t(l) : l}</option>
          ))}
        </select>
        <span class="muted">{t('Exactly what this app receives.')}</span>
      </div>
      {!p.data ? (
        p.error ? <ErrorBox error={p.error} retry={p.reload} /> : <Loading />
      ) : (
        <>
          {(p.data.skipped || []).length > 0 && (
            <div class="callout">
              <Icon name="info" size="sm" />
              <div>{t('Left out because this app does not support them: {list}.', { list: (p.data.skipped || []).join(', ') })}</div>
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
        title: t('New password for {name}?', { name: u.name }),
        body: <p style="margin-top:0">{t('A new password is generated and shown once. The old one stops working and {name} is signed out everywhere.', { name: u.name })}</p>,
        confirm: t('Generate password'),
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
    if (!(await ask({ title: t('Remove the sign-in?'), body: <p style="margin-top:0">{t('{name} can no longer sign in. Their link keeps working.', { name: u.name })}</p>, confirm: t('Remove sign-in'), danger: true }))) return
    if (await run(() => patch(`/api/users/${u.id}`, { username: '' }), t('Sign-in removed'))) props.onChanged()
  }
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">03</span>
        <h2 class="h">{t('Their own page')}</h2>
        <span class="pm">{t('usage per server, devices and the link')}</span>
      </div>
      {u.can_sign_in ? (
        <div class="row wrap" style="gap:14px">
          <dl class="kv grow" style="margin:0">
            <dt>{t('Signs in at')}</dt>
            <dd class="mono">{userURL()}</dd>
            <dt>{t('Username')}</dt>
            <dd class="mono">{u.username}</dd>
            <dt>{t('Last sign-in')}</dt>
            <dd>
              {u.last_login_at ? (
                <>
                  <Ago ts={u.last_login_at} /> <span class="faint">{t('from {ip}', { ip: u.last_login_ip })}</span>
                </>
              ) : (
                t('never')
              )}
            </dd>
          </dl>
          <div class="row wrap" style="gap:8px">
            <button class="btn" disabled={busy} onClick={() => generate(true)}>
              <Icon name="key" size="sm" />
              {t('New password')}
            </button>
            <button class="btn ghost" onClick={() => run(() => post(`/api/users/${u.id}/sign-out`), t('{name} signed out everywhere', { name: u.name }))}>
              {t('Sign out everywhere')}
            </button>
            <button class="btn ghost" onClick={remove}>
              {t('Remove sign-in')}
            </button>
          </div>
        </div>
      ) : (
        <div class="row wrap" style="gap:14px">
          <p class="muted grow" style="margin:0">
            {t('{name} has no sign-in. With one, they see their link, connected devices and usage per server on this site.', { name: u.name })}
          </p>
          <button class="btn primary" disabled={busy} onClick={() => generate(false)}>
            <Icon name="key" size="sm" />
            {t('Give {name} a sign-in', { name: u.name })}
          </button>
        </div>
      )}
    </section>
  )
}
