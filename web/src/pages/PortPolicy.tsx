// The port policy of one server (internal/panel/policy.go): what its agent found listening, the ports
// the supervisor approved and who may reach each, the supervisor's entries with their credentials, and
// what the agent applied. Every change asks first and goes from this browser only.
import { useEffect, useState } from 'preact/hooks'
import { AllowlistView, PolicyAccess, PolicyEntry, PolicyPort, PortPolicyView, Server, ago, del, get, post, put, until } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Code, ErrorBox, Loading, ask, errText, toast, useAsync } from '../ui'

const tutorialURL = 'https://github.com/Dokoyamo-Lisa/Meridian/blob/main/docs/port-policy-tutorial.md'

function accessLabel(a: PolicyAccess | ''): string {
  switch (a) {
    case '':
      return t('Closed')
    case 'entries':
      return t('Entries only')
    case 'users':
      return t('Users and entries')
    case 'open':
      return t('Everyone')
  }
}

function serviceLabel(s: string): string {
  switch (s) {
    case 'ssh':
      return 'SSH'
    case 'proxy':
      return t('Protocol')
    case 'wireguard':
      return 'WireGuard'
    case 'forward':
      return t('Forward')
    case 'relay':
      return t('Relay')
    case 'panel':
      return t('Panel')
    case 'other':
      return t('Other')
    default:
      return s
  }
}

function stateBadge(p: PolicyPort, on: boolean) {
  switch (p.state) {
    case 'candidate':
      return <span class="badge">{t('Found')}</span>
    case 'changed':
      return <span class="badge crit">{t('Another program')}</span>
    case 'stopped':
      return <span class="badge warn">{t('Stopped')}</span>
  }
  if (!on) return <span class="badge good">{t('Approved')}</span>
  return p.allowed ? <span class="badge good">{t('Open')}</span> : <span class="badge warn">{t('Closed now')}</span>
}

// FIXED_MAX is the most fixed addresses an entry takes (the panel's policyFixedMax)
const FIXED_MAX = 6

// splitAddrs reads addresses written one per line or separated by commas or spaces
const splitAddrs = (text: string) => text.split(/[\s,]+/).map((x) => x.trim()).filter(Boolean)

function entryBadge(e: PolicyEntry) {
  switch (e.status) {
    case 'applied':
      return <span class="badge good">{t('Applied')}</span>
    case 'waiting':
      return <span class="badge warn">{t('Waiting for the server')}</span>
    case 'error':
      return <span class="badge crit">{t('Not applied')}</span>
    case 'no-address':
      return <span class="badge">{t('Nothing reported yet')}</span>
  }
  return <span class="badge">{t('Policy off')}</span>
}

export function ServerPolicyPanel(props: { server: Server; n: string; onChanged: () => void }) {
  const s = props.server
  const base = `/api/servers/${s.id}/policy`
  const res = useAsync(() => get<PortPolicyView>(base), [s.id])
  const v = res.data
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  // credentials just made: shown this once
  const [credentials, setCredentials] = useState<{ name: string; value: string }[] | null>(null)
  const setCredential = (c: { name: string; value: string }) => setCredentials([c])
  const others = useAsync(() => get<Server[]>('/api/servers'), [s.id])
  const peers = (others.data || []).filter((x) => x.id !== s.id && !x.guest && x.caps?.port_policy)
  const [alsoOn, setAlsoOn] = useState<number[]>([])
  const [copyTo, setCopyTo] = useState<number[]>([])
  const [copied, setCopied] = useState<{ server: string; copied: string[]; skipped: string[]; error: string }[] | null>(null)
  const [name, setName] = useState('')
  const [ports, setPorts] = useState<string[]>([])
  const [editing, setEditing] = useState<number | null>(null)
  const [editPorts, setEditPorts] = useState<string[]>([])
  // an entry's fixed addresses, as written: for machines whose address does not change
  const [fixedText, setFixedText] = useState('')
  const [editingFixed, setEditingFixed] = useState<number | null>(null)
  const [editFixed, setEditFixed] = useState('')
  // the older IP allowlist this server still uses (Allowlist.tsx), to move into entries here
  const shared = useAsync(() => (s.allowlist?.on ? get<AllowlistView>('/api/allowlist') : Promise.resolve(null)), [s.id, s.allowlist?.on])

  // while the server has not applied what the panel sends, look again every few seconds
  useEffect(() => {
    if (!v || !v.on || v.applied) return
    const timer = setInterval(() => void res.reload(), 5000)
    return () => clearInterval(timer)
  }, [v?.on, v?.applied, v?.rev])

  const run = async (fn: () => Promise<unknown>, done?: string) => {
    setBusy(true)
    setErr('')
    try {
      await fn()
      if (done) toast(done)
      await res.reload()
      props.onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  if (!v) return <section class="panel">{res.error ? <ErrorBox error={res.error} retry={res.reload} /> : <Loading />}</section>
  const trial = v.on && v.until > 0
  const approvable = v.ports.filter((p, i) => v.ports.findIndex((q) => q.key === p.key) === i)

  const turn = async (on: boolean) => {
    const closed = approvable.filter((p) => p.active && !p.access)
    const approvedCount = approvable.filter((p) => p.access).length
    const ok = await ask({
      title: on ? t('Turn the port policy on for {name}?', { name: s.name }) : t('Turn the port policy off for {name}?', { name: s.name }),
      body: on ? (
        <>
          <p style="margin-top:0">
            {tCount(
              approvedCount,
              '{name} drops every new connection, IPv4 and IPv6, without an answer - except to the {n} approved port, from whom each takes. Connections already open stay.',
              '{name} drops every new connection, IPv4 and IPv6, without an answer - except to the {n} approved ports, from whom each takes. Connections already open stay.',
              { name: s.name },
            )}
          </p>
          {closed.length > 0 && (
            <p class="warn-ink">{t('Closed from now on: {ports}.', { ports: closed.map((p) => `${p.key} (${serviceLabel(p.service)})`).join(', ') })}</p>
          )}
          <p class="muted" style="margin-bottom:0">
            {t('It starts as a ')}
            <b>{t('10-minute trial')}</b>
            {t(' that the server ends by itself: open a new SSH connection, then press ')}
            <b>{t('Keep it on')}</b>
            {t(' here.')}
          </p>
        </>
      ) : (
        <p style="margin-top:0">{t('Every port of {name} takes new connections from everyone again. The approvals and entries are kept for next time.', { name: s.name })}</p>
      ),
      confirm: on ? t('Start its trial') : t('Turn it off'),
      danger: on,
    })
    if (!ok) return
    await run(
      async () => {
        const out = await put<{ warnings: string[] }>(base, {
          on,
          confirm: true,
        })
        for (const w of out.warnings || []) toast(w)
      },
      on ? t('Trial started') : t('Port policy off'),
    )
  }

  const keep = async () => {
    const ok = await ask({
      title: t('Keep the port policy on for {name}?', { name: s.name }),
      body: <p style="margin-top:0">{t('Did a new SSH connection to {name} get in, and do its users still connect? Then it stays on until you turn it off.', { name: s.name })}</p>,
      confirm: t('Keep it on'),
    })
    if (ok) await run(() => post(`${base}/keep`, { confirm: true }), t('The port policy stays on'))
  }

  const setAccess = async (p: PolicyPort, access: PolicyAccess | 'closed') => {
    const opening = access === 'open'
    const closing = access === 'closed'
    if (opening || closing || !p.access) {
      const ok = await ask({
        title: closing ? t('Close {key} on {name}?', { key: p.key, name: s.name }) : t('Approve {key} on {name}?', { key: p.key, name: s.name }),
        body: closing ? (
          <p style="margin-top:0">{t('While the policy is on, {key} takes no new connection. Connections already open stay.', { key: p.key })}</p>
        ) : (
          <p style="margin-top:0">
            {t('{key} takes new connections from ', { key: p.key })}
            {opening ? <b>{t('everyone')}</b> : access === 'users' ? t('users’ registered addresses and the entries bound to it') : t('the entries bound to it only')}
            {t(' - while ')}
            <span class="mono">{p.program}</span>
            {p.unit ? ` (${p.unit})` : ''}
            {t(' serves it. If another program takes the port, it closes until you approve it again.')}
          </p>
        ),
        confirm: closing ? t('Close it') : t('Approve'),
        danger: closing && v.on,
      })
      if (!ok) return
    }
    await run(() => put(`${base}/ports`, { proto: p.proto, port: p.port, access }), closing ? t('{key} closed', { key: p.key }) : t('{key} approved', { key: p.key }))
  }

  const addEntry = () =>
    run(async () => {
      if (alsoOn.length > 0) {
        // the same entry on several servers: SSH means each server's own SSH port
        const ssh = new Set(approvable.filter((p) => p.service === 'ssh').map((p) => p.key))
        const list = [...new Set(ports.map((k) => (ssh.has(k) ? 'ssh' : k)))]
        const out = await post<{ server: string; credential: string; error: string }[]>('/api/policy/entries', {
          name: name.trim(),
          servers: [s.id, ...alsoOn],
          ports: list,
        })
        const made = out.filter((x) => !x.error)
        for (const x of out.filter((x) => x.error)) toast(`${x.server}: ${x.error}`)
        setCredentials(made.map((x) => ({ name: t('{name} on {server}', { name: name.trim(), server: x.server }), value: x.credential })))
      } else {
        const out = await post<{ credential: string; entry: PolicyEntry }>(`${base}/entries`, { name: name.trim(), ports, fixed: splitAddrs(fixedText) })
        setCredential({ name: out.entry.name, value: out.credential })
      }
      setName('')
      setPorts([])
      setAlsoOn([])
      setFixedText('')
    }, t('Entry added'))

  const recommended = async () => {
    const ok = await ask({
      title: t('Approve the usual ports of {name}?', { name: s.name }),
      body: (
        <p style="margin-top:0">
          {t('SSH for your entries only; the protocols, WireGuard, forwards and the panel for everyone (or the users’ registered addresses, where users must register). Ports you approved already keep your choice; anything else is left for you to decide.')}
        </p>
      ),
      confirm: t('Approve them'),
    })
    if (!ok) return
    await run(async () => {
      const out = await post<{ approved: string[]; left: string[] }>(`${base}/recommended`, { confirm: true })
      toast(out.approved.length ? tCount(out.approved.length, 'Approved {n} port', 'Approved {n} ports') : t('Nothing new to approve'))
      for (const l of out.left) toast(l)
    })
  }

  const copy = async () => {
    const names = peers.filter((x) => copyTo.includes(x.id)).map((x) => x.name)
    const ok = await ask({
      title: t('Copy {name}’s approvals to {targets}?', { name: s.name, targets: names.join(', ') }),
      body: (
        <p style="margin-top:0">
          {t('Each port is approved there only where the same program serves it; SSH goes to each server’s own SSH port. What they approved already is replaced. Their policies stay on or off as they are.')}
        </p>
      ),
      confirm: t('Copy'),
    })
    if (!ok) return
    await run(async () => {
      setCopied(await post('/api/policy/copy', { from: s.id, to: copyTo, confirm: true }))
      setCopyTo([])
    })
  }

  const serverPicker = (sel: number[], set: (v: number[]) => void) => (
    <div class="row" style="gap:6px;flex-wrap:wrap">
      {peers.map((x) => (
        <label class="chip" style="cursor:pointer">
          <input
            type="checkbox"
            checked={sel.includes(x.id)}
            disabled={busy}
            onChange={(ev) => set(ev.currentTarget.checked ? [...sel, x.id] : sel.filter((i) => i !== x.id))}
          />{' '}
          {x.name}
        </label>
      ))}
    </div>
  )

  const newCredential = async (e: PolicyEntry) => {
    const ok = await ask({
      title: t('A new credential for {name}?', { name: e.name }),
      body: <p style="margin-top:0">{t('The one in its apps stops working at once. The address in force stays until the new credential reports.')}</p>,
      confirm: t('New credential'),
      danger: true,
    })
    if (ok)
      await run(async () => {
        const out = await post<{ credential: string }>(`${base}/entries/${e.id}/credential`)
        setCredential({ name: e.name, value: out.credential })
      })
  }
  const revoke = async (e: PolicyEntry) => {
    const ok = await ask({
      title: t('Revoke the credential of {name}?', { name: e.name }),
      body: (
        <p style="margin-top:0">
          {t('It stops working, and the addresses it reported no longer get in - until a new credential reports. Connections already open stay.')}
        </p>
      ),
      confirm: t('Revoke'),
      danger: true,
    })
    if (ok) await run(() => del(`${base}/entries/${e.id}/credential`), t('Credential revoked'))
  }
  const remove = async (e: PolicyEntry) => {
    const ok = await ask({
      title: t('Remove the entry {name}?', { name: e.name }),
      body: <p style="margin-top:0">{t('Its addresses lose what it let in, and its credential stops working.')}</p>,
      confirm: t('Remove'),
      danger: true,
    })
    if (ok) await run(() => del(`${base}/entries/${e.id}`), t('Entry removed'))
  }
  const saveFixed = (e: PolicyEntry) =>
    run(async () => {
      await put(`${base}/entries/${e.id}`, { fixed: splitAddrs(editFixed) })
      setEditingFixed(null)
    }, t('Saved'))

  // moveAllowlist puts the addresses of the older IP allowlist (the shared list and this server's own)
  // into entries here, bound to every port that is not open to everyone - six to an entry
  const moveAllowlist = async () => {
    const addrs = [...new Set([...(shared.data?.allowlist.entries || []), ...(s.allowlist?.entries || [])].map((e) => e.addr).filter(Boolean))]
    const bound = approvable.filter((p) => p.access === 'entries' || p.access === 'users').map((p) => p.key)
    const groups: string[][] = []
    for (let i = 0; i < addrs.length; i += FIXED_MAX) groups.push(addrs.slice(i, i + FIXED_MAX))
    const ok = await ask({
      title: t('Move the IP allowlist of {name} into the port policy?', { name: s.name }),
      body: (
        <>
          <p style="margin-top:0">
            {tCount(addrs.length, 'Its address ({list}) becomes an entry with a fixed address', 'Its {n} addresses ({list}) become entries with fixed addresses', { list: addrs.join(', ') })}
            {bound.length ? t(', bound to {ports}.', { ports: bound.join(', ') }) : t('. No port is approved for entries yet: bind them once you approved SSH.')}
          </p>
          <p class="muted" style="margin-bottom:0">{t('Nothing changes on the server until the port policy is on. The older allowlist stays as it is until you stop using it.')}</p>
        </>
      ),
      confirm: t('Move them'),
    })
    if (!ok) return
    await run(async () => {
      const taken = new Set(v!.entries.map((e) => e.name.toLowerCase()))
      for (const [i, g] of groups.entries()) {
        let n = i ? `allowlist-${i + 1}` : 'allowlist'
        while (taken.has(n)) n += '-x'
        taken.add(n)
        await post(`${base}/entries`, { name: n, ports: bound, fixed: g })
      }
    }, t('Moved into the port policy'))
  }

  // stopAllowlist ends the older IP allowlist on this server once the port policy does its work
  const stopAllowlist = async () => {
    const ok = await ask({
      title: t('Stop using the older IP allowlist on {name}?', { name: s.name }),
      body: <p style="margin-top:0">{t('The port policy keeps deciding who reaches {name}: only its approved ports, from whom each takes. Its entries are kept.', { name: s.name })}</p>,
      confirm: t('Stop using it'),
    })
    if (!ok) return
    const cur = s.allowlist!
    await run(() => put(`/api/servers/${s.id}/allowlist`, { on: false, users: !!cur.users, entries: cur.entries, tcp: cur.tcp, udp: cur.udp, confirm: true }), t('The older allowlist is off on {name}', { name: s.name }))
  }

  const saveEntry = (e: PolicyEntry) =>
    run(async () => {
      await put(`${base}/entries/${e.id}`, { ports: editPorts })
      setEditing(null)
    }, t('Saved'))

  const portPicker = (sel: string[], set: (p: string[]) => void) => (
    <div class="row" style="gap:6px;flex-wrap:wrap">
      {approvable.map((p) => (
        <label class="chip" style="cursor:pointer">
          <input
            type="checkbox"
            checked={sel.includes(p.key)}
            disabled={busy}
            onChange={(ev) => set(ev.currentTarget.checked ? [...sel, p.key] : sel.filter((k) => k !== p.key))}
          />{' '}
          <span class="mono">{p.key}</span> <span class="faint">{serviceLabel(p.service)}</span>
        </label>
      ))}
    </div>
  )

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{t('Port policy')}</h2>
        <span class="pm">
          {!v.on ? <span class="badge">{t('Off')}</span> : trial ? <span class="badge warn">{t('Trial · ends {time}', { time: until(v.until) })}</span> : <span class="badge good">{t('On')}</span>}{' '}
          {v.on &&
            (v.applied ? (
              <span class="badge good">{t('Applied')}</span>
            ) : v.error ? (
              <span class="badge crit">{t('Not applied')}</span>
            ) : (
              <span class="badge warn">{t('Waiting for the server')}</span>
            ))}{' '}
          <a href={tutorialURL} target="_blank" rel="noopener noreferrer">
            {t('Tutorial')}
          </a>
        </span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('While it is on, {name} drops every new connection - IPv4 and IPv6, any port - without an answer, except to the ports you approve below, from whom each takes. A port stays open only while the program you approved serves it: a new port, one another program takes, or an SSH server that moves stays closed until you approve it. Your entries reach their ports from the address their app last reported; users’ registered addresses are kept apart from them.', { name: s.name })}
      </p>
      {!v.supported && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('The port policy cannot run here: {why}.', { why: v.why })}</div>
        </div>
      )}
      {trial && (
        <div class="callout warn">
          <Icon name="clock" size="sm" />
          <div>
            {t('Trial: the policy ends by itself {until}, on the server too. Open a new SSH connection and check users connect - then press ', { until: until(v.until) })}
            <b>{t('Keep it on')}</b>
            {t('.')}
          </div>
        </div>
      )}
      {v.on && v.error && (
        <div class="callout crit">
          <Icon name="alert" size="sm" />
          <div>{v.error}</div>
        </div>
      )}
      {v.hold && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('{name} restarted and holds every new connection until its agent has checked its ports again.', { name: s.name })}</div>
        </div>
      )}
      {err && <ErrorBox error={err} />}
      {v.supported && s.allowlist?.on && (
        <div class="callout warn">
          <Icon name="info" size="sm" />
          <div style="flex:1;min-width:0">
            {v.on
              ? t('{name} still uses the older IP allowlist besides the port policy: both must let an address in. Move its addresses here, then stop using it.', { name: s.name })
              : t('{name} uses the older IP allowlist. The port policy does the same with more care: move its addresses here as fixed entries, turn the policy on, then stop using the allowlist.', { name: s.name })}
            <div class="row" style="gap:6px;margin-top:8px;flex-wrap:wrap">
              <button class="btn sm" disabled={busy || !shared.data} onClick={() => void moveAllowlist()}>
                {t('Move its addresses here')}
              </button>
              {v.on && v.applied && (
                <button class="btn sm ghost" disabled={busy} onClick={() => void stopAllowlist()}>
                  {t('Stop using the older allowlist')}
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      <h3 style="font-size:13px;margin:16px 0 6px">{t('Ports')}</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        {v.inventory_at ? t('What listens, as {name} reported it {when}', { name: s.name, when: ago(v.inventory_at) }) : t('{name} has not reported what listens yet', { name: s.name })}
        {v.stale && v.inventory_at ? t(' - this is old: the server is offline or has not reported lately, so nothing can be approved now.') : t('.')}
      </p>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>{t('Port')}</th>
              <th>{t('Served by')}</th>
              <th class="hide-sm">{t('Listens on')}</th>
              <th>{t('Now')}</th>
              <th>{t('Who may connect')}</th>
            </tr>
          </thead>
          <tbody>
            {v.ports.map((p, i) => (
              <tr class={!p.active ? 'faint' : ''}>
                <td>
                  <span class="mono">{p.key}</span>
                  <div class="cell-sub">{serviceLabel(p.service)}</div>
                </td>
                <td>
                  <span class="mono">{p.program || t('nothing')}</span>
                  {p.unit && <div class="cell-sub mono">{p.unit}</div>}
                  {p.state === 'changed' && p.approval && (
                    <div class="cell-sub warn-ink">
                      {t('approved for {program}', { program: p.approval.program })}
                      {p.approval.unit ? ` (${p.approval.unit})` : ''}
                    </div>
                  )}
                </td>
                <td class="hide-sm mono">
                  {p.bind || '-'} <span class="faint">{p.family}</span>
                </td>
                <td>
                  {stateBadge(p, v.on)}
                  {v.on && p.why && <div class="cell-sub">{p.why}</div>}
                </td>
                <td>
                  {v.ports.findIndex((q) => q.key === p.key) === i && (
                    <select
                      class="input"
                      style="width:auto"
                      value={p.access || 'closed'}
                      disabled={busy || !v.supported || (v.stale && !p.access)}
                      onChange={(e) => void setAccess(p, e.currentTarget.value as PolicyAccess | 'closed')}
                      aria-label={t('Who may connect to {key}', { key: p.key })}
                    >
                      <option value="closed">{accessLabel('')}</option>
                      <option value="entries">{accessLabel('entries')}</option>
                      <option value="users">{accessLabel('users')}</option>
                      <option value="open">{accessLabel('open')}</option>
                    </select>
                  )}
                  {p.entries && p.entries.length > 0 && <div class="cell-sub">{p.entries.join(', ')}</div>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div class="row" style="gap:8px;margin-top:10px;flex-wrap:wrap">
        <button class="btn" disabled={busy || !v.supported || v.stale} onClick={() => void recommended()}>
          {t('Approve the usual ports')}
        </button>
      </div>
      {peers.length > 0 && v.ports.some((p) => p.approval) && (
        <details style="margin-top:8px">
          <summary class="faint">{t('Copy these approvals to other servers')}</summary>
          <div style="margin-top:6px">{serverPicker(copyTo, setCopyTo)}</div>
          <button class="btn" style="margin-top:8px" disabled={busy || copyTo.length === 0} onClick={() => void copy()}>
            {t('Copy approvals')}
          </button>
          {copied && (
            <ul class="muted" style="font-size:12.5px;margin:8px 0 0;padding-left:18px">
              {copied.map((c) => (
                <li>
                  <b>{c.server}</b>: {c.error || (c.copied.length ? t('approved {list}', { list: c.copied.join(', ') }) : t('nothing approved'))}
                  {c.skipped.length > 0 && <span class="faint"> · {t('skipped {list}', { list: c.skipped.join('; ') })}</span>}
                </li>
              ))}
            </ul>
          )}
        </details>
      )}
      <details style="margin-top:8px">
        <summary class="faint">{t('What gets in by itself')}</summary>
        <ul class="muted" style="margin:6px 0 0;padding-left:18px">
          {v.automatic.map((a) => (
            <li>{a}</li>
          ))}
        </ul>
      </details>

      <h3 style="font-size:13px;margin:16px 0 6px">{t('Entries')}</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        {t('An entry (like management-ssh) reaches the ports it is bound to from the address its credential last reported - IPv4, and IPv6 as its /64. A new report replaces the address of its kind. For a machine whose address does not change, write its address in as a fixed one instead.')}
      </p>
      {credentials && credentials.length > 0 && (
        <div class="callout good">
          <Icon name="key" size="sm" />
          <div style="flex:1;min-width:0">
            {credentials.length === 1 ? (
              <>
                <b>{credentials[0].name}</b>
                {t(': its credential, shown this once.')}
              </>
            ) : (
              <>{t('Their credentials, shown this once - one per server.')}</>
            )}{' '}
            {t('Put it in the app’s or script’s settings (below) - never in a link.')}
            {credentials.map((c) => (
              <>
                {credentials.length > 1 && (
                  <div class="faint" style="margin-top:6px">
                    {c.name}
                  </div>
                )}
                <Code text={c.value} />
              </>
            ))}
            {credentials.length > 1 && (
              <>
                <div class="faint" style="margin-top:6px">
                  {t('All of them for one app (separated by commas)')}
                </div>
                <Code text={credentials.map((c) => c.value).join(',')} />
              </>
            )}
            <button class="btn ghost" onClick={() => setCredentials(null)}>
              {credentials.length === 1 ? t('I saved it') : t('I saved them')}
            </button>
          </div>
        </div>
      )}
      {v.entries.length > 0 && (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('Entry')}</th>
                <th>{t('Ports')}</th>
                <th>{t('Addresses')}</th>
                <th>{t('In force on the server')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {v.entries.map((e) => (
                <tr>
                  <td>
                    <b class="mono">{e.name}</b>
                    <div class="cell-sub">{e.credential ? t('credential …{hint}, {when}', { hint: e.hint, when: ago(e.credential_at) }) : t('no credential')}</div>
                  </td>
                  <td>
                    {editing === e.id ? (
                      <>
                        {portPicker(editPorts, setEditPorts)}
                        <div class="row" style="gap:6px;margin-top:6px">
                          <button class="btn primary" disabled={busy} onClick={() => void saveEntry(e)}>
                            {t('Save')}
                          </button>
                          <button class="btn ghost" disabled={busy} onClick={() => setEditing(null)}>
                            {t('Cancel')}
                          </button>
                        </div>
                      </>
                    ) : (
                      <span class="mono">{e.ports.length ? e.ports.join(', ') : t('none')}</span>
                    )}
                  </td>
                  <td>
                    {editingFixed === e.id ? (
                      <>
                        <textarea class="input mono" rows={3} value={editFixed} placeholder={'203.0.113.10\n198.51.100.0/24'} disabled={busy} aria-label={t('Fixed addresses')} onInput={(ev) => setEditFixed(ev.currentTarget.value)} />
                        <div class="row" style="gap:6px;margin-top:6px">
                          <button class="btn primary" disabled={busy} onClick={() => void saveFixed(e)}>
                            {t('Save')}
                          </button>
                          <button class="btn ghost" disabled={busy} onClick={() => setEditingFixed(null)}>
                            {t('Cancel')}
                          </button>
                        </div>
                      </>
                    ) : (
                      <>
                        {(e.fixed || []).length > 0 && (
                          <div>
                            <span class="mono">{e.fixed.join(', ')}</span> <span class="badge">{t('fixed')}</span>
                          </div>
                        )}
                        {e.reported.length > 0 ? <span class="mono">{e.reported.join(', ')}</span> : !(e.fixed || []).length && '-'}
                        {e.reported_at > 0 && <div class="cell-sub">{t('reported {when}', { when: `${ago(e.reported_at)}${e.via ? ` · ${e.via}` : ''}` })}</div>}
                      </>
                    )}
                  </td>
                  <td>
                    {entryBadge(e)}
                    {e.active.length > 0 && <div class="cell-sub mono">{e.active.join(', ')}</div>}
                  </td>
                  <td class="right">
                    <div class="row" style="gap:4px;justify-content:flex-end;flex-wrap:wrap">
                      <button
                        class="btn ghost sm"
                        disabled={busy}
                        onClick={() => {
                          setEditing(e.id)
                          setEditPorts(e.ports)
                        }}
                      >
                        {t('Ports')}
                      </button>
                      <button
                        class="btn ghost sm"
                        disabled={busy}
                        onClick={() => {
                          setEditingFixed(e.id)
                          setEditFixed((e.fixed || []).join('\n'))
                        }}
                      >
                        {t('Fixed addresses')}
                      </button>
                      <button class="btn ghost sm" disabled={busy} onClick={() => void newCredential(e)}>
                        {t('New credential')}
                      </button>
                      {e.credential && (
                        <button class="btn ghost sm" disabled={busy} onClick={() => void revoke(e)}>
                          {t('Revoke')}
                        </button>
                      )}
                      <button class="btn ghost sm danger" disabled={busy} onClick={() => void remove(e)}>
                        {t('Remove')}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div style="margin-top:10px">
        <label>
          <span class="faint" style="font-size:11.5px">
            {t('New entry')}
          </span>
          <input class="input mono" value={name} placeholder="management-ssh" maxLength={40} disabled={busy} onInput={(e) => setName(e.currentTarget.value)} />
        </label>
        {approvable.length > 0 && <div style="margin-top:6px">{portPicker(ports, setPorts)}</div>}
        {alsoOn.length === 0 && (
          <label style="display:block;margin-top:6px">
            <span class="faint" style="font-size:11.5px">
              {t('Fixed addresses (optional): addresses or networks that do not change, one per line, at most {n}', { n: FIXED_MAX })}
            </span>
            <textarea class="input mono" rows={2} value={fixedText} placeholder={'203.0.113.10\n198.51.100.0/24'} disabled={busy} onInput={(e) => setFixedText(e.currentTarget.value)} />
          </label>
        )}
        {peers.length > 0 && (
          <div style="margin-top:6px">
            <span class="faint" style="font-size:11.5px">
              {t('Also add it to (each gets its own credential; SSH means each server’s own SSH port)')}
            </span>
            {serverPicker(alsoOn, setAlsoOn)}
          </div>
        )}
        <button class="btn" style="margin-top:8px" disabled={busy || !name.trim()} onClick={() => void addEntry()}>
          {t('Add entry')}
        </button>
      </div>

      <h3 style="font-size:13px;margin:16px 0 6px">{t('Apps that report an entry’s address')}</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        {t('They report by themselves when the network changes and on a schedule, straight to the panel over HTTPS ({url}), with the credential in their own settings. The files carry no credential.', { url: v.report_url })}
      </p>
      {v.clients.map((c) => (
        <details style="margin-bottom:6px">
          <summary>
            <b>{c.name}</b>
            {c.install && (
              <>
                {' '}
                · <a href={c.install}>{t('Add')}</a>
              </>
            )}
            {c.file && (
              <>
                {' '}
                ·{' '}
                <a href={c.file} target="_blank" rel="noreferrer">
                  {t('File')}
                </a>
              </>
            )}
          </summary>
          <div class="muted" style="font-size:12.5px;padding:6px 0 0 14px">
            {c.credential && (
              <p style="margin:0 0 4px">
                <b>{t('Credential:')}</b> {c.credential}
              </p>
            )}
            {c.triggers && c.triggers.length > 0 && (
              <p style="margin:0 0 4px">
                <b>{t('Reports:')}</b> {c.triggers.join('; ')}
              </p>
            )}
            {c.steps && (
              <ol style="margin:0 0 4px;padding-left:18px">
                {c.steps.map((st) => (
                  <li>{st}</li>
                ))}
              </ol>
            )}
            {c.minimum && (
              <p style="margin:0 0 4px">
                <b>{t('Needs:')}</b> {c.minimum}. {c.tested}.
              </p>
            )}
            {c.docs && (
              <p style="margin:0">
                <b>{t('Its documentation:')}</b>{' '}
                {c.docs.map((d, i) => (
                  <>
                    {i > 0 && ', '}
                    <a href={d} target="_blank" rel="noreferrer">
                      {d.replace(/^https:\/\//, '')}
                    </a>
                  </>
                ))}
              </p>
            )}
          </div>
        </details>
      ))}

      <details style="margin-top:8px">
        <summary class="faint">{t('If you are locked out')}</summary>
        <p class="muted" style="font-size:12.5px">
          {t('Turn the policy off here - the server applies it within seconds. A trial ends by itself on the server, even without the panel. From the provider’s console: ')}
          <span class="mono">nft delete table inet meridian; nft delete table inet meridian_hold</span>
          {t(' lets everything in until the agent applies the policy again.')}
        </p>
      </details>

      <div class="row" style="gap:8px;margin-top:12px">
        {!v.on && (
          <button class="btn primary" disabled={busy || !v.supported} onClick={() => void turn(true)}>
            {t('Turn it on')}
          </button>
        )}
        {trial && (
          <button class="btn primary" disabled={busy} onClick={() => void keep()}>
            {t('Keep it on')}
          </button>
        )}
        {v.on && (
          <button class="btn ghost" disabled={busy} onClick={() => void turn(false)}>
            {t('Turn it off')}
          </button>
        )}
      </div>
    </section>
  )
}
