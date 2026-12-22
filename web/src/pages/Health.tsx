// Health checks: what each server's agent found that may be a break-in or abuse - a crypto-miner, a
// program run from a temporary folder, a new port, account or SSH key, a changed scheduled task or
// service, SSH sign-ins, traffic Rosélune does not account for, Rosélune's own programs changed - and
// what was decided about each. A risk may offer a protective step (stop it, remove the key, lock the
// account ...): it happens only when the supervisor presses its button and confirms, and can be undone.

import { useState } from 'preact/hooks'
import { Evidence, Protection, Risk, Server, ServerHealth, get, post, ServerBrief } from '../api'
import { checkNow } from '../checknow'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { setQuery, useLocation } from '../router'
import { Ago, Empty, ErrorBox, Loading, Modal, Seg, ask, errText, run, toast, useAsync, usePoll, SECONDARY } from '../ui'

const sevTone: Record<Risk['severity'], string> = { critical: 'crit', high: 'crit', warning: 'warn', info: '' }

function sevLabel(s: Risk['severity']): string {
  switch (s) {
    case 'critical':
      return t('Critical')
    case 'high':
      return t('High')
    case 'warning':
      return t('Warning')
    case 'info':
      return t('Info')
  }
}

const serious = (r: Risk) => r.severity === 'critical' || r.severity === 'high'

// Decisions says what the decisions mean, in the words the buttons use.
function Decisions() {
  return (
    <>
      <b>{t('Acknowledge')}</b>
      {t(': seen - it is flagged again if it happens again.')} <b>{t('Expected')}</b>
      {t(': it is yours - it is never flagged again, on its server or on every server.')} <b>{t('Open again')}</b>
      {t(' undoes either. Nothing is stopped or blocked because of a risk by itself: where a server can do something about one, its button says what, and it happens only after you confirm.')}
    </>
  )
}

// ExpectModal asks whether a risk is the operator's own, on its server or on every server: the
// latter is said plainly before it is chosen.
function ExpectModal(props: { risk: Risk; onClose: () => void; onDone: () => void }) {
  const r = props.risk
  const [scope, setScope] = useState<'server' | 'all'>('server')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      await post(`/api/risks/${r.id}/decide`, { decision: 'expected', scope })
      toast(scope === 'all' ? t('Expected on every server') : t('Expected on {server}', { server: r.server }))
      props.onDone()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Is this yours?')}
      onClose={props.onClose}
      footer={
        <>
          <button type="button" class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button type="button" class={'btn ' + (scope === 'all' ? 'danger' : 'primary')} disabled={busy} onClick={() => void save()}>
            {busy ? <span class="spin" /> : scope === 'all' ? t('Expected on every server') : t('Expected on {server}', { server: r.server })}
          </button>
        </>
      }
    >
      {err && <ErrorBox error={err} />}
      <p style="margin-top:0">
        <b>{r.title}</b>
      </p>
      <p class="muted">
        {t('Marked as expected, it is never flagged again. If you only want to say you have seen it - and hear about it again if it happens again - acknowledge it instead.')}
      </p>
      <Seg
        value={scope}
        onChange={setScope}
        label={t('Where')}
        options={[
          ['server', t('On {server} only', { server: r.server })],
          ['all', t('On every server')],
        ]}
      />
      {scope === 'all' && (
        <div class="callout warn" style="margin:12px 0 0">
          <Icon name="alert" size="sm" />
          <div>
            {t("It is never flagged again on any server - today's and those you add later - and every server's risk like it is closed now. Only do this for something you know is yours: a risk may be a real break-in.")}
          </div>
        </div>
      )}
    </Modal>
  )
}

// RiskRow is one risk with what it says, when it was seen, what was decided, and the buttons to
// decide about it.
// stepWord says how a protective step went, in a few words.
function stepWord(s: Protection['state']): string {
  switch (s) {
    case 'pending':
      return t('on its way to the server')
    case 'done':
      return t('done')
    case 'failed':
      return t('not done')
    case 'undoing':
      return t('being undone')
    case 'undone':
      return t('undone')
  }
}

/** What was seen of the process a risk is about: the first time, and the last when that was another one. */
function Seen(props: { e: Evidence; last?: Evidence }) {
  const [open, setOpen] = useState(false)
  return (
    <div class="ev">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon name="chevron" size="sm" />
        {t('What was seen')}
      </button>
      {open && <SeenOnce e={props.e} title={props.last ? t('The first time') : ''} />}
      {open && props.last && <SeenOnce e={props.last} title={t('The last time, another process')} />}
    </div>
  )
}

const utc = (ts: number) => new Date(ts * 1000).toISOString().slice(0, 19).replace('T', ' ') + ' UTC'

function SeenOnce(props: { e: Evidence; title: string }) {
  const e = props.e
  const from = (x: { unit?: string; container?: string }) => (x.container ? t('container {id}', { id: x.container }) : x.unit || '')
  const rows: [string, string][] = [
    [t('Seen'), utc(e.at)],
    [t('Process'), `${e.pid}${e.started_at ? ` · ${t('started {when}', { when: utc(e.started_at) })}` : ''}`],
    [t('Program'), (e.exe || t('unknown')) + (e.deleted ? ` · ${t('file deleted')}` : '')],
    [t('Rights'), e.euid < 0 ? t('unknown') : e.euid === 0 ? 'root (0)' : String(e.euid)],
    [t('Belongs to'), from(e) || (e.origin === 'session' ? t('somebody’s sign-in') : t('unknown'))],
    [t('Started by'), e.parent ? [`${e.parent.exe || t('unknown')} (${e.parent.pid})`, from(e.parent)].filter(Boolean).join(' · ') : t('unknown')],
    [t('Listened on'), e.listens?.join(t(', ')) || t('nothing')],
  ]
  if (e.signals?.length) rows.push([t('Against it'), e.signals.join('; ')])
  if (e.partial) rows.push([t('Not seen'), e.partial])
  return (
    <>
      {props.title && <h4>{props.title}</h4>}
      <dl>
        {rows.map(([k, v]) => (
          <>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </>
        ))}
      </dl>
    </>
  )
}

export function RiskRow(props: { risk: Risk; showServer?: boolean; onChanged: () => void }) {
  const r = props.risk
  const [busy, setBusy] = useState(false)
  const [expecting, setExpecting] = useState(false)
  const st = r.step
  const busyStep = st && (st.state === 'pending' || st.state === 'undoing')
  // a protective step: nothing happens before the supervisor confirms exactly this
  const protect = async () => {
    const f = r.fix
    if (!f) return
    const ok = await ask({
      title: t('{label}?', { label: f.label }),
      body: (
        <>
          <p style="margin-top:0">
            {t('On ')}
            <b>{r.server}</b>
            {t(': {explain}', { explain: f.explain })}
          </p>
          {f.addrs && f.addrs.length > 0 && <p class="mono" style="font-size:12px;overflow-wrap:anywhere">{f.addrs.join(', ')}</p>}
          <p class="muted" style="font-size:12px;margin-bottom:0">
            {t('The server checks it all again before it acts: if what was found is gone or changed, it does nothing and says so.')}
          </p>
        </>
      ),
      confirm: f.label,
      danger: true,
    })
    if (!ok) return
    setBusy(true)
    const done = await run(() => post(`/api/risks/${r.id}/protect`), t('Sent to the server'))
    setBusy(false)
    if (done) props.onChanged()
  }
  const undo = async () => {
    if (!st) return
    const ok = await ask({
      title: t('Undo it?'),
      body: (
        <p style="margin-top:0">
          {t('On ')}
          <b>{r.server}</b>
          {t(', undo: {what}. What it changed is put back{extra}.', {
            what: st.what,
            extra: st.kind === 'stop_process' ? t(' (the program comes back from quarantine; the process stays stopped)') : '',
          })}
        </p>
      ),
      confirm: t('Undo'),
    })
    if (!ok) return
    setBusy(true)
    const done = await run(() => post(`/api/protections/${st.id}/undo`), t('Sent to the server'))
    setBusy(false)
    if (done) props.onChanged()
  }
  const decide = async (decision: 'acknowledged' | 'open') => {
    // a risk expected everywhere opens again everywhere: say so first
    const scope = r.expected_everywhere ? 'all' : 'server'
    if (
      scope === 'all' &&
      !(await ask({
        title: t('Flag it again on every server?'),
        body: (
          <p style="margin-top:0">
            <b>{r.title}</b>
            {decision === 'open'
              ? t(" is expected on every server. From now on it is flagged again wherever it is found, and every server's risk like it is open again.")
              : t(" is expected on every server. From now on it is flagged again wherever it is found, and every server's risk like it is acknowledged again.")}
          </p>
        ),
        confirm: decision === 'open' ? t('Open again everywhere') : t('Acknowledge everywhere'),
      }))
    )
      return
    setBusy(true)
    const ok = await run(() => post(`/api/risks/${r.id}/decide`, { decision, scope }), decision === 'open' ? t('Opened again') : t('Acknowledged'))
    setBusy(false)
    if (ok) props.onChanged()
  }
  const decided = r.status === 'expected' ? (r.expected_everywhere ? t('expected on every server') : t('expected')) : t('acknowledged')
  return (
    <div class="li risk">
      <span class={'dot ' + sevTone[r.severity]} />
      <div class="grow" style="min-width:0">
        <div class="row wrap" style="gap:8px;align-items:baseline">
          <span class={'badge ' + sevTone[r.severity]}>{sevLabel(r.severity)}</span>
          {props.showServer && <a href={`/servers/${r.server_id}`}>{r.server}</a>}
          <b style="overflow-wrap:anywhere">{r.title}</b>
        </div>
        {r.detail && <div class="muted" style="margin-top:4px;white-space:pre-wrap;overflow-wrap:anywhere">{r.detail}</div>}
        <div class="faint" style="margin-top:4px;font-size:11.5px;overflow-wrap:anywhere">
          {r.count > 1 ? t('{n} times, first ', { n: r.count }) : t('Found ')}
          <Ago ts={r.first_seen} />
          {r.count > 1 && (
            <>
              {' '}
              · {t('last')} <Ago ts={r.last_seen} />
            </>
          )}
          {r.active && ` · ${t('still so')}`}
          {r.status !== 'open' && (
            <>
              {' '}
              · {decided}
              {r.decided_by && ` ${t('by {user}', { user: r.decided_by })}`} <Ago ts={r.decided_at} />
            </>
          )}{' '}
          ·{' '}
          <span class="mono" title={t('What it is recognised by when it is found again')}>
            {r.key}
          </span>
        </div>
        {r.evidence && <Seen e={r.evidence} last={r.evidence_last} />}
        {st && (
          <div class={'step-line ' + (st.state === 'failed' ? 'crit-ink' : st.state === 'done' ? 'good-ink' : 'muted')} style="margin-top:4px;font-size:12px;overflow-wrap:anywhere">
            <Icon name="shield" size="sm" /> {sentence(st.what)}: {stepWord(st.state)}
            {st.created_by && ` - ${t('asked by {user}', { user: st.created_by })}`} <Ago ts={st.state === 'undone' ? st.undone_at : st.done_at || st.created_at} />
            {st.output && <span class="faint"> · {st.output}</span>}
          </div>
        )}
      </div>
      <div class="risk-acts">
        {r.fix && (!st || st.state === 'failed' || st.state === 'undone') && (
          <button type="button" class="btn sm danger" disabled={busy} onClick={() => void protect()} title={r.fix.explain}>
            <Icon name="shield" size="sm" />
            {r.fix.label}…
          </button>
        )}
        {st && st.can_undo && (
          <button type="button" class="btn sm ghost" disabled={busy || !!busyStep} onClick={() => void undo()} title={t('Put back what the step changed')}>
            {t('Undo')}
          </button>
        )}
        {r.status === 'open' && (
          <button type="button" class="btn sm" disabled={busy} onClick={() => void decide('acknowledged')} title={t('Seen - flagged again if it happens again')}>
            {t('Acknowledge')}
          </button>
        )}
        {r.status !== 'expected' && (
          <button type="button" class="btn sm" disabled={busy} onClick={() => setExpecting(true)} title={t('Yours - never flagged again')}>
            {t('Expected…')}
          </button>
        )}
        {r.status !== 'open' && (
          <button type="button" class="btn sm ghost" disabled={busy} onClick={() => void decide('open')}>
            {t('Open again')}
          </button>
        )}
      </div>
      {expecting && (
        <ExpectModal
          risk={r}
          onClose={() => setExpecting(false)}
          onDone={() => {
            setExpecting(false)
            props.onChanged()
          }}
        />
      )}
    </div>
  )
}

// sentence starts a line with a capital letter.
function sentence(s: string) {
  return s ? s[0].toUpperCase() + s.slice(1) : s
}

// agentChecks says whether a server's agent runs health checks (1.0 and later).
function agentChecks(v: string) {
  const major = Number((v || '').split('.')[0])
  return major >= 1
}

/** The server page speaks of its health check only while something high or critical is open; the rest is in Audit › Health. */
export function HealthCard(props: { server: Server }) {
  const srv = props.server
  const h = useAsync(() => get<ServerHealth>(`/api/servers/${srv.id}/health`), [srv.id])
  usePoll(() => void h.reload(), SECONDARY, [srv.id])
  const list = (h.data?.risks || []).filter((r) => r.status === 'open' && serious(r))
  if (srv.status === 'pending' || !list.length) return null
  return (
    <div class="callout crit" id="health" style="flex-wrap:wrap;align-items:center">
      <Icon name="shield" size="sm" />
      <div class="grow" style="min-width:0">
        <b>{tCount(list.length, '{n} serious health risk', '{n} serious health risks')}</b>
      </div>
      <a class="btn sm" href={`/audit?tab=health&server=${srv.id}`}>
        {t("All of this server's risks")}
      </a>
      <div class="list" style="flex-basis:100%;min-width:0">
        {list.map((r) => (
          <RiskRow key={r.id} risk={r} onChanged={h.reload} />
        ))}
      </div>
    </div>
  )
}

/** When a server's health check last ran, or why it has not. */
function LastCheck(props: { server: ServerBrief }) {
  const h = useAsync(() => get<ServerHealth>(`/api/servers/${props.server.id}/health`), [props.server.id])
  usePoll(() => void h.reload(), SECONDARY, [props.server.id])
  if (!h.data) return null
  const parts: Record<string, string> = {
    programs: t('Programs'),
    listeners: t('What listens'),
    firewall: t('Host’s firewall'),
    connections: t('Connections'),
    'sign-ins': t('SSH sign-ins'),
  }
  const gaps = (h.data.coverage || []).filter((c) => c.problem)
  return (
    <>
    <p class="faint" style="margin:0 0 10px;font-size:12px">
      {h.data.baseline_at ? (
        <>
          {props.server.name} · {t('checked')} <Ago ts={h.data.scanned_at} />
        </>
      ) : agentChecks(props.server.agent_version) ? (
        t('The first check runs a few minutes after the agent starts: it records what is normal on the server, then reports what changes.')
      ) : (
        t('Health checks need agent 1.0 or later - upgrade the agent (More actions › Upgrade agent).')
      )}
    </p>
      {gaps.length > 0 && (
        <div class="callout warn" style="margin-bottom:12px">
          <Icon name="alert" size="sm" />
          <div>
            <b>{t('The last check did not see everything')}</b>
            {gaps.map((c) => (
              <div class="cell-sub">
                {parts[c.part] || c.part}: {c.problem} ·{' '}
                {c.at ? (
                  <>
                    {t('last seen whole')} <Ago ts={c.at} />
                  </>
                ) : (
                  t('never seen whole')
                )}
              </div>
            ))}
          </div>
        </div>
      )}
    </>
  )
}

type StatusFilter = 'open' | 'acknowledged' | 'expected' | 'all'

// HealthTab lists what every server's health check found (Audit › Health), with the buttons to decide
// about each, or about everything listed at once.
export function HealthTab(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  const server = Number(loc.query.get('server') || 0)
  const [status, setStatus] = useState<StatusFilter>('open')
  const [sev, setSev] = useState<'' | 'warning' | 'high'>('')
  const q = `/api/risks?status=${status}${sev ? `&severity=${sev}` : ''}${server ? `&server=${server}` : ''}`
  const list = useAsync(() => get<Risk[]>(q), [q])
  usePoll(() => void list.reload(), SECONDARY, [q])
  const [busy, setBusy] = useState(false)
  const picked = props.servers.find((s) => s.id === server)
  const unread = (list.data || []).filter((r) => r.status === 'open')
  const readAll = async () => {
    const bad = unread.filter(serious).length
    const ok = await ask({
      title: tCount(unread.length, 'Mark {n} risk as read?', 'Mark {n} risks as read?'),
      body: (
        <>
          {bad > 0 && (
            <p style="margin-top:0">
              <b class="crit-ink">{tCount(bad, '{n} of them is high or critical.', '{n} of them are high or critical.')}</b> {t('Look at it first: it may be a real break-in.')}
            </p>
          )}
          <p class="muted" style="margin:0">{t('They move to Acknowledged. Each is flagged again if it happens again.')}</p>
        </>
      ),
      confirm: t('Mark all as read'),
      danger: bad > 0,
    })
    if (!ok) return
    setBusy(true)
    const done = await run(() => post('/api/risks/read', { ids: unread.map((r) => r.id) }), t('Marked as read'))
    setBusy(false)
    if (done) void list.reload()
  }
  const look = async () => {
    setBusy(true)
    await checkNow(server ? [server] : [])
    setBusy(false)
  }
  return (
    <>
      <details class="intro muted">
        <summary>{t('Every 15 minutes each server\'s agent looks for signs of a break-in or abuse - what it looks for, and what the buttons do')}</summary>
        <p>
          {t("Crypto-miners, programs run from temporary folders, new ports, accounts and SSH keys, changed administrator rights, scheduled tasks and services, kernel modules, SSH sign-ins, traffic Rosélune does not account for, Rosélune's own programs changed.")}{' '}
          <Decisions />
        </p>
      </details>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg
          value={status}
          onChange={setStatus}
          label={t('Status')}
          options={[
            ['open', t('Open')],
            ['acknowledged', t('Acknowledged')],
            ['expected', t('Expected')],
            ['all', t('All')],
          ]}
        />
        <Seg
          value={sev}
          onChange={setSev}
          label={t('Severity')}
          options={[
            ['', t('All')],
            ['warning', t('Warnings and worse')],
            ['high', t('High and critical')],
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
        <button type="button" class="btn sm" style="margin-left:auto" disabled={busy || !props.servers.length} onClick={() => void look()}>
          <Icon name="refresh" size="sm" />
          {t('Check now')}
        </button>
        {unread.length > 0 && (
          <button type="button" class="btn sm" disabled={busy} onClick={() => void readAll()}>
            <Icon name="check" size="sm" />
            {t('Mark all as read')}
          </button>
        )}
      </div>
      {picked && <LastCheck server={picked} />}
      {list.error && <ErrorBox error={list.error} retry={list.reload} />}
      {!list.data ? (
        list.error ? null : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={status === 'open' ? t('No open risks') : t('Nothing here')}>
          {status === 'open' ? t('The health checks found nothing that needs you.') : t('No risks with this status.')}
        </Empty>
      ) : (
        <div class="list">
          {list.data.map((r) => (
            <RiskRow key={r.id} risk={r} showServer onChanged={list.reload} />
          ))}
        </div>
      )}
    </>
  )
}
