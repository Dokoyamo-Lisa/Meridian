// The network monitor's pages (Monitor › Network, Alerts, Recordings): what crosses the servers'
// networks, read by their agents from packet headers - the live picture, each connection, the
// history - and the supervisor's blocklists, favourites, alert rules, recordings and imported PCAP files.
import { useMemo, useState } from 'preact/hooks'
import { bytes, dateTime, del, flag, get, patch, post, put, rate, ServerBrief } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { useLivePace } from '../session'
import { Ago, AreaChart, Check, Empty, ErrorBox, Field, Loading, Modal, More, Search, Seg, ask, errText, run, toast, useAsync, usePoll, useShown } from '../ui'

// ---------------------------------------------------------------- what the API answers

export interface NetCounts {
  bi?: number
  bo?: number
  pi?: number
  po?: number
}
export interface NetPoint extends NetCounts {
  t: number
}
export interface NetIface {
  name: string
  up: boolean
  watched: boolean
  uplink?: boolean
  addrs?: string[]
  kind?: string
}
export interface NetFilter {
  ip?: number
  protos?: string[]
  ports?: string[]
  hosts?: string[]
  not?: boolean
}
export interface NetServerConf {
  off: boolean
  ifaces: string[]
  filter: NetFilter
}
export interface NetServerState {
  id: number
  name: string
  online: boolean
  supported: boolean
  on: boolean
  error?: string
  ifaces: NetIface[]
  open: number
  packets: number
  drops: number
  since: number
  memory: number
  at: number
  rate_in: number
  rate_out: number
  conf: NetServerConf
}
export interface NetUse {
  key: string
  label: string
  conns: number
  in: number
  out: number
  pkt_in: number
  pkt_out: number
  country?: string
  flag?: string
}
export interface NetOverview {
  servers: NetServerState[]
  series: NetPoint[]
  total: NetCounts
  domains: NetUse[]
  asns: NetUse[]
  hosts: NetUse[]
  services: NetUse[]
  programs: NetUse[]
  countries: NetUse[]
  protos: NetUse[]
  scopes: NetUse[]
  flagged: number
}
export interface NetFlow {
  server_id: number
  server: string
  proto: string
  local: string
  remote: string
  remote_ip: string
  remote_port: number
  local_port: number
  service: string
  service_port: number
  suspicious: boolean
  scope: string
  country: string
  city: string
  asn: number
  org: string
  name: string
  program: string
  opened_by: string
  in: number
  out: number
  pkt_in: number
  pkt_out: number
  rate_in: number
  rate_out: number
  first: number
  last: number
  flags?: string
  ended: boolean
  icmp?: number
  blocklist?: string
  favorite: boolean
}
interface NetHistory {
  rows: NetUse[]
  total: NetCounts
}
interface NetMinutes {
  step: number
  points: NetPoint[]
}
interface NetList {
  id: number
  name: string
  count: number
  enabled: boolean
  created_at: number
  updated_at: number
  skipped?: number
}
interface NetFavorite {
  id: number
  kind: 'host' | 'service' | 'program'
  value: string
  note: string
  created_at: number
}
interface NetRule {
  id: number
  name: string
  kind: string
  server_id: number
  threshold: number
  dir: string
  seconds: number
  cooldown: number
  enabled: boolean
  last_fired: number
}
interface NetCapture {
  id: string
  server_id: number
  server: string
  created_at: number
  seconds: number
  max_bytes: number
  snap: number
  filter: NetFilter
  note: string
  state: string
  packets: number
  bytes: number
  received: number
  error: string
  ended_at: number
}
interface NetImport {
  id: string
  name: string
  created_at: number
  size: number
  packets: number
  flows: number
}
interface NetAnalysis {
  packets: number
  skipped: number
  cut: boolean
  from: number
  to: number
  total: NetCounts
  flow_count: number
  series: NetPoint[]
  step: number
  flows: NetFlow[]
  hosts: NetUse[]
  services: NetUse[]
  protos: NetUse[]
  countries: NetUse[]
}

// ---------------------------------------------------------------- small pieces

// showConns opens the Connections view filtered by one parameter (an address or a program).
function showConns(key: 'q' | 'program', value: string) {
  const q = new URLSearchParams(location.search)
  q.set('view', 'conns')
  q.delete('q')
  q.delete('program')
  q.set(key, value)
  navigate(`${location.pathname}?${q}`, { replace: true })
}

const num = (n: number | undefined) => (n || 0).toLocaleString(intlLocale())

function ServerPick(props: { servers: ServerBrief[]; value: number; onChange: (v: number) => void }) {
  if (props.servers.length < 2) return null
  return (
    <select class="input" style="width:auto" value={props.value} onChange={(e) => props.onChange(Number(e.currentTarget.value))} aria-label={t('Server')}>
      <option value={0}>{t('All servers')}</option>
      {props.servers.map((s) => (
        <option value={s.id}>{s.name}</option>
      ))}
    </select>
  )
}

const scopeLabel = (s: string) =>
  ({ public: t('Internet'), local: t('Local network'), loopback: t('This server'), multicast: t('Multicast') })[s] || s

const kindLabel = (k: string) => ({ host: t('Address'), service: t('Service'), program: t('Program') })[k as 'host'] || k

// UseTable: a ranked list - hosts, services, programs, countries - with a bar for its share.
// compact: for a narrow column - without the connections; grow: a long list, drawn a page at a time
// as it is scrolled
function UseTable(props: { rows: NetUse[]; keyTitle: string; render?: (u: NetUse) => preact.ComponentChildren; limit?: number; onPick?: (u: NetUse) => void; compact?: boolean; grow?: boolean }) {
  const [shown, showMore] = useShown([props.rows])
  const all = props.limit ? props.rows.slice(0, props.limit) : props.rows
  const rows = props.grow ? all.slice(0, shown) : all
  const top = Math.max(1, ...all.map((r) => r.in + r.out))
  if (rows.length === 0) return <div class="muted" style="padding:10px 0">{t('Nothing yet')}</div>
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{props.keyTitle}</th>
            <th class="right">{t('In')}</th>
            <th class="right">{t('Out')}</th>
            {!props.compact && <th class="right hide-sm">{t('Connections')}</th>}
            <th class="hide-sm" style="width:90px" />
          </tr>
        </thead>
        <tbody>
          {rows.map((u) => (
            <tr class={props.onPick ? 'click' : ''} onClick={props.onPick ? () => props.onPick!(u) : undefined}>
              <td class="ellipsis" style="max-width:280px">
                {props.render ? props.render(u) : <span>{u.label || u.key}</span>}
                {u.flag && u.flag !== 'favorite' && (
                  <span class="badge crit" style="margin-left:6px" title={t('On the blocklist {name}', { name: u.flag })}>
                    {u.flag}
                  </span>
                )}
                {u.flag === 'favorite' && <span class="badge accent" style="margin-left:6px">★</span>}
              </td>
              <td class="right num nowrap">{bytes(u.in)}</td>
              <td class="right num nowrap">{bytes(u.out)}</td>
              {!props.compact && <td class="right num hide-sm">{num(u.conns)}</td>}
              <td class="hide-sm">
                <div class="meter">
                  <i style={{ width: `${((u.in + u.out) / top) * 100}%` }} />
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {props.grow && <More onMore={showMore} done={shown >= all.length} at={shown} />}
    </div>
  )
}

const hostCell = (u: NetUse) => (
  <>
    <span class="mono">{u.key}</span>
    {u.country && (
      <span class="faint" style="margin-left:6px" title={u.country}>
        {flag(u.country)}
      </span>
    )}
    {u.label && <div class="cell-sub ellipsis">{u.label}</div>}
  </>
)

// a site by name: the site, and one of the names it was reached by
const domainCell = (u: NetUse) => (
  <>
    <span class="site-name">{u.key}</span>
    {u.country && (
      <span class="faint" style="margin-left:6px" title={u.country}>
        {flag(u.country)}
      </span>
    )}
    {u.label && u.label !== u.key && <div class="cell-sub ellipsis mono">{u.label}</div>}
  </>
)

// a network: its owner and number
const asnCell = (u: NetUse) =>
  u.key === '0' ? (
    <span class="faint">{t('Unknown network')}</span>
  ) : (
    <>
      <span>{u.label || t('Unknown owner')}</span>
      {u.country && (
        <span class="faint" style="margin-left:6px" title={u.country}>
          {flag(u.country)}
        </span>
      )}
      <div class="cell-sub mono">AS{u.key}</div>
    </>
  )

const serviceCell = (u: NetUse) => (
  <>
    <span>{u.label || u.key}</span>
    {u.label && <span class="faint mono" style="margin-left:6px">{u.key}</span>}
  </>
)

const countryCell = (u: NetUse) => (
  <span>
    {u.country ? `${flag(u.country)} ${u.country}` : t('Unknown')}
    {u.label && <span class="faint" style="margin-left:6px">{u.label}</span>}
  </span>
)

function Panel(props: { n: string; title: string; meta?: string; children: preact.ComponentChildren; actions?: preact.ComponentChildren }) {
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{props.title}</h2>
        {props.meta && <span class="pm">{props.meta}</span>}
        {props.actions && (
          <>
            <span class="grow" />
            {props.actions}
          </>
        )}
      </div>
      {props.children}
    </section>
  )
}

// ---------------------------------------------------------------- Network: overview, connections, history

type NetView = 'now' | 'conns' | 'history'

export function NetworkTab(props: { servers: ServerBrief[] }) {
  const loc = useLocation()
  const view = (loc.query.get('view') || 'now') as NetView
  const [server, setServer] = useState(Number(loc.query.get('server')) || 0)
  return (
    <>
      <div class="row wrap" style="margin-bottom:14px">
        <Seg<NetView>
          value={view}
          onChange={(v) => setQuery('view', v === 'now' ? null : v)}
          options={[
            ['now', t('Now')],
            ['conns', t('Connections')],
            ['history', t('History')],
          ]}
          label={t('Show')}
        />
        <ServerPick servers={props.servers} value={server} onChange={setServer} />
      </div>
      {view === 'now' && <NetNow server={server} servers={props.servers} />}
      {view === 'conns' && <NetConnections server={server} />}
      {view === 'history' && <NetHistoryView server={server} />}
    </>
  )
}

function NetNow(props: { server: number; servers: ServerBrief[] }) {
  const pace = useLivePace(2000)
  const ov = useAsync(() => get<NetOverview>(`/api/net/overview${props.server ? `?server=${props.server}` : ''}`), [props.server])
  usePoll(() => void ov.reload(), pace, [props.server])
  const [unit, setUnit] = useState<'bytes' | 'packets'>('bytes')
  const [edit, setEdit] = useState<NetServerState | null>(null)
  if (ov.error && !ov.data) return <ErrorBox error={ov.error} retry={ov.reload} />
  if (!ov.data) return <Loading />
  const d = ov.data
  const last = d.series.slice(-5)
  const avg = (f: (p: NetPoint) => number) => (last.length ? last.reduce((s, p) => s + f(p), 0) / last.length : 0)
  const points = d.series.map((p) => (unit === 'bytes' ? { t: p.t, a: p.bi || 0, b: p.bo || 0 } : { t: p.t, a: p.pi || 0, b: p.po || 0 }))
  const watching = d.servers.filter((s) => s.on)
  const open = d.servers.reduce((s, x) => s + x.open, 0)
  const drops = d.servers.reduce((s, x) => s + x.drops, 0)
  const packets = d.servers.reduce((s, x) => s + x.packets, 0)
  // one server's own settings: the one picked, or the only one
  const one = props.server ? d.servers.find((s) => s.id === props.server) : d.servers.length === 1 ? d.servers[0] : undefined
  const off = d.servers.length > 0 && watching.length === 0
  const problems = d.servers.filter((s) => s.error && !(off && s.error.includes('off in Settings')))
  return (
    <>
      {off && (
        <div class="callout" style="margin-bottom:14px">
          <b>{t('The network monitor is off.')}</b> {t('It reads the headers of every packet on the servers, which costs them and the panel some work - turn it on in Settings › Monitoring when you need it. Visited sites works without it.')}{' '}
          <a href="/settings">{t('Open Settings')}</a>
        </div>
      )}
      {problems.length > 0 && (
        <div class="callout warn" style="margin-bottom:14px">
          {problems.map((s) => (
            <div>
              <b>{s.name}</b>: {s.error}
            </div>
          ))}
        </div>
      )}
      <div class="kpis">
        <div class="kpi">
          <div class="v num">{rate(avg((p) => p.bi || 0))}</div>
          <div class="l">{t('In now')}</div>
          <div class="s">{t('{n} packets/s', { n: num(Math.round(avg((p) => p.pi || 0))) })}</div>
        </div>
        <div class="kpi">
          <div class="v num">{rate(avg((p) => p.bo || 0))}</div>
          <div class="l">{t('Out now')}</div>
          <div class="s">{t('{n} packets/s', { n: num(Math.round(avg((p) => p.po || 0))) })}</div>
        </div>
        <div class="kpi">
          <div class="v num">{num(open)}</div>
          <div class="l">{t('Connections tracked')}</div>
          <div class="s">
            {d.flagged > 0 ? <span class="crit-ink">{tCount(d.flagged, '{n} to a blocklisted address', '{n} to blocklisted addresses')}</span> : t('none to blocklisted addresses')}
          </div>
        </div>
        <div class="kpi">
          <div class="v num">
            {watching.length}/{d.servers.length}
          </div>
          <div class="l">{t('Servers watched')}</div>
          <div class="s" title={t('Packets the capture lost because a server was too busy to read them - the traffic itself is never touched')}>
            {drops > 0 ? <span class="warn-ink">{t('{n} packets not read', { n: num(drops) })}</span> : t('{n} packets read', { n: num(packets) })}
          </div>
        </div>
      </div>
      <div class="grid side">
        <div>
          <Panel
            n="01"
            title={t('Traffic')}
            meta={t('last 10 minutes · per second')}
            actions={
              <>
                <Seg
                  value={unit}
                  onChange={setUnit}
                  options={[
                    ['bytes', t('Bytes')],
                    ['packets', t('Packets')],
                  ]}
                />
                {one && (
                  <button class="btn sm ghost" onClick={() => setEdit(one)} title={t('Monitor settings for {name}', { name: one.name })}>
                    <Icon name="settings" size="sm" />
                  </button>
                )}
              </>
            }
          >
            <AreaChart points={points} fmt={unit === 'bytes' ? rate : (v) => `${num(Math.round(v))}/s`} labels={[t('In'), t('Out')]} height={170} />
          </Panel>
          <Panel n="02" title={t('Domains')} meta={t('by the names of the other side')}>
            <UseTable rows={d.domains || []} keyTitle={t('Website')} render={domainCell} limit={15} onPick={(u) => showConns('q', u.key)} />
          </Panel>
        </div>
        <div>
          <Panel n="03" title={t('Networks (AS)')} meta={t('who owns the other side')}>
            <UseTable rows={d.asns || []} keyTitle={t('Network')} render={asnCell} limit={12} compact onPick={(u) => u.key !== '0' && showConns('q', u.label || 'AS' + u.key)} />
          </Panel>
          <Panel n="04" title={t('Countries')}>
            <UseTable rows={d.countries} keyTitle={t('Country')} render={countryCell} limit={8} compact />
          </Panel>
          <Panel n="05" title={t('Programs')} meta={t('on the servers')}>
            <UseTable rows={d.programs} keyTitle={t('Program')} limit={8} compact onPick={(u) => showConns('program', u.key)} />
          </Panel>
        </div>
      </div>
      {edit && (
        <ServerNetSettings
          state={edit}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null)
            void ov.reload()
          }}
        />
      )}
    </>
  )
}

const splitList = (s: string) =>
  s
    .split(/[\s,]+/)
    .map((x) => x.trim())
    .filter(Boolean)

function FilterFields(props: { value: NetFilter; onChange: (f: NetFilter) => void }) {
  const f = props.value
  return (
    <>
      <Field label={t('Protocols')} hint={t('tcp, udp, icmp, icmpv6, arp, gre, esp, sctp - empty for all')}>
        <input class="input" value={(f.protos || []).join(', ')} onChange={(e) => props.onChange({ ...f, protos: splitList(e.currentTarget.value) })} />
      </Field>
      <Field label={t('Ports')} hint={t('443 or 8000-8100, either side')}>
        <input class="input" value={(f.ports || []).join(', ')} onChange={(e) => props.onChange({ ...f, ports: splitList(e.currentTarget.value) })} />
      </Field>
      <Field label={t('Addresses')} hint={t('Addresses or ranges like 10.0.0.0/8, either side')}>
        <input class="input" value={(f.hosts || []).join(', ')} onChange={(e) => props.onChange({ ...f, hosts: splitList(e.currentTarget.value) })} />
      </Field>
      <Field label={t('IP version')}>
        <Seg
          value={f.ip || 0}
          onChange={(v) => props.onChange({ ...f, ip: v || undefined })}
          options={[
            [0, t('Both')],
            [4, 'IPv4'],
            [6, 'IPv6'],
          ]}
        />
      </Field>
      <Check checked={!!f.not} onChange={(v) => props.onChange({ ...f, not: v })} label={t('Everything except this')} />
    </>
  )
}

function ServerNetSettings(props: { state: NetServerState; onClose: () => void; onSaved: () => void }) {
  const [conf, setConf] = useState<NetServerConf>({ ...props.state.conf, ifaces: [...(props.state.conf.ifaces || [])], filter: { ...props.state.conf.filter } })
  const [busy, setBusy] = useState(false)
  const toggleIface = (name: string, on: boolean) => setConf({ ...conf, ifaces: on ? [...conf.ifaces, name] : conf.ifaces.filter((x) => x !== name) })
  const save = async () => {
    setBusy(true)
    if (await run(() => put(`/api/servers/${props.state.id}/netmon`, conf), t('Saved - the server follows within seconds'))) props.onSaved()
    setBusy(false)
  }
  return (
    <Modal
      title={t('Monitor settings for {name}', { name: props.state.name })}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" disabled={busy} onClick={save}>
            {t('Save')}
          </button>
        </>
      }
    >
      <Check checked={!conf.off} onChange={(v) => setConf({ ...conf, off: !v })} label={t('Watch this server')} hint={t('Applied live: nothing restarts and nobody is disconnected.')} />
      {!conf.off && (
        <>
          <Field label={t('Interfaces')} hint={t('None chosen: those with a route to the Internet.')}>
            {props.state.ifaces.length === 0 ? (
              <span class="muted">{t('The server has not listed its interfaces yet.')}</span>
            ) : (
              <div class="row wrap" style="gap:6px">
                {props.state.ifaces
                  .filter((i) => i.kind !== 'loopback')
                  .map((i) => (
                    <button type="button" class={`chip-pick ${conf.ifaces.includes(i.name) ? 'on' : ''}`} onClick={() => toggleIface(i.name, !conf.ifaces.includes(i.name))} title={(i.addrs || []).join(', ')}>
                      {i.name}
                      {i.uplink && <span class="faint">· {t('Internet')}</span>}
                      {!i.up && <span class="faint">· {t('down')}</span>}
                    </button>
                  ))}
              </div>
            )}
          </Field>
          <div class="muted" style="margin:6px 0 10px">{t('Count only some traffic (the rest is not read at all):')}</div>
          <FilterFields value={conf.filter} onChange={(filter) => setConf({ ...conf, filter })} />
        </>
      )}
    </Modal>
  )
}

// FlowTable lists connections; onFav marks the other side as a favourite.
export function FlowTable(props: { rows: NetFlow[]; showServer?: boolean; onPick?: (f: NetFlow) => void; live?: boolean }) {
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            {props.showServer && <th class="hide-sm">{t('Server')}</th>}
            <th>{t('Other side')}</th>
            <th>{t('Network')}</th>
            <th class="hide-sm">{t('Program')}</th>
            <th class="right">{t('In')}</th>
            <th class="right">{t('Out')}</th>
            {props.live && <th class="right">{t('Now')}</th>}
            <th class="hide-sm">{t('Last')}</th>
          </tr>
        </thead>
        <tbody>
          {props.rows.map((f) => (
            <tr class={props.onPick ? 'click' : ''} onClick={props.onPick ? () => props.onPick!(f) : undefined}>
              {props.showServer && <td class="hide-sm muted ellipsis" style="max-width:120px">{f.server}</td>}
              <td class="ellipsis" style="max-width:320px">
                {f.name ? <span class="site-name">{f.name}</span> : <span class="mono">{f.remote}</span>}
                {f.blocklist && (
                  <span class="badge crit" style="margin-left:6px" title={t('On the blocklist {name}', { name: f.blocklist })}>
                    {f.blocklist}
                  </span>
                )}
                {f.favorite && <span class="badge accent" style="margin-left:6px">★</span>}
                {f.scope && f.scope !== 'public' && <span class="chip" style="margin-left:6px">{scopeLabel(f.scope)}</span>}
                <div class="cell-sub ellipsis mono">
                  {f.name ? f.remote : f.local} · {f.proto}
                  {f.suspicious && (
                    <span class="badge warn" style="margin-left:6px" title={t('IANA has reports of unauthorized use of this port')}>
                      !
                    </span>
                  )}
                </div>
              </td>
              <td class="ellipsis" style="max-width:220px">
                {f.asn ? (
                  <>
                    <span>{f.org || t('Unknown owner')}</span>
                    {f.country && (
                      <span class="faint" style="margin-left:6px" title={f.country}>
                        {flag(f.country)}
                      </span>
                    )}
                    <div class="cell-sub mono">AS{f.asn}</div>
                  </>
                ) : (
                  <span class="faint">{f.country ? `${flag(f.country)} ${f.country}` : '—'}</span>
                )}
              </td>
              <td class="hide-sm">{f.program || <span class="faint">—</span>}</td>
              <td class="right num nowrap">{bytes(f.in)}</td>
              <td class="right num nowrap">{bytes(f.out)}</td>
              {props.live && <td class="right num nowrap">{f.rate_in + f.rate_out > 0 ? rate(f.rate_in + f.rate_out) : <span class="faint">—</span>}</td>}
              <td class="hide-sm nowrap muted">{f.ended ? t('closed') : <Ago ts={Math.floor(f.last / 1000)} />}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function FlowDetail(props: { flow: NetFlow; onClose: () => void }) {
  const f = props.flow
  const fav = (kind: string, value: string) => run(() => post('/api/net/favorites', { kind, value }), t('Added to favourites'))
  const row = (k: string, v: preact.ComponentChildren) => (
    <div class="row" style="align-items:flex-start">
      <span class="muted" style="width:150px;flex:none">{k}</span>
      <span style="min-width:0;word-break:break-all">{v}</span>
    </div>
  )
  return (
    <Modal title={`${f.proto.toUpperCase()} ${f.remote}`} onClose={props.onClose} wide>
      <div class="kv-list">
        {row(t('Server'), `${f.server} · ${f.local}`)}
        {row(t('Other side'), `${f.remote}${f.name ? ` (${f.name})` : ''}`)}
        {row(t('Location'), [scopeLabel(f.scope), f.country && `${flag(f.country)} ${f.country}`, f.city, f.asn ? `AS${f.asn} ${f.org}` : ''].filter(Boolean).join(' · '))}
        {row(t('Service'), f.service ? `${f.service} (${f.proto}/${f.service_port})` : t('not known'))}
        {f.suspicious && row('', <span class="warn-ink">{t('IANA has reports of unauthorized use of this port')}</span>)}
        {row(t('Program'), f.program || t('not known'))}
        {row(t('Opened'), f.opened_by === 'server' ? t('by the server') : f.opened_by === 'remote' ? t('from outside') : t('not known'))}
        {row(t('In'), `${bytes(f.in)} · ${tCount(f.pkt_in, '{n} packet', '{n} packets')}`)}
        {row(t('Out'), `${bytes(f.out)} · ${tCount(f.pkt_out, '{n} packet', '{n} packets')}`)}
        {row(t('Speed now'), `↓ ${rate(f.rate_in)} ↑ ${rate(f.rate_out)}`)}
        {row(t('Started'), dateTime(Math.floor(f.first / 1000)))}
        {row(t('Last'), dateTime(Math.floor(f.last / 1000)))}
        {f.flags && row(t('TCP flags'), <span class="mono">{f.flags}</span>)}
        {f.blocklist && row(t('Blocklist'), <span class="crit-ink">{f.blocklist}</span>)}
      </div>
      <div class="row wrap" style="margin-top:16px;gap:6px">
        <button class="btn sm" onClick={() => fav('host', f.remote_ip)}>
          ★ {t('Favourite address')}
        </button>
        {f.service && (
          <button class="btn sm" onClick={() => fav('service', f.service)}>
            ★ {t('Favourite service')}
          </button>
        )}
        {f.program && (
          <button class="btn sm" onClick={() => fav('program', f.program)}>
            ★ {t('Favourite program')}
          </button>
        )}
      </div>
    </Modal>
  )
}

function NetConnections(props: { server: number }) {
  const loc = useLocation()
  const [q, setQ] = useState(loc.query.get('q') || '')
  const [proto, setProto] = useState('')
  const [scope, setScope] = useState('')
  const [flagF, setFlag] = useState('')
  const [active, setActive] = useState(false)
  const [sort, setSort] = useState('rate')
  const [pick, setPick] = useState<NetFlow | null>(null)
  const program = loc.query.get('program') || ''
  const pace = useLivePace(3000)
  // the first 20 connections, more as the list is scrolled; each refresh asks for as many as are shown
  const [shown, showMore] = useShown([sort, q, proto, scope, flagF, program, active, props.server])
  const qs = new URLSearchParams({ sort })
  if (props.server) qs.set('server', String(props.server))
  if (q.trim()) qs.set('q', q.trim())
  if (proto) qs.set('proto', proto)
  if (scope) qs.set('scope', scope)
  if (flagF) qs.set('flag', flagF)
  if (program) qs.set('program', program)
  if (active) qs.set('active', '1')
  const key = qs.toString()
  const flows = useAsync(() => get<{ rows: NetFlow[]; total: number }>(`/api/net/flows?${key}&limit=${shown}`), [key, shown])
  usePoll(() => void flows.reload(), pace, [key])
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <select class="input" style="width:auto" value={proto} onChange={(e) => setProto(e.currentTarget.value)} aria-label={t('Protocol')}>
          <option value="">{t('All protocols')}</option>
          {['tcp', 'udp', 'icmp', 'icmpv6', 'arp', 'gre', 'esp', 'sctp'].map((p) => (
            <option value={p}>{p}</option>
          ))}
        </select>
        <select class="input" style="width:auto" value={scope} onChange={(e) => setScope(e.currentTarget.value)} aria-label={t('Location')}>
          <option value="">{t('Anywhere')}</option>
          {['public', 'local', 'loopback', 'multicast'].map((s) => (
            <option value={s}>{scopeLabel(s)}</option>
          ))}
        </select>
        <select class="input" style="width:auto" value={flagF} onChange={(e) => setFlag(e.currentTarget.value)} aria-label={t('Marked')}>
          <option value="">{t('Any mark')}</option>
          <option value="blocklist">{t('On a blocklist')}</option>
          <option value="favorite">{t('Favourites')}</option>
          <option value="suspicious">{t('Ports with reported misuse')}</option>
        </select>
        <select class="input" style="width:auto" value={sort} onChange={(e) => setSort(e.currentTarget.value)} aria-label={t('Sort')}>
          <option value="rate">{t('Busiest now')}</option>
          <option value="bytes">{t('Most bytes')}</option>
          <option value="packets">{t('Most packets')}</option>
          <option value="first">{t('Newest')}</option>
          <option value="last">{t('Last active')}</option>
        </select>
        <Check checked={active} onChange={setActive} label={t('Active now')} />
        {program && (
          <button class="chip-pick on" onClick={() => setQuery('program', null)}>
            {program} ×
          </button>
        )}
        <span class="grow" />
        <Search value={q} onInput={setQ} placeholder={t('Address, name, network, program')} />
      </div>
      {flows.error && <ErrorBox error={flows.error} retry={flows.reload} />}
      {!flows.data ? (
        <Loading />
      ) : flows.data.rows.length === 0 ? (
        <Empty title={t('No connections')}>{t('The live view holds the connections of the last hour on the servers the monitor watches.')}</Empty>
      ) : (
        <>
          <div class="muted" style="margin-bottom:8px">
            {flows.data.total > flows.data.rows.length
              ? t('{shown} of {n} connections', { shown: num(flows.data.rows.length), n: num(flows.data.total) })
              : tCount(flows.data.total, '{n} connection', '{n} connections')}
          </div>
          <FlowTable rows={flows.data.rows} showServer={!props.server} live onPick={setPick} />
          <More onMore={showMore} done={flows.data.rows.length >= flows.data.total || shown >= 5000} loading={flows.loading && flows.data.rows.length < shown} at={flows.data.rows.length} />
        </>
      )}
      {pick && <FlowDetail flow={pick} onClose={() => setPick(null)} />}
    </>
  )
}

type HistBy = 'domains' | 'asns' | 'countries' | 'programs'

function NetHistoryView(props: { server: number }) {
  const [hours, setHours] = useState(24)
  const [by, setBy] = useState<HistBy>('domains')
  const [q, setQ] = useState('')
  const srv = props.server ? `&server=${props.server}` : ''
  const days = Math.max(1, Math.ceil(hours / 24))
  const mins = useAsync(() => get<NetMinutes>(`/api/net/minutes?hours=${hours}${srv}`), [hours, props.server])
  const hist = useAsync(() => get<NetHistory>(`/api/net/history?by=${by}&days=${days}${srv}`), [by, days, props.server])
  // the step still filling would read as a sudden drop: it is left out
  const step = mins.data?.step || 60
  const points = (mins.data?.points || []).filter((p) => p.t + step <= Date.now() / 1000).map((p) => ({ t: p.t, a: (p.bi || 0) / (mins.data!.step || 60), b: (p.bo || 0) / (mins.data!.step || 60) }))
  const rows = useMemo(() => {
    const s = q.trim().toLowerCase()
    const list = hist.data?.rows || []
    return s ? list.filter((u) => `${u.key} ${u.label} ${u.country || ''}`.toLowerCase().includes(s)) : list
  }, [hist.data, q])
  const keyTitle = { domains: t('Website'), countries: t('Country'), asns: t('Network'), programs: t('Program') }[by]
  const render = { domains: domainCell, countries: countryCell, asns: asnCell, programs: undefined }[by]
  const tot = hist.data?.total
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg
          value={hours}
          onChange={setHours}
          options={[
            [1, t('1 hour')],
            [24, t('24 hours')],
            [168, t('7 days')],
            [720, t('30 days')],
          ]}
          label={t('Period')}
        />
      </div>
      <Panel n="01" title={t('Traffic')} meta={tot ? t('{in} in · {out} out', { in: bytes(tot.bi), out: bytes(tot.bo) }) : undefined}>
        {mins.error ? (
          <ErrorBox error={mins.error} retry={mins.reload} />
        ) : (
          <AreaChart
            points={points}
            fmt={rate}
            labels={[t('In'), t('Out')]}
            height={160}
            tfmt={hours > 48 ? (ts) => new Date(ts * 1000).toLocaleDateString(intlLocale(), { month: 'short', day: 'numeric' }) : undefined}
          />
        )}
      </Panel>
      <Panel
        n="02"
        title={t('By')}
        actions={
          <>
            <Seg<HistBy>
              value={by}
              onChange={setBy}
              options={[
                ['domains', t('Domains')],
                ['asns', t('Networks (AS)')],
                ['countries', t('Countries')],
                ['programs', t('Programs')],
              ]}
            />
            <Search value={q} onInput={setQ} placeholder={t('Filter')} />
          </>
        }
      >
        {hist.error && <ErrorBox error={hist.error} retry={hist.reload} />}
        {!hist.data ? <Loading /> : <UseTable rows={rows} keyTitle={keyTitle} render={render} limit={300} grow />}
      </Panel>
    </>
  )
}

// ---------------------------------------------------------------- Alerts: rules, blocklists, favourites

type AlertView = 'rules' | 'lists' | 'favorites'

export function AlertsTab(props: { servers: ServerBrief[] }) {
  const [view, setView] = useState<AlertView>('rules')
  return (
    <>
      <div class="row wrap" style="margin-bottom:14px">
        <Seg<AlertView>
          value={view}
          onChange={setView}
          options={[
            ['rules', t('Alert rules')],
            ['lists', t('Blocklists')],
            ['favorites', t('Favourites')],
          ]}
          label={t('Show')}
        />
      </div>
      <div class="callout" style="margin-bottom:14px">
        {t('Alerts only tell: they go to Events and to notifications (the Network group). Nothing is blocked or stopped by them.')}
      </div>
      {view === 'rules' && <RulesView servers={props.servers} />}
      {view === 'lists' && <ListsView />}
      {view === 'favorites' && <FavoritesView />}
    </>
  )
}

const ruleKinds: [string, string][] = [
  ['rate', 'Traffic over a speed'],
  ['packets', 'Packets over a rate'],
  ['data', 'Data in a day over an amount'],
  ['blocklist', 'A blocklisted address'],
  ['favorite', 'A favourite is active'],
  ['suspicious', 'A port with reported misuse'],
]

function ruleText(r: NetRule): string {
  const dir = { in: t('in'), out: t('out'), both: t('in and out') }[r.dir] || r.dir
  switch (r.kind) {
    case 'rate':
      return t('{dir} over {v} for {s} s', { dir, v: rate(r.threshold), s: r.seconds })
    case 'packets':
      return t('{dir} over {v} packets/s for {s} s', { dir, v: num(r.threshold), s: r.seconds })
    case 'data':
      return t('{dir} over {v} in a day', { dir, v: bytes(r.threshold) })
  }
  return t(ruleKinds.find((k) => k[0] === r.kind)?.[1] || r.kind)
}

function RulesView(props: { servers: ServerBrief[] }) {
  const rules = useAsync(() => get<NetRule[]>('/api/net/rules'))
  const [edit, setEdit] = useState<Partial<NetRule> | null>(null)
  const srvName = (id: number) => (id ? props.servers.find((s) => s.id === id)?.name || `#${id}` : t('All servers'))
  const toggle = (r: NetRule) => run(() => patch(`/api/net/rules/${r.id}`, { enabled: !r.enabled })).then(() => rules.reload())
  const remove = async (r: NetRule) => {
    if (!(await ask({ title: t('Remove the rule {name}?', { name: r.name }), body: t('Its alerts stop. Alerts it already raised stay in Events.'), danger: true, confirm: t('Remove') }))) return
    await run(() => del(`/api/net/rules/${r.id}`), t('Removed'))
    void rules.reload()
  }
  return (
    <>
      <div class="row" style="margin-bottom:12px">
        <span class="grow" />
        <button class="btn primary" onClick={() => setEdit({ kind: 'rate', dir: 'both', seconds: 10, cooldown: 600, server_id: 0, threshold: 10 << 20, name: '' })}>
          <Icon name="plus" size="sm" />
          {t('Add a rule')}
        </button>
      </div>
      {rules.error && <ErrorBox error={rules.error} retry={rules.reload} />}
      {!rules.data ? (
        <Loading />
      ) : rules.data.length === 0 ? (
        <Empty title={t('No alert rules')}>{t('A rule raises an alert when a server’s traffic passes a speed or an amount, or it talks to a blocklisted address.')}</Empty>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('Rule')}</th>
                <th>{t('When')}</th>
                <th class="hide-sm">{t('Servers')}</th>
                <th class="hide-sm">{t('Last alert')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rules.data.map((r) => (
                <tr class={r.enabled ? '' : 'faint'}>
                  <td>
                    <b>{r.name}</b>
                  </td>
                  <td>{ruleText(r)}</td>
                  <td class="hide-sm muted">{srvName(r.server_id)}</td>
                  <td class="hide-sm muted">{r.last_fired ? <Ago ts={r.last_fired} /> : t('never')}</td>
                  <td class="actions nowrap">
                    <button class="btn sm ghost" onClick={() => toggle(r)}>
                      {r.enabled ? t('Turn off') : t('Turn on')}
                    </button>
                    <button class="btn sm ghost" onClick={() => setEdit(r)} aria-label={t('Edit')}>
                      <Icon name="edit" size="sm" />
                    </button>
                    <button class="btn sm ghost" onClick={() => remove(r)} aria-label={t('Remove')}>
                      <Icon name="trash" size="sm" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {edit && (
        <RuleEditor
          rule={edit}
          servers={props.servers}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null)
            void rules.reload()
          }}
        />
      )}
    </>
  )
}

function RuleEditor(props: { rule: Partial<NetRule>; servers: ServerBrief[]; onClose: () => void; onSaved: () => void }) {
  const [r, setR] = useState<Partial<NetRule>>(props.rule)
  const unitOf = (k?: string) => (k === 'data' ? 1 << 30 : k === 'packets' ? 1 : 1 << 20)
  const [amount, setAmount] = useState(String((props.rule.threshold || 0) / unitOf(props.rule.kind)))
  const needsAmount = r.kind === 'rate' || r.kind === 'packets' || r.kind === 'data'
  const save = async () => {
    const body = { ...r, threshold: needsAmount ? Math.round(Number(amount) * unitOf(r.kind)) : 0 }
    const ok = await run(() => (r.id ? patch(`/api/net/rules/${r.id}`, body) : post('/api/net/rules', body)), t('Saved'))
    if (ok) props.onSaved()
  }
  return (
    <Modal
      title={r.id ? t('Edit the rule') : t('Add a rule')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" onClick={save}>
            {t('Save')}
          </button>
        </>
      }
    >
      <Field label={t('Name')}>
        <input class="input" value={r.name || ''} onInput={(e) => setR({ ...r, name: e.currentTarget.value })} placeholder={t('What the alert says it is')} />
      </Field>
      <Field label={t('When')}>
        <select class="input" value={r.kind} onChange={(e) => setR({ ...r, kind: e.currentTarget.value })}>
          {ruleKinds.map(([k, label]) => (
            <option value={k}>{t(label)}</option>
          ))}
        </select>
      </Field>
      {needsAmount && (
        <>
          <Field label={r.kind === 'rate' ? t('Speed (MB/s)') : r.kind === 'packets' ? t('Packets per second') : t('Amount (GB)')}>
            <input class="input" type="number" min="0" step="any" value={amount} onInput={(e) => setAmount(e.currentTarget.value)} />
          </Field>
          <Field label={t('Traffic')}>
            <Seg
              value={r.dir || 'both'}
              onChange={(dir) => setR({ ...r, dir })}
              options={[
                ['both', t('In and out')],
                ['in', t('In')],
                ['out', t('Out')],
              ]}
            />
          </Field>
        </>
      )}
      {(r.kind === 'rate' || r.kind === 'packets') && (
        <Field label={t('Over (seconds)')} hint={t('The average over this many seconds (1-600)')}>
          <input class="input" type="number" min="1" max="600" value={r.seconds} onInput={(e) => setR({ ...r, seconds: Number(e.currentTarget.value) })} />
        </Field>
      )}
      <Field label={t('Server')}>
        <select class="input" value={r.server_id || 0} onChange={(e) => setR({ ...r, server_id: Number(e.currentTarget.value) })}>
          <option value={0}>{t('All servers')}</option>
          {props.servers.map((s) => (
            <option value={s.id}>{s.name}</option>
          ))}
        </select>
      </Field>
      <Field label={t('Quiet for (minutes)')} hint={t('Before the same alert may come again')}>
        <input class="input" type="number" min="1" max="1440" value={Math.round((r.cooldown || 600) / 60)} onInput={(e) => setR({ ...r, cooldown: Number(e.currentTarget.value) * 60 })} />
      </Field>
    </Modal>
  )
}

function ListsView() {
  const lists = useAsync(() => get<NetList[]>('/api/net/lists'))
  const [edit, setEdit] = useState<{ id?: number; name: string; text: string } | null>(null)
  const save = async () => {
    if (!edit) return
    let res: NetList | undefined
    const ok = await run(async () => {
      res = edit.id ? await patch<NetList>(`/api/net/lists/${edit.id}`, { name: edit.name, ...(edit.text ? { text: edit.text } : {}) }) : await post<NetList>('/api/net/lists', { name: edit.name, text: edit.text })
    })
    if (ok) {
      toast(res?.skipped ? t('Saved: {n} ranges, {skipped} lines without an address skipped', { n: num(res.count), skipped: num(res.skipped) }) : t('Saved: {n} ranges', { n: num(res?.count) }))
      setEdit(null)
      void lists.reload()
    }
  }
  const readFile = (file: File | undefined) => {
    if (!file || !edit) return
    if (file.size > 8 << 20) return toast(t('The file is larger than 8 MB - split it'))
    void file.text().then((text) => setEdit({ ...edit, text, name: edit.name || file.name.replace(/\.[a-z]+$/i, '') }))
  }
  const remove = async (l: NetList) => {
    if (!(await ask({ title: t('Remove the blocklist {name}?', { name: l.name }), body: t('Connections are no longer marked with it.'), danger: true, confirm: t('Remove') }))) return
    await run(() => del(`/api/net/lists/${l.id}`), t('Removed'))
    void lists.reload()
  }
  return (
    <>
      <div class="row" style="margin-bottom:12px">
        <span class="muted">{t('Connections to these addresses are marked and can raise alerts. To refuse an address, block it on the Users tab.')}</span>
        <span class="grow" />
        <button class="btn primary" onClick={() => setEdit({ name: '', text: '' })}>
          <Icon name="plus" size="sm" />
          {t('Add a blocklist')}
        </button>
      </div>
      {lists.error && <ErrorBox error={lists.error} retry={lists.reload} />}
      {!lists.data ? (
        <Loading />
      ) : lists.data.length === 0 ? (
        <Empty title={t('No blocklists')}>{t('Paste a published list of bad addresses, or your own: one address or range per line.')}</Empty>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th>{t('Name')}</th>
                <th class="right">{t('Ranges')}</th>
                <th class="hide-sm">{t('Updated')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {lists.data.map((l) => (
                <tr class={l.enabled ? '' : 'faint'}>
                  <td>
                    <b>{l.name}</b>
                  </td>
                  <td class="right num">{num(l.count)}</td>
                  <td class="hide-sm muted">
                    <Ago ts={l.updated_at} />
                  </td>
                  <td class="actions nowrap">
                    <button class="btn sm ghost" onClick={() => run(() => patch(`/api/net/lists/${l.id}`, { enabled: !l.enabled })).then(() => lists.reload())}>
                      {l.enabled ? t('Turn off') : t('Turn on')}
                    </button>
                    <button class="btn sm ghost" onClick={() => setEdit({ id: l.id, name: l.name, text: '' })} aria-label={t('Edit')}>
                      <Icon name="edit" size="sm" />
                    </button>
                    <button class="btn sm ghost" onClick={() => remove(l)} aria-label={t('Remove')}>
                      <Icon name="trash" size="sm" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {edit && (
        <Modal
          title={edit.id ? t('Edit the blocklist') : t('Add a blocklist')}
          onClose={() => setEdit(null)}
          wide
          footer={
            <>
              <button class="btn ghost" onClick={() => setEdit(null)}>
                {t('Cancel')}
              </button>
              <button class="btn primary" onClick={save}>
                {t('Save')}
              </button>
            </>
          }
        >
          <Field label={t('Name')}>
            <input class="input" value={edit.name} onInput={(e) => setEdit({ ...edit, name: e.currentTarget.value })} />
          </Field>
          <Field label={t('Addresses')} hint={edit.id ? t('Leave empty to keep what the list holds; anything here replaces it.') : t('One address, CIDR range or first-last range per line; # and ; start comments.')}>
            <textarea class="input mono" rows={10} value={edit.text} onInput={(e) => setEdit({ ...edit, text: e.currentTarget.value })} placeholder={'203.0.113.7\n198.51.100.0/24\n# a comment'} />
          </Field>
          <label class="btn sm">
            <Icon name="download" size="sm" />
            {t('Read from a file')}
            <input type="file" accept=".txt,.list,.netset,.ipset,.csv,text/plain" hidden onChange={(e) => readFile(e.currentTarget.files?.[0])} />
          </label>
        </Modal>
      )}
    </>
  )
}

function FavoritesView() {
  const favs = useAsync(() => get<NetFavorite[]>('/api/net/favorites'))
  const [kind, setKind] = useState<NetFavorite['kind']>('host')
  const [value, setValue] = useState('')
  const add = async () => {
    if (await run(() => post('/api/net/favorites', { kind, value }), t('Added to favourites'))) {
      setValue('')
      void favs.reload()
    }
  }
  return (
    <>
      <div class="row wrap" style="margin-bottom:12px">
        <Seg
          value={kind}
          onChange={setKind}
          options={[
            ['host', t('Address')],
            ['service', t('Service')],
            ['program', t('Program')],
          ]}
        />
        <input
          class="input"
          style="width:260px"
          value={value}
          onInput={(e) => setValue(e.currentTarget.value)}
          onKeyDown={(e) => e.key === 'Enter' && add()}
          placeholder={kind === 'host' ? t('Address or range') : kind === 'service' ? t('e.g. https or ssh') : t('e.g. xray or sshd')}
        />
        <button class="btn primary" disabled={!value.trim()} onClick={add}>
          {t('Add')}
        </button>
      </div>
      {favs.error && <ErrorBox error={favs.error} retry={favs.reload} />}
      {!favs.data ? (
        <Loading />
      ) : favs.data.length === 0 ? (
        <Empty title={t('No favourites')}>{t('Favourites are marked with ★ in connections and history, and a rule can tell you when one is active.')}</Empty>
      ) : (
        <div class="row wrap" style="gap:6px">
          {favs.data.map((f) => (
            <span class="chip">
              <span class="faint">{kindLabel(f.kind)}</span> {f.value}
              <button class="btn sm ghost" style="height:18px;padding:0 4px" aria-label={t('Remove')} onClick={() => run(() => del(`/api/net/favorites/${f.id}`)).then(() => favs.reload())}>
                ×
              </button>
            </span>
          ))}
        </div>
      )}
    </>
  )
}

// ---------------------------------------------------------------- Recordings: captures and imported files

export function RecordingsTab(props: { servers: ServerBrief[] }) {
  const caps = useAsync(() => get<NetCapture[]>('/api/net/captures'))
  const imports = useAsync(() => get<NetImport[]>('/api/net/imports'))
  const busy = (caps.data || []).some((c) => c.state === 'asked' || c.state === 'recording' || c.state === 'uploading')
  usePoll(() => busy && void caps.reload(), 2000, [busy])
  const [start, setStart] = useState(false)
  const [open, setOpen] = useState<{ title: string; url: string } | null>(null)
  const [uploading, setUploading] = useState(false)
  const upload = async (file: File | undefined) => {
    if (!file) return
    if (file.size > 256 << 20) return toast(t('The file is larger than 256 MB'))
    setUploading(true)
    try {
      const res = await fetch(`/api/net/imports?name=${encodeURIComponent(file.name)}`, {
        method: 'POST',
        headers: { 'X-Meridian': '1', 'Content-Type': 'application/vnd.tcpdump.pcap' },
        body: file,
        credentials: 'same-origin',
      })
      const data = await res.json().catch(() => null)
      if (!res.ok) throw new Error(data?.error || res.statusText)
      toast(t('Imported: {n} packets', { n: num(data.packets) }))
      void imports.reload()
      setOpen({ title: file.name, url: `/api/net/imports/${data.id}` })
    } catch (e) {
      toast(errText(e))
    }
    setUploading(false)
  }
  const stateText = (c: NetCapture) =>
    ({
      asked: t('waiting for the server'),
      recording: t('recording'),
      uploading: c.bytes ? t('sending to the panel · {pct}%', { pct: Math.floor((c.received / Math.max(1, c.bytes)) * 100) }) : t('sending to the panel'),
      done: t('ready'),
      failed: t('failed'),
    })[c.state] || c.state
  const removeCap = async (c: NetCapture) => {
    if (!(await ask({ title: t('Remove this recording?'), body: t('The file is deleted from the panel.'), danger: true, confirm: t('Remove') }))) return
    await run(() => del(`/api/net/captures/${c.id}`), t('Removed'))
    void caps.reload()
  }
  return (
    <>
      <Panel
        n="01"
        title={t('Recordings')}
        meta={t('packet headers, never their content')}
        actions={
          <button class="btn primary sm" onClick={() => setStart(true)}>
            <Icon name="play" size="sm" />
            {t('Record')}
          </button>
        }
      >
        {caps.error && <ErrorBox error={caps.error} retry={caps.reload} />}
        {!caps.data ? (
          <Loading />
        ) : caps.data.length === 0 ? (
          <Empty title={t('No recordings')}>{t('A recording saves the headers of the packets a server sees for a while, as a PCAP file you can open here or in Wireshark.')}</Empty>
        ) : (
          <div class="table-wrap">
            <table class="t">
              <thead>
                <tr>
                  <th>{t('Server')}</th>
                  <th>{t('Started')}</th>
                  <th>{t('State')}</th>
                  <th class="right">{t('Packets')}</th>
                  <th class="right hide-sm">{t('Size')}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {caps.data.map((c) => (
                  <tr>
                    <td>
                      {c.server}
                      {c.note && <div class="cell-sub">{c.note}</div>}
                    </td>
                    <td class="nowrap muted">{dateTime(c.created_at)}</td>
                    <td>
                      <span class={`badge ${c.state === 'done' ? 'good' : c.state === 'failed' ? 'crit' : 'accent'}`}>{stateText(c)}</span>
                      {c.error && <div class="cell-sub crit-ink">{c.error}</div>}
                    </td>
                    <td class="right num">{num(c.packets)}</td>
                    <td class="right num hide-sm">{bytes(c.bytes)}</td>
                    <td class="actions nowrap">
                      {(c.state === 'asked' || c.state === 'recording') && (
                        <button class="btn sm ghost" onClick={() => run(() => post(`/api/net/captures/${c.id}/stop`), t('It stops within seconds')).then(() => caps.reload())}>
                          <Icon name="pause" size="sm" />
                          {t('Stop')}
                        </button>
                      )}
                      {c.state === 'done' && (
                        <>
                          <button class="btn sm ghost" onClick={() => setOpen({ title: `${c.server} · ${dateTime(c.created_at)}`, url: `/api/net/captures/${c.id}/analysis` })}>
                            <Icon name="eye" size="sm" />
                            {t('Open')}
                          </button>
                          <a class="btn sm ghost" href={`/api/net/captures/${c.id}/file`} download>
                            <Icon name="download" size="sm" />
                            PCAP
                          </a>
                        </>
                      )}
                      <button class="btn sm ghost" onClick={() => removeCap(c)} aria-label={t('Remove')}>
                        <Icon name="trash" size="sm" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
      <Panel
        n="02"
        title={t('Imported files')}
        meta={t('your own PCAP captures, read the monitor’s way')}
        actions={
          <label class={`btn sm ${uploading ? 'disabled' : ''}`}>
            <Icon name="plus" size="sm" />
            {uploading ? t('Reading…') : t('Import a PCAP file')}
            <input type="file" accept=".pcap,.cap,.dmp,application/vnd.tcpdump.pcap" hidden disabled={uploading} onChange={(e) => upload(e.currentTarget.files?.[0])} />
          </label>
        }
      >
        {!imports.data ? (
          <Loading />
        ) : imports.data.length === 0 ? (
          <div class="muted">{t('Classic PCAP files (not pcapng) of Ethernet, raw IP or Linux captures, up to 256 MB.')}</div>
        ) : (
          <div class="table-wrap">
            <table class="t">
              <tbody>
                {imports.data.map((x) => (
                  <tr>
                    <td>
                      <b>{x.name}</b>
                      <div class="cell-sub">{t('{packets} packets · {flows} connections · {size}', { packets: num(x.packets), flows: num(x.flows), size: bytes(x.size) })}</div>
                    </td>
                    <td class="muted nowrap">
                      <Ago ts={x.created_at} />
                    </td>
                    <td class="actions nowrap">
                      <button class="btn sm ghost" onClick={() => setOpen({ title: x.name, url: `/api/net/imports/${x.id}` })}>
                        <Icon name="eye" size="sm" />
                        {t('Open')}
                      </button>
                      <button class="btn sm ghost" aria-label={t('Remove')} onClick={() => run(() => del(`/api/net/imports/${x.id}`), t('Removed')).then(() => imports.reload())}>
                        <Icon name="trash" size="sm" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
      {start && (
        <StartRecording
          servers={props.servers}
          onClose={() => setStart(false)}
          onStarted={() => {
            setStart(false)
            void caps.reload()
          }}
        />
      )}
      {open && <AnalysisView title={open.title} url={open.url} onClose={() => setOpen(null)} />}
    </>
  )
}

function StartRecording(props: { servers: ServerBrief[]; onClose: () => void; onStarted: () => void }) {
  const [server, setServer] = useState(props.servers[0]?.id || 0)
  const [seconds, setSeconds] = useState(60)
  const [maxMB, setMaxMB] = useState(32)
  const [snap, setSnap] = useState(128)
  const [note, setNote] = useState('')
  const [filter, setFilter] = useState<NetFilter>({})
  const go = async () => {
    if (await run(() => post('/api/net/captures', { server_id: server, seconds, max_mb: maxMB, snap, note, filter }), t('The server starts recording within seconds'))) props.onStarted()
  }
  return (
    <Modal
      title={t('Record packet headers')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" disabled={!server} onClick={go}>
            {t('Record')}
          </button>
        </>
      }
    >
      <Field label={t('Server')}>
        <select class="input" value={server} onChange={(e) => setServer(Number(e.currentTarget.value))}>
          {props.servers.map((s) => (
            <option value={s.id}>{s.name}</option>
          ))}
        </select>
      </Field>
      <div class="grid two">
        <Field label={t('For (seconds)')} hint="1-600">
          <input class="input" type="number" min="1" max="600" value={seconds} onInput={(e) => setSeconds(Number(e.currentTarget.value))} />
        </Field>
        <Field label={t('At most (MB)')} hint="1-256">
          <input class="input" type="number" min="1" max="256" value={maxMB} onInput={(e) => setMaxMB(Number(e.currentTarget.value))} />
        </Field>
      </div>
      <Field label={t('Bytes kept of each packet')} hint={t('64-256: enough for the headers; the content is never kept')}>
        <input class="input" type="number" min="64" max="256" value={snap} onInput={(e) => setSnap(Number(e.currentTarget.value))} />
      </Field>
      <Field label={t('Note')}>
        <input class="input" value={note} onInput={(e) => setNote(e.currentTarget.value)} placeholder={t('Why you are recording')} />
      </Field>
      <div class="muted" style="margin:6px 0 10px">{t('Record only some packets:')}</div>
      <FilterFields value={filter} onChange={setFilter} />
    </Modal>
  )
}

type AnTab = 'flows' | 'hosts' | 'services' | 'protos' | 'countries'

function AnalysisView(props: { title: string; url: string; onClose: () => void }) {
  const an = useAsync(() => get<NetAnalysis>(props.url), [props.url])
  const [tab, setTab] = useState<AnTab>('flows')
  const [pick, setPick] = useState<NetFlow | null>(null)
  const d = an.data
  return (
    <Modal title={props.title} onClose={props.onClose} wide class="wide-xl">
      {an.error && <ErrorBox error={an.error} retry={an.reload} />}
      {!d ? (
        <Loading label={t('Reading the file…')} />
      ) : (
        <>
          <div class="kpis">
            <div class="kpi">
              <div class="v num">{num(d.packets)}</div>
              <div class="l">{t('Packets')}</div>
              <div class="s">{d.skipped ? t('{n} not IP or ARP', { n: num(d.skipped) }) : d.cut ? t('only the first were read') : t('all read')}</div>
            </div>
            <div class="kpi">
              <div class="v num">{num(d.flow_count)}</div>
              <div class="l">{t('Connections')}</div>
            </div>
            <div class="kpi">
              <div class="v num">{bytes((d.total.bi || 0) + (d.total.bo || 0))}</div>
              <div class="l">{t('Traffic')}</div>
              <div class="s">{t('{in} in · {out} out', { in: bytes(d.total.bi), out: bytes(d.total.bo) })}</div>
            </div>
            <div class="kpi">
              <div class="v num">{d.from ? `${Math.max(1, Math.round((d.to - d.from) / 1000))} s` : '—'}</div>
              <div class="l">{t('Span')}</div>
              <div class="s">{d.from ? dateTime(Math.floor(d.from / 1000)) : ''}</div>
            </div>
          </div>
          <AreaChart
            points={d.series.map((p) => ({ t: p.t, a: (p.bi || 0) / d.step, b: (p.bo || 0) / d.step }))}
            fmt={rate}
            labels={[t('In'), t('Out')]}
            height={120}
            tfmt={(ts) => new Date(ts * 1000).toLocaleTimeString(intlLocale())}
          />
          <div class="row wrap" style="margin:14px 0 10px">
            <Seg<AnTab>
              value={tab}
              onChange={setTab}
              options={[
                ['flows', t('Connections')],
                ['hosts', t('Hosts')],
                ['services', t('Services')],
                ['protos', t('Protocols')],
                ['countries', t('Countries')],
              ]}
            />
          </div>
          {tab === 'flows' && <FlowTable rows={d.flows} onPick={setPick} />}
          {tab === 'hosts' && <UseTable rows={d.hosts} keyTitle={t('Address')} render={hostCell} limit={500} grow />}
          {tab === 'services' && <UseTable rows={d.services} keyTitle={t('Service')} render={serviceCell} />}
          {tab === 'protos' && <UseTable rows={d.protos} keyTitle={t('Protocol')} render={(u) => <span class="mono">{u.key}</span>} />}
          {tab === 'countries' && <UseTable rows={d.countries} keyTitle={t('Country')} render={countryCell} />}
        </>
      )}
      {pick && <FlowDetail flow={pick} onClose={() => setPick(null)} />}
    </Modal>
  )
}
