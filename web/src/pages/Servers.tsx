import '../drawbridge.css' // the route map's styles and the chips and tiles that share them: with the pages that use them
import { ComponentChildren } from 'preact'
import { useEffect, useMemo, useRef, useState } from 'preact/hooks'
import { AgentsUpgraded, SERVERS_BRIEF, Server, ServerBrief, bits, bytes, size, flag, pct, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { useLivePace, useSession } from '../session'
import { Check, Empty, ErrorBox, Field, Menu, Meter, Modal, More, PageHead, Search, Seg, Skeleton, ask, errText, toast, toastError, usePoll, useResource, useShown } from '../ui'
import { upgradedText } from './agentUpgrades'
import { TuneSteps, allSteps, startTune, tuneReady } from './Tune'
import { stepLabel } from '../tuning.ts'
import { DynamicDNSFields, isName, PanelIPv6Note, confirmCloudflare } from './DynamicDNS'
import { openConsole } from './consoleStore'
import { restartEverywhere } from './restartAll'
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

// cores a server's agent waits to be asked to install, as a sentence: "Xray and Hysteria"
const coreList = (titles: string[] = []) => {
  const names = titles.map((x) => x.split(' ')[0])
  return names.length > 1 ? names.slice(0, -1).join(', ') + t(' and ') + names[names.length - 1] : names[0] || ''
}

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
const daysLeft = (s: ServerBrief) => (s.expires_on ? Math.floor((Date.parse(s.expires_on + 'T23:59:59') - Date.now()) / DAY) : Infinity)
const needsLook = (s: ServerBrief) => !!s.apply_errors || !!s.pending_restart || (s.missing || []).length > 0 || !!s.access?.problem
const dataShare = (s: ServerBrief) => (s.bw_limit > 0 ? s.bw_used / s.bw_limit : 0)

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

// what the page was last left showing: the table or small cards, and how it groups when its link
// does not say (a convenience only - the link still wins)
function saved(key: string, ok: string[], fallback: string): string {
  try {
    const v = localStorage.getItem(key)
    if (v && ok.includes(v)) return v
  } catch {
    /* a convenience only */
  }
  return fallback
}
function keep(key: string, v: string) {
  try {
    localStorage.setItem(key, v)
  } catch {
    /* a convenience only */
  }
}

export interface ServerGroup {
  key: string
  title?: ComponentChildren
  summary?: string
  rows: ServerBrief[]
}

// Servers: one list for any number of servers. The chips on top are the counts and the filters at once;
// the search takes words and keys; the list groups and sorts as asked, and its address keeps all of it.
// It asks for the light view (ServerBrief) at the live pace - the server's own page has the rest.
export function Servers() {
  const loc = useLocation()
  const list = useResource<ServerBrief[]>(SERVERS_BRIEF)
  usePoll(() => void list.reload(), useLivePace(10000))
  const [sel, setSel] = useState<Set<number>>(new Set())
  const [folded, setFolded] = useState<Set<string>>(new Set())
  const [view, setViewState] = useState<'table' | 'cards'>(() => saved('meridian.servers.view', ['table', 'cards'], 'table') as 'table' | 'cards')
  const setView = (v: 'table' | 'cards') => {
    setViewState(v)
    keep('meridian.servers.view', v)
  }
  // the group the jump bar shows as the one at the top of the page
  const [at, setAt] = useState('')
  const adding = loc.query.get('add') === '1'
  const version = useSession().meta?.version
  const all = list.data || []

  const q = loc.query.get('q') || ''
  const only = (loc.query.get('only') || '') as Only
  const group = (loc.query.get('group') || saved('meridian.servers.group', ['none', 'country', 'status', 'agent'], 'none')) as GroupBy
  const sort = (loc.query.get('sort') || 'name') as SortBy
  const set = (k: string, v: string) => setQuery(k, v)
  const old = (s: ServerBrief) => !!(s.agent_version && version && s.agent_version !== version)

  // servers whose agent is not the panel's: all of them upgrade with one click (nobody is disconnected)
  const older = all.filter(old)
  const online = all.filter((s) => s.status === 'online').length
  const lacking = all.filter((s) => !s.guest && s.caps?.prepare && (s.missing || []).length > 0)
  const chosen = all.filter((s) => sel.has(s.id))
  const toggle = (id: number, on: boolean) =>
    setSel((x) => {
      const n = new Set(x)
      if (on) n.add(id)
      else n.delete(id)
      return n
    })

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

  // installMissing installs the cores the given servers lack, each from the official releases
  const installMissing = async (servers: ServerBrief[]) => {
    const can = servers.filter((s) => !s.guest && s.caps?.prepare && (s.missing || []).length > 0)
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
                <b>{s.name}</b>: {coreList(s.missing)}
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
    const forwards = can.reduce((n, s) => n + s.forwards, 0)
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

  // what is shown: the chip, the search, the order and the groups
  const count = {
    online,
    offline: all.filter((s) => s.status === 'offline').length,
    pending: all.filter((s) => s.status === 'pending').length,
    attention: all.filter(needsLook).length,
    old: older.length,
    data: all.filter((s) => dataShare(s) >= 0.8).length,
    expiring: all.filter((s) => daysLeft(s) <= 14).length,
  }
  const p = parseSearch(q)
  const match = (s: ServerBrief) => {
    if (p.cc.length && !p.cc.includes((s.country || '').toUpperCase())) return false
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
  const by: Record<SortBy, (a: ServerBrief, b: ServerBrief) => number> = {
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
  const sorted = useMemo(() => [...shown].sort((a, b) => by[sort](a, b) || a.name.localeCompare(b.name)), [list.data, q, only, sort])
  const summary = (rows: ServerBrief[]) => {
    const on = rows.filter((s) => s.status === 'online').length
    const users = rows.reduce((a, s) => a + (s.status === 'online' ? s.online_ips : 0), 0)
    return [tCount(rows.length, '{n} server', '{n} servers'), t('{n} online', { n: on }), users ? tCount(users, '{n} device', '{n} devices') : ''].filter(Boolean).join(' · ')
  }
  let groups: ServerGroup[]
  if (group === 'none') groups = [{ key: 'all', rows: sorted }]
  else {
    const keyOf = (s: ServerBrief) => (group === 'country' ? s.country || '' : group === 'status' ? s.status : s.agent_version || '')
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
              ? version && k !== version
                ? t('Agent {version} · older than the panel', { version: k })
                : t('Agent {version}', { version: k })
              : t('Agent not connected yet')
      return { key: k, title, summary: summary(rows), rows }
    })
  }
  // the figures on top count and filter: a click shows only those servers, another shows all again
  const stat = (k: Only, label: string, v: number, tone = '') => (
    <button type="button" class={'pm-stat' + (only === k ? ' on' : '') + (tone && v ? ' ' + tone : '')} onClick={() => set('only', only === k ? '' : k)} aria-pressed={only === k} disabled={!v && only !== k}>
      <b>{v}</b>
      <span>{label}</span>
    </button>
  )
  const filtering = !!(q || only)
  const grouped = group !== 'none' && groups.length > 1
  const anyOpen = groups.some((g) => !folded.has(g.key))
  const jumpTo = (key: string) => {
    if (folded.has(key))
      setFolded((x) => {
        const n = new Set(x)
        n.delete(key)
        return n
      })
    setAt(key)
    requestAnimationFrame(() =>
      document.querySelector(`[data-group="${CSS.escape(key)}"]`)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' }),
    )
  }
  const jumpBar = useRef<HTMLDivElement>(null)
  // the bar follows the page: the group whose heading is nearest the top
  useEffect(() => {
    if (!grouped) return
    const io = new IntersectionObserver(
      (es) => {
        const top = es.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0]
        if (top) setAt((top.target as HTMLElement).dataset.group || '')
      },
      { rootMargin: '-120px 0px -60% 0px' },
    )
    for (const el of document.querySelectorAll<HTMLElement>('[data-group]')) io.observe(el)
    return () => io.disconnect()
  }, [grouped, group, view, groups.map((g) => g.key).join(), folded.size])
  useEffect(() => {
    const el = jumpBar.current?.querySelector<HTMLElement>(`[data-jump="${CSS.escape(at)}"]`)
    if (el && jumpBar.current) jumpBar.current.scrollTo({ left: el.offsetLeft - 40, behavior: 'smooth' })
  }, [at])

  return (
    <>
      <PageHead
        title={t('Servers')}
        actions={
          <>
            {(older.length > 0 || lacking.length > 0 || online > 0) && (
              <Menu label={t('Actions on every server')}>
                <div class="who">{t('Every server')}</div>
                <button disabled={!older.length} onClick={() => void upgradeAll()}>
                  <Icon name="download" size="sm" />
                  {older.length ? t('Upgrade all agents ({n})', { n: older.length }) : t('Every agent is up to date')}
                </button>
                {lacking.length > 0 && (
                  <button onClick={() => void installMissing(lacking)}>
                    <Icon name="download" size="sm" />
                    {t('Install missing software ({n})', { n: lacking.length })}
                  </button>
                )}
                <button disabled={!online} onClick={() => void restartEverywhere()}>
                  <Icon name="refresh" size="sm" />
                  {t('Restart everything')}
                </button>
              </Menu>
            )}
            <a class="btn" href="/audit?tab=servers">
              {t('Change settings')}
            </a>
            <button class="btn primary" onClick={() => setQuery('add', '1')}>
              <Icon name="plus" size="sm" />
              {t('Add server')}
            </button>
          </>
        }
      />
      {list.error && !list.data && <ErrorBox error={list.error} retry={list.reload} />}
      {!list.data && !list.error && (
        <div class="panel">
          <Skeleton lines={6} />
        </div>
      )}
      {list.data && all.length === 0 && (
        <div class="panel">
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
        </div>
      )}
      {all.length > 0 && (
        <>
          <div class="pm-strip">
            <div class="pm-stat static">
              <b>{all.length}</b>
              <span>{t('Servers')}</span>
            </div>
            {stat('online', t('Online'), count.online)}
            {stat('offline', t('Offline'), count.offline, 'crit')}
            {count.pending > 0 && stat('pending', t('Waiting'), count.pending, 'warn')}
            {stat('attention', t('Need a look'), count.attention, 'warn')}
            {count.old > 0 && stat('old', t('Older agent'), count.old)}
            {count.data > 0 && stat('data', t('Data 80%+'), count.data, 'warn')}
            {count.expiring > 0 && stat('expiring', t('Ends in 14 days'), count.expiring, 'warn')}
          </div>
          <div class="sx-tools">
            <Search value={q} onInput={(v) => set('q', v)} placeholder={t('Name, place… or cc:jp kind:vless is:v6')} />
            <span class="sx-help" title={searchHelp()} aria-label={searchHelp()}>
              <Icon name="info" size="sm" />
            </span>
            <span class="grow" />
            <label class="sx-sel">
              <span>{t('Group')}</span>
              <select
                class="input sm"
                value={group}
                onChange={(e) => {
                  const v = e.currentTarget.value
                  keep('meridian.servers.group', v)
                  set('group', v === 'none' ? '' : v)
                }}
              >
                <option value="none">{t('No groups')}</option>
                <option value="country">{t('By country')}</option>
                <option value="status">{t('By status')}</option>
                <option value="agent">{t('By agent version')}</option>
              </select>
            </label>
            <Seg
              value={view}
              onChange={setView}
              label={t('View')}
              options={[
                ['table', t('Table')],
                ['cards', t('Cards')],
              ]}
            />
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
          {chosen.length > 0 && (
            <div class="bulkbar" role="region" aria-label={t('Selected servers')}>
              <b>{t('{n} selected', { n: chosen.length })}</b>
              {chosen.length < shown.length && (
                <button class="btn sm ghost" onClick={() => setSel(new Set(shown.map((s) => s.id)))}>
                  {t('Select all {n} shown', { n: shown.length })}
                </button>
              )}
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
          {filtering && (
            <p class="pm-note">
              {t('{shown} of {total} servers.', { shown: shown.length, total: all.length })}{' '}
              <button
                type="button"
                class="linkish"
                onClick={() => {
                  const keep = new URLSearchParams(location.search)
                  for (const k of ['q', 'only']) keep.delete(k)
                  const s = keep.toString()
                  navigate(location.pathname + (s ? '?' + s : ''), { replace: true })
                }}
              >
                {t('Show all')}
              </button>
              {' · '}
              <span class="faint">{t("this view's link keeps the filters")}</span>
            </p>
          )}
          {grouped && shown.length > 0 && (
            <nav class="proto-jump" aria-label={t('Go to a group')}>
              <div class="proto-jump-list" ref={jumpBar}>
                {groups.map((g) => (
                  <button type="button" data-jump={g.key} class={'chip-pick proto-jump-s' + (at === g.key ? ' on' : '')} onClick={() => jumpTo(g.key)}>
                    <span class={'dot ' + (g.rows.some((x) => x.status === 'offline') ? 'crit' : g.rows.every((x) => x.status === 'online') ? 'good' : 'warn')} />
                    {g.title}
                    <small>{g.rows.length}</small>
                  </button>
                ))}
              </div>
              <button type="button" class="btn sm ghost proto-jump-fold" onClick={() => setFolded(anyOpen ? new Set(groups.map((g) => g.key)) : new Set())}>
                <Icon name="chevron" size="sm" />
                {anyOpen ? t('Fold all') : t('Unfold all')}
              </button>
            </nav>
          )}
          <div>
            {shown.length ? (
              <ServerTable
                cards={view === 'cards'}
                groups={groups}
                folded={folded}
                fold={(k) =>
                  setFolded((x) => {
                    const n = new Set(x)
                    if (n.has(k)) n.delete(k)
                    else n.add(k)
                    return n
                  })
                }
                sel={sel}
                setSel={setSel}
                toggle={toggle}
                version={version}
              />
            ) : (
              <Empty title={t('No server matches')}>{t('Try fewer filters, or a word from its name, address or city.')}</Empty>
            )}
          </div>
        </>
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

// ServerTable: the servers, under a heading per group when they are grouped. A long list draws a page
// at a time and more as it is scrolled (useShown).
function ServerTable(props: {
  cards?: boolean
  groups: ServerGroup[]
  folded: Set<string>
  fold: (key: string) => void
  sel: Set<number>
  setSel: (f: (x: Set<number>) => Set<number>) => void
  toggle: (id: number, on: boolean) => void
  version?: string
}) {
  const { sel, setSel, toggle } = props
  const all = props.groups.flatMap((g) => g.rows)
  const [n, more] = useShown([all.length, props.groups.length], 40)
  let left = n
  if (props.cards) {
    return (
      <div class="scards-wrap">
        {props.groups.map((g) => {
          const open = !props.folded.has(g.key)
          const rows = open ? g.rows.slice(0, Math.max(0, left)) : []
          left -= rows.length
          return (
            <div class="sc-grp" data-group={g.title ? g.key : undefined}>
              {g.title && (
                <button type="button" class="sx-gh" aria-expanded={open} onClick={() => props.fold(g.key)}>
                  <Icon name="chevron" size="sm" />
                  <b>{g.title}</b>
                  <span>{g.summary}</span>
                  <i class="sx-gh-bar" style={{ '--on': String(g.rows.filter((x) => x.status === 'online').length / Math.max(1, g.rows.length)) } as any} />
                </button>
              )}
              {rows.length > 0 && (
                <div class="scards">
                  {rows.map((s) => (
                    <ServerCard s={s} picked={sel.has(s.id)} toggle={toggle} old={!!(s.agent_version && props.version && s.agent_version !== props.version)} />
                  ))}
                </div>
              )}
            </div>
          )
        })}
        <More onMore={more} done={left > 0 || n >= all.length} at={n} />
      </div>
    )
  }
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
                    const next = new Set(x)
                    for (const s of all) {
                      if (on) next.add(s.id)
                      else next.delete(s.id)
                    }
                    return next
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
        {props.groups.map((g) => {
          const open = !props.folded.has(g.key)
          const rows = open ? g.rows.slice(0, Math.max(0, left)) : []
          left -= rows.length
          return (
            <tbody data-group={g.title ? g.key : undefined}>
              {g.title && (
                <tr class="sx-grp">
                  <td colSpan={9}>
                    <button type="button" class="sx-gh" aria-expanded={open} onClick={() => props.fold(g.key)}>
                      <Icon name="chevron" size="sm" />
                      <b>{g.title}</b>
                      <span>{g.summary}</span>
                      <i class="sx-gh-bar" style={{ '--on': String(g.rows.filter((x) => x.status === 'online').length / Math.max(1, g.rows.length)) } as any} />
                    </button>
                  </td>
                </tr>
              )}
              {rows.map((s) => (
                <ServerRow s={s} picked={sel.has(s.id)} toggle={toggle} old={!!(s.agent_version && props.version && s.agent_version !== props.version)} />
              ))}
            </tbody>
          )
        })}
      </table>
      <More onMore={more} done={left > 0 || n >= all.length} at={n} />
    </div>
  )
}

// problemLine is the one thing about a server that wants a look, if any, under its status
function problemLine(s: ServerBrief, old: boolean) {
  return s.apply_errors ? (
    <div class="cell-sub crit-ink">{t('apply error')}</div>
  ) : s.pending_restart ? (
    <div class="cell-sub warn-ink">{t('restart needed')}</div>
  ) : (s.missing || []).length > 0 ? (
    <div class="cell-sub warn-ink">{t('without {names}', { names: coreList(s.missing) })}</div>
  ) : s.access?.problem ? (
    <div class="cell-sub crit-ink" title={s.access.problem}>
      {t('port policy problem')}
    </div>
  ) : old ? (
    <div class="cell-sub">{t('older agent')}</div>
  ) : null
}

// ServerCard: one server as a small card, like the Protocols page's - its state as the edge, its
// place, its protocols, who is on it now and how busy it is. The card opens the server's page.
function ServerCard(props: { s: ServerBrief; picked: boolean; old: boolean; toggle: (id: number, on: boolean) => void }) {
  const s = props.s
  const nodes = s.nodes.filter((x) => !x.pass_only)
  const edge = s.status === 'offline' ? ' broken' : s.status === 'pending' ? ' off' : ''
  return (
    <div class={'proto scard' + edge + (props.picked ? ' chosen' : '')} onClick={() => navigate(`/servers/${s.id}`)}>
      <div class="head">
        <span class={'dot ' + statusDot(s.status) + (s.status === 'online' ? ' live' : '')} title={s.status === 'online' ? t('Online') : s.status === 'offline' ? t('Offline') : t('Waiting for agent')} />
        <a class="scard-name" href={`/servers/${s.id}`} onClick={(e) => e.stopPropagation()}>
          {s.name}
        </a>
        <span class="grow" />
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
        <input type="checkbox" aria-label={t('Select {name}', { name: s.name })} checked={props.picked} onClick={(e) => e.stopPropagation()} onChange={(e) => props.toggle(s.id, e.currentTarget.checked)} />
      </div>
      <div class="cell-sub scard-where">
        {s.country ? flag(s.country) + ' ' : ''}
        {s.city ? s.city + ' · ' : ''}
        {s.address || s.ipv4 || s.ipv6 || t('address not reported yet')}
      </div>
      {problemLine(s, props.old)}
      <div class="row wrap" style="gap:4px">
        {nodes.length === 0 && <span class="faint mini">{t('no protocols yet')}</span>}
        {nodes.slice(0, 4).map((n) => (
          <span class={'badge' + (n.enabled ? '' : ' off')} title={t('port {port}', { port: n.port })}>
            {n.label}
          </span>
        ))}
        {nodes.length > 4 && (
          <span class="badge" title={nodes.slice(4).map((n) => n.label).join(', ')}>
            +{nodes.length - 4}
          </span>
        )}
        {s.forwards > 0 && <span class="badge">{t('{n} fwd', { n: s.forwards })}</span>}
      </div>
      <div class="scard-nums">
        <span>
          <b>{s.status === 'online' ? s.online_ips : '—'}</b>
          {t('online')}
        </span>
        <span>
          <b>{s.sys ? bits(s.sys.tx_rate) : '—'}</b>
          {t('now')}
        </span>
        <span>
          <b>{bytes(s.bw_used)}</b>
          {s.bw_limit > 0 ? t('of {size}', { size: size(s.bw_limit) }) : t('this cycle')}
        </span>
      </div>
      {s.sys && (
        <div class="scard-meters">
          <span class="faint mini">{t('CPU')}</span>
          <Meter pct={s.sys.cpu} label={t('CPU')} />
          <span class="faint mini">{t('MEM')}</span>
          <Meter pct={pct(s.sys.mem_used, s.sys.mem_total)} label={t('Memory')} />
        </div>
      )}
    </div>
  )
}

function ServerRow(props: { s: ServerBrief; picked: boolean; old: boolean; toggle: (id: number, on: boolean) => void }) {
  const s = props.s
  const nodes = s.nodes.filter((x) => !x.pass_only)
  return (
    <tr class={'click' + (props.picked ? ' selected' : '')} onClick={() => navigate(`/servers/${s.id}`)}>
      <td class="pick" onClick={(e) => e.stopPropagation()}>
        <input type="checkbox" aria-label={t('Select {name}', { name: s.name })} checked={props.picked} onChange={(e) => props.toggle(s.id, e.currentTarget.checked)} />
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
        {problemLine(s, props.old)}
      </td>
      <td class="hide-sm">
        <div class="row wrap" style="gap:4px">
          {nodes.length === 0 && <span class="faint">{t('none')}</span>}
          {nodes.slice(0, 3).map((n) => (
            <span class={'badge' + (n.enabled ? '' : ' off')} title={t('port {port}', { port: n.port })}>
              {n.label}
            </span>
          ))}
          {nodes.length > 3 && (
            <span class="badge" title={nodes.slice(3).map((n) => n.label).join(', ')}>
              +{nodes.length - 3}
            </span>
          )}
          {s.forwards > 0 && <span class="badge">{t('{n} fwd', { n: s.forwards })}</span>}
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
  )
}

/** How to write the ports a server's provider forwards. */
export const portsHint = () =>
  t("As the provider lists them, e.g. 20000-20019. Where the provider's number differs from the server's, write public:server - e.g. 40001-40010:10001-10010 or 10022:22. Add /tcp or /udp if only one is forwarded. Protocols and forwards then use only these ports, and links carry the provider's numbers.")

/** Whether the last server was added with the one-click setup. */
const SETUP_NEW = 'rl-setup-new'

function AddServer(props: { onClose: () => void }) {
  const [shared, setShared] = useState(false)
  const [name, setName] = useState('')
  const [address, setAddress] = useState('')
  const [nat, setNat] = useState(false)
  const [ports, setPorts] = useState('')
  const [cf, setCf] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [setup, setSetup] = useState(() => localStorage.getItem(SETUP_NEW) === '1')
  const [steps, setSteps] = useState(allSteps)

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
      if (!shared) localStorage.setItem(SETUP_NEW, setup ? '1' : '')
      if (!shared && setup) {
        // the server is there already: what the setup refuses is told, and can be done on its page
        await startTune(r.server.id, steps).then(
          (x) => {
            const bad = x.steps.find((y) => y.state === 'failed')
            if (bad) toast(`${stepLabel(bad.key)}: ${bad.detail}`)
          },
          (e) => toast(`${t('One-click setup')}: ${errText(e)}`),
        )
      }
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
          <button class="btn primary" form="add-server" disabled={busy || !name.trim() || (!shared && setup && !tuneReady(steps))}>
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
            <Check checked={setup} onChange={setSetup} label={t('One-click setup')} hint={t('BBR + fq, fail2ban, SSH on a high port and by keys only - done once it connects; what it has already is skipped.')} />
            {setup && <TuneSteps value={steps} onChange={setSteps} disabled={busy} />}
            <p class="faint" style="margin-bottom:0">
              {t('Once it is connected, it protects itself the way you chose for new servers under Security › Protection.')}
            </p>
          </>
        )}
      </form>
    </Modal>
  )
}
