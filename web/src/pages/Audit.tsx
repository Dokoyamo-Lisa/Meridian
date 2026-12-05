// Audit: the change log and what became of each change on each server, a server's configuration
// revisions, gaps in what was collected, the health findings' history and users' forwarding usage by
// day and rule. Each record says what was observed, where, and what is not known.

import { useMemo, useState } from 'preact/hooks'
import { Server, User, bytes, dateTime, get, plural } from '../api'
import { setQuery, useLocation } from '../router'
import { Empty, ErrorBox, Loading, PageHead, Search, Tabs, useAsync } from '../ui'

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

const CHANNEL: Record<string, string> = { browser: 'Browser', token: 'API token', plugin: 'Plugin', mcp: 'Assistant (MCP)', user: "User's page" }
const OUTCOME: Record<string, [string, string]> = {
  sent: ['Sent, no answer yet', 'accent'],
  applied: ['Applied', 'good'],
  partial: ['Applied with errors', 'crit'],
  pending: ['Waits for a restart', 'warn'],
  superseded: ['Replaced before it was applied', ''],
  unchanged: ['Already so', ''],
  unknown: ['Not known', 'warn'],
}
const GAP: Record<string, string> = {
  ips: 'Client addresses',
  dests: 'Destinations',
  events: 'Agent events',
  pings: 'Ping rounds',
  batches: 'Reports',
  health: 'Health scans',
}
const RISK: Record<string, string> = {
  found: 'Found',
  holds: 'Holds again',
  gone: 'No longer found',
  decided: 'Decided',
  protect_asked: 'Protective step asked',
  protect_done: 'Step done',
  protect_failed: 'Step failed',
  resolved: 'Resolved after the step',
  still_holds: 'Still holds after the step',
  undo_asked: 'Undo asked',
  undone: 'Undone',
  undo_failed: 'Undo failed',
  baseline: 'New baseline',
  scan_gap: 'Scans missing',
  dropped: 'Findings left out',
}

export function Audit() {
  const loc = useLocation()
  const tab = (loc.query.get('tab') || 'changes') as Tab
  const servers = useAsync(() => get<Server[]>('/api/servers'))
  return (
    <>
      <PageHead title="Audit" sub="What was changed and by whom, what the servers did with it, what was not collected, and the history of health findings." />
      <Tabs<Tab>
        value={tab}
        onChange={(t) => setQuery('tab', t === 'changes' ? null : t)}
        tabs={[
          ['changes', 'Changes'],
          ['revisions', 'Revisions'],
          ['gaps', 'Gaps'],
          ['health', 'Health history'],
          ['forwarding', 'Forwarding usage'],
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

function ServerPick(props: { servers: Server[]; value: number; onChange: (v: number) => void; any?: boolean }) {
  return (
    <select class="input" style="max-width:220px" value={props.value} onChange={(e) => props.onChange(Number(e.currentTarget.value))} aria-label="Server">
      {props.any !== false ? <option value={0}>Every server</option> : <option value={0}>Choose a server…</option>}
      {props.servers.map((s) => (
        <option value={s.id} key={s.id}>
          {s.name}
        </option>
      ))}
    </select>
  )
}

function Changes(props: { servers: Server[] }) {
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
        <Search value={q} onInput={setQ} placeholder="Path, who, request or error" />
        <ServerPick servers={props.servers} value={server} onChange={setServer} />
        <select class="input" style="max-width:180px" value={channel} onChange={(e) => setChannel(e.currentTarget.value)} aria-label="Channel">
          <option value="">Every channel</option>
          {Object.entries(CHANNEL).map(([k, v]) => (
            <option value={k}>{v}</option>
          ))}
        </select>
        <select class="input" style="max-width:150px" value={outcome} onChange={(e) => setOutcome(e.currentTarget.value)} aria-label="Result">
          <option value="">Any result</option>
          <option value="ok">Accepted</option>
          <option value="failed">Refused or failed</option>
        </select>
        <select class="input" style="max-width:130px" value={days} onChange={(e) => setDays(Number(e.currentTarget.value))} aria-label="Period">
          {[1, 7, 30, 90, 365].map((d) => (
            <option value={d}>{d === 1 ? 'Last day' : `Last ${d} days`}</option>
          ))}
        </select>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title="No changes in this period">Changes made through the panel, its API, plugins, the assistant and users' pages appear here.</Empty>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>When</th>
                <th>Who</th>
                <th>What</th>
                <th>Result</th>
                <th class="hide-sm">Servers</th>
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
                        {CHANNEL[c.channel] || c.channel} · {c.ip}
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
                        <span class="faint">none</span>
                      ) : (
                        c.servers.map((s) => {
                          const [l, sev] = OUTCOME[s.outcome] || [s.outcome, '']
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
        Route <span class="mono">{c.route}</span> · took {c.ms} ms · change #{c.id}
        {Object.keys(c.resources).length > 0 && (
          <>
            {' '}
            · names{' '}
            {Object.entries(c.resources)
              .map(([k, v]) => `${k} ${v}`)
              .join(', ')}
          </>
        )}
      </div>
      {c.body !== undefined ? (
        <pre class="code" style="max-height:240px;overflow:auto;white-space:pre-wrap">{JSON.stringify(c.body, null, 2)}</pre>
      ) : (
        <p class="faint">{c.note || 'The request was not kept (the change log keeps requests only while that is on).'}</p>
      )}
      {c.servers.map((s) => (
        <div class="cell-sub" style="margin-top:4px">
          <b>{s.server}</b>:{' '}
          {s.revision ? (
            <>
              revision <span class="mono">{s.revision.rev.slice(0, 12)}</span> compiled {dateTime(s.revision.compiled_at)}
              {s.revision.applied_at ? `, applied ${dateTime(s.revision.applied_at)}` : ', not reported by the agent yet'}
              {s.revision.errors ? ` - errors: ${s.revision.errors}` : ''}
              {s.revision.pending ? ` - waits for a restart: ${s.revision.pending}` : ''}
            </>
          ) : (
            'which revision carried it is not known (the panel restarted before it was compiled, or it is not compiled yet)'
          )}
        </div>
      ))}
      <p class="faint" style="margin-bottom:0">
        The values before the change are not kept; the request shows what was asked for. Whether the change had the effect its author wanted is not something the panel can see.
      </p>
    </div>
  )
}

function Revisions(props: { servers: Server[] }) {
  const [server, setServer] = useState(0)
  const sid = server || props.servers[0]?.id || 0
  const list = useAsync(() => (sid ? get<Rev[]>(`/api/servers/${sid}/revisions`) : Promise.resolve([] as Rev[])), [sid])
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <ServerPick servers={props.servers} value={sid} onChange={setServer} any={false} />
        <span class="muted">Each configuration the server was given, what its agent said about it, and the changes it carried.</span>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title="No revisions recorded yet" />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>Revision</th>
                <th>Compiled</th>
                <th>Agent</th>
                <th>Changes</th>
              </tr>
            </thead>
            <tbody>
              {list.data.map((v) => {
                const [l, sev] = OUTCOME[v.outcome] || [v.outcome, '']
                return (
                  <tr key={v.id}>
                    <td class="mono">{v.rev.slice(0, 12)}</td>
                    <td class="nowrap">
                      {dateTime(v.compiled_at)}
                      {v.ended_at ? <div class="cell-sub">replaced {dateTime(v.ended_at)}</div> : <div class="cell-sub">current</div>}
                    </td>
                    <td>
                      <span class={'badge ' + sev}>{l}</span>
                      {v.applied_at > 0 && <div class="cell-sub">{dateTime(v.applied_at)}</div>}
                      {v.errors && <div class="cell-sub">{v.errors}</div>}
                      {v.pending && <div class="cell-sub">waits: {v.pending}</div>}
                    </td>
                    <td>
                      {(v.changes || []).length === 0 ? (
                        <span class="faint">none recorded (the panel's own update, or made before a restart)</span>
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

function Gaps(props: { servers: Server[] }) {
  const [server, setServer] = useState(0)
  const list = useAsync(() => get<{ gaps: Gap[]; off: string[] }>(`/api/audit/gaps${server ? `?server_id=${server}` : ''}`), [server])
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <ServerPick servers={props.servers} value={server} onChange={setServer} />
        <span class="muted">Something happened but was not recorded - not the same as a measured zero. Traffic and usage are never left out.</span>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : (
        <>
          {list.data.off.length > 0 && (
            <div class="callout warn">
              <div>
                Not collected at all now: {list.data.off.join('; ')}. For these there is no record either way.
              </div>
            </div>
          )}
          {list.data.gaps.length === 0 ? (
            <Empty title="No gaps in the last 30 days" />
          ) : (
            <div class="table-wrap">
              <table class="t">
                <thead>
                  <tr>
                    <th>Server</th>
                    <th>What</th>
                    <th>From</th>
                    <th>To</th>
                    <th class="right">Lost</th>
                  </tr>
                </thead>
                <tbody>
                  {list.data.gaps.map((g) => (
                    <tr key={g.id}>
                      <td>{g.server}</td>
                      <td>
                        {GAP[g.kind] || g.kind}
                        <div class="cell-sub">{g.reason}</div>
                      </td>
                      <td class="nowrap">{dateTime(g.from)}</td>
                      <td class="nowrap">{dateTime(g.to)}</td>
                      <td class="right">{g.lost > 0 ? g.lost : 'not known'}</td>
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

function HealthHistory(props: { servers: Server[] }) {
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
            Showing one finding - show all
          </button>
        )}
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title="No health history in the last 90 days" />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>When</th>
                <th>What</th>
                <th>Finding</th>
                <th>Detail</th>
              </tr>
            </thead>
            <tbody>
              {list.data.map((e) => (
                <tr key={e.id}>
                  <td class="nowrap">{dateTime(e.ts)}</td>
                  <td>
                    <span class={'badge ' + (e.kind === 'resolved' ? 'good' : e.kind === 'still_holds' || e.kind === 'scan_gap' || e.kind === 'dropped' ? 'warn' : '')}>
                      {RISK[e.kind] || e.kind}
                    </span>
                    {e.actor && <div class="cell-sub">{e.actor}</div>}
                  </td>
                  <td>
                    {e.risk_id ? (
                      <a href={`/audit?tab=health&server=${sid}&risk=${e.risk_id}`}>#{e.risk_id}</a>
                    ) : (
                      <span class="faint">the server</span>
                    )}
                    {e.step_id ? <div class="cell-sub">step #{e.step_id}</div> : null}
                  </td>
                  <td>
                    {e.detail}
                    {e.evidence !== undefined && (
                      <details>
                        <summary class="cell-sub">Evidence</summary>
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
        <select class="input" style="max-width:220px" value={user} onChange={(e) => setUser(Number(e.currentTarget.value))} aria-label="User">
          <option value={0}>Every user</option>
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
                    authorization #{g.id} · {name.get(g.user_id) || 'removed user'} · this cycle (billable)
                  </div>
                  <div class="s">
                    {bytes(g.used_total)} all time · cycle since {dateTime(g.cycle_start)}
                  </div>
                </div>
              ))}
            </div>
          )}
          <p class="faint">{list.data.note}</p>
          {list.data.rows.length === 0 ? (
            <Empty title="No forwarding traffic in the last 30 days" />
          ) : (
            <div class="table-wrap">
              <table class="t">
                <thead>
                  <tr>
                    <th>Day</th>
                    <th>Rule</th>
                    <th>User · authorization</th>
                    <th class="right">Up</th>
                    <th class="right">Down</th>
                    <th class="right">Connections</th>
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
                          {r.rule || `rule #${r.forward_id}`}
                          {r.removed ? ' · removed' : ''}
                        </div>
                      </td>
                      <td>
                        {name.get(r.user_id) || `user #${r.user_id}`}
                        <div class="cell-sub">#{r.grant_id}</div>
                      </td>
                      <td class="right">{bytes(r.up)}</td>
                      <td class="right">{bytes(r.down)}</td>
                      <td class="right">{plural(r.conns, 'connection')}</td>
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
