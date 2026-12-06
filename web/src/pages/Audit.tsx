// Audit: the change log and what became of each change on each server, a server's configuration
// revisions, gaps in what was collected, the health findings' history and users' forwarding usage by
// day and rule. Each record says what was observed, where, and what is not known.

import { useMemo, useState } from 'preact/hooks'
import { User, bytes, dateTime, get, ServerBrief, SERVERS_BRIEF } from '../api'
import { t, tCount } from '../i18n.ts'
import { setQuery, useLocation } from '../router'
import { Empty, ErrorBox, Loading, PageHead, Search, Tabs, useAsync, useResource } from '../ui'

type Tab = 'changes' | 'revisions' | 'gaps' | 'health' | 'forwarding'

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
  const tab = (loc.query.get('tab') || 'changes') as Tab
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
  return (
    <>
      <PageHead title={t('Audit')} sub={t('What was changed and by whom, what the servers did with it, what was not collected, and the history of health findings.')} />
      <Tabs<Tab>
        value={tab}
        onChange={(next) => setQuery('tab', next === 'changes' ? null : next)}
        tabs={[
          ['changes', t('Changes')],
          ['revisions', t('Revisions')],
          ['gaps', t('Gaps')],
          ['health', t('Health history')],
          ['forwarding', t('Forwarding usage')],
        ]}
      />
      {tab === 'changes' && <Changes servers={servers.data || []} />}
      {tab === 'revisions' && <Revisions servers={servers.data || []} />}
      {tab === 'gaps' && <Gaps servers={servers.data || []} />}
      {tab === 'health' && <HealthHistory servers={servers.data || []} />}
      {tab === 'forwarding' && <Forwarding />}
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
  const [days, setDays] = useState(30)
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
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <Search value={q} onInput={setQ} placeholder={t('Path, who, request or error')} />
        <ServerPick servers={props.servers} value={server} onChange={setServer} />
        <select class="input" style="max-width:180px" value={channel} onChange={(e) => setChannel(e.currentTarget.value)} aria-label={t('Channel')}>
          <option value="">{t('Every channel')}</option>
          {channelEntries().map(([k, v]) => (
            <option value={k}>{v}</option>
          ))}
        </select>
        <select class="input" style="max-width:150px" value={outcome} onChange={(e) => setOutcome(e.currentTarget.value)} aria-label={t('Result')}>
          <option value="">{t('Any result')}</option>
          <option value="ok">{t('Accepted')}</option>
          <option value="failed">{t('Refused or failed')}</option>
        </select>
        <select class="input" style="max-width:130px" value={days} onChange={(e) => setDays(Number(e.currentTarget.value))} aria-label={t('Period')}>
          {[1, 7, 30, 90, 365].map((d) => (
            <option value={d}>{tCount(d, 'Last day', 'Last {n} days')}</option>
          ))}
        </select>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No changes in this period')}>{t("Changes made through the panel, its API, plugins, the assistant and users' pages appear here.")}</Empty>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('When')}</th>
                <th>{t('Who')}</th>
                <th>{t('What')}</th>
                <th>{t('Result')}</th>
                <th class="hide-sm">{t('Servers')}</th>
              </tr>
            </thead>
            <tbody>
              {list.data.map((c) => (
                <>
                  <tr key={c.id} onClick={() => setOpen(open === c.id ? null : c.id)} style="cursor:pointer" aria-expanded={open === c.id}>
                    <td class="nowrap">{dateTime(c.ts)}</td>
                    <td>
                      {c.actor}
                      <div class="cell-sub">
                        {channelLabel(c.channel)} · {c.ip}
                      </div>
                    </td>
                    <td>
                      <span class="mono">
                        {c.method} {c.path}
                      </span>
                    </td>
                    <td>
                      <span class={'badge ' + (c.status >= 400 ? 'crit' : 'good')}>{c.status}</span>
                      {c.error && <div class="cell-sub">{c.error}</div>}
                    </td>
                    <td class="hide-sm">
                      {c.servers.length === 0 ? (
                        <span class="faint">{t('none')}</span>
                      ) : (
                        c.servers.map((s) => {
                          const [l, sev] = outcomeInfo(s.outcome)
                          return (
                            <div>
                              {s.server} <span class={'badge ' + sev}>{l}</span>
                            </div>
                          )
                        })
                      )}
                    </td>
                  </tr>
                  {open === c.id && (
                    <tr>
                      <td colSpan={5}>
                        <ChangeDetail c={c} />
                      </td>
                    </tr>
                  )}
                </>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  )
}

function ChangeDetail(props: { c: Change }) {
  const c = props.c
  return (
    <div style="padding:6px 0">
      <div class="cell-sub">
        {t('Route')} <span class="mono">{c.route}</span> · {t('took {ms} ms', { ms: c.ms })} · {t('change #{id}', { id: c.id })}
        {Object.keys(c.resources).length > 0 && (
          <>
            {' '}
            · {t('names')}{' '}
            {Object.entries(c.resources)
              .map(([k, v]) => `${k} ${v}`)
              .join(', ')}
          </>
        )}
      </div>
      {c.body !== undefined ? (
        <pre class="code" style="max-height:240px;overflow:auto;white-space:pre-wrap">{JSON.stringify(c.body, null, 2)}</pre>
      ) : (
        <p class="faint">{c.note || t('The request was not kept (the change log keeps requests only while that is on).')}</p>
      )}
      {c.servers.map((s) => (
        <div class="cell-sub" style="margin-top:4px">
          <b>{s.server}</b>:{' '}
          {s.revision ? (
            <>
              {t('revision')} <span class="mono">{s.revision.rev.slice(0, 12)}</span> {t('compiled {time}', { time: dateTime(s.revision.compiled_at) })}
              {s.revision.applied_at ? t(', applied {time}', { time: dateTime(s.revision.applied_at) }) : t(', not reported by the agent yet')}
              {s.revision.errors ? ` - ${t('errors: {msg}', { msg: s.revision.errors })}` : ''}
              {s.revision.pending ? ` - ${t('waits for a restart: {msg}', { msg: s.revision.pending })}` : ''}
            </>
          ) : (
            t('which revision carried it is not known (the panel restarted before it was compiled, or it is not compiled yet)')
          )}
        </div>
      ))}
      <p class="faint" style="margin-bottom:0">
        {t('The values before the change are not kept; the request shows what was asked for. Whether the change had the effect its author wanted is not something the panel can see.')}
      </p>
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
                      <a href={`/audit?tab=health&server=${sid}&risk=${e.risk_id}`}>#{e.risk_id}</a>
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
  const users = useAsync(() => get<User[]>('/api/users'))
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
