// The records Audit keeps as tables: the addresses that used people's links and those blocked, the
// destinations by name, and the timeline of events. A user's own page shows its part of them.

import { useEffect, useMemo, useState } from 'preact/hooks'
import { DestRow, PanelEvent, IPRow, User, dateTime, del, flag, get, post, ServerBrief } from '../api'
import { intlLocale, t } from '../i18n.ts'
import { Icon } from '../icons'
import { setQuery, useLocation } from '../router'
import { Ago, Empty, ErrorBox, Field, Loading, Modal, More, PAGE, Search, Seg, ask, errText, run, toast, useAsync, usePaged, usePoll, EVENTS, useResource } from '../ui'
import { EventList } from './events'

export function Where(props: { country?: string; city?: string; org?: string; asn?: number }) {
  const place = [props.city, props.country].filter(Boolean).join(', ')
  return (
    <div>
      <div class="nowrap">
        {props.country ? flag(props.country) + ' ' : ''}
        {place || <span class="faint">{t('unknown')}</span>}
      </div>
      {!!(props.org || props.asn) && (
        <div class="cell-sub ellipsis" style="max-width:240px" title={props.org}>
          {props.asn ? `AS${props.asn} ` : ''}
          {props.org}
        </div>
      )}
    </div>
  )
}

export function BlockIPModal(props: { ip?: string; onClose: () => void; onSaved?: () => void }) {
  const [ip, setIp] = useState(props.ip || '')
  const [reason, setReason] = useState('')
  const [hours, setHours] = useState(24)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const body: Record<string, unknown> = { ip: ip.trim(), reason: reason.trim(), hours }
      await post('/api/blocks', body)
      toast(t('{ip} blocked', { ip: ip.trim() }))
      props.onSaved?.()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Block an IP')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn danger" form="block-form" disabled={busy || !ip.trim()}>
            {busy ? <span class="spin" /> : t('Block')}
          </button>
        </>
      }
    >
      <form id="block-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <p class="muted" style="margin-top:0">
          {t('The address can no longer reach any protocol on your servers, and its open connections are dropped. SSH and other services on the servers are not affected.')}
        </p>
        <Field label={t('IP address or range')} hint={t('e.g. 203.0.113.7 or 203.0.113.0/24')}>
          <input class="input mono" value={ip} onInput={(e) => setIp(e.currentTarget.value)} autoComplete="off" spellcheck={false} required />
        </Field>
        <Field label={t('For')}>
          <Seg
            value={hours}
            onChange={setHours}
            options={[
              [1, t('1 hour')],
              [24, t('1 day')],
              [168, t('7 days')],
              [0, t('Until removed')],
            ]}
          />
        </Field>
        <Field label={t('Reason')} hint={t('Optional - for your records.')}>
          <input class="input" value={reason} maxLength={200} onInput={(e) => setReason(e.currentTarget.value)} />
        </Field>
      </form>
    </Modal>
  )
}

export function IPTable(props: { rows: IPRow[]; subName?: Map<number, User>; srvName: Map<number, string>; onBlock: (ip: string) => void; showSubs?: boolean }) {
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{t('IP')}</th>
            <th>{t('From')}</th>
            {props.showSubs && <th>{t('Users')}</th>}
            <th class="hide-sm">{t('Servers')}</th>
            <th class="right hide-sm">{t('Connections')}</th>
            <th class="right hide-sm">{t('Days')}</th>
            <th>{t('Last seen')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {props.rows.map((r) => (
            <tr>
              <td class="mono nowrap">
                {r.online && <span class="dot good live" style="margin-right:8px" title={t('online now')} />}
                {r.ip}
              </td>
              <td>
                <Where country={r.country} city={r.city} org={r.org} asn={r.asn} />
              </td>
              {props.showSubs && (
                <td>
                  <div class="row wrap" style="gap:4px">
                    {(r.users || []).map((id) => (
                      <a class="chip" href={`/users/${id}`}>
                        {props.subName?.get(id)?.name || `#${id}`}
                      </a>
                    ))}
                    {(r.users || []).length > 1 && (
                      <span class="badge warn" title={t('More than one user connected from this IP')}>
                        {t('shared')}
                      </span>
                    )}
                  </div>
                </td>
              )}
              <td class="hide-sm muted">{r.servers.map((id) => props.srvName.get(id) || `#${id}`).join(', ')}</td>
              <td class="right hide-sm">{r.conns.toLocaleString(intlLocale())}</td>
              <td class="right hide-sm">{r.days}</td>
              <td class="nowrap muted" title={t('first seen {time}', { time: dateTime(r.first) })}>
                <Ago ts={r.last} />
              </td>
              <td class="actions">
                <button class="btn sm ghost" onClick={() => props.onBlock(r.ip)}>
                  <Icon name="ban" size="sm" />
                  {t('Block')}
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

// AddressesTab: who connected from where.
export function AddressesTab(props: { servers: ServerBrief[] }) {
  const users = useResource<User[]>('/api/users')
  const subName = useMemo(() => new Map((users.data || []).map((s) => [s.id, s])), [users.data])
  const srvName = useMemo(() => new Map(props.servers.map((s) => [s.id, s.name])), [props.servers])
  return <IPsTab subName={subName} srvName={srvName} servers={props.servers} />
}

function IPsTab(props: { subName: Map<number, User>; srvName: Map<number, string>; servers: ServerBrief[] }) {
  const [days, setDays] = useState(7)
  const [q, setQ] = useState('')
  const [server, setServer] = useState(0)
  const [debounced, setDebounced] = useState('')
  const [block, setBlock] = useState<string | null>(null)
  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(q.trim()), 300)
    return () => window.clearTimeout(timer)
  }, [q])
  const ips = usePaged(
    (offset, limit) => get<IPRow[]>(`/api/ips?days=${days}&q=${encodeURIComponent(debounced)}${server ? `&server=${server}` : ''}&offset=${offset}&limit=${limit}`),
    [days, debounced, server],
  )
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg value={days} onChange={setDays} options={[[1, t('24 h')], [7, t('7 days')], [30, t('30 days')], [90, t('90 days')]]} label={t('Period')} />
        {props.servers.length > 1 && (
          <select class="input" style="width:auto" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))} aria-label={t('Server')}>
            <option value={0}>{t('All servers')}</option>
            {props.servers.map((s) => (
              <option value={s.id}>{s.name}</option>
            ))}
          </select>
        )}
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder={t('IP, network, city, country code')} />
      </div>
      {ips.error && <ErrorBox error={ips.error} retry={ips.rows ? ips.more : ips.reload} />}
      {!ips.rows ? (
        !ips.error && <Loading />
      ) : ips.rows.length === 0 ? (
        <Empty title={t('No connections in this period')} />
      ) : (
        <>
          <IPTable rows={ips.rows} subName={props.subName} srvName={props.srvName} onBlock={setBlock} showSubs />
          <More onMore={ips.more} done={ips.done} loading={ips.loading} at={ips.rows.length} />
        </>
      )}
      {block && <BlockIPModal ip={block} onClose={() => setBlock(null)} />}
    </>
  )
}

// DestTable lists destinations by visits (connections): every protocol counts those, while bytes per
// destination are measured for WireGuard only - a traffic column would leave the rest blank.
export function DestTable(props: { rows: DestRow[]; subName?: Map<number, User>; showSubs?: boolean }) {
  const max = Math.max(1, ...props.rows.map((r) => r.conns))
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{t('Destination')}</th>
            <th class="right">{t('Visits')}</th>
            {props.showSubs && <th class="hide-sm">{t('Users')}</th>}
            <th class="hide-sm">{t('Last')}</th>
          </tr>
        </thead>
        <tbody>
          {props.rows.map((r) => (
            <tr>
              <td>
                <span class="mono">{r.host}</span>
                <span class="faint">
                  :{r.port} {r.network !== 'tcp' ? r.network : ''}
                </span>
                <div class="meter" style="margin-top:5px;max-width:220px">
                  <i style={{ width: (r.conns * 100) / max + '%' }} />
                </div>
              </td>
              <td class="right nowrap num">{r.conns.toLocaleString(intlLocale())}</td>
              {props.showSubs && (
                <td class="hide-sm">
                  <div class="row wrap" style="gap:4px">
                    {(r.users || []).slice(0, 4).map((id) => (
                      <a class="chip" href={`/users/${id}`}>
                        {props.subName?.get(id)?.name || `#${id}`}
                      </a>
                    ))}
                    {(r.users || []).length > 4 && <span class="faint">+{(r.users || []).length - 4}</span>}
                  </div>
                </td>
              )}
              <td class="hide-sm nowrap muted">
                <Ago ts={r.last} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function EventsTab(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  const [level, setLevel] = useState<'all' | 'warn'>('all')
  const server = Number(loc.query.get('server') || 0)
  const base = `/api/events?${level === 'warn' ? 'level=warn&' : ''}${server ? `server=${server}&` : ''}`
  const ev = usePaged<PanelEvent>((_, limit, last) => get<PanelEvent[]>(`${base}limit=${limit}${last ? `&before=${last.id}` : ''}`), [base])
  // new events go on top; the pages already loaded stay
  usePoll(
    () =>
      void get<PanelEvent[]>(`${base}limit=${PAGE}`).then((fresh) => {
        const have = ev.rows || []
        const top = have[0]?.id || 0
        const add = fresh.filter((x) => x.id > top)
        if (add.length) ev.set([...add, ...have])
      }, () => {}),
    EVENTS,
    [base],
  )
  const all = ev.rows || []
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg
          value={level}
          onChange={setLevel}
          options={[
            ['all', t('All')],
            ['warn', t('Warnings')],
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
      </div>
      {ev.error && <ErrorBox error={ev.error} retry={ev.rows ? ev.more : ev.reload} />}
      {!ev.rows ? (
        !ev.error && <Loading />
      ) : all.length === 0 ? (
        <Empty title={t('No events')} />
      ) : (
        <>
          <EventList events={all} />
          <More onMore={ev.more} done={ev.done} loading={ev.loading} at={all.length} />
        </>
      )}
    </>
  )
}

interface Block {
  id: number
  ip: string
  reason: string
  created_at: number
  expires_at: number
}

export function BlocksTab() {
  const list = useAsync(() => get<Block[]>('/api/blocks'))
  const [adding, setAdding] = useState(false)
  const remove = async (b: Block) => {
    if (await ask({ title: t('Unblock {ip}?', { ip: b.ip }), body: <p style="margin-top:0">{t('It can connect again right away.')}</p>, confirm: t('Unblock') }))
      await run(() => del(`/api/blocks/${b.id}`), t('{ip} unblocked', { ip: b.ip })).then(list.reload)
  }
  return (
    <>
      <div class="row" style="margin-bottom:12px">
        <span class="muted grow">
          {t('Blocked addresses cannot reach any protocol or forward on your servers. Use it against abuse; to stop a person, pause the user instead. Whole countries are blocked on the Security page.')}
        </span>
        <button class="btn" onClick={() => setAdding(true)}>
          <Icon name="ban" size="sm" />
          {t('Block an IP')}
        </button>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No blocked IPs')} />
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('IP')}</th>
                <th>{t('Reason')}</th>
                <th>{t('Since')}</th>
                <th>{t('Until')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.data.map((b) => (
                <tr>
                  <td class="mono">{b.ip}</td>
                  <td class="muted">{b.reason || '—'}</td>
                  <td class="nowrap muted">
                    <Ago ts={b.created_at} />
                  </td>
                  <td class="nowrap">{b.expires_at ? dateTime(b.expires_at) : t('removed by hand')}</td>
                  <td class="actions">
                    <button class="btn sm ghost" onClick={() => remove(b)}>
                      {t('Unblock')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && <BlockIPModal onClose={() => setAdding(false)} onSaved={list.reload} />}
    </>
  )
}

