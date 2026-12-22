import { useEffect, useMemo, useState } from 'preact/hooks'
import { DestRow, SiteList, SiteRow, User, bytes, get, ServerBrief } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Ago, Empty, ErrorBox, Loading, More, Search, Seg, useAsync, usePaged, useResource } from '../ui'
import { DestTable } from './Records'

// Often visited sites: where users went, folded into the websites it belongs to (youtube.com, not
// rr3---sn-x.googlevideo.com) and ranked by how often - on how many days, at how many hours - not by
// how many connections one page opened. The raw names and ports stay one click away.

type Mode = 'sites' | 'raw'
type Sort = 'freq' | 'conns' | 'users' | 'last'

const num = (n: number) => n.toLocaleString(intlLocale())

function useDebounced(v: string, ms = 300) {
  const [d, setD] = useState(v)
  useEffect(() => {
    const timer = window.setTimeout(() => setD(v.trim()), ms)
    return () => window.clearTimeout(timer)
  }, [v])
  return d
}

// SitesView: for every user (Audit), or one (user: that user's page).
export function SitesView(props: { subs?: User[]; servers: ServerBrief[]; user?: number }) {
  const [mode, setMode] = useState<Mode>('sites')
  const [days, setDays] = useState(7)
  const [sub, setSub] = useState(props.user || 0)
  const [server, setServer] = useState(0)
  const [sort, setSort] = useState<Sort>('freq')
  const [q, setQ] = useState('')
  const [hideIP, setHideIP] = useState(true)
  const [hideNoise, setHideNoise] = useState(true)
  const query = useDebounced(q)
  const subName = useMemo(() => new Map((props.subs || []).map((s) => [s.id, s])), [props.subs])
  const filters = `days=${days}${sub ? `&user=${sub}` : ''}${server ? `&server=${server}` : ''}${query ? `&q=${encodeURIComponent(query)}` : ''}`
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg<Mode>
          value={mode}
          onChange={setMode}
          options={[
            ['sites', t('By site')],
            ['raw', t('Names and ports')],
          ]}
          label={t('Show')}
        />
        <Seg value={days} onChange={setDays} options={[[1, t('Today')], [7, t('7 days')], [30, t('30 days')]]} label={t('Period')} />
        {!props.user && (
          <select class="input" style="width:auto" value={sub} onChange={(e) => setSub(Number(e.currentTarget.value))} aria-label={t('User')}>
            <option value={0}>{t('All users')}</option>
            {(props.subs || []).map((s) => (
              <option value={s.id}>{s.name}</option>
            ))}
          </select>
        )}
        {props.servers.length > 1 && (
          <select class="input" style="width:auto" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))} aria-label={t('Server')}>
            <option value={0}>{t('All servers')}</option>
            {props.servers.map((s) => (
              <option value={s.id}>{s.name}</option>
            ))}
          </select>
        )}
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder={mode === 'sites' ? t('Site or domain') : t('Domain or IP')} />
      </div>
      {mode === 'sites' && (
        <div class="row wrap" style="margin-bottom:12px;gap:14px">
          <label class="row" style="gap:6px">
            <span class="muted">{t('Order')}</span>
            <select class="input" style="width:auto" value={sort} onChange={(e) => setSort(e.currentTarget.value as Sort)}>
              <option value="freq">{t('Most often')}</option>
              <option value="conns">{t('Most connections')}</option>
              <option value="users">{t('Most people')}</option>
              <option value="last">{t('Most recent')}</option>
            </select>
          </label>
          <label class="inline-check">
            <input type="checkbox" checked={hideIP} onChange={(e) => setHideIP(e.currentTarget.checked)} />
            {t('Hide addresses without a name')}
          </label>
          <label class="inline-check" title={t('Connectivity checks, clocks, certificate checks, encrypted DNS and push channels - what devices reach by themselves')}>
            <input type="checkbox" checked={hideNoise} onChange={(e) => setHideNoise(e.currentTarget.checked)} />
            {t('Hide background traffic')}
          </label>
        </div>
      )}
      {mode === 'sites' ? (
        <SiteTable
          filters={filters + `&sort=${sort}&hide_ip=${hideIP ? 1 : 0}&hide_noise=${hideNoise ? 1 : 0}`}
          rawFilters={filters}
          subName={subName}
          showUsers={!sub}
          onUser={props.user ? undefined : setSub}
          searching={!!query}
        />
      ) : (
        <RawDests filters={filters} subName={subName} showUsers={!sub} searching={!!query} />
      )}
    </>
  )
}

// SitesTab: every user's (Audit).
export function SitesTab(props: { servers: ServerBrief[] }) {
  const users = useResource<User[]>('/api/users')
  return <SitesView subs={users.data || []} servers={props.servers} />
}

function NoDests(props: { searching?: boolean }) {
  if (props.searching) return <Empty title={t('Nothing matches the search')} />
  return (
    <Empty title={t('No destinations recorded')}>
      <p class="muted" style="margin:6px 0 0">{t('Destinations are recorded when “Record destinations” is on in Settings › Monitoring.')}</p>
      <p class="muted" style="margin:6px 0 0">
        {t('WireGuard users show names only when their protocol has “Log the names devices look up” on (Protocols). Packet capture is not needed for this.')}
      </p>
      <div class="row" style="justify-content:center;gap:8px;margin-top:12px">
        <a class="btn sm" href="/settings">
          {t('Open Settings')}
        </a>
        <a class="btn sm ghost" href="/protocols">
          {t('Open Protocols')}
        </a>
      </div>
    </Empty>
  )
}

function SiteTable(props: { filters: string; rawFilters: string; subName: Map<number, User>; showUsers: boolean; onUser?: (id: number) => void; searching?: boolean }) {
  const [meta, setMeta] = useState({ days: 1, total: 0 })
  const list = usePaged(
    async (offset, limit) => {
      const r = await get<SiteList>(`/api/dests/sites?${props.filters}&offset=${offset}&limit=${limit}`)
      setMeta({ days: r.days, total: r.total })
      return r.sites
    },
    [props.filters],
  )
  const [open, setOpen] = useState('')
  if (list.error && !list.rows) return <ErrorBox error={list.error} retry={list.reload} />
  if (!list.rows) return <Loading />
  const sites = list.rows
  const { days } = meta
  if (sites.length === 0) return <NoDests searching={props.searching} />
  const hoursMax = Math.max(1, ...sites.map((s) => s.active_hours))
  return (
    <>
      <div class="table-wrap">
        <table class="t sites">
          <thead>
            <tr>
              <th>{t('Website')}</th>
              <th>{t('How often')}</th>
              <th class="right">{t('Connections')}</th>
              {props.showUsers && <th class="hide-sm">{t('Visited by')}</th>}
              <th class="hide-sm">{t('Last')}</th>
            </tr>
          </thead>
          <tbody>
            {sites.map((s) => {
              const isOpen = open === s.site
              return (
                <>
                  <tr class="click" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? '' : s.site)}>
                    <td>
                      <div class="row" style="gap:6px;flex-wrap:nowrap">
                        <span class={'site-chev' + (isOpen ? ' open' : '')} aria-hidden="true">
                          <Icon name="chevron" size="sm" />
                        </span>
                        <span class={s.ip ? 'mono' : 'site-name'}>{s.site}</span>
                      </div>
                      <div class="cell-sub" style="margin-left:22px">
                        {s.ip ? t('an address without a name') : tCount(s.subdomain_count, '1 name', '{n} names')}
                      </div>
                    </td>
                    <td class="nowrap">
                      <div>
                        {days > 1 ? t('{d} of {days} days', { d: s.active_days, days }) : t('today')}
                        <span class="faint"> · {tCount(s.active_hours, '1 hour', '{n} hours')}</span>
                      </div>
                      <div class="meter" style="margin-top:5px;max-width:180px" title={t('Hours it was reached in, compared with the most often visited site')}>
                        <i style={{ width: (s.active_hours * 100) / hoursMax + '%' }} />
                      </div>
                    </td>
                    <td class="right nowrap num">{num(s.conns)}</td>
                    {props.showUsers && (
                      <td class="hide-sm">
                        <UserChips users={s.users.map((u) => u.id)} subName={props.subName} onUser={props.onUser} />
                      </td>
                    )}
                    <td class="hide-sm nowrap muted">
                      <Ago ts={s.last} />
                    </td>
                  </tr>
                  {isOpen && (
                    <tr class="site-more">
                      <td colSpan={props.showUsers ? 5 : 4}>
                        <SiteDetail site={s} filters={props.rawFilters} subName={props.subName} showUsers={props.showUsers} />
                      </td>
                    </tr>
                  )}
                </>
              )
            })}
          </tbody>
        </table>
      </div>
      {list.error && <ErrorBox error={list.error} retry={list.more} />}
      <More onMore={list.more} done={list.done} loading={list.loading} at={sites.length} />
    </>
  )
}

function UserChips(props: { users: number[]; subName: Map<number, User>; onUser?: (id: number) => void }) {
  return (
    <div class="row wrap" style="gap:4px">
      {props.users.slice(0, 4).map((id) =>
        props.onUser ? (
          <button
            type="button"
            class="chip"
            title={t('Show only this user')}
            onClick={(e) => {
              e.stopPropagation()
              props.onUser!(id)
            }}
          >
            {props.subName.get(id)?.name || `#${id}`}
          </button>
        ) : (
          <a class="chip" href={`/users/${id}`} onClick={(e) => e.stopPropagation()}>
            {props.subName.get(id)?.name || `#${id}`}
          </a>
        ),
      )}
      {props.users.length > 4 && <span class="faint">+{props.users.length - 4}</span>}
    </div>
  )
}

// SiteDetail: the names and ports a site was reached by, and how much each person used it.
function SiteDetail(props: { site: SiteRow; filters: string; subName: Map<number, User>; showUsers: boolean }) {
  const s = props.site
  const names = useAsync(() => get<DestRow[]>(`/api/dests?${props.filters}&site=${encodeURIComponent(s.site)}`), [s.site, props.filters])
  const total = Math.max(1, s.conns)
  return (
    <div class={props.showUsers && s.users.length > 1 ? 'site-detail two' : 'site-detail'}>
      <div>
        <div class="site-h">{t('Names and ports')}</div>
        {names.error ? (
          <ErrorBox error={names.error} retry={names.reload} />
        ) : !names.data ? (
          <Loading />
        ) : (
          <div class="kv-list">
            {names.data.slice(0, 40).map((d) => (
              <div class="row" style="gap:8px">
                <span class="mono ellipsis grow" title={d.host}>
                  {d.host}
                </span>
                <span class="faint nowrap">
                  {d.network.toUpperCase()} {d.port}
                </span>
                <span class="num nowrap" style="min-width:52px;text-align:right">
                  {num(d.conns)}
                </span>
              </div>
            ))}
            {names.data.length > 40 && <div class="faint">{t('and {n} more', { n: names.data.length - 40 })}</div>}
          </div>
        )}
      </div>
      {props.showUsers && s.users.length > 1 && (
        <div>
          <div class="site-h">{t('Visited by')}</div>
          <div class="kv-list">
            {s.users.map((u) => (
              <div>
                <div class="row" style="gap:8px">
                  <a class="ellipsis grow" href={`/users/${u.id}`}>
                    {props.subName.get(u.id)?.name || `#${u.id}`}
                  </a>
                  <span class="faint nowrap">
                    {tCount(u.days, '1 day', '{n} days')} · {tCount(u.hours, '1 hour', '{n} hours')}
                  </span>
                  <span class="num nowrap" style="min-width:52px;text-align:right">
                    {num(u.conns)}
                  </span>
                </div>
                <div class="meter" style="margin-top:4px">
                  <i style={{ width: (u.conns * 100) / total + '%' }} />
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
      {s.bytes > 0 && <div class="faint">{t('{bytes} measured (WireGuard)', { bytes: bytes(s.bytes) })}</div>}
    </div>
  )
}

function RawDests(props: { filters: string; subName: Map<number, User>; showUsers: boolean; searching?: boolean }) {
  const dests = usePaged((offset, limit) => get<DestRow[]>(`/api/dests?${props.filters}&offset=${offset}&limit=${limit}`), [props.filters])
  if (dests.error && !dests.rows) return <ErrorBox error={dests.error} retry={dests.reload} />
  if (!dests.rows) return <Loading />
  if (dests.rows.length === 0) return <NoDests searching={props.searching} />
  return (
    <>
      <DestTable rows={dests.rows} subName={props.subName} showSubs={props.showUsers} />
      {dests.error && <ErrorBox error={dests.error} retry={dests.more} />}
      <More onMore={dests.more} done={dests.done} loading={dests.loading} at={dests.rows.length} />
    </>
  )
}
