import { ComponentChildren } from 'preact'
import { useMemo, useState } from 'preact/hooks'
import { AgentsUpgraded, Server, bits, bytes, size, flag, get, pct, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { useLivePace, useSession } from '../session'
import { Check, Empty, ErrorBox, Field, Loading, Meter, Modal, PageHead, Search, Seg, ask, errText, toast, toastError, useAsync, usePoll } from '../ui'
import { upgradedText } from './agentUpgrades'
import { DynamicDNSFields, isName, PanelIPv6Note, confirmCloudflare } from './DynamicDNS'
import { openConsole } from './Console'
import { restartEverywhere } from './restartAll'
import { coreNames, missingCores } from './ServerPrep'
import { countryName } from './Access'

export function statusDot(status: string) {
  return status === 'online' ? 'good' : status === 'offline' ? 'crit' : ''
}

export function StatusWord(props: { status: string }) {
  return (
    <span class="row nowrap" style="gap:8px">
      <span class={'dot ' + statusDot(props.status) + (props.status === 'online' ? ' live' : '')} />
      {props.status === 'online' ? t('Online') : props.status === 'offline' ? t('Offline') : t('Waiting for agent')}
    </span>
  )
}

const LAYOUT_KEY = 'meridian.servers.layout'
const savedLayout = (): 'classic' | 'explorer' => {
  try {
    return localStorage.getItem(LAYOUT_KEY) === 'explorer' ? 'explorer' : 'classic'
  } catch {
    return 'classic'
  }
}

export function Servers() {
  const loc = useLocation()
  const list = useAsync(() => get<Server[]>('/api/servers'))
  const [q, setQ] = useState('')
  const [sel, setSel] = useState<Set<number>>(new Set())
  const [layout, setLayoutState] = useState<'classic' | 'explorer'>(savedLayout)
  const setLayout = (v: 'classic' | 'explorer') => {
    setLayoutState(v)
    try {
      localStorage.setItem(LAYOUT_KEY, v)
    } catch {
      /* private mode: kept until the page closes */
    }
  }
  const explorer = layout === 'explorer' && (list.data || []).length > 0
  usePoll(() => void list.reload(), useLivePace(10000))
  const adding = loc.query.get('add') === '1'

  const rows = (list.data || []).filter((s) => {
    const term = q.trim().toLowerCase()
    if (!term) return true
    return [s.name, s.address, s.ipv4, s.hostname, s.country, s.city].some((x) => (x || '').toLowerCase().includes(term))
  })
  const online = (list.data || []).filter((s) => s.status === 'online').length
  const version = useSession().meta?.version
  // servers whose agent is not the panel's: all of them upgrade with one click (nobody is disconnected)
  const older = (list.data || []).filter((s) => s.agent_version && version && s.agent_version !== version)
  const upgradeAll = async () => {
    const ok = await ask({
      title: tCount(older.length, 'Upgrade the agent on {n} server?', 'Upgrade the agent on {n} servers?'),
      body: (
        <p style="margin-top:0">
          {t("Each agent downloads Rosélune {version}'s agent from this panel and restarts itself. The proxies keep running and nobody is disconnected. Offline servers upgrade as soon as they connect.", {
            version: version || '',
          })}
        </p>
      ),
      confirm: t('Upgrade agents'),
    })
    if (!ok) return
    try {
      toast(upgradedText(await post<AgentsUpgraded>('/api/agents/upgrade')))
    } catch (e) {
      toastError(e)
    }
  }

  // servers whose agent waits to be asked before it installs the cores it never had
  const lacking = (list.data || []).filter((s) => !s.guest && s.caps?.prepare && missingCores(s.prepare).length > 0)
  const chosen = (list.data || []).filter((s) => sel.has(s.id))
  const toggle = (id: number, on: boolean) =>
    setSel((x) => {
      const n = new Set(x)
      if (on) n.add(id)
      else n.delete(id)
      return n
    })

  // installMissing installs the cores the given servers lack, each from the official releases
  const installMissing = async (servers: Server[]) => {
    const can = servers.filter((s) => !s.guest && s.caps?.prepare && missingCores(s.prepare).length > 0)
    if (!can.length) {
      toast(t('None of these servers lacks proxy software it can install (that needs agent 1.4)'))
      return
    }
    const ok = await ask({
      title: tCount(can.length, 'Install the missing proxy software on {n} server?', 'Install the missing proxy software on {n} servers?'),
      body: (
        <>
          <ul style="margin:0 0 10px;padding-left:18px">
            {can.map((s) => (
              <li>
                <b>{s.name}</b>: {coreNames(missingCores(s.prepare))}
              </li>
            ))}
          </ul>
          <p class="muted" style="margin:0">
            {t('Each agent downloads them from the official releases on GitHub and checks each against its published checksum. Nothing that runs restarts and nobody is disconnected.')}
          </p>
        </>
      ),
      confirm: t('Install'),
    })
    if (!ok) return
    const failed: string[] = []
    for (const s of can) {
      try {
        await post(`/api/servers/${s.id}/actions`, { kind: 'install_cores' })
      } catch (e) {
        failed.push(`${s.name} (${errText(e)})`)
      }
    }
    toast(
      failed.length
        ? t('Not sent to: {list}', { list: failed.join(', ') })
        : tCount(can.length, "Installing on {n} server - each server's page shows the download", "Installing on {n} servers - each server's page shows the download"),
    )
    void list.reload()
  }

  // reinstallMany reinstalls the chosen servers - keeping their protocols, or starting them over
  const reinstallMany = async (clean: boolean) => {
    const can = chosen.filter((s) => !s.guest && s.caps?.reinstall)
    const left = chosen.filter((s) => !can.includes(s))
    if (!can.length) {
      toast(t('None of these servers can be reinstalled from here (that needs agent 1.4, on a server of your own)'))
      return
    }
    const protocols = can.reduce((n, s) => n + s.nodes.length, 0)
    const forwards = can.reduce((n, s) => n + s.forwards.length, 0)
    const removedText =
      protocols && forwards
        ? t('{protocols} and {forwards} are removed for good', {
            protocols: tCount(protocols, '{n} protocol', '{n} protocols'),
            forwards: tCount(forwards, '{n} forward', '{n} forwards'),
          })
        : protocols
          ? tCount(protocols, '{n} protocol is removed for good', '{n} protocols are removed for good')
          : forwards
            ? tCount(forwards, '{n} forward is removed for good', '{n} forwards are removed for good')
            : ''
    const ok = await ask({
      title: clean
        ? tCount(can.length, 'Clean reinstall of {n} server?', 'Clean reinstall of {n} servers?')
        : tCount(can.length, 'Reinstall {n} server?', 'Reinstall {n} servers?'),
      body: (
        <>
          <p style="margin-top:0">{can.map((s) => s.name).join(', ')}</p>
          {clean ? (
            <div class="callout crit">
              <Icon name="alert" size="sm" />
              <div>
                {removedText && (
                  <>
                    <b>{removedText}</b>
                    {t(' - users’ links lose them and their keys are gone.')}{' '}
                  </>
                )}
                {t('Each server starts over as if just added: the cores and everything Rosélune set up there are cleared, fresh cores come from the official releases and its setup script runs once more. Everyone connected is disconnected.')}
              </div>
            </div>
          ) : (
            <div class="callout warn">
              <Icon name="alert" size="sm" />
              <div>
                {t('Each server downloads its cores again from the official releases and sets every proxy up again from the panel - the same ports, keys and links. Everyone connected to them is disconnected for a moment, and their apps reconnect by themselves.')}
              </div>
            </div>
          )}
          {left.length > 0 && <p class="muted" style="margin:0">{t('Left out: {list} (needs agent 1.4, on a server of your own).', { list: left.map((s) => s.name).join(', ') })}</p>}
        </>
      ),
      confirm: clean ? t('Clean reinstall') : t('Reinstall'),
      danger: true,
      typed: clean ? 'clean reinstall' : undefined,
    })
    if (!ok) return
    const failed: string[] = []
    for (const s of can) {
      try {
        await post(`/api/servers/${s.id}/reinstall`, { clean, confirm: true })
      } catch (e) {
        failed.push(`${s.name} (${errText(e)})`)
      }
    }
    toast(
      failed.length
        ? t('Not sent to: {list}', { list: failed.join(', ') })
        : clean
          ? tCount(can.length, 'Starting over {n} server', 'Starting over {n} servers')
          : tCount(can.length, 'Reinstalling {n} server', 'Reinstalling {n} servers'),
    )
    setSel(new Set())
    void list.reload()
  }

  return (
    <>
      <PageHead
        title={t('Servers')}
        sub={list.data ? t('{online} of {total} online', { online, total: list.data.length }) : ' '}
        actions={
          <>
            {list.data && list.data.length > 1 && (
              <Seg
                value={layout}
                onChange={setLayout}
                options={[
                  ['classic', t('Classic')],
                  ['explorer', t('Explorer')],
                ]}
                label={t('Layout')}
              />
            )}
            {!explorer && list.data && list.data.length > 5 && <Search value={q} onInput={setQ} placeholder={t('Find a server')} />}
            {lacking.length > 0 && (
              <button type="button" class="btn" onClick={() => void installMissing(lacking)} title={t('Servers that ran before agent 1.4 get cores they never had only when you ask')}>
                <Icon name="download" size="sm" />
                {t('Install missing software ({n})', { n: lacking.length })}
              </button>
            )}
            {older.length > 0 && (
              <button type="button" class="btn" onClick={() => void upgradeAll()} title={t('{n} server(s) run an older agent than the panel ({version})', { n: older.length, version: version || '' })}>
                <Icon name="download" size="sm" />
                {t('Upgrade all agents ({n})', { n: older.length })}
              </button>
            )}
            {online > 0 && (
              <button type="button" class="btn" onClick={() => void restartEverywhere()} title={t("Restart Xray, Hysteria2, users' own servers, realm forwards and the agents on every online server")}>
                <Icon name="refresh" size="sm" />
                {t('Restart everything')}
              </button>
            )}
            <button class="btn primary" onClick={() => setQuery('add', '1')}>
              <Icon name="plus" size="sm" />
              {t('Add server')}
            </button>
          </>
        }
      />
      {list.error && !list.data && <ErrorBox error={list.error} retry={list.reload} />}
      {!list.data && !list.error && <Loading />}
      {list.data && list.data.length === 0 && (
        <Empty
          title={t('No servers yet')}
          action={
            <button class="btn primary" onClick={() => setQuery('add', '1')}>
              <Icon name="plus" size="sm" />
              {t('Add your first server')}
            </button>
          }
        >
          {t('Add a Linux server, paste one command on it, and it is ready.')}
        </Empty>
      )}
      {chosen.length > 0 && (
        <div class="bulkbar" role="region" aria-label={t('Selected servers')}>
          <b>{t('{n} selected', { n: chosen.length })}</b>
          <span class="grow" />
          <button class="btn sm" onClick={() => void installMissing(chosen)}>
            <Icon name="download" size="sm" />
            {t('Install missing software')}
          </button>
          <button class="btn sm" onClick={() => void reinstallMany(false)}>
            <Icon name="refresh" size="sm" />
            {t('Reinstall…')}
          </button>
          <button class="btn sm danger" onClick={() => void reinstallMany(true)}>
            <Icon name="trash" size="sm" />
            {t('Clean reinstall…')}
          </button>
          <button class="btn sm ghost" onClick={() => setSel(new Set())}>
            {t('Clear')}
          </button>
        </div>
      )}
      {explorer && list.data ? (
        <Explorer servers={list.data} version={version}>
          {(groups) => <ServerTable groups={groups} sel={sel} setSel={setSel} toggle={toggle} />}
        </Explorer>
      ) : (
        rows.length > 0 && <ServerTable groups={[{ key: 'all', rows }]} sel={sel} setSel={setSel} toggle={toggle} />
      )}
      {adding && (
        <AddServer
          onClose={() => {
            setQuery('add', null)
            void list.reload()
          }}
        />
      )}
    </>
  )
}

export interface ServerGroup {
  key: string
  head?: ComponentChildren
  rows: Server[]
}

// ServerTable: the servers, in groups when the Explorer groups them (a heading row before each)
function ServerTable(props: { groups: ServerGroup[]; sel: Set<number>; setSel: (f: (x: Set<number>) => Set<number>) => void; toggle: (id: number, on: boolean) => void }) {
  const { sel, setSel, toggle } = props
  const all = props.groups.flatMap((g) => g.rows)
  return (
        <div class="table-wrap">
          <table class="t">
            <thead>
              <tr>
                <th class="pick">
                  <input
                    type="checkbox"
                    aria-label={t('Select every server shown')}
                    checked={all.length > 0 && all.every((s) => sel.has(s.id))}
                    onChange={(e) => {
                      const on = e.currentTarget.checked
                      setSel((x) => {
                        const n = new Set(x)
                        for (const s of all) {
                          if (on) n.add(s.id)
                          else n.delete(s.id)
                        }
                        return n
                      })
                    }}
                  />
                </th>
                <th>{t('Server')}</th>
                <th>{t('Status')}</th>
                <th class="hide-sm">{t('Protocols')}</th>
                <th class="right">{t('Online')}</th>
                <th class="right hide-sm">{t('Now')}</th>
                <th class="hide-sm">{t('Load')}</th>
                <th class="hide-sm">{t('This cycle')}</th>
                <th class="right" aria-label={t('Console')} />
              </tr>
            </thead>
            {props.groups.map((g) => (
              <tbody>
                {g.head && (
                  <tr class="sx-grp">
                    <td colSpan={9}>{g.head}</td>
                  </tr>
                )}
              {g.rows.map((s) => (
                <tr class={'click' + (sel.has(s.id) ? ' selected' : '')} onClick={() => navigate(`/servers/${s.id}`)}>
                  <td class="pick" onClick={(e) => e.stopPropagation()}>
                    <input type="checkbox" aria-label={t('Select {name}', { name: s.name })} checked={sel.has(s.id)} onChange={(e) => toggle(s.id, e.currentTarget.checked)} />
                  </td>
                  <td>
                    <a class="cell-main" href={`/servers/${s.id}`}>
                      {s.name}
                    </a>
                    <div class="cell-sub">
                      {s.country ? flag(s.country) + ' ' : ''}
                      {s.address || s.ipv4 || s.ipv6 || t('address not reported yet')}
                    </div>
                  </td>
                  <td>
                    <StatusWord status={s.status} />
                    {s.pending_restart && <div class="cell-sub warn-ink">{t('restart needed')}</div>}
                    {s.apply_errors && <div class="cell-sub crit-ink">{t('apply error')}</div>}
                    {missingCores(s.prepare).length > 0 && <div class="cell-sub warn-ink">{t('without {names}', { names: coreNames(missingCores(s.prepare)) })}</div>}
                  </td>
                  <td class="hide-sm">
                    <div class="row wrap" style="gap:4px">
                      {s.nodes.length === 0 && <span class="faint">{t('none')}</span>}
                      {s.nodes.map((n) => (
                        <span class={'badge' + (n.enabled ? '' : ' off')} title={t('port {port}', { port: n.port })}>
                          {n.label}
                        </span>
                      ))}
                      {s.forwards.length > 0 && <span class="badge">{t('{n} fwd', { n: s.forwards.length })}</span>}
                      {s.access && s.access.policy !== 'off' && (
                        <span
                          class={'badge ' + (s.access.problem ? 'crit' : s.access.policy === 'trial' || !s.access.applied ? 'warn' : 'good')}
                          title={s.access.problem || (s.access.applied ? t('The server applied its port policy') : t('Waiting for the server to apply its port policy'))}
                        >
                          {s.access.policy === 'trial' ? t('policy trial') : t('policy')}
                        </span>
                      )}
                    </div>
                  </td>
                  <td class="right num">{s.status === 'online' ? s.online_ips : '—'}</td>
                  <td class="right hide-sm nowrap">{s.sys ? bits(s.sys.tx_rate) : '—'}</td>
                  <td class="hide-sm" style="min-width:110px">
                    {s.sys ? (
                      <div class="col" style="gap:5px">
                        <div class="row" style="gap:6px">
                          <span class="faint mini">{t('CPU')}</span>
                          <Meter pct={s.sys.cpu} label={t('CPU')} />
                        </div>
                        <div class="row" style="gap:6px">
                          <span class="faint mini">{t('MEM')}</span>
                          <Meter pct={pct(s.sys.mem_used, s.sys.mem_total)} label={t('Memory')} />
                        </div>
                      </div>
                    ) : (
                      <span class="faint">—</span>
                    )}
                  </td>
                  <td class="hide-sm nowrap">
                    {bytes(s.bw_used)}
                    {s.bw_limit > 0 && <span class="faint"> / {size(s.bw_limit)}</span>}
                  </td>
                  <td class="right">
                    {s.status === 'online' && s.caps?.console && (
                      <button
                        class="btn sm ghost"
                        title={t('Console of {name}', { name: s.name })}
                        aria-label={t('Open the console of {name}', { name: s.name })}
                        onClick={(e) => {
                          e.stopPropagation()
                          openConsole({ id: s.id, name: s.name })
                        }}
                      >
                        <Icon name="terminal" size="sm" />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
              </tbody>
            ))}
          </table>
        </div>
  )
}

// ---------------------------------------------------------------- Explorer: finding servers among many

type Only = '' | 'online' | 'offline' | 'pending' | 'attention' | 'old' | 'data' | 'expiring'
type GroupBy = 'none' | 'country' | 'status' | 'agent'
type SortBy = 'name' | 'country' | 'status' | 'online' | 'speed' | 'load' | 'data' | 'expires' | 'price'

const kindNames: Record<string, string> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  shadowsocks: 'Shadowsocks',
  hysteria2: 'Hysteria2',
  wireguard: 'WireGuard',
  socks: 'SOCKS5',
  http: 'HTTP',
  mieru: 'mieru',
  snell: 'Snell',
  anytls: 'AnyTLS',
}

const DAY = 86400000
const daysLeft = (s: Server) => (s.expires_on ? Math.floor((Date.parse(s.expires_on + 'T23:59:59') - Date.now()) / DAY) : Infinity)
const needsLook = (s: Server) => !!s.apply_errors || !!s.pending_restart || missingCores(s.prepare).length > 0
const dataShare = (s: Server) => (s.bw_limit > 0 ? s.bw_used / s.bw_limit : 0)

// the search box takes words and a few keys: cc:jp, status:offline, kind:vless, is:v6 / nat / shared / old
const searchHelp = () =>
  t('Words match the name, address, city or a protocol. Keys narrow it: cc:jp,us · status:offline · kind:vless · is:v6 · is:nat · is:shared · is:old · is:restart')
function parseSearch(q: string) {
  const out = { words: [] as string[], cc: [] as string[], status: '', kind: '', is: [] as string[] }
  for (const tok of q.trim().toLowerCase().split(/\s+/).filter(Boolean)) {
    const m = tok.match(/^(cc|country|status|kind|protocol|is|has):(.+)$/)
    if (!m) out.words.push(tok)
    else if (m[1] === 'cc' || m[1] === 'country') out.cc.push(...m[2].split(',').map((x) => x.toUpperCase()))
    else if (m[1] === 'status') out.status = m[2]
    else if (m[1] === 'kind' || m[1] === 'protocol') out.kind = m[2]
    else out.is.push(m[2])
  }
  return out
}

function Explorer(props: { servers: Server[]; version?: string; children: (groups: ServerGroup[]) => ComponentChildren }) {
  const loc = useLocation()
  const q = loc.query.get('q') || ''
  const cc = (loc.query.get('cc') || '').split(',').filter(Boolean)
  const only = (loc.query.get('only') || '') as Only
  const kind = loc.query.get('kind') || ''
  const group = (loc.query.get('group') || 'country') as GroupBy
  const sort = (loc.query.get('sort') || 'name') as SortBy
  const [folded, setFolded] = useState<Set<string>>(new Set())
  const all = props.servers
  const old = (s: Server) => !!(s.agent_version && props.version && s.agent_version !== props.version)

  const count = {
    online: all.filter((s) => s.status === 'online').length,
    offline: all.filter((s) => s.status === 'offline').length,
    pending: all.filter((s) => s.status === 'pending').length,
    attention: all.filter(needsLook).length,
    old: all.filter(old).length,
    data: all.filter((s) => dataShare(s) >= 0.8).length,
    expiring: all.filter((s) => daysLeft(s) <= 14).length,
  }
  const countries = useMemo(() => {
    const m = new Map<string, { n: number; on: number }>()
    for (const s of all) {
      const c = m.get(s.country || '') || { n: 0, on: 0 }
      c.n++
      if (s.status === 'online') c.on++
      m.set(s.country || '', c)
    }
    return [...m.entries()].sort((a, b) => b[1].n - a[1].n || a[0].localeCompare(b[0]))
  }, [all])
  const kinds = [...new Set(all.flatMap((s) => s.nodes.map((n) => n.kind)))].sort()

  const p = parseSearch(q)
  const match = (s: Server) => {
    if (cc.length && !cc.includes(s.country || '')) return false
    if (p.cc.length && !p.cc.includes((s.country || '').toUpperCase())) return false
    if (kind && !s.nodes.some((n) => n.kind === kind)) return false
    if (p.kind && !s.nodes.some((n) => n.kind === p.kind || (kindNames[n.kind] || '').toLowerCase() === p.kind)) return false
    if (p.status && !(s.status === p.status || (p.status === 'waiting' && s.status === 'pending'))) return false
    for (const f of p.is) {
      if ((f === 'v6' || f === 'ipv6') && !s.ipv6) return false
      if (f === 'v4only' && (s.ipv6 || s.ip_version === 'ipv6')) return false
      if (f === 'nat' && !s.public_ports) return false
      if (f === 'shared' && !s.guest) return false
      if (f === 'own' && s.guest) return false
      if (f === 'old' && !old(s)) return false
      if (f === 'restart' && !s.pending_restart) return false
      if (f === 'error' && !s.apply_errors) return false
      if (['online', 'offline', 'pending'].includes(f) && s.status !== f) return false
    }
    if (only === 'online' || only === 'offline' || only === 'pending') {
      if (s.status !== only) return false
    } else if (only === 'attention' && !needsLook(s)) return false
    else if (only === 'old' && !old(s)) return false
    else if (only === 'data' && dataShare(s) < 0.8) return false
    else if (only === 'expiring' && daysLeft(s) > 14) return false
    const hay = [s.name, s.address, s.ipv4, s.ipv6, s.hostname, s.country, s.city, s.note, ...s.nodes.map((n) => n.label)].map((x) => (x || '').toLowerCase())
    return p.words.every((w) => hay.some((h) => h.includes(w)))
  }
  const shown = all.filter(match)
  const order = { offline: 0, pending: 1, online: 2 } as Record<string, number>
  const by: Record<SortBy, (a: Server, b: Server) => number> = {
    name: () => 0,
    country: (a, b) => (a.country || '~').localeCompare(b.country || '~'),
    status: (a, b) => (order[a.status] ?? 3) - (order[b.status] ?? 3),
    online: (a, b) => b.online_ips - a.online_ips,
    speed: (a, b) => (b.sys?.tx_rate || 0) + (b.sys?.rx_rate || 0) - (a.sys?.tx_rate || 0) - (a.sys?.rx_rate || 0),
    load: (a, b) => (b.sys?.cpu ?? -1) - (a.sys?.cpu ?? -1),
    data: (a, b) => dataShare(b) - dataShare(a) || b.bw_used - a.bw_used,
    expires: (a, b) => daysLeft(a) - daysLeft(b),
    price: (a, b) => b.price - a.price,
  }
  const sorted = [...shown].sort((a, b) => by[sort](a, b) || a.name.localeCompare(b.name))

  const set = (k: string, v: string) => setQuery(k, v)
  const setCC = (list: string[]) => set('cc', list.join(','))
  const filtering = !!(q || cc.length || only || kind)
  const clear = () => {
    const keep = new URLSearchParams(location.search)
    for (const k of ['q', 'cc', 'only', 'kind']) keep.delete(k)
    const s = keep.toString()
    navigate(location.pathname + (s ? '?' + s : ''), { replace: true })
  }

  const summary = (rows: Server[]) => {
    const on = rows.filter((s) => s.status === 'online').length
    const now = rows.reduce((a, s) => a + (s.sys?.tx_rate || 0), 0)
    const users = rows.reduce((a, s) => a + (s.status === 'online' ? s.online_ips : 0), 0)
    return [
      tCount(rows.length, '{n} server', '{n} servers'),
      t('{n} online', { n: on }),
      users ? t('{n} connected', { n: users }) : '',
      now ? t('{rate} now', { rate: bits(now) }) : '',
    ]
      .filter(Boolean)
      .join(' · ')
  }
  const head = (key: string, title: ComponentChildren, rows: Server[]) => (
    <button
      type="button"
      class="sx-gh"
      aria-expanded={!folded.has(key)}
      onClick={() => {
        const n = new Set(folded)
        if (n.has(key)) n.delete(key)
        else n.add(key)
        setFolded(n)
      }}
    >
      <Icon name="chevron" size="sm" />
      <b>{title}</b>
      <span>{summary(rows)}</span>
      <i class="sx-gh-bar" style={{ '--on': String(rows.filter((s) => s.status === 'online').length / Math.max(1, rows.length)) } as any} />
    </button>
  )
  let groups: ServerGroup[]
  if (group === 'none') groups = [{ key: 'all', rows: sorted }]
  else {
    const keyOf = (s: Server) => (group === 'country' ? s.country || '' : group === 'status' ? s.status : s.agent_version || '')
    const keys = [...new Set(sorted.map(keyOf))]
    const statusOrder = ['offline', 'pending', 'online']
    keys.sort((a, b) =>
      group === 'status' ? statusOrder.indexOf(a) - statusOrder.indexOf(b) : group === 'agent' ? b.localeCompare(a, undefined, { numeric: true }) : a ? (b ? countryName(a).localeCompare(countryName(b)) : -1) : 1,
    )
    groups = keys.map((k) => {
      const rows = sorted.filter((s) => keyOf(s) === k)
      const title =
        group === 'country'
          ? k
            ? `${flag(k)} ${countryName(k)}`
            : t('Not placed yet')
          : group === 'status'
            ? k === 'online'
              ? t('Online')
              : k === 'offline'
                ? t('Offline')
                : t('Waiting for their agent')
            : k
              ? props.version && k !== props.version
                ? t('Agent {version} · older than the panel', { version: k })
                : t('Agent {version}', { version: k })
              : t('Agent not connected yet')
      return { key: k, head: head(k, title, rows), rows: folded.has(k) ? [] : rows }
    })
  }

  const stat = (k: Only, label: string, v: number, tone = '') => (
    <button type="button" class={'pm-stat' + (only === k ? ' on' : '') + (tone && v ? ' ' + tone : '')} onClick={() => set('only', only === k ? '' : k)} aria-pressed={only === k} disabled={!v && only !== k}>
      <b>{v}</b>
      <span>{label}</span>
    </button>
  )
  return (
    <div class="sx">
      <div class="pm-strip">
        <div class="pm-stat static">
          <b>{all.length}</b>
          <span>{t('Servers')}</span>
        </div>
        {stat('online', t('Online'), count.online)}
        {stat('offline', t('Offline'), count.offline, 'crit')}
        {stat('pending', t('Waiting'), count.pending, 'warn')}
        {stat('attention', t('Need a look'), count.attention, 'warn')}
        {stat('old', t('Older agent'), count.old)}
        {stat('data', t('Data 80%+'), count.data, 'warn')}
        {stat('expiring', t('Ends in 14 days'), count.expiring, 'warn')}
      </div>
      {countries.length > 1 && (
        <div class="sx-cc" role="group" aria-label={t('Countries')}>
          {countries.map(([c, v]) => (
            <button
              type="button"
              class={cc.includes(c) ? 'on' : ''}
              onClick={(e) => setCC(cc.includes(c) ? cc.filter((x) => x !== c) : e.shiftKey || e.metaKey || e.ctrlKey ? [...cc, c] : [c])}
              title={
                cc.length
                  ? t('{place}: {on} of {total} online', { place: c ? countryName(c) : t('Not placed yet'), on: v.on, total: v.n })
                  : t('{place}: {on} of {total} online (shift-click to add more)', { place: c ? countryName(c) : t('Not placed yet'), on: v.on, total: v.n })
              }
            >
              <span class="sx-cc-f">{c ? flag(c) : '·'}</span>
              <span class="sx-cc-c">{c || '—'}</span>
              <span class="sx-cc-n">{v.n}</span>
              <i style={{ '--on': String(v.on / v.n) } as any} />
            </button>
          ))}
        </div>
      )}
      <div class="sx-tools">
        <Search value={q} onInput={(v) => set('q', v)} placeholder={t('Name, place… or cc:jp kind:vless is:v6')} />
        <span class="sx-help" title={searchHelp()} aria-label={searchHelp()}>
          <Icon name="info" size="sm" />
        </span>
        <div class="pm-kinds" role="group" aria-label={t('Has the protocol')}>
          {kinds.map((k) => (
            <button type="button" class={kind === k ? 'on' : ''} onClick={() => set('kind', kind === k ? '' : k)}>
              {kindNames[k] || k}
            </button>
          ))}
        </div>
        <span class="grow" />
        <label class="sx-sel">
          <span>{t('Group')}</span>
          <select class="input sm" value={group} onChange={(e) => set('group', e.currentTarget.value === 'country' ? '' : e.currentTarget.value)}>
            <option value="country">{t('By country')}</option>
            <option value="status">{t('By status')}</option>
            <option value="agent">{t('By agent version')}</option>
            <option value="none">{t('No groups')}</option>
          </select>
        </label>
        <label class="sx-sel">
          <span>{t('Order')}</span>
          <select class="input sm" value={sort} onChange={(e) => set('sort', e.currentTarget.value === 'name' ? '' : e.currentTarget.value)}>
            <option value="name">{t('Name')}</option>
            <option value="country">{t('Country')}</option>
            <option value="status">{t('Offline first')}</option>
            <option value="online">{t('Most connected')}</option>
            <option value="speed">{t('Busiest now')}</option>
            <option value="load">{t('Highest CPU')}</option>
            <option value="data">{t('Most data used')}</option>
            <option value="expires">{t('Ends soonest')}</option>
            <option value="price">{t('Most expensive')}</option>
          </select>
        </label>
      </div>
      {filtering && (
        <p class="pm-note">
          {t('{shown} of {total} servers.', { shown: shown.length, total: all.length })}{' '}
          <button type="button" class="linkish" onClick={clear}>
            {t('Show all')}
          </button>
          {' · '}
          <span class="faint">{t("this view's link keeps the filters")}</span>
        </p>
      )}
      {shown.length ? props.children(groups) : <Empty title={t('No server matches')}>{t('Try fewer filters, or a word from its name, address or city.')}</Empty>}
    </div>
  )
}

/** How to write the ports a server's provider forwards. */
export const portsHint = () =>
  t("As the provider lists them, e.g. 20000-20019. Where the provider's number differs from the server's, write public:server - e.g. 40001-40010:10001-10010 or 10022:22. Add /tcp or /udp if only one is forwarded. Protocols and forwards then use only these ports, and links carry the provider's numbers.")

function AddServer(props: { onClose: () => void }) {
  const [shared, setShared] = useState(false)
  const [name, setName] = useState('')
  const [address, setAddress] = useState('')
  const [nat, setNat] = useState(false)
  const [ports, setPorts] = useState('')
  const [cf, setCf] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const submit = async (e: Event) => {
    e.preventDefault()
    if (cf && !(await confirmCloudflare(address.trim()))) return
    setBusy(true)
    setErr('')
    try {
      const r = await post<{ server: Server; install: string }>(
        '/api/servers',
        shared
          ? { name: name.trim(), address: address.trim(), shared: true }
          : {
              name: name.trim(),
              address: address.trim(),
              public_ports: nat ? ports.trim() : '',
              ddns_cloudflare: cf && isName(address.trim()),
            },
      )
      navigate(shared ? `/servers/${r.server.id}` : `/servers/${r.server.id}?setup=1`)
    } catch (e) {
      setErr(errText(e))
      setBusy(false)
    }
  }

  return (
    <Modal
      title={t('Add a server')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="add-server" disabled={busy || !name.trim()}>
            {busy ? <span class="spin" /> : shared ? t('Add and show the share code') : t('Add and show me what to do')}
          </button>
        </>
      }
    >
      <form id="add-server" onSubmit={submit}>
        {err && <ErrorBox error={err} />}
        <Seg
          value={shared ? 'shared' : 'own'}
          onChange={(v) => setShared(v === 'shared')}
          options={[
            ['own', t('My own server')],
            ['shared', t('Shared with me')],
          ]}
        />
        {shared ? (
          <p class="muted">
            {t('A server someone else runs with Rosélune, who shares it with you: you get a share code to send them, and once they paste it, you set up your own protocols and users on it. Its console, upgrades and country rule stay theirs.')}
          </p>
        ) : (
          <>
            <PanelIPv6Note />
            <p class="muted" style="margin-top:0">
              {t('Any Linux server you rent (a VPS) works. Give it a name - next you get one command to paste on it, and this page follows along until it is ready.')}
            </p>
          </>
        )}
        <Field label={t('Name')} hint={t('Shown to your users, e.g. “Tokyo 1”.')}>
          <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} required autoFocus />
        </Field>
        <Field label={t('Address users connect to')} hint={t("The server's domain or IP. Leave empty to use the IP the server reports. An IP here also places the server on the map (DB-IP).")}>
          <input
            class="input mono"
            value={address}
            placeholder={t('optional')}
            onInput={(e) => setAddress(e.currentTarget.value)}
            autoComplete="off"
            spellcheck={false}
          />
        </Field>
        {!shared && (
          <>
            <DynamicDNSFields address={address} cloudflare={cf} setCloudflare={setCf} />
            <Check checked={nat} onChange={setNat} label={t('Its provider decides the ports')} hint={t('NAT servers, LXC and Incus containers: only the ports the provider forwards reach the server.')} />
            {nat && (
              <Field label={t('Ports from the provider')} hint={portsHint()}>
                <input class="input mono" value={ports} placeholder="20000-20019" onInput={(e) => setPorts(e.currentTarget.value)} autoComplete="off" spellcheck={false} required />
              </Field>
            )}
          </>
        )}
      </form>
    </Modal>
  )
}
