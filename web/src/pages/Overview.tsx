// Overview: how everything is, at a glance - whether anything needs you, four figures, the traffic, the
// servers that matter most now and what happened lately. Each thing is said once; the rest is a click
// away. It loads in steps: the figures and alerts first (one light request), the activity only when it
// is scrolled to.

import { useEffect, useState } from 'preact/hooks'
import { Alert, DayTraffic, PanelEvent, bits, bytes } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { lazyPage } from '../lazy'
import { navigate } from '../router'
import { useLang, useLivePace, useTone } from '../session'
import { topServers } from '../topservers'
import { AreaChart, BarChart, Defer, EVENTS, Empty, ErrorBox, PageHead, Seg, Skeleton, useResource, usePoll } from '../ui'
import { EventList } from './events'

interface OverviewData {
  servers: { total: number; online: number; pending: number }
  rx: number
  tx: number
  users: number
  paused: number
  out_of_data: number
  online_users: number
  online_ips: number
  today: DayTraffic
  alerts: Alert[]
  rates: { t: number; rx: number; tx: number }[] | null
  days: DayTraffic[]
  map: { id: number; name: string; status: string; rx: number; tx: number; online: number }[]
}

const SantaMap = lazyPage(() => import('./SantaMap'), 'SantaMap')

// the servers the overview lists: enough to see what matters, however many there are
const SERVERS_SHOWN = 8

export function AlertList(props: { alerts: Alert[] }) {
  useLang()
  if (props.alerts.length === 0)
    return (
      <div class="li">
        <span class="dot good" />
        <span class="grow">{t('Everything is running. Nothing needs you right now.')}</span>
      </div>
    )
  return (
    <div class="list">
      {props.alerts.map((a) => {
        const href = a.kind === 'health_risk' ? `/audit?tab=health&server=${a.server_id}` : a.server_id ? `/servers/${a.server_id}` : a.user_id ? `/users/${a.user_id}` : ''
        return (
          <a class={'li' + (href ? ' click' : '')} href={href || undefined}>
            <span class={'dot ' + (a.level === 'crit' ? 'crit' : a.level === 'warn' ? 'warn' : '')} />
            <span class="grow">{a.message}</span>
            {href && <Icon name="forward" size="sm" class="faint" />}
          </a>
        )
      })}
    </div>
  )
}

function Welcome() {
  return (
    <>
      <PageHead title={t('Welcome')} sub={t('Three steps and your first users are online.')} />
      <div class="steps">
        <div class="step">
          <span class="pn">01</span>
          <b>{t('Add a server')}</b>
          <p class="muted">{t('Any Linux VPS. Give it a name and its address, then paste one command on it - the panel walks you through it.')}</p>
          <button class="btn primary" onClick={() => navigate('/servers?add=1')}>
            <Icon name="plus" size="sm" />
            {t('Add server')}
          </button>
        </div>
        <div class="step">
          <span class="pn">02</span>
          <b>{t('Add protocols and users')}</b>
          <p class="muted">{t('Pick protocols on the Protocols page - only combinations that work can be saved. Then add users: each gets a link for their apps and a sign-in to see their own usage.')}</p>
        </div>
        <div class="step">
          <span class="pn">03</span>
          <b>{t('Watch it')}</b>
          <p class="muted">{t('See every IP that connects, as which user, and where the traffic goes. Block countries or addresses on the Security page.')}</p>
        </div>
      </div>
    </>
  )
}

// the page's shape while its figures are on the way, so nothing jumps when they come
function OverviewSkeleton() {
  return (
    <>
      <PageHead title={t('Overview')} sub=" " />
      <div class="kpis">
        {[0, 1, 2, 3].map(() => (
          <div class="kpi">
            <Skeleton lines={2} />
          </div>
        ))}
      </div>
      <div class="grid side">
        <section class="panel">
          <Skeleton height={150} />
        </section>
        <section class="panel">
          <Skeleton lines={4} />
        </section>
      </div>
    </>
  )
}

// Traffic: one chart, two spans - what moves now, and what users used day by day.
function Traffic(props: { d: OverviewData }) {
  const [span, setSpan] = useState<'now' | 'days'>('now')
  const rates = (props.d.rates || []).map((r) => ({ t: r.t, a: r.rx, b: r.tx }))
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">01</span>
        <h2 class="h">{t('Traffic')}</h2>
        <span class="pm">
          <Seg<'now' | 'days'>
            value={span}
            onChange={setSpan}
            label={t('Period')}
            options={[
              ['now', t('all servers · last 30 min')],
              ['days', t('users · 14 days')],
            ]}
          />
        </span>
      </div>
      {span === 'now' ? (
        <AreaChart points={rates} fmt={bits} labels={[t('Out'), t('In')]} />
      ) : (
        <BarChart days={props.d.days.map((x) => ({ day: x.day, a: x.down, b: x.up }))} labels={[t('Download'), t('Upload')]} />
      )}
    </section>
  )
}

function ServerList(props: { d: OverviewData }) {
  const list = topServers(props.d.map, SERVERS_SHOWN)
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">03</span>
        <h2 class="h">{t('Servers')}</h2>
        <a class="pm" href="/servers">
          {t('All {n}', { n: props.d.map.length })}
        </a>
      </div>
      <div class="list">
        {list.shown.map((m) => (
          <a class="li click" href={`/servers/${m.id}`}>
            <span class={'dot ' + (m.status === 'online' ? 'good' : m.status === 'offline' ? 'crit' : '')} />
            <span class="grow ellipsis">{m.name}</span>
            <span class="muted nowrap">
              {m.status === 'online'
                ? t('{n} online · {rate}', { n: m.online, rate: bits(m.tx) })
                : m.status === 'offline'
                  ? t('offline')
                  : t('pending')}
            </span>
          </a>
        ))}
        {list.more > 0 && (
          <a class="li click muted" href="/servers">
            <span class="grow">{tCount(list.more, '{n} more server', '{n} more servers')}</span>
            <Icon name="forward" size="sm" class="faint" />
          </a>
        )}
      </div>
    </section>
  )
}

// Activity: what happened lately - fetched once it is scrolled to.
function Activity() {
  const ev = useResource<PanelEvent[]>('/api/events?limit=8', 60_000)
  usePoll(() => void ev.reload(), EVENTS)
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">04</span>
        <h2 class="h">{t('Recent activity')}</h2>
        <a class="pm" href="/audit?tab=events">
          {t('All events')}
        </a>
      </div>
      {ev.data ? ev.data.length ? <EventList events={ev.data} /> : <Empty title={t('No activity yet')} /> : <Skeleton lines={5} />}
    </section>
  )
}

export function Overview() {
  useLang()
  const tone = useTone()
  const o = useResource<OverviewData>('/api/overview')
  usePoll(() => void o.reload(), useLivePace(10000))

  if (!o.data) return o.error ? <ErrorBox error={o.error} retry={o.reload} /> : <OverviewSkeleton />
  const d = o.data
  if (d.servers.total === 0) return <Welcome />

  // the line under the title: whether anything needs you, then the people
  const crit = d.alerts.some((a) => a.level === 'crit')
  const state = d.alerts.length === 0 ? t('Everything is running') : tCount(d.alerts.length, '{n} thing needs you', '{n} things need you')
  const people = [tCount(d.users, '{n} user', '{n} users')]
  if (d.paused) people.push(t('{n} paused', { n: d.paused }))
  if (d.out_of_data) people.push(t('{n} out of data', { n: d.out_of_data }))

  const head = (
    <PageHead
      kind="page-hero"
      over={<Today />}
      title={t('Overview')}
      sub={
        <span class="row wrap" style="gap:6px 14px">
          <span class="row" style="gap:7px">
            <span class={'dot ' + (d.alerts.length === 0 ? 'good live' : crit ? 'crit' : 'warn')} />
            <span class={d.alerts.length === 0 ? '' : crit ? 'crit-ink' : 'warn-ink'}>{state}</span>
          </span>
          <span>{people.join(' · ')}</span>
        </span>
      }
      actions={
        <>
          <a class="btn" href="/users?add=1">
            <Icon name="plus" size="sm" />
            {t('User')}
          </a>
          <a class="btn" href="/servers?add=1">
            <Icon name="plus" size="sm" />
            {t('Server')}
          </a>
        </>
      }
    />
  )
  const figures = (
    <div class="kpis">
      <a class="kpi" href="/servers">
        <div class="v">
          {d.servers.online}
          <span class="unit">/ {d.servers.total}</span>
        </div>
        <div class="l">{t('Servers online')}</div>
        <div class={'s' + (d.servers.total - d.servers.online - d.servers.pending > 0 ? ' crit-ink' : '')}>
          {d.servers.pending
            ? t('{n} waiting for agent', { n: d.servers.pending })
            : d.servers.online === d.servers.total
              ? t('All reachable')
              : t('{n} offline', { n: d.servers.total - d.servers.online - d.servers.pending })}
        </div>
      </a>
      <a class="kpi" href="/monitor">
        <div class="v">{d.online_ips}</div>
        <div class="l">{t('IPs connected now')}</div>
        <div class="s">{tCount(d.online_users, 'across {n} user', 'across {n} users')}</div>
      </a>
      <div class="kpi">
        <div class="v">{bits(d.tx)}</div>
        <div class="l">{t('Throughput now')}</div>
        <div class="s">{t('in {rate}', { rate: bits(d.rx) })}</div>
      </div>
      <div class="kpi">
        <div class="v">{bytes(d.today.up + d.today.down)}</div>
        <div class="l">{t('Today')}</div>
        <div class="s">
          ↓ {bytes(d.today.down)} · ↑ {bytes(d.today.up)}
        </div>
      </div>
    </div>
  )
  const attention = (
    <section class="panel ov-need">
      <div class="ph">
        <span class="pn">02</span>
        <h2 class="h">{t('Needs attention')}</h2>
        <span class="pm">{d.alerts.length || ''}</span>
      </div>
      <div class="alerts-box">
        <AlertList alerts={d.alerts} />
      </div>
    </section>
  )

  // Silent Night lays the page out its own way: the world with Santa on his round fills the window,
  // and the rest follows in bands as wide as the page
  if (tone === 'silentnight')
    return (
      <div class="ov">
        <section class="ov-world">
          <div class="sn-heaven" aria-hidden="true">
            <i />
            <i />
          </div>
          <div class="ov-top">
            {head}
            {figures}
          </div>
          <SantaMap />
        </section>
        {d.alerts.length > 0 && attention}
        <ServerList d={d} />
        <Traffic d={d} />
        <Defer height={240}>{() => <Activity />}</Defer>
      </div>
    )

  return (
    <>
      {head}
      {figures}

      <div class="grid side">
        <Traffic d={d} />
        {attention}
      </div>

      <div class="grid side">
        <ServerList d={d} />
        <Defer height={240}>{() => <Activity />}</Defer>
      </div>
    </>
  )
}

// Today is the date and the time above the overview's title, where a look shows it ("17 · XII · 2026 —
// 14:32"), kept to the minute.
const ROMAN = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'XI', 'XII']
function Today() {
  const [d, setD] = useState(() => new Date())
  useEffect(() => {
    const id = window.setInterval(() => setD(new Date()), 15000)
    return () => window.clearInterval(id)
  }, [])
  const two = (n: number) => String(n).padStart(2, '0')
  return <>{`${d.getDate()} · ${ROMAN[d.getMonth()]} · ${d.getFullYear()} — ${two(d.getHours())}:${two(d.getMinutes())}`}</>
}
