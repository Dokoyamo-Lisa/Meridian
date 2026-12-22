// Users' limits side by side: devices, speed, data, end date, blocked sites and access, changed where they
// stand - for one user, or for everyone ticked. What is left alone in a window stays as each user has it.

import { useMemo, useState } from 'preact/hooks'
import { CountMode, Plan, SERVERS_BRIEF, ServerBrief, User, date, patch, post, size } from '../api'
import { endOfDay, toDateInput, today } from '../days.ts'
import { t, tCount } from '../i18n.ts'
import { failedText, inTurn } from '../many.ts'
import { Check, ErrorBox, Field, Search, Seg, Skeleton, ask, toast, useResource } from '../ui'
import { AddCategory } from './BlockPage'
import { Column, EditGrid, EditModal, shared } from './EditGrid'
import { ApplyPlan, countNames, quotaBytes } from './Plans'
import { ScopePicker, ScopeState, scopeBody, scopeState } from './ScopePicker'

type Key = 'devices' | 'speed' | 'data' | 'ends' | 'sites' | 'access'
interface Done {
  changed: number
  failed: { id: number; name: string; error: string }[]
}

const DAY = 86400
const nowSec = () => Math.floor(Date.now() / 1000)
const speedText = (mbps: number) => (mbps >= 1000 && mbps % 1000 === 0 ? `${mbps / 1000} Gbps` : `${mbps} Mbps`)
const usersText = (n: number) => tCount(n, '{n} user', '{n} users')
const resetText = (u: User) =>
  u.reset_every ? t('resets every {n} days', { n: u.reset_every }) : u.reset_day ? t('resets monthly on day {day}', { day: u.reset_day }) : ''

const filters: Record<string, (u: User) => boolean> = {
  devices: (u) => !u.ip_limit,
  data: (u) => !u.quota,
  ending: (u) => u.expires_at > 0 && u.expires_at < nowSec() + 14 * DAY,
  sites: (u) => !!u.site_block?.sites.length,
  paused: (u) => u.paused,
}

export function Limits() {
  const list = useResource<User[]>('/api/users')
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
  const plans = useResource<{ plans: Plan[] }>('/api/plans')
  const [q, setQ] = useState('')
  const [only, setOnly] = useState('')
  const [picked, setPicked] = useState<Set<number>>(new Set())
  const [edit, setEdit] = useState<{ key: Key | 'plan'; users: User[] } | null>(null)
  const rows = useMemo(() => {
    const words = q.trim().toLowerCase()
    const plan = only.startsWith('plan:') ? Number(only.slice(5)) : 0
    return (list.data || []).filter(
      (u) => (!only || (plan ? u.plan_id === plan : filters[only]?.(u))) && (!words || [u.name, u.note, u.username].some((x) => (x || '').toLowerCase().includes(words))),
    )
  }, [list.data, q, only])
  const srv = servers.data || []
  const accessText = (u: User) => {
    const s = scopeState(u.scope)
    if (u.scope?.none) return t('Nothing')
    if (s.all) return null
    return [s.servers.length && tCount(s.servers.length, '{n} server', '{n} servers'), s.protocols.length && tCount(s.protocols.length, '{n} protocol', '{n} protocols')].filter(Boolean).join(', ')
  }
  const columns: Column<User, Key>[] = [
    {
      key: 'devices',
      label: t('Devices'),
      value: (u) => (u.ip_limit ? String(u.ip_limit) : null),
      sub: (u) => (u.ip_limit ? (u.device_mode === 'refuse' ? t('extra ones refused') : t('alert only')) : ''),
      warn: (u) => u.ip_limit > 0 && u.online_ips > u.ip_limit,
    },
    { key: 'speed', label: t('Speed'), value: (u) => (u.speed_limit ? speedText(u.speed_limit) : null) },
    { key: 'data', label: t('Data'), value: (u) => (u.quota ? size(u.quota) : null), sub: resetText, warn: (u) => u.status === 'out_of_data' },
    { key: 'ends', label: t('Ends'), value: (u) => (u.expires_at ? date(u.expires_at) : null), warn: (u) => u.expires_at > 0 && u.expires_at < nowSec() },
    {
      key: 'sites',
      label: t('Blocked sites'),
      value: (u) => (u.site_block?.sites.length ? tCount(u.site_block.sites.length, '{n} site', '{n} sites') : null),
      sub: (u) => u.site_block?.sites.slice(0, 2).join(', '),
    },
    { key: 'access', label: t('Access'), value: (u) => accessText(u) ?? t('All') },
  ]
  const refresh = () => {
    setEdit(null)
    void list.reload()
  }
  const act = async (users: User[], action: 'pause' | 'resume' | 'reset-usage') => {
    const names = users.map((u) => u.name).join(', ')
    const o = {
      pause: { title: t('Pause {users}?', { users: usersText(users.length) }), body: t('Every device of theirs is disconnected now, until you resume them.'), confirm: t('Pause') },
      resume: { title: t('Resume {users}?', { users: usersText(users.length) }), body: t('Their devices can connect again.'), confirm: t('Resume') },
      'reset-usage': { title: t('Reset the usage of {users}?', { users: usersText(users.length) }), body: t('This cycle starts again at zero. Anyone out of data can connect again at once.'), confirm: t('Reset usage') },
    }[action]
    const ok = await ask({
      title: o.title,
      body: (
        <>
          <p style="margin-top:0">{o.body}</p>
          <p class="muted lm-names">{names}</p>
        </>
      ),
      confirm: o.confirm,
      danger: action === 'pause',
    })
    if (!ok) return
    const failed = await inTurn(users, (u) => post(`/api/users/${u.id}/${action}`))
    toast(failed.length ? failedText(failed) : t('Saved'))
    void list.reload()
  }
  if (!list.data) return list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Skeleton lines={6} />
  const E = edit && edit.key !== 'plan' ? editors[edit.key] : null
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <Search value={q} onInput={setQ} placeholder={t('Find a user')} />
        <select class="input" style="width:auto" value={only} onChange={(e) => setOnly(e.currentTarget.value)} aria-label={t('Show')}>
          <option value="">{t('Every user')}</option>
          <option value="ending">{t('Ended, or ending within 14 days')}</option>
          <option value="devices">{t('Without a device limit')}</option>
          <option value="data">{t('Without a data limit')}</option>
          <option value="sites">{t('With blocked sites')}</option>
          <option value="paused">{t('Paused')}</option>
          {(plans.data?.plans || []).map((p) => (
            <option value={`plan:${p.id}`}>{t('Plan: {name}', { name: p.name })}</option>
          ))}
        </select>
      </div>
      <EditGrid<User, Key>
        rows={rows}
        columns={columns}
        head={t('User')}
        href={(u) => `/users/${u.id}`}
        note={(u) => (u.paused ? t('Paused') : u.status === 'out_of_data' ? t('Out of data') : u.note)}
        picked={picked}
        onPick={setPicked}
        onEdit={(key, users) => setEdit({ key, users })}
        deps={[q, only]}
        actions={(users) => (
          <>
            <button class="btn sm" onClick={() => setEdit({ key: 'plan', users })}>
              {t('Plan…')}
            </button>
            {users.some((u) => u.paused) && (
              <button class="btn sm" onClick={() => void act(users.filter((u) => u.paused), 'resume')}>
                {t('Resume')}
              </button>
            )}
            {users.some((u) => !u.paused) && (
              <button class="btn sm" onClick={() => void act(users.filter((u) => !u.paused), 'pause')}>
                {t('Pause')}
              </button>
            )}
            <button class="btn sm" onClick={() => void act(users, 'reset-usage')}>
              {t('Reset usage')}
            </button>
          </>
        )}
      />
      {edit?.key === 'plan' && <ApplyPlan users={edit.users} onClose={() => setEdit(null)} onSaved={refresh} />}
      {edit && E && <E users={edit.users} servers={srv} onClose={() => setEdit(null)} onSaved={refresh} />}
    </>
  )
}

interface EditProps {
  users: User[]
  servers: ServerBrief[]
  onClose: () => void
  onSaved: () => void
}

/** Sends one change for the users, and says who was left out. */
async function saveFor(p: EditProps, body: Record<string, unknown>) {
  const r = await patch<Done>('/api/users/limits', { ids: p.users.map((u) => u.id), ...body })
  if (!r.changed && r.failed.length) throw new Error(r.failed[0].error)
  toast(r.failed.length ? t('Not changed: {list}', { list: r.failed.map((f) => `${f.name} (${f.error})`).join(', ') }) : t('Saved'))
  p.onSaved()
}

const digits = (s: string, dec = false) => s.replace(dec ? /[^0-9.]/g : /[^0-9]/g, '')
// what a field shows where the users differ
const differs = (many: boolean) => (many ? t('they differ - leave empty to keep') : '')

function Warn(props: { users: User[]; text: string }) {
  if (!props.users.length) return null
  return (
    <div class="callout warn">
      <div>
        {props.text} <span class="muted">{props.users.map((u) => u.name).join(', ')}</span>
      </div>
    </div>
  )
}

function DevicesEdit(p: EditProps) {
  const limit = shared(p.users, (u) => u.ip_limit)
  const mode = shared(p.users, (u) => u.device_mode)
  const [n, setN] = useState(limit ? String(limit) : '')
  const [m, setM] = useState<string>(mode ?? 'keep')
  const [none, setNone] = useState(limit === 0)
  const want = none ? 0 : n ? Number(n) : undefined
  const body: Record<string, unknown> = {}
  if (want !== undefined && want !== limit) body.ip_limit = want
  if (!none && m !== 'keep' && m !== mode) body.device_mode = m || 'alert'
  const over = m === 'refuse' && want ? p.users.filter((u) => u.online_ips > want) : []
  return (
    <EditModal what={t('Devices')} rows={p.users} many={usersText(p.users.length)} ready={Object.keys(body).length > 0} save={() => saveFor(p, body)} onClose={p.onClose}>
      <Check checked={none} onChange={setNone} label={t('No limit')} />
      {!none && (
        <>
          <Field label={t('Devices online at once')}>
            <input class="input" inputMode="numeric" value={n} placeholder={differs(limit === undefined)} onInput={(e) => setN(digits(e.currentTarget.value))} />
          </Field>
          <Field label={t('Beyond the limit')}>
            <Seg
              value={m}
              onChange={setM}
              options={[...(mode === undefined ? [['keep', t('As each has it')] as [string, string]] : []), ['', t('Alert only')], ['refuse', t('Refuse extra devices')]]}
            />
          </Field>
        </>
      )}
      <Warn users={over} text={t('Over it now, so some of their devices are turned away:')} />
    </EditModal>
  )
}

function SpeedEdit(p: EditProps) {
  const cur = shared(p.users, (u) => u.speed_limit)
  const big = !!cur && cur >= 1000 && cur % 1000 === 0
  const [n, setN] = useState(cur ? String(big ? cur / 1000 : cur) : '')
  const [unit, setUnit] = useState<'mbps' | 'gbps'>(big ? 'gbps' : 'mbps')
  const [none, setNone] = useState(cur === 0)
  const want = none ? 0 : Number(n) ? Math.round(Number(n) * (unit === 'gbps' ? 1000 : 1)) : undefined
  return (
    <EditModal what={t('Speed')} rows={p.users} many={usersText(p.users.length)} ready={want !== undefined && want !== cur} save={() => saveFor(p, { speed_limit: want })} onClose={p.onClose}>
      <Check checked={none} onChange={setNone} label={t('No limit')} />
      {!none && (
        <Field label={t('At most')} hint={t("Each user's devices together, on each server.")}>
          <div class="row" style="gap:8px">
            <input class="input" inputMode="decimal" value={n} placeholder={differs(cur === undefined)} onInput={(e) => setN(digits(e.currentTarget.value, true))} />
            <Seg value={unit} onChange={setUnit} options={[['mbps', 'Mbps'], ['gbps', 'Gbps']]} />
          </div>
        </Field>
      )}
    </EditModal>
  )
}

function DataEdit(p: EditProps) {
  const quota = shared(p.users, (u) => u.quota)
  const count = shared(p.users, (u) => u.count_mode || 'both')
  const resetOf = (u: User) => (u.reset_every ? `d${u.reset_every}` : u.reset_day ? `m${u.reset_day}` : 'never')
  const reset = shared(p.users, resetOf)
  const gb = 1024 ** 3
  const [none, setNone] = useState(quota === 0)
  const [n, setN] = useState(quota ? String(Math.round((quota / gb) * 100) / 100) : '')
  const [c, setC] = useState<string>(count ?? 'keep')
  const [how, setHow] = useState<string>(reset === undefined ? 'keep' : reset === 'never' ? 'never' : reset[0])
  const [day, setDay] = useState(reset?.[0] === 'm' ? reset.slice(1) : '1')
  const [every, setEvery] = useState(reset?.[0] === 'd' ? reset.slice(1) : '30')
  const want = none ? 0 : Number(n) ? quotaBytes(n, quota) : undefined
  const body: Record<string, unknown> = {}
  if (want !== undefined && want !== quota) body.quota = want
  if (c !== 'keep' && c !== count) body.count_mode = c
  const wantReset = how === 'm' ? `m${Math.min(31, Math.max(1, Number(day) || 1))}` : how === 'd' ? `d${Math.max(1, Number(every) || 1)}` : how
  if (wantReset !== 'keep' && wantReset !== reset) {
    body.reset_day = how === 'm' ? Number(wantReset.slice(1)) : 0
    body.reset_every = how === 'd' ? Number(wantReset.slice(1)) : 0
  }
  const out = want ? p.users.filter((u) => !u.paused && u.status !== 'out_of_data' && u.used >= want) : []
  return (
    <EditModal what={t('Data')} rows={p.users} many={usersText(p.users.length)} ready={Object.keys(body).length > 0} save={() => saveFor(p, body)} onClose={p.onClose}>
      <Check checked={none} onChange={setNone} label={t('Unlimited')} />
      {!none && (
        <Field label={t('Quota per cycle (GB)')}>
          <input class="input" inputMode="decimal" value={n} placeholder={differs(quota === undefined)} onInput={(e) => setN(digits(e.currentTarget.value, true))} />
        </Field>
      )}
      <Field label={t('What counts')}>
        <select class="input" value={c} onChange={(e) => setC(e.currentTarget.value as CountMode)}>
          {count === undefined && <option value="keep">{t('As each has it')}</option>}
          {countNames.map(([k, label]) => (
            <option value={k}>{t(label)}</option>
          ))}
        </select>
      </Field>
      <Field label={t('Usage resets')}>
        <div class="row wrap" style="gap:8px">
          <Seg
            value={how}
            onChange={setHow}
            options={[...(reset === undefined ? [['keep', t('As each has it')] as [string, string]] : []), ['never', t('Never')], ['m', t('Monthly')], ['d', t('Every N days')]]}
          />
          {how === 'm' && <input class="input" style="width:90px" inputMode="numeric" aria-label={t('Day of the month')} value={day} onInput={(e) => setDay(digits(e.currentTarget.value))} />}
          {how === 'd' && <input class="input" style="width:90px" inputMode="numeric" aria-label={t('Days')} value={every} onInput={(e) => setEvery(digits(e.currentTarget.value))} />}
        </div>
      </Field>
      <Warn users={out} text={t('They have used this much already, so no server serves them until their data starts over:')} />
    </EditModal>
  )
}

function EndsEdit(p: EditProps) {
  const cur = shared(p.users, (u) => toDateInput(u.expires_at))
  const dated = p.users.filter((u) => u.expires_at > 0)
  const [how, setHow] = useState<'extend' | 'date' | 'none'>(dated.length ? 'extend' : 'date')
  const [days, setDays] = useState('30')
  const [on, setOn] = useState(cur || '')
  const n = Number(days)
  const ready = how === 'extend' ? n >= 1 && n <= 3650 && dated.length > 0 : how === 'date' ? !!on && on !== cur : cur !== ''
  const body = how === 'extend' ? { extend_days: n } : { expires_at: how === 'date' ? endOfDay(on) : 0 }
  const without = p.users.filter((u) => !u.expires_at)
  return (
    <EditModal what={t('Ends')} rows={p.users} many={usersText(p.users.length)} ready={ready} save={() => saveFor(p, body)} onClose={p.onClose}>
      <Field label={t('End date')} hint={t('An end date only raises an alert. Nobody is disconnected by it.')}>
        <Seg
          value={how}
          onChange={setHow}
          options={[
            ['extend', t('Extend')],
            ['date', t('On a date')],
            ['none', t('Never')],
          ]}
        />
      </Field>
      {how === 'extend' && (
        <Field label={t('Days to add')} hint={t("Added to each user's own end date, or to today when it has passed.")}>
          <div class="row wrap" style="gap:8px">
            <input class="input" style="width:100px" inputMode="numeric" value={days} onInput={(e) => setDays(digits(e.currentTarget.value))} />
            {['7', '30', '90', '365'].map((d) => (
              <button type="button" class={'btn sm' + (days === d ? ' primary' : '')} onClick={() => setDays(d)}>
                {d}
              </button>
            ))}
          </div>
        </Field>
      )}
      {how === 'date' && (
        <Field label={t('Last day')}>
          <input class="input" type="date" min={today()} value={on} onInput={(e) => setOn(e.currentTarget.value)} />
        </Field>
      )}
      {how === 'extend' && <Warn users={without} text={t('No end date to extend, so nothing changes for:')} />}
    </EditModal>
  )
}

const sitesOf = (text: string) => text.split(/[\s,]+/).filter(Boolean)

function SitesEdit(p: EditProps) {
  const one = p.users.length === 1 ? p.users[0] : null
  const had = one?.site_block?.sites || []
  const [how, setHow] = useState<'add' | 'remove' | 'replace'>(one ? 'replace' : 'add')
  const [text, setText] = useState(had.join('\n'))
  const [everywhere, setEverywhere] = useState(false)
  const sites = sitesOf(text)
  const ready = how === 'replace' ? !one || sites.join() !== had.join() || everywhere : sites.length > 0
  const solo = p.servers.some((s) => s.nodes.some((n) => n.kind === 'mieru' || n.kind === 'anytls'))
  return (
    <EditModal
      what={t('Blocked sites')}
      rows={p.users}
      many={usersText(p.users.length)}
      ready={ready}
      save={() => saveFor(p, { sites: { mode: how, sites, everywhere } })}
      onClose={p.onClose}
      wide
    >
      {!one && (
        <Field label={t('Their lists')}>
          <Seg
            value={how}
            onChange={setHow}
            options={[
              ['add', t('Add these')],
              ['remove', t('Remove these')],
              ['replace', t('Replace with these')],
            ]}
          />
        </Field>
      )}
      <Field label={t('Sites')} hint={t('One per line, such as anthropic.com. Its subdomains are included.')}>
        <textarea class="input mono" rows={6} value={text} placeholder={'anthropic.com\ngoogle.com'} spellcheck={false} onInput={(e) => setText(e.currentTarget.value)} />
      </Field>
      <AddCategory text={text} onChange={setText} />
      {how !== 'remove' && (
        <Check
          checked={everywhere}
          onChange={setEverywhere}
          label={t('Block on every protocol that can')}
          hint={t('Off: whoever has a list keeps the protocols chosen for it, and whoever has none gets every protocol that can.')}
        />
      )}
      <p class="faint" style="margin-bottom:0">
        {t('Hysteria2, Snell and WireGuard cannot block sites for single users.')}
        {solo && ' ' + t('mieru and AnyTLS take it when you click Restart now on their server.')}
      </p>
    </EditModal>
  )
}

function AccessEdit(p: EditProps) {
  const same = shared(p.users, (u) => JSON.stringify(u.scope || {})) !== undefined
  const [scope, setScope] = useState<ScopeState>(same ? scopeState(p.users[0].scope) : { all: false, servers: [], protocols: [] })
  const [touched, setTouched] = useState(false)
  const some = scope.all || scope.servers.length + scope.protocols.length > 0
  return (
    <EditModal what={t('Access')} rows={p.users} many={usersText(p.users.length)} ready={touched && some} save={() => saveFor(p, scopeBody(scope, p.servers))} onClose={p.onClose} wide>
      {!same && <p class="muted">{t('Their access differs. What you choose here replaces it for all of them.')}</p>}
      <ScopePicker
        servers={p.servers}
        value={scope}
        onChange={(v) => {
          setTouched(true)
          setScope(v)
        }}
      />
      {touched && !scope.all && (
        <div class="callout warn">
          <div>{t('Devices connected through anything you leave out are disconnected, and it leaves their links at the next refresh.')}</div>
        </div>
      )}
    </EditModal>
  )
}

const editors: Record<Key, (p: EditProps) => any> = { devices: DevicesEdit, speed: SpeedEdit, data: DataEdit, ends: EndsEdit, sites: SitesEdit, access: AccessEdit }
