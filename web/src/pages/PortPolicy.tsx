// The port policy of one server (internal/panel/policy.go): what its agent found listening, the ports
// the supervisor approved and who may reach each, the supervisor's entries with their credentials, and
// what the agent applied. Every change asks first and goes from this browser only.
import { useEffect, useState } from 'preact/hooks'
import { PolicyAccess, PolicyEntry, PolicyPort, PortPolicyView, Server, ago, del, get, post, put, until } from '../api'
import { Icon } from '../icons'
import { Code, ErrorBox, Loading, ask, errText, toast, useAsync } from '../ui'

const tutorialURL = 'https://github.com/Dokoyamo-Lisa/Meridian/blob/main/docs/port-policy-tutorial.md'

const accessName: Record<PolicyAccess | '', string> = {
  '': 'Closed',
  entries: 'Entries only',
  users: 'Users and entries',
  open: 'Everyone',
}

const serviceName: Record<string, string> = {
  ssh: 'SSH',
  proxy: 'Protocol',
  wireguard: 'WireGuard',
  forward: 'Forward',
  relay: 'Relay',
  panel: 'Panel',
  other: 'Other',
}

function stateBadge(p: PolicyPort, on: boolean) {
  switch (p.state) {
    case 'candidate':
      return <span class="badge">Found</span>
    case 'changed':
      return <span class="badge crit">Another program</span>
    case 'stopped':
      return <span class="badge warn">Stopped</span>
  }
  if (!on) return <span class="badge good">Approved</span>
  return p.allowed ? <span class="badge good">Open</span> : <span class="badge warn">Closed now</span>
}

function entryBadge(e: PolicyEntry) {
  switch (e.status) {
    case 'applied':
      return <span class="badge good">Applied</span>
    case 'waiting':
      return <span class="badge warn">Waiting for the server</span>
    case 'error':
      return <span class="badge crit">Not applied</span>
    case 'no-address':
      return <span class="badge">Nothing reported yet</span>
  }
  return <span class="badge">Policy off</span>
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

  // while the server has not applied what the panel sends, look again every few seconds
  useEffect(() => {
    if (!v || !v.on || v.applied) return
    const t = setInterval(() => void res.reload(), 5000)
    return () => clearInterval(t)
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
    const ok = await ask({
      title: on ? `Turn the port policy on for ${s.name}?` : `Turn the port policy off for ${s.name}?`,
      body: on ? (
        <>
          <p style="margin-top:0">
            {s.name} drops every new connection, IPv4 and IPv6, without an answer - except to the {approvable.filter((p) => p.access).length} approved ports,
            from whom each takes. Connections already open stay.
          </p>
          {closed.length > 0 && (
            <p class="warn-ink">Closed from now on: {closed.map((p) => `${p.key} (${serviceName[p.service] || p.service})`).join(', ')}.</p>
          )}
          <p class="muted" style="margin-bottom:0">
            It starts as a <b>10-minute trial</b> that the server ends by itself: open a new SSH connection, then press <b>Keep it on</b> here.
          </p>
        </>
      ) : (
        <p style="margin-top:0">Every port of {s.name} takes new connections from everyone again. The approvals and entries are kept for next time.</p>
      ),
      confirm: on ? 'Start its trial' : 'Turn it off',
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
      on ? 'Trial started' : 'Port policy off',
    )
  }

  const keep = async () => {
    const ok = await ask({
      title: `Keep the port policy on for ${s.name}?`,
      body: <p style="margin-top:0">Did a new SSH connection to {s.name} get in, and do its users still connect? Then it stays on until you turn it off.</p>,
      confirm: 'Keep it on',
    })
    if (ok) await run(() => post(`${base}/keep`, { confirm: true }), 'The port policy stays on')
  }

  const setAccess = async (p: PolicyPort, access: PolicyAccess | 'closed') => {
    const opening = access === 'open'
    const closing = access === 'closed'
    if (opening || closing || !p.access) {
      const ok = await ask({
        title: closing ? `Close ${p.key} on ${s.name}?` : `Approve ${p.key} on ${s.name}?`,
        body: closing ? (
          <p style="margin-top:0">While the policy is on, {p.key} takes no new connection. Connections already open stay.</p>
        ) : (
          <p style="margin-top:0">
            {p.key} takes new connections from{' '}
            {opening ? <b>everyone</b> : access === 'users' ? 'users’ registered addresses and the entries bound to it' : 'the entries bound to it only'} -
            while <span class="mono">{p.program}</span>
            {p.unit ? ` (${p.unit})` : ''} serves it. If another program takes the port, it closes until you approve it again.
          </p>
        ),
        confirm: closing ? 'Close it' : 'Approve',
        danger: closing && v.on,
      })
      if (!ok) return
    }
    await run(() => put(`${base}/ports`, { proto: p.proto, port: p.port, access }), closing ? `${p.key} closed` : `${p.key} approved`)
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
        setCredentials(made.map((x) => ({ name: `${name.trim()} on ${x.server}`, value: x.credential })))
      } else {
        const out = await post<{ credential: string; entry: PolicyEntry }>(`${base}/entries`, { name: name.trim(), ports })
        setCredential({ name: out.entry.name, value: out.credential })
      }
      setName('')
      setPorts([])
      setAlsoOn([])
    }, 'Entry added')

  const recommended = async () => {
    const ok = await ask({
      title: `Approve the usual ports of ${s.name}?`,
      body: (
        <p style="margin-top:0">
          SSH for your entries only; the protocols, WireGuard, forwards and the panel for everyone (or the users’ registered addresses, where users must
          register). Ports you approved already keep your choice; anything else is left for you to decide.
        </p>
      ),
      confirm: 'Approve them',
    })
    if (!ok) return
    await run(async () => {
      const out = await post<{ approved: string[]; left: string[] }>(`${base}/recommended`, { confirm: true })
      toast(out.approved.length ? `Approved ${out.approved.length} ports` : 'Nothing new to approve')
      for (const l of out.left) toast(l)
    })
  }

  const copy = async () => {
    const names = peers.filter((x) => copyTo.includes(x.id)).map((x) => x.name)
    const ok = await ask({
      title: `Copy ${s.name}’s approvals to ${names.join(', ')}?`,
      body: (
        <p style="margin-top:0">
          Each port is approved there only where the same program serves it; SSH goes to each server’s own SSH port. What they approved already is replaced.
          Their policies stay on or off as they are.
        </p>
      ),
      confirm: 'Copy',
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
      title: `A new credential for ${e.name}?`,
      body: <p style="margin-top:0">The one in its apps stops working at once. The address in force stays until the new credential reports.</p>,
      confirm: 'New credential',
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
      title: `Revoke the credential of ${e.name}?`,
      body: (
        <p style="margin-top:0">
          It stops working, and the addresses it reported no longer get in - until a new credential reports. Connections already open stay.
        </p>
      ),
      confirm: 'Revoke',
      danger: true,
    })
    if (ok) await run(() => del(`${base}/entries/${e.id}/credential`), 'Credential revoked')
  }
  const remove = async (e: PolicyEntry) => {
    const ok = await ask({
      title: `Remove the entry ${e.name}?`,
      body: <p style="margin-top:0">Its addresses lose what it let in, and its credential stops working.</p>,
      confirm: 'Remove',
      danger: true,
    })
    if (ok) await run(() => del(`${base}/entries/${e.id}`), 'Entry removed')
  }
  const saveEntry = (e: PolicyEntry) =>
    run(async () => {
      await put(`${base}/entries/${e.id}`, { ports: editPorts })
      setEditing(null)
    }, 'Saved')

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
          <span class="mono">{p.key}</span> <span class="faint">{serviceName[p.service] || p.service}</span>
        </label>
      ))}
    </div>
  )

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">Port policy</h2>
        <span class="pm">
          {!v.on ? <span class="badge">Off</span> : trial ? <span class="badge warn">Trial · ends {until(v.until)}</span> : <span class="badge good">On</span>}{' '}
          {v.on &&
            (v.applied ? (
              <span class="badge good">Applied</span>
            ) : v.error ? (
              <span class="badge crit">Not applied</span>
            ) : (
              <span class="badge warn">Waiting for the server</span>
            ))}{' '}
          <a href={tutorialURL} target="_blank" rel="noopener noreferrer">
            Tutorial
          </a>
        </span>
      </div>
      <p class="muted" style="margin-top:0">
        While it is on, {s.name} drops every new connection - IPv4 and IPv6, any port - without an answer, except to the ports you approve below, from whom each
        takes. A port stays open only while the program you approved serves it: a new port, one another program takes, or an SSH server that moves stays closed
        until you approve it. Your entries reach their ports from the address their app last reported; users’ registered addresses are kept apart from them.
      </p>
      {!v.supported && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>The port policy cannot run here: {v.why}.</div>
        </div>
      )}
      {trial && (
        <div class="callout warn">
          <Icon name="clock" size="sm" />
          <div>
            Trial: the policy ends by itself {until(v.until)}, on the server too. Open a new SSH connection and check users connect - then press{' '}
            <b>Keep it on</b>.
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
          <div>{s.name} restarted and holds every new connection until its agent has checked its ports again.</div>
        </div>
      )}
      {err && <ErrorBox error={err} />}

      <h3 style="font-size:13px;margin:16px 0 6px">Ports</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        {v.inventory_at ? `What listens, as ${s.name} reported it ${ago(v.inventory_at)}` : `${s.name} has not reported what listens yet`}
        {v.stale && v.inventory_at ? ' - this is old: the server is offline or has not reported lately, so nothing can be approved now.' : '.'}
      </p>
      <div class="table-wrap">
        <table class="t">
          <thead>
            <tr>
              <th>Port</th>
              <th>Served by</th>
              <th class="hide-sm">Listens on</th>
              <th>Now</th>
              <th>Who may connect</th>
            </tr>
          </thead>
          <tbody>
            {v.ports.map((p, i) => (
              <tr class={!p.active ? 'faint' : ''}>
                <td>
                  <span class="mono">{p.key}</span>
                  <div class="cell-sub">{serviceName[p.service] || p.service}</div>
                </td>
                <td>
                  <span class="mono">{p.program || 'nothing'}</span>
                  {p.unit && <div class="cell-sub mono">{p.unit}</div>}
                  {p.state === 'changed' && p.approval && (
                    <div class="cell-sub warn-ink">
                      approved for {p.approval.program}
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
                      aria-label={`Who may connect to ${p.key}`}
                    >
                      <option value="closed">{accessName['']}</option>
                      <option value="entries">{accessName.entries}</option>
                      <option value="users">{accessName.users}</option>
                      <option value="open">{accessName.open}</option>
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
          Approve the usual ports
        </button>
      </div>
      {peers.length > 0 && v.ports.some((p) => p.approval) && (
        <details style="margin-top:8px">
          <summary class="faint">Copy these approvals to other servers</summary>
          <div style="margin-top:6px">{serverPicker(copyTo, setCopyTo)}</div>
          <button class="btn" style="margin-top:8px" disabled={busy || copyTo.length === 0} onClick={() => void copy()}>
            Copy approvals
          </button>
          {copied && (
            <ul class="muted" style="font-size:12.5px;margin:8px 0 0;padding-left:18px">
              {copied.map((c) => (
                <li>
                  <b>{c.server}</b>: {c.error || (c.copied.length ? `approved ${c.copied.join(', ')}` : 'nothing approved')}
                  {c.skipped.length > 0 && <span class="faint"> · skipped {c.skipped.join('; ')}</span>}
                </li>
              ))}
            </ul>
          )}
        </details>
      )}
      <details style="margin-top:8px">
        <summary class="faint">What gets in by itself</summary>
        <ul class="muted" style="margin:6px 0 0;padding-left:18px">
          {v.automatic.map((a) => (
            <li>{a}</li>
          ))}
        </ul>
      </details>

      <h3 style="font-size:13px;margin:16px 0 6px">Entries</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        An entry (like management-ssh) reaches the ports it is bound to from the address its credential last reported - IPv4, and IPv6 as its /64. A new report
        replaces the address of its kind.
      </p>
      {credentials && credentials.length > 0 && (
        <div class="callout good">
          <Icon name="key" size="sm" />
          <div style="flex:1;min-width:0">
            {credentials.length === 1 ? (
              <>
                <b>{credentials[0].name}</b>: its credential, shown this once.
              </>
            ) : (
              <>Their credentials, shown this once - one per server.</>
            )}{' '}
            Put it in the app’s or script’s settings (below) - never in a link.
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
                  All of them for one app (separated by commas)
                </div>
                <Code text={credentials.map((c) => c.value).join(',')} />
              </>
            )}
            <button class="btn ghost" onClick={() => setCredentials(null)}>
              I saved {credentials.length === 1 ? 'it' : 'them'}
            </button>
          </div>
        </div>
      )}
      {v.entries.length > 0 && (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>Entry</th>
                <th>Ports</th>
                <th>Reported</th>
                <th>In force on the server</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {v.entries.map((e) => (
                <tr>
                  <td>
                    <b class="mono">{e.name}</b>
                    <div class="cell-sub">{e.credential ? `credential …${e.hint}, ${ago(e.credential_at)}` : 'no credential'}</div>
                  </td>
                  <td>
                    {editing === e.id ? (
                      <>
                        {portPicker(editPorts, setEditPorts)}
                        <div class="row" style="gap:6px;margin-top:6px">
                          <button class="btn primary" disabled={busy} onClick={() => void saveEntry(e)}>
                            Save
                          </button>
                          <button class="btn ghost" disabled={busy} onClick={() => setEditing(null)}>
                            Cancel
                          </button>
                        </div>
                      </>
                    ) : (
                      <span class="mono">{e.ports.length ? e.ports.join(', ') : 'none'}</span>
                    )}
                  </td>
                  <td>
                    <span class="mono">{e.reported.length ? e.reported.join(', ') : '-'}</span>
                    {e.reported_at > 0 && <div class="cell-sub">{`${ago(e.reported_at)}${e.via ? ` · ${e.via}` : ''}`}</div>}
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
                        Ports
                      </button>
                      <button class="btn ghost sm" disabled={busy} onClick={() => void newCredential(e)}>
                        New credential
                      </button>
                      {e.credential && (
                        <button class="btn ghost sm" disabled={busy} onClick={() => void revoke(e)}>
                          Revoke
                        </button>
                      )}
                      <button class="btn ghost sm danger" disabled={busy} onClick={() => void remove(e)}>
                        Remove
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
            New entry
          </span>
          <input class="input mono" value={name} placeholder="management-ssh" maxLength={40} disabled={busy} onInput={(e) => setName(e.currentTarget.value)} />
        </label>
        {approvable.length > 0 && <div style="margin-top:6px">{portPicker(ports, setPorts)}</div>}
        {peers.length > 0 && (
          <div style="margin-top:6px">
            <span class="faint" style="font-size:11.5px">
              Also add it to (each gets its own credential; SSH means each server’s own SSH port)
            </span>
            {serverPicker(alsoOn, setAlsoOn)}
          </div>
        )}
        <button class="btn" style="margin-top:8px" disabled={busy || !name.trim()} onClick={() => void addEntry()}>
          Add entry
        </button>
      </div>

      <h3 style="font-size:13px;margin:16px 0 6px">Apps that report an entry’s address</h3>
      <p class="faint" style="font-size:12px;margin:0 0 6px">
        They report by themselves when the network changes and on a schedule, straight to the panel over HTTPS ({v.report_url}), with the credential in their
        own settings. The files carry no credential.
      </p>
      {v.clients.map((c) => (
        <details style="margin-bottom:6px">
          <summary>
            <b>{c.name}</b>
            {c.install && (
              <>
                {' '}
                · <a href={c.install}>Add</a>
              </>
            )}
            {c.file && (
              <>
                {' '}
                ·{' '}
                <a href={c.file} target="_blank" rel="noreferrer">
                  File
                </a>
              </>
            )}
          </summary>
          <div class="muted" style="font-size:12.5px;padding:6px 0 0 14px">
            {c.credential && (
              <p style="margin:0 0 4px">
                <b>Credential:</b> {c.credential}
              </p>
            )}
            {c.triggers && c.triggers.length > 0 && (
              <p style="margin:0 0 4px">
                <b>Reports:</b> {c.triggers.join('; ')}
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
                <b>Needs:</b> {c.minimum}. {c.tested}.
              </p>
            )}
            {c.docs && (
              <p style="margin:0">
                <b>Its documentation:</b>{' '}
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
        <summary class="faint">If you are locked out</summary>
        <p class="muted" style="font-size:12.5px">
          Turn the policy off here - the server applies it within seconds. A trial ends by itself on the server, even without the panel. From the provider’s
          console: <span class="mono">nft delete table inet meridian; nft delete table inet meridian_hold</span> lets everything in until the agent applies the
          policy again.
        </p>
      </details>

      <div class="row" style="gap:8px;margin-top:12px">
        {!v.on && (
          <button class="btn primary" disabled={busy || !v.supported} onClick={() => void turn(true)}>
            Turn it on
          </button>
        )}
        {trial && (
          <button class="btn primary" disabled={busy} onClick={() => void keep()}>
            Keep it on
          </button>
        )}
        {v.on && (
          <button class="btn ghost" disabled={busy} onClick={() => void turn(false)}>
            Turn it off
          </button>
        )}
      </div>
    </section>
  )
}
