// Audit, in four parts. Limits: what users and servers are held to, changed where it stands, for one or for
// many (Limits, ServerSettings), and the blocked addresses. Activity: the sites people visit, the addresses
// they come from, events and forwarding usage. Health: what the checks found, with its history. Changes: the
// change log as a day-by-day timeline in plain words (auditwords.ts), each server's configuration revisions
// and the records that could not be collected. Each record says what was observed and what is not known.

import { useMemo, useState } from 'preact/hooks'
import { User, bytes, dateTime, get, ServerBrief, SERVERS_BRIEF } from '../api'
import { dayLabel, describe, outcome as resultOf } from '../auditwords'
import { Icon } from '../icons'
import { intlLocale, t, tCount } from '../i18n.ts'
import { navigate, setQuery, useLocation } from '../router'
import { Empty, ErrorBox, Loading, PageHead, Search, Seg, Tabs, useAsync, useResource } from '../ui'
import { lazyPage } from '../lazy'

type WithServers = { servers: ServerBrief[] }
const Limits = lazyPage(() => import('./Limits'), 'Limits')
const ServerSettings = lazyPage(() => import('./ServerSettings'), 'ServerSettings')
const HealthTab = lazyPage<WithServers>(() => import('./Health'), 'HealthTab')
const SitesTab = lazyPage<WithServers>(() => import('./Sites'), 'SitesTab')
const AddressesTab = lazyPage<WithServers>(() => import('./Records'), 'AddressesTab')
const BlocksTab = lazyPage(() => import('./Records'), 'BlocksTab')
const EventsTab = lazyPage<WithServers>(() => import('./Records'), 'EventsTab')

type Tab = 'limits' | 'servers' | 'blocked' | 'sites' | 'addresses' | 'events' | 'forwarding' | 'health' | 'changes' | 'revisions' | 'gaps'
type Part = 'limits' | 'activity' | 'health' | 'changes'

const parts: Record<Part, Tab[]> = {
  limits: ['limits', 'servers', 'blocked'],
  activity: ['sites', 'addresses', 'events', 'forwarding'],
  health: ['health'],
  changes: ['changes', 'revisions', 'gaps'],
}
const partOf = (tab: Tab) => (Object.keys(parts) as Part[]).find((p) => parts[p].includes(tab))

function tabLabel(tab: Tab): string {
  return {
    limits: t('Users'),
    servers: t('Servers'),
    blocked: t('Blocked addresses'),
    sites: t('Visited sites'),
    addresses: t('Addresses'),
    events: t('Events'),
    forwarding: t('Forwarding usage'),
    health: t('Health'),
    changes: t('Changes'),
    revisions: t('Server configurations'),
    gaps: t('Missing records'),
  }[tab]
}

interface ChangeServer {
  server_id: number
  server: string
  outcome: string
  revision?: { rev: string; compiled_at: number; applied_at: number; errors?: string; pending?: string }
}
interface Change {
  id: number
  ts: number
  channel: string
  actor: string
  ip: string
  method: string
  route: string
  path: string
  resources: Record<string, string>
  body?: unknown
  note?: string
  status: number
  error?: string
  ms: number
  servers: ChangeServer[]
}
interface Rev {
  id: number
  rev: string
  compiled_at: number
  outcome: string
  applied_at: number
  errors?: string
  pending?: string
  ended_at: number
  changes?: number[]
}
interface Gap {
  id: number
  server_id: number
  server: string
  kind: string
  reason: string
  from: number
  to: number
  lost: number
}
interface RiskEvent {
  id: number
  risk_id: number
  ts: number
  kind: string
  actor?: string
  detail: string
  evidence?: unknown
  step_id?: number
}
interface FwdUsage {
  rows: { day: string; forward_id: number; rule: string; listen_port: number; target: string; removed: boolean; user_id: number; grant_id: number; up: number; down: number; conns: number }[]
  grants: { id: number; user_id: number; server_id: number; cycle_start: number; used: number; used_total: number }[]
  note: string
}

function channelEntries(): [string, string][] {
  return [
    ['browser', t('Browser')],
    ['token', t('API token')],
    ['plugin', t('Plugin')],
    ['mcp', t('Assistant (MCP)')],
    ['user', t("User's page")],
  ]
}
function channelLabel(k: string): string {
  switch (k) {
    case 'browser':
      return t('Browser')
    case 'token':
      return t('API token')
    case 'plugin':
      return t('Plugin')
    case 'mcp':
      return t('Assistant (MCP)')
    case 'user':
      return t("User's page")
    default:
      return k
  }
}
function outcomeInfo(k: string): [string, string] {
  switch (k) {
    case 'sent':
      return [t('Sent, no answer yet'), 'accent']
    case 'applied':
      return [t('Applied'), 'good']
    case 'partial':
      return [t('Applied with errors'), 'crit']
    case 'pending':
      return [t('Waits for a restart'), 'warn']
    case 'superseded':
      return [t('Replaced before it was applied'), '']
    case 'unchanged':
      return [t('Already so'), '']
    case 'unknown':
      return [t('Not known'), 'warn']
    default:
      return [k, '']
  }
}
function gapLabel(k: string): string {
  switch (k) {
    case 'ips':
      return t('Client addresses')
    case 'dests':
      return t('Destinations')
    case 'events':
      return t('Agent events')
    case 'pings':
      return t('Ping rounds')
    case 'batches':
      return t('Reports')
    case 'health':
      return t('Health scans')
    default:
      return k
  }
}
function riskLabel(k: string): string {
  switch (k) {
    case 'found':
      return t('Found')
    case 'holds':
      return t('Holds again')
    case 'gone':
      return t('No longer found')
    case 'decided':
      return t('Decided')
    case 'protect_asked':
      return t('Protective step asked')
    case 'protect_done':
      return t('Step done')
    case 'protect_failed':
      return t('Step failed')
    case 'resolved':
      return t('Resolved after the step')
    case 'still_holds':
      return t('Still holds after the step')
    case 'undo_asked':
      return t('Undo asked')
    case 'undone':
      return t('Undone')
    case 'undo_failed':
      return t('Undo failed')
    case 'baseline':
      return t('New baseline')
    case 'scan_gap':
      return t('Scans missing')
    case 'dropped':
      return t('Findings left out')
    default:
      return k
  }
}

export function Audit() {
  const loc = useLocation()
  const asked = (loc.query.get('tab') || 'limits') as Tab
  const part = partOf(asked) || 'limits'
  const tab: Tab = partOf(asked) ? asked : 'limits'
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
  const go = (next: Tab) => navigate('/audit' + (next === 'limits' ? '' : `?tab=${next}`), { replace: true })
  const list = servers.data || []
  return (
    <>
      <PageHead title={t('Audit')} sub={t('What users and servers may do, what they did, and who changed what.')} />
      <Tabs<Part>
        value={part}
        onChange={(next) => go(parts[next][0])}
        tabs={[
          ['limits', t('Limits')],
          ['activity', t('Activity')],
          ['health', t('Health')],
          ['changes', t('Changes')],
        ]}
      />
      {parts[part].length > 1 && (
        <div class="au-sub">
          <Seg<Tab> value={tab} onChange={go} label={t('Show')} options={parts[part].map((x) => [x, tabLabel(x)] as [Tab, string])} />
        </div>
      )}
      <div class="tab-pane" key={tab}>
        {tab === 'limits' && <Limits />}
        {tab === 'servers' && <ServerSettings />}
        {tab === 'blocked' && <BlocksTab />}
        {tab === 'sites' && <SitesTab servers={list} />}
        {tab === 'addresses' && <AddressesTab servers={list} />}
        {tab === 'events' && <EventsTab servers={list} />}
        {tab === 'forwarding' && <Forwarding />}
        {tab === 'health' && <Health servers={list} />}
        {tab === 'changes' && <Changes servers={list} />}
        {tab === 'revisions' && <Revisions servers={list} />}
        {tab === 'gaps' && <Gaps servers={list} />}
      </div>
    </>
  )
}

function ServerPick(props: { servers: ServerBrief[]; value: number; onChange: (v: number) => void; any?: boolean }) {
  return (
    <select class="input" style="max-width:220px" value={props.value} onChange={(e) => props.onChange(Number(e.currentTarget.value))} aria-label={t('Server')}>
      {props.any !== false ? <option value={0}>{t('Every server')}</option> : <option value={0}>{t('Choose a server…')}</option>}
      {props.servers.map((s) => (
        <option value={s.id} key={s.id}>
          {s.name}
        </option>
      ))}
    </select>
  )
}

function Changes(props: { servers: ServerBrief[] }) {
  const [server, setServer] = useState(0)
  const [channel, setChannel] = useState('')
  const [outcome, setOutcome] = useState('')
  const [q, setQ] = useState('')
  const [days, setDays] = useState(7)
  const [open, setOpen] = useState<number | null>(null)
  const path = useMemo(() => {
    const p = new URLSearchParams({ limit: '200', from: String(Math.floor(Date.now() / 1000) - days * 86400) })
    if (server) p.set('server_id', String(server))
    if (channel) p.set('channel', channel)
    if (outcome) p.set('outcome', outcome)
    if (q.trim()) p.set('q', q.trim())
    return '/api/audit/changes?' + p
  }, [server, channel, outcome, q, days])
  const list = useAsync(() => get<Change[]>(path), [path])
  const serverName = (id: number) => props.servers.find((s) => s.id === id)?.name
  // the changes by day, newest first (as the panel sends them)
  const byDay = useMemo(() => {
    const out: { day: string; items: Change[] }[] = []
    for (const c of list.data || []) {
      const day = dayLabel(c.ts)
      if (out.length && out[out.length - 1].day === day) out[out.length - 1].items.push(c)
      else out.push({ day, items: [c] })
    }
    return out
  }, [list.data])
  const more = !!(server || channel)
  return (
    <>
      <div class="audit-bar">
        <Search value={q} onInput={setQ} placeholder={t('Search changes')} />
        <Seg<number>
          value={days}
          onChange={setDays}
          label={t('Period')}
          options={[
            [1, t('Today')],
            [7, t('7 days')],
            [30, t('30 days')],
            [365, t('Year')],
          ]}
        />
        <Seg<string>
          value={outcome}
          onChange={setOutcome}
          label={t('Result')}
          options={[
            ['', t('All')],
            ['failed', t('Refused only')],
          ]}
        />
        <details class="audit-more" open={more}>
          <summary>{more ? t('Filters on') : t('More filters')}</summary>
          <div class="row wrap" style="gap:8px">
            <ServerPick servers={props.servers} value={server} onChange={setServer} />
            <select class="input" style="max-width:180px" value={channel} onChange={(e) => setChannel(e.currentTarget.value)} aria-label={t('Made from')}>
              <option value="">{t('Made from anywhere')}</option>
              {channelEntries().map(([k, v]) => (
                <option value={k}>{v}</option>
              ))}
            </select>
          </div>
        </details>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No changes in this period')}>{t("Changes made through the panel, its API, plugins, the assistant and users' pages appear here.")}</Empty>
      ) : (
        <div class="audit-days">
          {byDay.map((g) => (
            <section class="audit-day" key={g.day}>
              <h3>
                {g.day} <small>{tCount(g.items.length, '{n} change', '{n} changes')}</small>
              </h3>
              <ol class="audit-list">
                {g.items.map((c) => {
                  const w = describe(c.method, c.route, c.resources, serverName)
                  const r = resultOf(c.status, c.servers)
                  const on = open === c.id
                  return (
                    <li key={c.id} class={'audit-item' + (on ? ' open' : '')}>
                      <button type="button" class="audit-row" onClick={() => setOpen(on ? null : c.id)} aria-expanded={on}>
                        <span class="audit-time">{clockTime(c.ts)}</span>
                        <span class={'audit-dot ' + r.tone} aria-hidden="true" />
                        <span class="audit-what">
                          <b>{w.what}</b>
                          {w.where && <span class="muted"> · {w.where}</span>}
                          <small>
                            {c.actor} · {channelLabel(c.channel)}
                          </small>
                        </span>
                        <span class={'badge ' + r.tone}>{r.label}</span>
                        <Icon name="chevron" size="sm" />
                      </button>
                      {on && <ChangeDetail c={c} />}
                    </li>
                  )
                })}
              </ol>
            </section>
          ))}
          {list.data.length >= 200 && <p class="faint">{t('Showing the latest 200 changes. Search or choose a shorter period to find older ones.')}</p>}
        </div>
      )}
    </>
  )
}

// clockTime is the hour and minute of a moment, for a list already grouped by day
function clockTime(ts: number): string {
  return new Date(ts * 1000).toLocaleTimeString(intlLocale(), { hour: '2-digit', minute: '2-digit' })
}

function ChangeDetail(props: { c: Change }) {
  const c = props.c
  return (
    <div class="audit-detail">
      {c.error && <div class="callout crit">{c.error}</div>}
      {c.servers.length > 0 && (
        <ul class="audit-servers">
          {c.servers.map((s) => {
            const [l, sev] = outcomeInfo(s.outcome)
            return (
              <li>
                <b>{s.server}</b> <span class={'badge ' + sev}>{l}</span>
                {s.revision?.applied_at ? <span class="muted"> · {dateTime(s.revision.applied_at)}</span> : null}
                {s.revision?.errors && <div class="cell-sub crit-ink">{s.revision.errors}</div>}
                {s.revision?.pending && <div class="cell-sub">{t('waits for a restart: {msg}', { msg: s.revision.pending })}</div>}
              </li>
            )
          })}
        </ul>
      )}
      {c.body !== undefined ? (
        <>
          <div class="cell-sub">{t('What was asked for')}</div>
          <pre class="code" style="max-height:240px;overflow:auto;white-space:pre-wrap">{JSON.stringify(c.body, null, 2)}</pre>
        </>
      ) : (
        c.note && <p class="faint">{c.note}</p>
      )}
      <details class="audit-tech">
        <summary>{t('Technical details')}</summary>
        <div class="cell-sub">
          <span class="mono">
            {c.method} {c.path}
          </span>{' '}
          · {t('answer {status}', { status: c.status })} · {t('took {ms} ms', { ms: c.ms })} · {t('change #{id}', { id: c.id })} · {c.ip}
        </div>
        {c.servers.map((s) =>
          s.revision ? (
            <div class="cell-sub">
              {s.server}: {t('revision')} <span class="mono">{s.revision.rev.slice(0, 12)}</span> {t('compiled {time}', { time: dateTime(s.revision.compiled_at) })}
            </div>
          ) : null,
        )}
        <p class="faint" style="margin-bottom:0">
          {t('The values before the change are not kept; the request shows what was asked for.')}
        </p>
      </details>
    </div>
  )
}

function Revisions(props: { servers: ServerBrief[] }) {
  const [server, setServer] = useState(0)
  const sid = server || props.servers[0]?.id || 0
  const list = useAsync(() => (sid ? get<Rev[]>(`/api/servers/${sid}/revisions`) : Promise.resolve([] as Rev[])), [sid])
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <ServerPick servers={props.servers} value={sid} onChange={setServer} any={false} />
        <span class="muted">{t('Each configuration the server was given, what its agent said about it, and the changes it carried.')}</span>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No revisions recorded yet')} />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('Revision')}</th>
                <th>{t('Compiled')}</th>
                <th>{t('Agent')}</th>
                <th>{t('Changes')}</th>
              </tr>
            </thead>
            <tbody>
              {list.data.map((v) => {
                const [l, sev] = outcomeInfo(v.outcome)
                return (
                  <tr key={v.id}>
                    <td class="mono">{v.rev.slice(0, 12)}</td>
                    <td class="nowrap">
                      {dateTime(v.compiled_at)}
                      {v.ended_at ? <div class="cell-sub">{t('replaced {time}', { time: dateTime(v.ended_at) })}</div> : <div class="cell-sub">{t('current')}</div>}
                    </td>
                    <td>
                      <span class={'badge ' + sev}>{l}</span>
                      {v.applied_at > 0 && <div class="cell-sub">{dateTime(v.applied_at)}</div>}
                      {v.errors && <div class="cell-sub">{v.errors}</div>}
                      {v.pending && <div class="cell-sub">{t('waits: {pending}', { pending: v.pending })}</div>}
                    </td>
                    <td>
                      {(v.changes || []).length === 0 ? (
                        <span class="faint">{t("none recorded (the panel's own update, or made before a restart)")}</span>
                      ) : (
                        (v.changes || []).map((c) => <span class="badge" style="margin-right:4px">#{c}</span>)
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

function Gaps(props: { servers: ServerBrief[] }) {
  const [server, setServer] = useState(0)
  const list = useAsync(() => get<{ gaps: Gap[]; off: string[] }>(`/api/audit/gaps${server ? `?server_id=${server}` : ''}`), [server])
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <ServerPick servers={props.servers} value={server} onChange={setServer} />
        <span class="muted">{t('Something happened but was not recorded - not the same as a measured zero. Traffic and usage are never left out.')}</span>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : (
        <>
          {list.data.off.length > 0 && (
            <div class="callout warn">
              <div>{t('Not collected at all now: {list}. For these there is no record either way.', { list: list.data.off.join('; ') })}</div>
            </div>
          )}
          {list.data.gaps.length === 0 ? (
            <Empty title={t('No gaps in the last 30 days')} />
          ) : (
            <div class="table-wrap">
              <table class="t">
                <thead>
                  <tr>
                    <th>{t('Server')}</th>
                    <th>{t('What')}</th>
                    <th>{t('From')}</th>
                    <th>{t('To')}</th>
                    <th class="right">{t('Lost')}</th>
                  </tr>
                </thead>
                <tbody>
                  {list.data.gaps.map((g) => (
                    <tr key={g.id}>
                      <td>{g.server}</td>
                      <td>
                        {gapLabel(g.kind)}
                        <div class="cell-sub">{g.reason}</div>
                      </td>
                      <td class="nowrap">{dateTime(g.from)}</td>
                      <td class="nowrap">{dateTime(g.to)}</td>
                      <td class="right">{g.lost > 0 ? g.lost : t('not known')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </>
  )
}

// Health: what the servers' health checks found and is to be decided about, and what became of each.
function Health(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  // a link to one finding's history (?risk=) opens the history
  const view = loc.query.get('view') === 'history' || loc.query.get('risk') ? 'history' : 'now'
  const go = (v: string) => {
    const q = new URLSearchParams({ tab: 'health' })
    const server = loc.query.get('server')
    if (server) q.set('server', server)
    if (v === 'history') q.set('view', v)
    navigate(`/audit?${q}`, { replace: true })
  }
  return (
    <>
      <div style="margin-bottom:12px">
        <Seg
          value={view}
          onChange={go}
          label={t('Show')}
          options={[
            ['now', t('Risks')],
            ['history', t('History')],
          ]}
        />
      </div>
      {view === 'now' ? <HealthTab servers={props.servers} /> : <HealthHistory servers={props.servers} />}
    </>
  )
}

function HealthHistory(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  const [server, setServer] = useState(Number(loc.query.get('server')) || 0)
  const risk = loc.query.get('risk')
  const sid = server || props.servers[0]?.id || 0
  const list = useAsync(
    () => (sid ? get<RiskEvent[]>(`/api/servers/${sid}/health/history${risk ? `?risk_id=${risk}` : ''}`) : Promise.resolve([] as RiskEvent[])),
    [sid, risk],
  )
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <ServerPick servers={props.servers} value={sid} onChange={setServer} any={false} />
        {risk && (
          <button class="btn sm" onClick={() => setQuery('risk', null)}>
            {t('Showing one finding - show all')}
          </button>
        )}
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No health history in the last 90 days')} />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('When')}</th>
                <th>{t('What')}</th>
                <th>{t('Finding')}</th>
                <th>{t('Detail')}</th>
              </tr>
            </thead>
            <tbody>
              {list.data.map((e) => (
                <tr key={e.id}>
                  <td class="nowrap">{dateTime(e.ts)}</td>
                  <td>
                    <span class={'badge ' + (e.kind === 'resolved' ? 'good' : e.kind === 'still_holds' || e.kind === 'scan_gap' || e.kind === 'dropped' ? 'warn' : '')}>
                      {riskLabel(e.kind)}
                    </span>
                    {e.actor && <div class="cell-sub">{e.actor}</div>}
                  </td>
                  <td>
                    {e.risk_id ? (
                      <a href={`/audit?tab=health&view=history&server=${sid}&risk=${e.risk_id}`}>#{e.risk_id}</a>
                    ) : (
                      <span class="faint">{t('the server')}</span>
                    )}
                    {e.step_id ? <div class="cell-sub">{t('step #{id}', { id: e.step_id })}</div> : null}
                  </td>
                  <td>
                    {e.detail}
                    {e.evidence !== undefined && (
                      <details>
                        <summary class="cell-sub">{t('Evidence')}</summary>
                        <pre class="code" style="white-space:pre-wrap">{JSON.stringify(e.evidence, null, 2)}</pre>
                      </details>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

function Forwarding() {
  const users = useResource<User[]>('/api/users')
  const [user, setUser] = useState(0)
  const list = useAsync(() => get<FwdUsage>(`/api/forward-usage${user ? `?user_id=${user}` : ''}`), [user])
  const name = useMemo(() => new Map((users.data || []).map((u) => [u.id, u.name])), [users.data])
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <select class="input" style="max-width:220px" value={user} onChange={(e) => setUser(Number(e.currentTarget.value))} aria-label={t('User')}>
          <option value={0}>{t('Every user')}</option>
          {(users.data || []).map((u) => (
            <option value={u.id}>{u.name}</option>
          ))}
        </select>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : (
        <>
          {list.data.grants.length > 0 && (
            <div class="kpis">
              {list.data.grants.map((g) => (
                <div class="kpi">
                  <div class="v">{bytes(g.used)}</div>
                  <div class="l">
                    {t('authorization #{id} · {name} · this cycle (billable)', { id: g.id, name: name.get(g.user_id) || t('removed user') })}
                  </div>
                  <div class="s">
                    {t('{total} all time · cycle since {time}', { total: bytes(g.used_total), time: dateTime(g.cycle_start) })}
                  </div>
                </div>
              ))}
            </div>
          )}
          <p class="faint">{list.data.note}</p>
          {list.data.rows.length === 0 ? (
            <Empty title={t('No forwarding traffic in the last 30 days')} />
          ) : (
            <div class="table-wrap">
              <table class="t">
                <thead>
                  <tr>
                    <th>{t('Day')}</th>
                    <th>{t('Rule')}</th>
                    <th>{t('User · authorization')}</th>
                    <th class="right">{t('Up')}</th>
                    <th class="right">{t('Down')}</th>
                    <th class="right">{t('Connections')}</th>
                  </tr>
                </thead>
                <tbody>
                  {list.data.rows.map((r) => (
                    <tr key={r.day + r.forward_id}>
                      <td class="nowrap">{r.day}</td>
                      <td>
                        <span class="mono">
                          :{r.listen_port} → {r.target}
                        </span>
                        <div class="cell-sub">
                          {r.rule || t('rule #{id}', { id: r.forward_id })}
                          {r.removed ? ` · ${t('removed')}` : ''}
                        </div>
                      </td>
                      <td>
                        {name.get(r.user_id) || t('user #{id}', { id: r.user_id })}
                        <div class="cell-sub">#{r.grant_id}</div>
                      </td>
                      <td class="right">{bytes(r.up)}</td>
                      <td class="right">{bytes(r.down)}</td>
                      <td class="right">{tCount(r.conns, '{n} connection', '{n} connections')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </>
  )
}
