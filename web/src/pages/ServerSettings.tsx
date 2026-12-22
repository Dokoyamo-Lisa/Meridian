// The servers' settings side by side - traffic allowance, renewal, country rule and status page - changed
// where they stand, for one server or for everyone ticked. Nothing here restarts or disconnects anything,
// except a country rule for whoever it shuts out.

import { useMemo, useState } from 'preact/hooks'
import { SERVERS_BRIEF, Server, date, patch, size, until } from '../api'
import { forget } from '../cache'
import { startOfDay } from '../days.ts'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { failedText, inTurn } from '../many.ts'
import { nextRenewal } from '../renewal.ts'
import { doneCount, STEPS } from '../tuning.ts'
import { Check, ErrorBox, Field, SECONDARY, Search, Seg, Skeleton, toast, usePoll, useResource } from '../ui'
import { countryName } from './Access'
import { portsState } from './AccessControl'
import { CountryRuleEdit } from './CountryRule'
import { Column, EditGrid, EditModal, shared } from './EditGrid'
import { ShellDialog } from './Shell'
import { TuneDialog } from './Tune'

type Key = 'setup' | 'ports' | 'traffic' | 'renewal' | 'country' | 'status'

const serversText = (n: number) => tCount(n, '{n} server', '{n} servers')
const modes = (): [string, string][] => [
  ['both', t('in + out')],
  ['up', t('out only')],
  ['down', t('in only')],
  ['max', t('the larger direction')],
]
const cycles = (): [string, string][] => [
  ['month', t('month')],
  ['quarter', t('quarter')],
  ['half', t('half-year')],
  ['year', t('year')],
]
const wordOf = (list: [string, string][], k: string) => list.find((x) => x[0] === k)?.[1] || k

export function ServerSettings() {
  const list = useResource<Server[]>('/api/servers')
  usePoll(() => void list.reload(), SECONDARY)
  const [q, setQ] = useState('')
  const [picked, setPicked] = useState<Set<number>>(new Set())
  const [edit, setEdit] = useState<{ key: Key; servers: Server[]; pick?: boolean } | null>(null)
  const rows = useMemo(() => {
    const words = q.trim().toLowerCase()
    return (list.data || []).filter((s) => !words || [s.name, s.note, countryName(s.country || '')].some((x) => (x || '').toLowerCase().includes(words)))
  }, [list.data, q])
  const columns: Column<Server, Key>[] = [
    {
      key: 'setup',
      label: t('One-click setup'),
      value: (s) => (s.guest ? null : t('{n} of {all} done', { n: doneCount(s), all: STEPS.length })),
      sub: (s) => (s.ssh_move ? t('SSH on two ports') : ''),
      warn: (s) => !!s.ssh_move && s.ssh_move.state !== 'checking',
    },
    {
      key: 'ports',
      label: t('Own ports (SSH)'),
      value: (s) => (s.guest ? null : portsState(s)),
      sub: (s) => (s.access?.shell === 'trial' && s.allowlist?.shell_until ? t('ends {time}', { time: until(s.allowlist.shell_until) }) : ''),
      warn: (s) => s.access?.shell === 'trial',
    },
    {
      key: 'traffic',
      label: t('Traffic allowance'),
      value: (s) => (s.bw_limit ? size(s.bw_limit) : null),
      sub: (s) => (s.bw_limit ? `${wordOf(modes(), s.bw_mode || 'both')} · ${t('day {day}', { day: s.bw_reset_day || 1 })}` : ''),
      warn: (s) => s.bw_limit > 0 && s.bw_used >= s.bw_limit,
    },
    {
      key: 'renewal',
      label: t('Renewal'),
      value: (s) => (s.expires_on ? date(startOfDay(s.expires_on)) : null),
      sub: (s) => (s.price ? `${s.price} ${s.currency} / ${wordOf(cycles(), s.billing_cycle || 'month')}` : ''),
      warn: (s) => !!s.expires_on && startOfDay(s.expires_on) * 1000 < Date.now() + 7 * 86400_000,
    },
    {
      key: 'country',
      label: t('Country rule'),
      value: (s) =>
        s.country_mode === '' ? t('The rule for all') : s.country_mode === 'off' ? t('No rule') : s.country_mode === 'block' ? t('Blocks {n}', { n: s.countries.length }) : t('Allows only {n}', { n: s.countries.length }),
      sub: (s) => (s.country_mode === 'block' || s.country_mode === 'allow' ? s.countries.slice(0, 3).map((c) => countryName(c)).join(', ') : ''),
    },
    { key: 'status', label: t('Status page'), value: (s) => (s.status_hidden ? t('Hidden') : t('Listed')) },
  ]
  const refresh = () => {
    setEdit(null)
    forget(SERVERS_BRIEF)
    void list.reload()
  }
  if (!list.data) return list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Skeleton lines={6} />
  const p = edit && { servers: edit.servers, onClose: () => setEdit(null), onSaved: refresh }
  return (
    <>
      <div class="row wrap" style="gap:8px;margin-bottom:12px">
        <Search value={q} onInput={setQ} placeholder={t('Find a server')} />
        <span class="grow" />
        <a class="btn sm ghost" href="/security">
          {t('Protection is on the Security page')}
        </a>
        <button class="btn sm" disabled={!list.data.some((s) => !s.guest)} onClick={() => setEdit({ key: 'setup', servers: list.data!, pick: true })}>
          <Icon name="zap" size="sm" />
          {t('One-click setup')}
        </button>
      </div>
      <EditGrid<Server, Key>
        rows={rows}
        columns={columns}
        head={t('Server')}
        href={(s) => `/servers/${s.id}`}
        note={(s) => countryName(s.country || '')}
        picked={picked}
        onPick={setPicked}
        onEdit={(key, servers) => {
          const own = servers.filter((s) => !s.guest)
          if (key !== 'setup' && key !== 'ports') setEdit({ key, servers })
          else if (own.length) setEdit({ key, servers: own })
          else toast(t('Its owner decides about that'))
        }}
        deps={[q]}
      />
      {p && edit!.key === 'setup' && <TuneDialog servers={p.servers} pick={edit!.pick} onClose={refresh} />}
      {p && edit!.key === 'ports' && <ShellDialog servers={p.servers} all={list.data} onClose={p.onClose} onChanged={refresh} />}
      {p && edit!.key === 'traffic' && <TrafficEdit {...p} />}
      {p && edit!.key === 'renewal' && <RenewalEdit {...p} />}
      {p && edit!.key === 'country' && <CountryRuleEdit {...p} />}
      {p && edit!.key === 'status' && <StatusEdit {...p} />}
    </>
  )
}

interface EditProps {
  servers: Server[]
  onClose: () => void
  onSaved: () => void
}

async function saveFor(p: EditProps, body: (s: Server) => Record<string, unknown>) {
  const failed = await inTurn(p.servers, (s) => patch(`/api/servers/${s.id}`, body(s)))
  if (failed.length === p.servers.length) throw failed[0].error
  toast(failed.length ? failedText(failed) : t('Saved'))
  p.onSaved()
}

const digits = (s: string) => s.replace(/[^0-9.]/g, '')

function TrafficEdit(p: EditProps) {
  const gb = 1024 ** 3
  const limit = shared(p.servers, (s) => s.bw_limit)
  const mode = shared(p.servers, (s) => s.bw_mode || 'both')
  const day = shared(p.servers, (s) => s.bw_reset_day || 1)
  const [none, setNone] = useState(limit === 0)
  const [n, setN] = useState(limit ? String(Math.round((limit / gb) * 100) / 100) : '')
  const [m, setM] = useState(mode ?? 'keep')
  const [d, setD] = useState(day ? String(day) : '')
  const body: Record<string, unknown> = {}
  const shown = limit ? Math.round((limit / gb) * 100) / 100 : 0
  if (none ? limit !== 0 : Number(n) > 0 && Number(n) !== shown) body.bw_limit = none ? 0 : Math.round(Number(n) * gb)
  if (m !== 'keep' && m !== mode) body.bw_mode = m
  if (Number(d) && Number(d) !== day) body.bw_reset_day = Math.min(31, Number(d))
  return (
    <EditModal what={t('Traffic allowance')} rows={p.servers} many={serversText(p.servers.length)} ready={Object.keys(body).length > 0} save={() => saveFor(p, () => body)} onClose={p.onClose}>
      <p class="muted" style="margin-top:0">{t('For alerts only: the server keeps running when it is used up.')}</p>
      <Check checked={none} onChange={setNone} label={t('Unlimited')} />
      {!none && (
        <Field label={t('GB per month')}>
          <input class="input" inputMode="decimal" value={n} placeholder={limit === undefined ? t('they differ - leave empty to keep') : ''} onInput={(e) => setN(digits(e.currentTarget.value))} />
        </Field>
      )}
      <div class="inline-fields">
        <Field label={t('What counts')}>
          <select class="input" value={m} onChange={(e) => setM(e.currentTarget.value)}>
            {mode === undefined && <option value="keep">{t('As each has it')}</option>}
            {modes().map(([k, label]) => (
              <option value={k}>{label}</option>
            ))}
          </select>
        </Field>
        <Field label={t('Resets on day')}>
          <input class="input" inputMode="numeric" value={d} placeholder={day === undefined ? t('As each has it') : ''} onInput={(e) => setD(e.currentTarget.value.replace(/\D/g, ''))} />
        </Field>
      </div>
    </EditModal>
  )
}

function RenewalEdit(p: EditProps) {
  const on = shared(p.servers, (s) => s.expires_on || '')
  const price = shared(p.servers, (s) => s.price || 0)
  const currency = shared(p.servers, (s) => s.currency || 'USD')
  const cycle = shared(p.servers, (s) => s.billing_cycle || 'month')
  const dated = p.servers.filter((s) => s.expires_on)
  const [how, setHow] = useState<'keep' | 'paid' | 'date' | 'none'>(dated.length ? 'paid' : 'date')
  const [d, setD] = useState(on || '')
  const [pr, setPr] = useState(price ? String(price) : '')
  const [cur, setCur] = useState(currency || '')
  const [cy, setCy] = useState(cycle ?? 'keep')
  const common: Record<string, unknown> = {}
  if (pr !== '' && Number(pr) !== price) common.price = Number(pr)
  if (pr === '' && price) common.price = 0
  if (cur.trim() && cur.trim() !== currency) common.currency = cur.trim()
  if (cy !== 'keep' && cy !== cycle) common.billing_cycle = cy
  const bodyOf = (s: Server) => {
    const b = { ...common }
    if (how === 'paid' && s.expires_on) b.expires_on = nextRenewal(s.expires_on, (common.billing_cycle as string) || s.billing_cycle || 'month')
    if (how === 'date' && d && d !== s.expires_on) b.expires_on = d
    if (how === 'none' && s.expires_on) b.expires_on = ''
    return b
  }
  const ready = p.servers.some((s) => Object.keys(bodyOf(s)).length > 0)
  const next = how === 'paid' && dated.length === 1 ? (bodyOf(dated[0]).expires_on as string) : ''
  return (
    <EditModal what={t('Renewal')} rows={p.servers} many={serversText(p.servers.length)} ready={ready} save={() => saveFor(p, bodyOf)} onClose={p.onClose}>
      <Field label={t('Renewal date')} hint={next ? t('Next: {date}', { date: date(startOfDay(next)) }) : how === 'paid' ? t("Each server's date moves on by its own billing cycle.") : undefined}>
        <Seg
          value={how}
          onChange={setHow}
          options={[
            ['keep', t('Leave as it is')],
            ['paid', t('One cycle later')],
            ['date', t('On a date')],
            ['none', t('None')],
          ]}
        />
      </Field>
      {how === 'date' && (
        <Field label={t('Date')}>
          <input class="input" type="date" value={d} onInput={(e) => setD(e.currentTarget.value)} />
        </Field>
      )}
      <div class="inline-fields">
        <Field label={t('Price')}>
          <input class="input" inputMode="decimal" value={pr} placeholder={price === undefined ? t('As each has it') : ''} onInput={(e) => setPr(digits(e.currentTarget.value))} />
        </Field>
        <Field label={t('Currency')}>
          <input class="input" maxLength={3} value={cur} placeholder={currency === undefined ? t('As each has it') : ''} onInput={(e) => setCur(e.currentTarget.value.toUpperCase())} />
        </Field>
        <Field label={t('Billed every')}>
          <select class="input" value={cy} onChange={(e) => setCy(e.currentTarget.value)}>
            {cycle === undefined && <option value="keep">{t('As each has it')}</option>}
            {cycles().map(([k, label]) => (
              <option value={k}>{label}</option>
            ))}
          </select>
        </Field>
      </div>
    </EditModal>
  )
}

function StatusEdit(p: EditProps) {
  const cur = shared(p.servers, (s) => !!s.status_hidden)
  const [hidden, setHidden] = useState<boolean | undefined>(cur)
  return (
    <EditModal
      what={t('Status page')}
      rows={p.servers}
      many={serversText(p.servers.length)}
      ready={hidden !== undefined && hidden !== cur}
      save={() => saveFor(p, () => ({ status_hidden: hidden }))}
      onClose={p.onClose}
    >
      <Seg
        value={hidden === undefined ? '' : hidden ? 'no' : 'yes'}
        onChange={(v) => setHidden(v === 'no')}
        options={[
          ['yes', t('Listed')],
          ['no', t('Hidden')],
        ]}
      />
      <p class="muted" style="margin-bottom:0">{t('Listed servers are seen by everyone the status page is open to.')}</p>
    </EditModal>
  )
}
