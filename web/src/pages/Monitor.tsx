import { useEffect, useRef, useState } from 'preact/hooks'
import { SpeedView, bits, get, ServerBrief, SERVERS_BRIEF } from '../api'
import { t } from '../i18n.ts'
import { navigate, useLocation } from '../router'
import { ErrorBox, Loading, PageHead, Search, Seg, Tabs, useAsync, usePoll, useResource } from '../ui'
import { useLivePace } from '../session'
import { History, LiveGraph, LiveRow } from './LiveGraph'
import { LiveList, updown } from './LiveList'
import { Rolling } from '../motion'
import { movedToAudit } from '../moved.ts'
import { lazyPage } from '../lazy'
import { BlockIPModal } from './Records'

// ---------------------------------------------------------------- page

// What moves by itself: who is online, Ping, and the packet-level tools - Network (now, connections,
// history, read from packet headers), its Alerts and Recordings, off until the supervisor turns the
// network monitor on. What is looked up afterwards - visited sites, addresses, events, health - is in
// Audit, and the old links lead there.
type Tab = 'live' | 'ping' | 'network' | 'alerts' | 'recordings'

const tabNames: Tab[] = ['live', 'ping', 'network', 'alerts', 'recordings']

const NetworkTab = lazyPage<{ servers: ServerBrief[] }>(() => import('./Network'), 'NetworkTab')
const AlertsTab = lazyPage<{ servers: ServerBrief[] }>(() => import('./Network'), 'AlertsTab')
const RecordingsTab = lazyPage<{ servers: ServerBrief[] }>(() => import('./Network'), 'RecordingsTab')
const PingTab = lazyPage<{ servers: ServerBrief[] }>(() => import('./Ping'), 'PingTab')

export function Monitor() {
  const loc = useLocation()
  const raw = loc.query.get('tab') || 'live'
  const moved = movedToAudit(loc.query)
  useEffect(() => {
    if (moved) navigate(moved, { replace: true })
  }, [moved])
  const tab: Tab = tabNames.includes(raw as Tab) ? (raw as Tab) : 'live'
  const servers = useResource<ServerBrief[]>(SERVERS_BRIEF)
  if (moved) return null
  return (
    <>
      <PageHead title={t('Monitor')} sub={t('Who is online, and how the connections are, right now.')} />
      <Tabs<Tab>
        value={tab}
        onChange={(next) => navigate(location.pathname + (next === 'live' ? '' : `?tab=${next}`), { replace: true })}
        tabs={[
          ['live', t('Online now')],
          ['ping', t('Ping')],
          ['network', t('Network')],
          ['alerts', t('Alerts')],
          ['recordings', t('Recordings')],
        ]}
      />
      <div class="tab-pane" key={tab}>
        {tab === 'live' && <LiveTab servers={servers.data || []} />}
        {tab === 'ping' && <PingTab servers={servers.data || []} />}
        {tab === 'network' && <NetworkTab servers={servers.data || []} />}
        {tab === 'alerts' && <AlertsTab servers={servers.data || []} />}
        {tab === 'recordings' && <RecordingsTab servers={servers.data || []} />}
      </div>
    </>
  )
}

// LiveNow is the part of /api/overview the Live tab shows: what all servers' network carries now.
interface LiveNow {
  rx: number
  tx: number
}

const whole = (n: number) => String(Math.round(n))

const VIEW_KEY = 'meridian.live.view'

// LiveTab: everyone connected now. Sessions (LiveGraph) draws users and the servers they are on, the
// busiest first, to find someone among many; the list groups by user - each user's speed (all servers
// and protocols, counted once), and under them each address once, with its protocols and speeds.
function LiveTab(props: { servers: ServerBrief[] }) {
  const live = useAsync(() => get<LiveRow[]>('/api/live'))
  // live=1: while this tab is open, the servers send their speeds twice a second (livespeed.go)
  const speed = useAsync(() => get<SpeedView>('/api/live/speed?live=1'))
  const now = useAsync(() => get<LiveNow>('/api/overview'))
  const [q, setQ] = useState('')
  const [block, setBlock] = useState<LiveRow | null>(null)
  const [view, setViewState] = useState<'sessions' | 'list'>(() => (localStorage.getItem(VIEW_KEY) === 'list' ? 'list' : 'sessions'))
  const setView = (v: 'sessions' | 'list') => {
    setViewState(v)
    try {
      localStorage.setItem(VIEW_KEY, v)
    } catch {
      /* private mode */
    }
  }
  const pace = useLivePace(5000)
  // the speeds: as often as the servers send them for this tab, else at the usual pace
  const speedPace = speed.data?.live_ms ? Math.min(pace, Math.max(500, speed.data.live_ms)) : pace
  // each user's speed over the last three minutes, while the page is open (the sparklines)
  const history = useRef<History>(new Map())
  useEffect(() => {
    const users = speed.data?.users || []
    const seen = new Set<number>()
    const t = performance.now()
    const add = (id: number, v: number) => {
      const h = (history.current.get(id) || []).filter((x) => t - x.t < 200_000)
      history.current.set(id, [...h, { t, v }])
    }
    for (const u of users) {
      add(u.user_id, u.up + u.down)
      seen.add(u.user_id)
    }
    for (const [id, h] of history.current) {
      if (seen.has(id)) continue
      if (h.some((x) => x.v > 0)) add(id, 0)
      else history.current.delete(id)
    }
  }, [speed.data])
  usePoll(() => {
    void live.reload()
    void now.reload()
  }, pace)
  usePoll(() => void speed.reload(), speedPace)
  if (!live.data) return live.error ? <ErrorBox error={live.error} retry={live.reload} /> : <Loading />
  const sp = speed.data
  const term = q.trim().toLowerCase()
  const rows = live.data.filter((r) => !term || [r.ip, r.user, r.server, r.protocol, r.country, r.city, r.org].some((x) => (x || '').toLowerCase().includes(term)))
  const usersOnline = new Set(live.data.map((r) => r.user_id)).size
  const over = new Set(live.data.filter((r) => r.ip_limit > 0 && r.user_ips > r.ip_limit).map((r) => r.user_id)).size
  return (
    <>
      <div class="kpis">
        <div class="kpi">
          <Rolling class="v num" value={usersOnline} say={whole} />
          <div class="l">{t('Users online')}</div>
          <div class="s">{over > 0 ? <span class="crit-ink">{t('{n} over their IP limit', { n: over })}</span> : t('with at least one connection')}</div>
        </div>
        <div class="kpi">
          <Rolling class="v num" value={new Set(live.data.map((r) => r.ip)).size} say={whole} />
          <div class="l">{t('Addresses online')}</div>
          <div class="s">{t('one per address, as IP limits count')}</div>
        </div>
        <div class="kpi">
          {sp ? <Rolling class="v num" value={sp.down} say={bits} /> : <div class="v num">—</div>}
          <div class="l">{t('Users downloading')}</div>
          <div class="s">{t('all users, each counted once')}</div>
        </div>
        <div class="kpi">
          {sp ? <Rolling class="v num" value={sp.up} say={bits} /> : <div class="v num">—</div>}
          <div class="l">{t('Users uploading')}</div>
          <div class="s">{t('all users, each counted once')}</div>
        </div>
      </div>
      {sp && sp.unmeasured.length > 0 && (
        <div class="callout warn" style="margin-bottom:12px">
          {t('Speed is not measured on {servers}: their agent is older. Upgrade it (server page › More actions › Upgrade agent - nobody is disconnected).', {
            servers: sp.unmeasured.join(', '),
          })}
        </div>
      )}
      <div class="row wrap" style="margin-bottom:12px">
        <span class="muted grow" style="font-size:12.5px">
          {speedPace < pace ? t('Speeds update every {n} s while this page is open', { n: speedPace / 1000 }) : t('Updates every {n} s', { n: pace / 1000 })}
          {sp ? ` · ${t("speed over each server's last {n} s", { n: sp.interval })}` : ''}
          {now.data && (
            <span title={t("What every server's network carries now. A proxy pass counts on both its servers - the users' speed above counts each user once.")}>
              {' '}
              · {t("servers' network")} {updown(now.data.rx, now.data.tx)}
            </span>
          )}
        </span>
        <Seg
          value={view}
          onChange={setView}
          options={[
            ['sessions', t('Sessions')],
            ['list', t('List')],
          ]}
          label={t('Show')}
        />
        {view === 'list' && <Search value={q} onInput={setQ} placeholder={t('User, IP, server, place…')} />}
      </div>
      {view === 'sessions' ? (
        <LiveGraph rows={live.data} speed={sp} servers={props.servers} history={history.current} pace={speedPace} onBlock={setBlock} />
      ) : (
        <LiveList rows={rows} speed={sp} any={live.data.length > 0} term={term} onBlock={setBlock} />
      )}
      {block && <BlockIPModal ip={block.ip} onClose={() => setBlock(null)} onSaved={live.reload} />}
    </>
  )
}

