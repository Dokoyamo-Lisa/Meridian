// A user's port forwarding, for the supervisor: the servers the user may forward on (authorizations),
// what each allows and has used, and the user's rules - which can be turned off (locked: only the
// supervisor turns them on again) or removed. Rules stop by themselves when an authorization is off,
// ended or out of data, and run again once it is back.

import { useState } from 'preact/hooks'
import { ForwardGrant, GB, UserForwardRule, User, bytes, date, del, get, patch, pct, post, size, ServerBrief, SERVERS_BRIEF } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Ago, CopyButton, Empty, ErrorBox, Field, Loading, Meter, Modal, ask, run, toastError, useAsync, usePoll, SECONDARY, useResource } from '../ui'
import { endOfDay, toDateInput } from '../days.ts'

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
  usePoll(() => void list.reload(), SECONDARY, [props.sub.id])
  if (!list.data) return list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
  return (
    <>
      <div class="row wrap" style="justify-content:space-between;margin-bottom:12px">
        <p class="muted" style="margin:0;max-width:70ch">
          {t('Let {name} forward ports of a server to hosts of their choice from their own page. This is separate from their link and plan: its own data (upload plus download), speed and end date, shared by all their rules on that server.', { name: props.sub.name })}
        </p>
        <button class="btn primary" onClick={() => setEditing('new')}>
          <Icon name="plus" size="sm" />
          {t('Allow on a server')}
        </button>
      </div>
      {list.data.length === 0 ? (
        <Empty title={t('No port forwarding')}>{t("{name} can't forward ports anywhere yet.", { name: props.sub.name })}</Empty>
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
        title: t("Turn off {user}'s port forwarding on {server}?", { user: g.user, server: g.server }),
        body: <p style="margin-top:0">{t('Their {rules} stop now and every connection open through them ends. Their rules stay, and run again when you turn it on.', { rules: tCount(g.rules.length, '{n} rule', '{n} rules') })}</p>,
        confirm: t('Turn off'),
        danger: true,
      })
      if (!ok) return
    }
    if (await run(() => patch(path, { enabled: !g.enabled }), g.enabled ? t('Turned off') : t('Turned on'))) props.reload()
  }
  const reset = async () => {
    if (
      await ask({
        title: t('Start this cycle’s forwarding data over?'),
        body: (
          <p style="margin-top:0">
            {g.state === 'out_of_data'
              ? t('{used} used this cycle goes back to zero; the all-time total stays. Their rules run again at once.', { used: bytes(g.used) })
              : t('{used} used this cycle goes back to zero; the all-time total stays.', { used: bytes(g.used) })}
          </p>
        ),
        confirm: t('Reset usage'),
      })
    )
      if (await run(() => post(path + '/reset-usage'), t('Usage reset'))) props.reload()
  }
  const revoke = async () => {
    const ok = await ask({
      title: t("Revoke {user}'s port forwarding on {server}?", { user: g.user, server: g.server }),
      body: <p style="margin-top:0">{t("Their {rules} are removed for good, every connection open through them ends, and they can't add new ones. Usage history goes with it.", { rules: tCount(g.rules.length, '{n} rule', '{n} rules') })}</p>,
      confirm: t('Revoke'),
      danger: true,
      typed: g.user,
    })
    if (ok && (await run(() => del(path), t('Port forwarding revoked')))) props.reload()
  }
  return (
    <section class="panel">
      <div class="ph">
        <h2 class="h">{g.server}</h2>
        <span class={'badge ' + sev}>{t(label)}</span>
        <span class="pm">
          {[
            netName(g.network),
            t('ports {ports}', { ports: g.ports }),
            t('{rules} of {max}', { rules: tCount(g.rules.length, '{n} rule', '{n} rules'), max: g.max_rules }),
            g.mbps ? t('{mbps} Mbit/s shared', { mbps: g.mbps }) : '',
            g.expires_at ? t('until {date}', { date: date(g.expires_at) }) : '',
          ]
            .filter(Boolean)
            .join(' · ')}
        </span>
        <div class="row" style="margin-left:auto;gap:6px">
          <button class="btn sm" onClick={props.onEdit}>
            <Icon name="edit" size="sm" />
            {t('Edit')}
          </button>
          <button class="btn sm" onClick={toggle}>
            {g.enabled ? t('Turn off') : t('Turn on')}
          </button>
          <button class="btn sm" onClick={reset}>
            {t('Reset usage')}
          </button>
          <button class="btn sm" onClick={revoke}>
            <Icon name="trash" size="sm" />
            {t('Revoke')}
          </button>
        </div>
      </div>
      <div style="padding:0 16px 14px">
        {g.state !== 'active' && <p class="muted">{g.message}</p>}
        <div class="row wrap" style="gap:24px;margin:6px 0 10px">
          <div style="min-width:220px">
            <b>{bytes(g.used)}</b>
            <span class="muted"> {g.quota > 0 ? t('of {quota} this cycle', { quota: size(g.quota) }) : t('this cycle · no data limit')}</span>
            {g.quota > 0 && <Meter pct={pct(g.used, g.quota)} label={t('Forwarding data used')} />}
            <div class="cell-sub">
              {[t('{used} all time', { used: bytes(g.used_total) }), g.next_reset ? t('starts over {date}', { date: date(g.next_reset) }) : ''].filter(Boolean).join(' · ')}
            </div>
          </div>
          {g.allow_targets.length > 0 && (
            <div class="faint" style="max-width:40ch">
              {t('May also lead to:')} <span class="mono">{g.allow_targets.join(', ')}</span>
            </div>
          )}
          {g.note && <div class="faint" style="white-space:pre-wrap;max-width:40ch">{g.note}</div>}
        </div>
        {g.rules.length === 0 ? (
          <p class="faint">{t('No rules yet - the user adds them on their own page.')}</p>
        ) : (
          <div class="table-wrap">
            <table class="t">
              <thead>
                <tr>
                  <th>{t('Entry')}</th>
                  <th>{t('Destination')}</th>
                  <th>{t('Status')}</th>
                  <th class="right">{t('Today')}</th>
                  <th class="right hide-sm">{t('All time')}</th>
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
        title: t('Turn off the rule :{port} → {target}?', { port: r.listen_port, target: r.target }),
        body: <p style="margin-top:0">{t("It stops now and its open connections end. The user can't turn it on again - only you can.")}</p>,
        confirm: t('Turn off'),
        danger: true,
      })
      if (!ok) return
    }
    if (await run(() => patch(`/api/forwards/${r.id}`, { enabled: r.locked }), r.locked ? t('Rule allowed again') : t('Rule turned off'))) props.reload()
  }
  const remove = async () => {
    const ok = await ask({
      title: t('Remove the rule :{port} → {target}?', { port: r.listen_port, target: r.target }),
      body: <p style="margin-top:0">{t('It is removed for the user too, and its open connections end. The data it used stays counted.')}</p>,
      confirm: t('Remove'),
      danger: true,
    })
    if (ok && (await run(() => del(`/api/forwards/${r.id}`), t('Rule removed')))) props.reload()
  }
  const [a1, a2] = t('added {ago}').split('{ago}')
  return (
    <tr>
      <td>
        <span class="mono">{r.address || ':' + r.listen_port}</span> {r.address && <CopyButton text={r.address} small />}
        <div class="cell-sub">
          {netName(r.network)}
          {r.name ? ` · ${r.name}` : ''}
          {r.sources.length ? ` · ${t('only from {sources}', { sources: r.sources.join(', ') })}` : ''}
        </div>
      </td>
      <td>
        <span class="mono">{r.target}</span>
        {r.resolved.length > 0 && r.status === 'running' && <div class="cell-sub mono">{r.resolved.join(', ')}</div>}
      </td>
      <td>
        <span class={'badge ' + sev} title={r.message}>
          {t(label)}
        </span>
        {r.locked && <div class="cell-sub">{t('turned off by you')}</div>}
        {!r.enabled && !r.locked && <div class="cell-sub">{t('turned off by the user')}</div>}
        {r.status === 'error' && <div class="cell-sub">{r.message}</div>}
      </td>
      <td class="right">
        {bytes(r.today)}
        <div class="cell-sub">{tCount(r.conns_today, '{n} connection', '{n} connections')}</div>
      </td>
      <td class="right hide-sm">
        {bytes(r.up + r.down)}
        <div class="cell-sub">
          {a1}<Ago ts={r.created_at} />{a2}
        </div>
      </td>
      <td class="right">
        <div class="row" style="gap:6px;justify-content:flex-end">
          <button class="btn sm" onClick={lock}>
            {r.locked ? t('Allow') : t('Turn off')}
          </button>
          <button class="btn sm" aria-label={t('Remove the rule on port {port}', { port: r.listen_port })} onClick={remove}>
            <Icon name="trash" size="sm" />
          </button>
        </div>
      </td>
    </tr>
  )
}

function GrantForm(props: { sub: User; grant?: ForwardGrant; taken: number[]; onClose: () => void; onSaved: () => void }) {
  const g = props.grant
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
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
      toastError(new Error(t('Ports, rules, data and speed are numbers')))
      return
    }
    if (!g) {
      if (!server) {
        toastError(new Error(t('Choose a server')))
        return
      }
      body.user_id = props.sub.id
      body.server_id = server
    }
    setBusy(true)
    const ok = await run(() => (g ? patch(`/api/forward-grants/${g.id}`, body) : post('/api/forward-grants', body)), g ? t('Saved') : t('{name} may forward ports there now', { name: props.sub.name }))
    setBusy(false)
    if (ok) props.onSaved()
  }

  return (
    <Modal
      title={g ? t('Port forwarding on {server}', { server: g.server }) : t('Let {name} forward ports', { name: props.sub.name })}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" type="button" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" type="submit" form="grant-form" disabled={busy}>
            {g ? t('Save') : t('Allow')}
          </button>
        </>
      }
    >
      <form id="grant-form" onSubmit={save}>
        {!g && (
          <Field label={t('Server')} hint={t('One authorization per server. The server needs nftables.')}>
            {servers.error ? (
              <ErrorBox error={servers.error} retry={servers.reload} />
            ) : (
              <select class="input" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))} required>
                <option value={0}>{t('Choose a server…')}</option>
                {choices.map((s) => (
                  <option value={s.id} key={s.id}>
                    {s.name}
                  </option>
                ))}
              </select>
            )}
          </Field>
        )}
        <Field label={t('Networks')}>
          <select class="input" value={network} onChange={(e) => setNetwork(e.currentTarget.value)}>
            <option value="tcp+udp">{t('TCP and UDP')}</option>
            <option value="tcp">{t('TCP only')}</option>
            <option value="udp">{t('UDP only')}</option>
          </select>
        </Field>
        <Field label={t('Entry ports')} hint={ranged ? t('Rules must use a port in this range. Narrowing it stops rules outside until the user moves them.') : t('Any free port from 1024 up; picked from 20000 up when the user leaves it empty.')}>
          <div class="row" style="gap:8px">
            <select class="input" value={ranged ? 'range' : 'any'} onChange={(e) => setRanged(e.currentTarget.value === 'range')} style="max-width:160px">
              <option value="any">{t('Any free port')}</option>
              <option value="range">{t('A range')}</option>
            </select>
            {ranged && (
              <>
                <input class="input" inputMode="numeric" value={from} onInput={(e) => setFrom(e.currentTarget.value)} aria-label={t('First port')} style="max-width:110px" />
                <span>{t('to')}</span>
                <input class="input" inputMode="numeric" value={to} onInput={(e) => setTo(e.currentTarget.value)} aria-label={t('Last port')} style="max-width:110px" />
              </>
            )}
          </div>
        </Field>
        <div class="fields2">
          <Field label={t('Most rules')}>
            <input class="input" inputMode="numeric" value={rules} onInput={(e) => setRules(e.currentTarget.value)} />
          </Field>
          <Field label={t('Data per cycle (GB)')} hint={t('Upload plus download, all rules together. Empty = unlimited.')}>
            <input class="input" inputMode="decimal" value={quota} onInput={(e) => setQuota(e.currentTarget.value)} placeholder={t('unlimited')} />
          </Field>
          <Field label={t('Speed (Mbit/s)')} hint={t('Shared by all rules, each way. Empty = unlimited.')}>
            <input class="input" inputMode="numeric" value={mbps} onInput={(e) => setMbps(e.currentTarget.value)} placeholder={t('unlimited')} />
          </Field>
          <Field label={t('Data starts over on day')} hint={t('Of each month. 0 = never.')}>
            <input class="input" inputMode="numeric" value={resetDay} onInput={(e) => setResetDay(e.currentTarget.value)} />
          </Field>
          <Field label={t('Ends')} hint={t('Empty = never. The rules stop then, and their connections end.')}>
            <input class="input" type="date" value={expires} onInput={(e) => setExpires(e.currentTarget.value)} />
          </Field>
        </div>
        <Field
          label={t('May also lead to')}
          hint={t("By default rules can't reach this server itself, private networks (10.0.0.0/8, 192.168.0.0/16 ...) or link-local addresses such as the cloud's metadata service. List addresses or networks to allow, or 'self' for this server.")}
        >
          <input class="input mono" value={allow} onInput={(e) => setAllow(e.currentTarget.value)} placeholder={t('nothing extra')} spellcheck={false} />
        </Field>
        <Field label={t('Note')} hint={t('Only you see it.')}>
          <textarea class="input" rows={2} value={note} onInput={(e) => setNote(e.currentTarget.value)} maxLength={500} />
        </Field>
      </form>
    </Modal>
  )
}
