// A user's port forwarding, for the supervisor: the servers the user may forward on (authorizations),
// what each allows and has used, and the user's rules - which can be turned off (locked: only the
// supervisor turns them on again) or removed. Rules stop by themselves when an authorization is off,
// ended or out of data, and run again once it is back.

import { useState } from 'preact/hooks'
import { ForwardGrant, GB, Server, UserForwardRule, User, bytes, date, del, get, patch, pct, plural, post, size } from '../api'
import { Icon } from '../icons'
import { Ago, CopyButton, Empty, ErrorBox, Field, Loading, Meter, Modal, ask, run, toastError, useAsync, usePoll } from '../ui'
import { endOfDay, toDateInput } from './Users'

const STATE: Record<ForwardGrant['state'], [string, string]> = {
  active: ['Active', 'good'],
  disabled: ['Turned off', 'crit'],
  expired: ['Ended', 'crit'],
  out_of_data: ['Out of data', 'warn'],
  user_paused: ['User paused', 'warn'],
  server_gone: ['Server removed', 'crit'],
  unsupported: ['Agent too old', 'warn'],
}

const RULE: Record<UserForwardRule['status'], [string, string]> = {
  running: ['Running', 'good'],
  starting: ['Starting', 'accent'],
  error: ['Not working', 'crit'],
  offline: ['Server offline', 'warn'],
  off: ['Off', ''],
  stopped: ['Stopped', 'warn'],
}

const netName = (n: string) => (n === 'tcp+udp' ? 'TCP + UDP' : n.toUpperCase())

export function UserForwards(props: { sub: User }) {
  const list = useAsync(() => get<ForwardGrant[]>(`/api/forward-grants?user_id=${props.sub.id}`), [props.sub.id])
  const [editing, setEditing] = useState<ForwardGrant | 'new' | null>(null)
  usePoll(() => void list.reload(), 10000, [props.sub.id])
  if (!list.data) return list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
  return (
    <>
      <div class="row wrap" style="justify-content:space-between;margin-bottom:12px">
        <p class="muted" style="margin:0;max-width:70ch">
          Let {props.sub.name} forward ports of a server to hosts of their choice from their own page. This is separate from their link and plan: its own data (upload plus download), speed and end date, shared by all their rules on that server.
        </p>
        <button class="btn primary" onClick={() => setEditing('new')}>
          <Icon name="plus" size="sm" />
          Allow on a server
        </button>
      </div>
      {list.data.length === 0 ? (
        <Empty title="No port forwarding">{props.sub.name} can't forward ports anywhere yet.</Empty>
      ) : (
        list.data.map((g) => <GrantCard key={g.id} g={g} onEdit={() => setEditing(g)} reload={list.reload} />)
      )}
      {editing && (
        <GrantForm
          sub={props.sub}
          grant={editing === 'new' ? undefined : editing}
          taken={list.data.map((g) => g.server_id)}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            void list.reload()
          }}
        />
      )}
    </>
  )
}

function GrantCard(props: { g: ForwardGrant; onEdit: () => void; reload: () => void }) {
  const g = props.g
  const [label, sev] = STATE[g.state] || [g.state, '']
  const path = `/api/forward-grants/${g.id}`
  const toggle = async () => {
    if (g.enabled) {
      const ok = await ask({
        title: `Turn off ${g.user}'s port forwarding on ${g.server}?`,
        body: <p style="margin-top:0">Their {plural(g.rules.length, 'rule')} stop now and every connection open through them ends. Their rules stay, and run again when you turn it on.</p>,
        confirm: 'Turn off',
        danger: true,
      })
      if (!ok) return
    }
    if (await run(() => patch(path, { enabled: !g.enabled }), g.enabled ? 'Turned off' : 'Turned on')) props.reload()
  }
  const reset = async () => {
    const back = g.state === 'out_of_data' ? ' Their rules run again at once.' : ''
    if (await ask({ title: 'Start this cycle’s forwarding data over?', body: <p style="margin-top:0">{bytes(g.used)} used this cycle goes back to zero; the all-time total stays.{back}</p>, confirm: 'Reset usage' }))
      if (await run(() => post(path + '/reset-usage'), 'Usage reset')) props.reload()
  }
  const revoke = async () => {
    const ok = await ask({
      title: `Revoke ${g.user}'s port forwarding on ${g.server}?`,
      body: <p style="margin-top:0">Their {plural(g.rules.length, 'rule')} are removed for good, every connection open through them ends, and they can't add new ones. Usage history goes with it.</p>,
      confirm: 'Revoke',
      danger: true,
      typed: g.user,
    })
    if (ok && (await run(() => del(path), 'Port forwarding revoked'))) props.reload()
  }
  return (
    <section class="panel">
      <div class="ph">
        <h2 class="h">{g.server}</h2>
        <span class={'badge ' + sev}>{label}</span>
        <span class="pm">
          {netName(g.network)} · ports {g.ports} · {plural(g.rules.length, 'rule')} of {g.max_rules}
          {g.mbps ? ` · ${g.mbps} Mbit/s shared` : ''}
          {g.expires_at ? ` · until ${date(g.expires_at)}` : ''}
        </span>
        <div class="row" style="margin-left:auto;gap:6px">
          <button class="btn sm" onClick={props.onEdit}>
            <Icon name="edit" size="sm" />
            Edit
          </button>
          <button class="btn sm" onClick={toggle}>
            {g.enabled ? 'Turn off' : 'Turn on'}
          </button>
          <button class="btn sm" onClick={reset}>
            Reset usage
          </button>
          <button class="btn sm" onClick={revoke}>
            <Icon name="trash" size="sm" />
            Revoke
          </button>
        </div>
      </div>
      <div style="padding:0 16px 14px">
        {g.state !== 'active' && <p class="muted">{g.message}</p>}
        <div class="row wrap" style="gap:24px;margin:6px 0 10px">
          <div style="min-width:220px">
            <b>{bytes(g.used)}</b>
            <span class="muted"> {g.quota > 0 ? `of ${size(g.quota)} this cycle` : 'this cycle · no data limit'}</span>
            {g.quota > 0 && <Meter pct={pct(g.used, g.quota)} label="Forwarding data used" />}
            <div class="cell-sub">
              {bytes(g.used_total)} all time{g.next_reset ? ` · starts over ${date(g.next_reset)}` : ''}
            </div>
          </div>
          {g.allow_targets.length > 0 && (
            <div class="faint" style="max-width:40ch">
              May also lead to: <span class="mono">{g.allow_targets.join(', ')}</span>
            </div>
          )}
          {g.note && <div class="faint" style="white-space:pre-wrap;max-width:40ch">{g.note}</div>}
        </div>
        {g.rules.length === 0 ? (
          <p class="faint">No rules yet - the user adds them on their own page.</p>
        ) : (
          <div class="table-wrap">
            <table class="t">
              <thead>
                <tr>
                  <th>Entry</th>
                  <th>Destination</th>
                  <th>Status</th>
                  <th class="right">Today</th>
                  <th class="right hide-sm">All time</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {g.rules.map((r) => (
                  <RuleRow key={r.id} r={r} reload={props.reload} />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </section>
  )
}

function RuleRow(props: { r: UserForwardRule; reload: () => void }) {
  const r = props.r
  const [label, sev] = RULE[r.status] || [r.status, '']
  const lock = async () => {
    if (!r.locked) {
      const ok = await ask({
        title: `Turn off the rule :${r.listen_port} → ${r.target}?`,
        body: <p style="margin-top:0">It stops now and its open connections end. The user can't turn it on again - only you can.</p>,
        confirm: 'Turn off',
        danger: true,
      })
      if (!ok) return
    }
    if (await run(() => patch(`/api/forwards/${r.id}`, { enabled: r.locked }), r.locked ? 'Rule allowed again' : 'Rule turned off')) props.reload()
  }
  const remove = async () => {
    const ok = await ask({
      title: `Remove the rule :${r.listen_port} → ${r.target}?`,
      body: <p style="margin-top:0">It is removed for the user too, and its open connections end. The data it used stays counted.</p>,
      confirm: 'Remove',
      danger: true,
    })
    if (ok && (await run(() => del(`/api/forwards/${r.id}`), 'Rule removed'))) props.reload()
  }
  return (
    <tr>
      <td>
        <span class="mono">{r.address || ':' + r.listen_port}</span> {r.address && <CopyButton text={r.address} small />}
        <div class="cell-sub">
          {netName(r.network)}
          {r.name ? ` · ${r.name}` : ''}
          {r.sources.length ? ` · only from ${r.sources.join(', ')}` : ''}
        </div>
      </td>
      <td>
        <span class="mono">{r.target}</span>
        {r.resolved.length > 0 && r.status === 'running' && <div class="cell-sub mono">{r.resolved.join(', ')}</div>}
      </td>
      <td>
        <span class={'badge ' + sev} title={r.message}>
          {label}
        </span>
        {r.locked && <div class="cell-sub">turned off by you</div>}
        {!r.enabled && !r.locked && <div class="cell-sub">turned off by the user</div>}
        {r.status === 'error' && <div class="cell-sub">{r.message}</div>}
      </td>
      <td class="right">
        {bytes(r.today)}
        <div class="cell-sub">{plural(r.conns_today, 'connection')}</div>
      </td>
      <td class="right hide-sm">
        {bytes(r.up + r.down)}
        <div class="cell-sub">
          added <Ago ts={r.created_at} />
        </div>
      </td>
      <td class="right">
        <div class="row" style="gap:6px;justify-content:flex-end">
          <button class="btn sm" onClick={lock}>
            {r.locked ? 'Allow' : 'Turn off'}
          </button>
          <button class="btn sm" aria-label={`Remove the rule on port ${r.listen_port}`} onClick={remove}>
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </td>
    </tr>
  )
}

function GrantForm(props: { sub: User; grant?: ForwardGrant; taken: number[]; onClose: () => void; onSaved: () => void }) {
  const g = props.grant
  const servers = useAsync(() => get<Server[]>('/api/servers'))
  const [server, setServer] = useState(g?.server_id || 0)
  const [network, setNetwork] = useState(g?.network || 'tcp+udp')
  const [ranged, setRanged] = useState(!!g?.port_from)
  const [from, setFrom] = useState(String(g?.port_from || 20000))
  const [to, setTo] = useState(String(g?.port_to || 20099))
  const [rules, setRules] = useState(String(g?.max_rules || 5))
  const [quota, setQuota] = useState(g?.quota ? String(Math.round((g.quota / GB) * 100) / 100) : '')
  const [mbps, setMbps] = useState(g?.mbps ? String(g.mbps) : '')
  const [expires, setExpires] = useState(toDateInput(g?.expires_at || 0))
  const [resetDay, setResetDay] = useState(String(g?.reset_day || 0))
  const [allow, setAllow] = useState((g?.allow_targets || []).join(', '))
  const [note, setNote] = useState(g?.note || '')
  const [busy, setBusy] = useState(false)
  const choices = (servers.data || []).filter((s) => !s.guest && (s.id === g?.server_id || !props.taken.includes(s.id)))

  const save = async (e: Event) => {
    e.preventDefault()
    const num = (v: string) => (v.trim() === '' ? 0 : Number(v))
    const body: Record<string, unknown> = {
      network,
      port_from: ranged ? num(from) : 0,
      port_to: ranged ? num(to) : 0,
      max_rules: num(rules),
      quota: Math.round(num(quota) * GB),
      mbps: num(mbps),
      expires_at: endOfDay(expires),
      reset_day: num(resetDay),
      allow_targets: allow.split(/[\s,]+/).filter(Boolean),
      note,
    }
    if ([body.port_from, body.port_to, body.max_rules, body.quota, body.mbps].some((v) => !Number.isFinite(v as number))) {
      toastError(new Error('Ports, rules, data and speed are numbers'))
      return
    }
    if (!g) {
      if (!server) {
        toastError(new Error('Choose a server'))
        return
      }
      body.user_id = props.sub.id
      body.server_id = server
    }
    setBusy(true)
    const ok = await run(() => (g ? patch(`/api/forward-grants/${g.id}`, body) : post('/api/forward-grants', body)), g ? 'Saved' : `${props.sub.name} may forward ports there now`)
    setBusy(false)
    if (ok) props.onSaved()
  }

  return (
    <Modal
      title={g ? `Port forwarding on ${g.server}` : `Let ${props.sub.name} forward ports`}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" type="button" onClick={props.onClose}>
            Cancel
          </button>
          <button class="btn primary" type="submit" form="grant-form" disabled={busy}>
            {g ? 'Save' : 'Allow'}
          </button>
        </>
      }
    >
      <form id="grant-form" onSubmit={save}>
        {!g && (
          <Field label="Server" hint="One authorization per server. The server needs nftables.">
            {servers.error ? (
              <ErrorBox error={servers.error} retry={servers.reload} />
            ) : (
              <select class="input" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))} required>
                <option value={0}>Choose a server…</option>
                {choices.map((s) => (
                  <option value={s.id} key={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
        )}
        <Field label="Networks">
          <select class="input" value={network} onChange={(e) => setNetwork(e.currentTarget.value)}>
            <option value="tcp+udp">TCP and UDP</option>
            <option value="tcp">TCP only</option>
            <option value="udp">UDP only</option>
          </select>
        </Field>
        <Field label="Entry ports" hint={ranged ? 'Rules must use a port in this range. Narrowing it stops rules outside until the user moves them.' : 'Any free port from 1024 up; picked from 20000 up when the user leaves it empty.'}>
          <div class="row" style="gap:8px">
            <select class="input" value={ranged ? 'range' : 'any'} onChange={(e) => setRanged(e.currentTarget.value === 'range')} style="max-width:160px">
              <option value="any">Any free port</option>
              <option value="range">A range</option>
            </select>
            {ranged && (
              <>
                <input class="input" inputMode="numeric" value={from} onInput={(e) => setFrom(e.currentTarget.value)} aria-label="First port" style="max-width:110px" />
                <span>to</span>
                <input class="input" inputMode="numeric" value={to} onInput={(e) => setTo(e.currentTarget.value)} aria-label="Last port" style="max-width:110px" />
              </>
            )}
          </div>
        </Field>
        <div class="fields2">
          <Field label="Most rules">
            <input class="input" inputMode="numeric" value={rules} onInput={(e) => setRules(e.currentTarget.value)} />
          </Field>
          <Field label="Data per cycle (GB)" hint="Upload plus download, all rules together. Empty = unlimited.">
            <input class="input" inputMode="decimal" value={quota} onInput={(e) => setQuota(e.currentTarget.value)} placeholder="unlimited" />
          </Field>
          <Field label="Speed (Mbit/s)" hint="Shared by all rules, each way. Empty = unlimited.">
            <input class="input" inputMode="numeric" value={mbps} onInput={(e) => setMbps(e.currentTarget.value)} placeholder="unlimited" />
          </Field>
          <Field label="Data starts over on day" hint="Of each month. 0 = never.">
            <input class="input" inputMode="numeric" value={resetDay} onInput={(e) => setResetDay(e.currentTarget.value)} />
          </Field>
          <Field label="Ends" hint="Empty = never. The rules stop then, and their connections end.">
            <input class="input" type="date" value={expires} onInput={(e) => setExpires(e.currentTarget.value)} />
          </Field>
        </div>
        <Field
          label="May also lead to"
          hint="By default rules can't reach this server itself, private networks (10.0.0.0/8, 192.168.0.0/16 ...) or link-local addresses such as the cloud's metadata service. List addresses or networks to allow, or 'self' for this server."
        >
          <input class="input mono" value={allow} onInput={(e) => setAllow(e.currentTarget.value)} placeholder="nothing extra" spellcheck={false} />
        </Field>
        <Field label="Note" hint="Only you see it.">
          <textarea class="input" rows={2} value={note} onInput={(e) => setNote(e.currentTarget.value)} maxLength={500} />
        </Field>
      </form>
    </Modal>
  )
}
