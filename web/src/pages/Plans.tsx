import { useEffect, useState } from 'preact/hooks'
import { CountMode, GB, Plan, User, size, del, get, patch, post, ServerBrief, SERVERS_BRIEF } from '../api'
import { cachedGet } from '../cache'
import { t, tCount } from '../i18n.ts'
import { today } from '../days.ts'
import { failedText, inTurn } from '../many.ts'
import { Icon } from '../icons'
import { Check, Empty, ErrorBox, Field, Loading, Modal, Seg, ask, errText, run, toast, useAsync } from '../ui'
import { ScopePicker, ScopeState, scopeBody, scopeState } from './ScopePicker'

// Traffic settings and preset plans: what counts toward a user's quota, when it resets, device and
// speed limits - the fields the user form and the plan form share - and the plans themselves.

export const countNames: [CountMode, string][] = [
  ['both', 'Upload + download'],
  ['down', 'Download only'],
  ['up', 'Upload only'],
  ['max', 'Whichever is larger'],
]

export function countName(m: CountMode | undefined): string {
  return t(countNames.find((c) => c[0] === (m || 'both'))?.[1] || 'Upload + download')
}

export interface Limits {
  quota: string
  countMode: CountMode
  resetMode: 'never' | 'month' | 'days'
  resetDay: string
  resetEvery: string
  ipLimit: string
  deviceMode: '' | 'refuse'
  speed: string
  speedUnit: 'mbps' | 'gbps'
  /** Limits per protocol, as rows of the form. */
  nodeQuotas: NodeQuotaRow[]
  nodeMode: '' | 'stop'
  /** How many addresses the user may register (servers that let in registered addresses only). */
  regIPs: string
}

export interface NodeQuotaRow {
  node: number
  amount: string
  unit: 'MB' | 'GB' | 'TB'
  stored?: number // the exact bytes saved, kept while the amount is not changed
}

const units: Record<NodeQuotaRow['unit'], number> = { MB: 1024 ** 2, GB: GB, TB: 1024 * GB }

function rowOf(node: number, b: number): NodeQuotaRow {
  const unit: NodeQuotaRow['unit'] = b >= units.TB && b % units.TB === 0 ? 'TB' : b < GB ? 'MB' : 'GB'
  return { node, amount: String(Math.round((b / units[unit]) * 100) / 100), unit, stored: b }
}

function rowBytes(r: NodeQuotaRow): number {
  const n = Number(r.amount) || 0
  if (r.stored && Math.round((r.stored / units[r.unit]) * 100) / 100 === n) return r.stored
  return Math.round(n * units[r.unit])
}

interface HasLimits {
  quota: number
  count_mode?: CountMode
  reset_day: number
  reset_every?: number
  ip_limit: number
  device_mode?: '' | 'refuse'
  speed_limit?: number
  node_quotas?: Record<string, number> | null
  node_quota_mode?: '' | 'stop'
  reg_ips?: number
}

/** The form's view of stored limits; a new one resets monthly on day 1. */
export function limitsOf(v?: HasLimits): Limits {
  const speed = v?.speed_limit || 0
  const gbps = speed >= 1000 && speed % 1000 === 0
  return {
    // up to two decimals: a quota set elsewhere (0.5 GB) is shown, and saved back, as it is
    quota: v?.quota ? String(Math.round((v.quota / GB) * 100) / 100) : '',
    countMode: v?.count_mode || 'both',
    resetMode: v ? (v.reset_every ? 'days' : v.reset_day ? 'month' : 'never') : 'month',
    resetDay: String(v?.reset_day || 1),
    resetEvery: String(v?.reset_every || 30),
    ipLimit: v?.ip_limit ? String(v.ip_limit) : '',
    deviceMode: v?.device_mode || '',
    speed: speed ? String(gbps ? speed / 1000 : speed) : '',
    speedUnit: gbps ? 'gbps' : 'mbps',
    nodeQuotas: Object.entries(v?.node_quotas || {}).map(([k, b]) => rowOf(Number(k), b)),
    nodeMode: v?.node_quota_mode || '',
    regIPs: String(v?.reg_ips || 3),
  }
}

// quotaBytes is the quota field in bytes; an unchanged field keeps the exact stored value (a quota set
// through the API need not be a round number of GB).
export function quotaBytes(field: string, stored = 0): number {
  const gb = Number(field) || 0
  if (stored && Math.round((stored / GB) * 100) / 100 === gb) return stored
  return Math.round(gb * GB)
}

/** The request fields for the limits. */
export function limitsBody(l: Limits, storedQuota = 0) {
  const speed = Number(l.speed) || 0
  return {
    quota: quotaBytes(l.quota, storedQuota),
    count_mode: l.countMode,
    reset_day: l.resetMode === 'month' ? Math.min(31, Math.max(1, Number(l.resetDay) || 1)) : 0,
    reset_every: l.resetMode === 'days' ? Math.max(1, Number(l.resetEvery) || 1) : 0,
    ip_limit: Number(l.ipLimit) || 0,
    device_mode: l.deviceMode,
    speed_limit: Math.round(l.speedUnit === 'gbps' ? speed * 1000 : speed),
    node_quotas: Object.fromEntries(l.nodeQuotas.filter((r) => r.node && rowBytes(r) > 0).map((r) => [String(r.node), rowBytes(r)])),
    node_quota_mode: l.nodeMode,
    reg_ips: Math.min(30, Math.max(1, Number(l.regIPs) || 3)),
  }
}

/** Quota, what counts, resets, devices, speed and limits per protocol. */
export function LimitFields(props: { v: Limits; set: (v: Limits) => void; startHint?: string; servers?: ServerBrief[] }) {
  const v = props.v
  const up = (p: Partial<Limits>) => props.set({ ...v, ...p })
  const num = (s: string, dec = false) => s.replace(dec ? /[^0-9.]/g : /[^0-9]/g, '')
  return (
    <>
      <div class="inline-fields">
        <Field label={t('Quota per cycle (GB)')} hint={t('Empty = unlimited. Used up, the user is off every server until their data starts over - then back by themselves.')}>
          <input class="input" inputMode="decimal" value={v.quota} placeholder={t('unlimited')} onInput={(e) => up({ quota: num(e.currentTarget.value, true) })} />
        </Field>
        <Field label={t('What counts')} hint={t("Download is what the user's devices receive.")}>
          <select class="input" value={v.countMode} onChange={(e) => up({ countMode: e.currentTarget.value as CountMode })}>
            {countNames.map(([k, label]) => (
              <option value={k}>{t(label)}</option>
            ))}
          </select>
        </Field>
      </div>
      <Field
        label={t('Usage resets')}
        hint={
          v.resetMode === 'days'
            ? t('Every {days}, counted from {start}.', {
                days: tCount(Number(v.resetEvery) || 1, '{n} day', '{n} days'),
                start: props.startHint || t('the start date'),
              })
            : v.resetMode === 'month'
              ? t('On this day each month (the 31st is the last day in shorter months).')
              : t('Usage keeps adding up until you reset it.')
        }
      >
        <div class="row wrap" style="gap:8px">
          <Seg
            value={v.resetMode}
            onChange={(m) => up({ resetMode: m })}
            options={[
              ['never', t('Never')],
              ['month', t('Monthly')],
              ['days', t('Every N days')],
            ]}
          />
          {v.resetMode === 'month' && (
            <input class="input" style="width:84px" inputMode="numeric" value={v.resetDay} aria-label={t('Day of the month')} onInput={(e) => up({ resetDay: num(e.currentTarget.value) })} />
          )}
          {v.resetMode === 'days' && (
            <input class="input" style="width:84px" inputMode="numeric" value={v.resetEvery} aria-label={t('Days')} onInput={(e) => up({ resetEvery: num(e.currentTarget.value) })} />
          )}
        </div>
      </Field>
      <div class="inline-fields">
        <Field label={t('Devices online at once')} hint={t('Counted by IP address, on all servers together. Empty = no limit.')}>
          <input class="input" inputMode="numeric" value={v.ipLimit} placeholder={t('no limit')} onInput={(e) => up({ ipLimit: num(e.currentTarget.value) })} />
        </Field>
        <Field label={t('Speed limit')} hint={t("For the user's devices together, on each server. Empty = no limit.")}>
          <div class="row" style="gap:6px">
            <input class="input" inputMode="decimal" value={v.speed} placeholder={t('no limit')} onInput={(e) => up({ speed: num(e.currentTarget.value, true) })} />
            <select class="input" style="width:auto" value={v.speedUnit} aria-label={t('Unit')} onChange={(e) => up({ speedUnit: e.currentTarget.value as 'mbps' | 'gbps' })}>
              <option value="mbps">Mbps</option>
              <option value="gbps">Gbps</option>
            </select>
          </div>
        </Field>
      </div>
      {Number(v.ipLimit) > 0 && (
        <Field label={t('More devices than that')}>
          <Seg
            value={v.deviceMode}
            onChange={(m) => up({ deviceMode: m })}
            options={[
              ['', t('Only an alert')],
              ['refuse', t('Turn the extra devices away')],
            ]}
          />
        </Field>
      )}
      <details class="adv" open={v.nodeQuotas.length > 0}>
        <summary>{t('More limits')}</summary>
        <Field
          label={t('Addresses the user may register')}
          hint={t("For servers where users must register their address (the server's page › IP allowlist): from their page, or by themselves with the Loon plugin or Surge / Shadowrocket module. 1 to 30; when all are taken, the one seen longest ago makes way.")}
        >
          <input class="input" style="width:84px" inputMode="numeric" value={v.regIPs} onInput={(e) => up({ regIPs: num(e.currentTarget.value) })} />
        </Field>
        {props.servers && <NodeQuotaFields v={v} set={props.set} servers={props.servers} />}
      </details>
    </>
  )
}

/** Limits on single protocols: at most this much through one protocol each cycle. */
function NodeQuotaFields(props: { v: Limits; set: (v: Limits) => void; servers: ServerBrief[] }) {
  const v = props.v
  const rows = v.nodeQuotas
  const protos = props.servers.flatMap((s) => s.nodes.filter((n) => !n.pass_only).map((n) => ({ s, n })))
  const setRows = (r: NodeQuotaRow[]) => props.set({ ...v, nodeQuotas: r })
  const upRow = (i: number, p: Partial<NodeQuotaRow>) => setRows(rows.map((r, k) => (k === i ? { ...r, ...p } : r)))
  const free = protos.find((x) => !rows.some((r) => r.node === x.n.id))
  return (
    <>
      <Field
        label={t('Limits per protocol')}
        hint={
          rows.length
            ? t("At most this much through one protocol each cycle, counted like the quota. The user's own page shows what is left of each.")
            : t('Optional: at most so much through a single protocol each cycle - a costly server, say - besides the quota.')
        }
      >
        <div class="nq-rows">
          {rows.map((r, i) => (
            <div class="nq-row">
              <select class="input" value={r.node} aria-label={t('Protocol')} onChange={(e) => upRow(i, { node: Number(e.currentTarget.value) })}>
                {!protos.some((x) => x.n.id === r.node) && <option value={r.node}>{t('A removed protocol')}</option>}
                {props.servers.map((s) => (
                  <optgroup label={s.name}>
                    {s.nodes
                      .filter((n) => !n.pass_only)
                      .map((n) => (
                        <option value={n.id} disabled={n.id !== r.node && rows.some((o) => o.node === n.id)}>
                          {s.name} · {n.name || n.label}
                        </option>
                      ))}
                  </optgroup>
                ))}
              </select>
              <input class="input nq-amount" inputMode="decimal" value={r.amount} aria-label={t('Limit')} placeholder="20" onInput={(e) => upRow(i, { amount: e.currentTarget.value.replace(/[^0-9.]/g, '') })} />
              <select class="input nq-unit" value={r.unit} aria-label={t('Unit')} onChange={(e) => upRow(i, { unit: e.currentTarget.value as NodeQuotaRow['unit'] })}>
                <option value="MB">MB</option>
                <option value="GB">GB</option>
                <option value="TB">TB</option>
              </select>
              <button type="button" class="btn sm ghost" aria-label={t('Remove this limit')} onClick={() => setRows(rows.filter((_, k) => k !== i))}>
                <Icon name="x" size="sm" />
              </button>
            </div>
          ))}
          <button type="button" class="btn sm" disabled={!free} title={free ? undefined : protos.length ? t('Every protocol has a limit') : t('There are no protocols yet')} onClick={() => free && setRows([...rows, { node: free.n.id, amount: '', unit: 'GB' }])}>
            <Icon name="plus" size="sm" />
            {t('Add a limit')}
          </button>
        </div>
      </Field>
      {rows.length > 0 && (
        <Field label={t('When one is used up')} hint={v.nodeMode === 'stop' ? t('That protocol stops serving the user until their cycle starts over - their other protocols keep working. You get an alert either way.') : t('You get an alert; nothing is stopped.')}>
          <Seg
            value={v.nodeMode}
            onChange={(m) => props.set({ ...v, nodeMode: m })}
            options={[
              ['', t('Only an alert')],
              ['stop', t('Stop that protocol for them')],
            ]}
          />
        </Field>
      )}
    </>
  )
}

/** A short description of a plan or a user's limits. */
export function limitsSummary(v: HasLimits & { duration?: number; duration_unit?: string }): string {
  const parts: string[] = []
  parts.push(v.quota ? `${size(v.quota)}${v.count_mode && v.count_mode !== 'both' ? ' ' + countName(v.count_mode).toLowerCase() : ''}` : t('unlimited'))
  if (v.duration) parts.push(v.duration_unit === 'month' ? tCount(v.duration, '{n} month', '{n} months') : tCount(v.duration, '{n} day', '{n} days'))
  if (v.reset_every) parts.push(t('resets every {n} days', { n: v.reset_every }))
  else if (v.reset_day) parts.push(t('resets monthly on day {day}', { day: v.reset_day }))
  if (v.ip_limit) {
    const devs = tCount(v.ip_limit, '{n} device', '{n} devices')
    parts.push(v.device_mode === 'refuse' ? t('{devices} (enforced)', { devices: devs }) : devs)
  }
  if (v.speed_limit) parts.push(v.speed_limit >= 1000 && v.speed_limit % 1000 === 0 ? `${v.speed_limit / 1000} Gbps` : `${v.speed_limit} Mbps`)
  const nq = Object.keys(v.node_quotas || {}).length
  if (nq) {
    const lims = tCount(nq, '{n} protocol limit', '{n} protocol limits')
    parts.push(v.node_quota_mode === 'stop' ? t('{limits} (enforced)', { limits: lims }) : lims)
  }
  return parts.join(' · ')
}

// ---------------------------------------------------------------- the plans

export function Plans() {
  const list = useAsync(() => get<{ plans: Plan[] }>('/api/plans'))
  const [editing, setEditing] = useState<Plan | 'new' | null>(null)
  const plans = list.data?.plans || []

  const remove = async (pl: Plan) => {
    const ok = await ask({
      title: t('Remove the plan {name}?', { name: pl.name }),
      body: <p style="margin-top:0">{pl.users ? t('Its {users} keep what it gave them.', { users: tCount(pl.users, '{n} user', '{n} users') }) : t('No user is on it.')}</p>,
      confirm: t('Remove plan'),
      danger: true,
    })
    if (ok && (await run(() => del(`/api/plans/${pl.id}`), t('Plan removed')))) void list.reload()
  }

  if (list.error && !list.data) return <ErrorBox error={list.error} retry={list.reload} />
  if (!list.data) return <Loading />
  return (
    <>
      <div class="row" style="justify-content:space-between;margin-bottom:12px">
        <p class="muted" style="margin:0">{t('Presets for new users and renewals: a quota and what counts toward it, how long it lasts, resets, devices, speed and access.')}</p>
        <button class="btn primary" onClick={() => setEditing('new')}>
          <Icon name="plus" size="sm" />
          {t('New plan')}
        </button>
      </div>
      {plans.length === 0 ? (
        <Empty title={t('No plans yet')} action={<button class="btn primary" onClick={() => setEditing('new')}>{t('Add a plan')}</button>}>
          {t('A plan fills in the user form for you - create users with it, or start a new period for a user on it.')}
        </Empty>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('Plan')}</th>
                <th>{t('What users get')}</th>
                <th class="right hide-sm">{t('Price')}</th>
                <th class="right">{t('Users')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {plans.map((pl) => (
                <tr>
                  <td>
                    <span class="cell-main">{pl.name}</span>
                    {pl.note && <div class="cell-sub ellipsis" style="max-width:240px">{pl.note}</div>}
                  </td>
                  <td class="muted">
                    {limitsSummary(pl)}
                    {pl.scope?.none && <div class="crit-ink">{t('its servers were removed - it gives no access')}</div>}
                  </td>
                  <td class="right hide-sm nowrap">{pl.price ? `${pl.price} ${pl.currency}` : <span class="faint">—</span>}</td>
                  <td class="right num">{pl.users}</td>
                  <td class="right nowrap">
                    <button class="btn sm" onClick={() => setEditing(pl)}>
                      <Icon name="edit" size="sm" />
                      {t('Edit')}
                    </button>{' '}
                    <button class="btn sm ghost" aria-label={t('Remove {name}', { name: pl.name })} onClick={() => remove(pl)}>
                      <Icon name="trash" size="sm" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && (
        <PlanForm
          plan={editing === 'new' ? undefined : editing}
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

function PlanForm(props: { plan?: Plan; onClose: () => void; onSaved: () => void }) {
  const v = props.plan
  const [name, setName] = useState(v?.name || '')
  const [note, setNote] = useState(v?.note || '')
  const [limits, setLimits] = useState<Limits>(limitsOf(v))
  const [duration, setDuration] = useState(v?.duration ? String(v.duration) : '')
  const [unit, setUnit] = useState<'day' | 'month'>(v?.duration_unit || 'month')
  const [price, setPrice] = useState(v?.price ? String(v.price) : '')
  const [currency, setCurrency] = useState(v?.currency || 'USD')
  const [scope, setScope] = useState<ScopeState>(scopeState(v?.scope))
  const [servers, setServers] = useState<ServerBrief[]>([])
  const [updateUsers, setUpdateUsers] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  useEffect(() => {
    cachedGet<ServerBrief[]>(SERVERS_BRIEF, 30_000)
      .then(setServers)
      .catch(() => setServers([]))
  }, [])

  const save = async (e: Event) => {
    e.preventDefault()
    if (!scope.all && scope.servers.length === 0 && scope.protocols.length === 0) {
      setErr(t('Pick at least one server or protocol, or choose “Everything”.'))
      return
    }
    if (v && updateUsers && v.users > 0) {
      const ok = await ask({
        title: t('Change {users} too?', { users: tCount(v.users, '{n} user', '{n} users') }),
        body: <p style="margin-top:0">{t('Users on {name} take its quota, counting, reset, limits and access now. Their own start and end dates and their usage so far stay. Devices lose servers the plan leaves out.', { name: v.name })}</p>,
        confirm: t('Save and change them'),
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      const body = {
        name: name.trim(),
        note,
        ...limitsBody(limits, v?.quota),
        duration: Number(duration) || 0,
        duration_unit: unit,
        price: Number(price) || 0,
        currency: currency.trim(),
        ...scopeBody(scope, servers),
        update_users: !!v && updateUsers,
      }
      if (v) await patch(`/api/plans/${v.id}`, body)
      else await post('/api/plans', body)
      toast(v ? t('Plan saved') : t('Plan added'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={v ? t('Edit {name}', { name: v.name }) : t('New plan')}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="plan-form" disabled={busy || !name.trim()}>
            {busy ? <span class="spin" /> : v ? t('Save') : t('Add plan')}
          </button>
        </>
      }
    >
      <form id="plan-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <div class="inline-fields">
          <Field label={t('Name')} hint={t('e.g. Monthly 100 GB')}>
            <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} required autoFocus />
          </Field>
          <Field label={t('Lasts')} hint={t("From the user's start date. Empty = no end date.")}>
            <div class="row" style="gap:6px">
              <input class="input" inputMode="numeric" value={duration} placeholder={t('no end')} onInput={(e) => setDuration(e.currentTarget.value.replace(/[^0-9]/g, ''))} />
              <select class="input" style="width:auto" value={unit} aria-label={t('Unit')} onChange={(e) => setUnit(e.currentTarget.value as 'day' | 'month')}>
                <option value="month">{t('months')}</option>
                <option value="day">{t('days')}</option>
              </select>
            </div>
          </Field>
        </div>
        <LimitFields v={limits} set={setLimits} startHint={t("each user's start date")} servers={servers} />
        <ScopePicker servers={servers} value={scope} onChange={setScope} label={t('Access')} />
        <div class="inline-fields">
          <Field label={t('Price (for your records)')}>
            <input class="input" inputMode="decimal" value={price} placeholder="—" onInput={(e) => setPrice(e.currentTarget.value.replace(/[^0-9.]/g, ''))} />
          </Field>
          <Field label={t('Currency')}>
            <input class="input" value={currency} maxLength={8} onInput={(e) => setCurrency(e.currentTarget.value.toUpperCase())} />
          </Field>
        </div>
        <Field label={t('Note')}>
          <textarea class="input" value={note} maxLength={2000} onInput={(e) => setNote(e.currentTarget.value)} />
        </Field>
        {v && v.users > 0 && (
          <Check
            checked={updateUsers}
            onChange={setUpdateUsers}
            label={t('Change its {users} too', { users: tCount(v.users, '{n} user', '{n} users') })}
            hint={t('Otherwise the change is for users who get the plan from now on; users on it keep what they have.')}
          />
        )}
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- a new period on a plan

/** Starts a new period for a user, or several, on a plan. */
export function ApplyPlan(props: { users: User[]; onClose: () => void; onSaved: () => void }) {
  const one = props.users.length === 1 ? props.users[0] : null
  const who = one ? one.name : tCount(props.users.length, '{n} user', '{n} users')
  const list = useAsync(() => get<{ plans: Plan[] }>('/api/plans'))
  const plans = list.data?.plans || []
  const [planId, setPlanId] = useState(one?.plan_id || 0)
  const [start, setStart] = useState(today())
  const [resetUsage, setResetUsage] = useState(true)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const pl = plans.find((x) => x.id === planId) || plans[0]

  const save = async (e: Event) => {
    e.preventDefault()
    if (!pl) return
    setBusy(true)
    setErr('')
    try {
      const [y, m, d] = start.split('-').map(Number)
      const startsAt = start === today() ? undefined : Math.floor(new Date(y, m - 1, d).getTime() / 1000)
      const failed = await inTurn(props.users, (u) => post(`/api/users/${u.id}/plan`, { plan_id: pl.id, starts_at: startsAt, reset_usage: resetUsage }))
      if (one && failed.length) throw failed[0].error
      toast(failed.length ? failedText(failed) : one ? t('{user} is on {plan}', { user: who, plan: pl.name }) : t('{users}: on {plan}', { users: who, plan: pl.name }))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={t('New period for {name}', { name: who })}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="apply-plan" disabled={busy || !pl}>
            {busy ? <span class="spin" /> : t('Start the period')}
          </button>
        </>
      }
    >
      <form id="apply-plan" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        {list.data && plans.length === 0 ? (
          <p class="muted">{t('There are no plans yet - add one under Users › Plans.')}</p>
        ) : (
          <>
            <Field label={t('Plan')}>
              <select class="input" value={pl?.id || 0} onChange={(e) => setPlanId(Number(e.currentTarget.value))}>
                {plans.map((x) => (
                  <option value={x.id}>{x.name}</option>
                ))}
              </select>
            </Field>
            {pl && <p class="muted" style="margin-top:-4px">{limitsSummary(pl)}</p>}
            <Field
              label={t('Starts')}
              hint={
                pl?.duration
                  ? t('It ends {duration} later.', {
                      duration: pl.duration_unit === 'month' ? tCount(pl.duration, '{n} month', '{n} months') : tCount(pl.duration, '{n} day', '{n} days'),
                    })
                  : t('The plan has no end date.')
              }
            >
              <input class="input" type="date" value={start} onInput={(e) => setStart(e.currentTarget.value)} required />
            </Field>
            <Check checked={resetUsage} onChange={setResetUsage} label={t('Start with usage at zero')} hint={t('Off keeps what this cycle counted so far.')} />
            <p class="faint" style="margin-bottom:0">
              {one
                ? t("The plan's quota, counting, reset, limits and access replace {name}'s. Devices lose servers the plan leaves out.", { name: one.name })
                : t("The plan's quota, counting, reset, limits and access replace theirs. Devices lose servers the plan leaves out.")}
            </p>
          </>
        )}
      </form>
    </Modal>
  )
}
