import { Alert, DayTraffic, PanelEvent, bits, bytes, get } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate } from '../router'
import { AreaChart, BarChart, Empty, ErrorBox, Loading, PageHead, useAsync, usePoll, EVENTS } from '../ui'
import { useLang, useLivePace } from '../session'
import { EventList } from './Monitor'
import { topServers } from '../topservers'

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
        const href = a.kind === 'health_risk' ? `/monitor?tab=health&server=${a.server_id}` : a.server_id ? `/servers/${a.server_id}` : a.user_id ? `/users/${a.user_id}` : ''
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

export function Overview() {
  useLang()
  const o = useAsync(() => get<OverviewData>('/api/overview'))
  const ev = useAsync(() => get<PanelEvent[]>('/api/events?limit=8'))
  usePoll(() => void o.reload(), useLivePace(10000))
  usePoll(() => void ev.reload(), EVENTS)

  if (!o.data) return o.error ? <ErrorBox error={o.error} retry={o.reload} /> : <Loading />
  const d = o.data
  const list = topServers(d.map, SERVERS_SHOWN)
  const rates = (d.rates || []).map((r) => ({ t: r.t, a: r.rx, b: r.tx }))

  if (d.servers.total === 0)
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
            <p class="muted">{t('See every IP that connects, as which user, and where the traffic goes. Block countries or addresses on the Access page.')}</p>
          </div>
        </div>
      </>
    )

  const subParts = [tCount(d.servers.total, '{n} server', '{n} servers'), tCount(d.users, '{n} user', '{n} users')]
  if (d.paused) subParts.push(t('{n} paused', { n: d.paused }))
  if (d.out_of_data) subParts.push(t('{n} out of data', { n: d.out_of_data }))

  return (
    <>
      <PageHead
        title={t('Overview')}
        sub={subParts.join(' · ')}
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
      <div class="kpis">
        <div class="kpi">
          <div class="v">
            {d.servers.online}
            <span class="unit">/ {d.servers.total}</span>
          </div>
          <div class="l">{t('Servers online')}</div>
          <div class="s">
            {d.servers.pending
              ? t('{n} waiting for agent', { n: d.servers.pending })
              : d.servers.online === d.servers.total
                ? t('All reachable')
                : t('{n} offline', { n: d.servers.total - d.servers.online - d.servers.pending })}
          </div>
        </div>
        <div class="kpi">
          <div class="v">{d.online_ips}</div>
          <div class="l">{t('IPs connected now')}</div>
          <div class="s">{tCount(d.online_users, 'across {n} user', 'across {n} users')}</div>
        </div>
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

      <div class="grid side">
        <div>
          <section class="panel">
            <div class="ph">
              <span class="pn">01</span>
              <h2 class="h">{t('Throughput')}</h2>
              <span class="pm">{t('all servers · last 30 min')}</span>
            </div>
            <AreaChart points={rates} fmt={bits} labels={[t('Out'), t('In')]} />
          </section>
          <section class="panel">
            <div class="ph">
              <span class="pn">02</span>
              <h2 class="h">{t('Traffic')}</h2>
              <span class="pm">{t('users · 14 days')}</span>
            </div>
            <BarChart days={d.days.map((x) => ({ day: x.day, a: x.down, b: x.up }))} labels={[t('Download'), t('Upload')]} />
          </section>
        </div>
        <div>
          <section class="panel">
            <div class="ph">
              <span class="pn">03</span>
              <h2 class="h">{t('Needs attention')}</h2>
              <span class="pm">{d.alerts.length || ''}</span>
            </div>
            <div class="alerts-box">
              <AlertList alerts={d.alerts} />
            </div>
          </section>
          <section class="panel">
            <div class="ph">
              <span class="pn">04</span>
              <h2 class="h">{t('Servers')}</h2>
              <a class="pm" href="/servers">
                {t('All {n}', { n: d.map.length })}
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
                        : m.status === 'pending'
                          ? t('pending')
                          : m.status}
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
        </div>
      </div>

      <section class="panel">
        <div class="ph">
          <span class="pn">05</span>
          <h2 class="h">{t('Recent activity')}</h2>
          <a class="pm" href="/monitor?tab=events">
            {t('All events')}
          </a>
        </div>
        {ev.data ? ev.data.length ? <EventList events={ev.data} /> : <Empty title={t('No activity yet')} /> : <Loading />}
      </section>
    </>
  )
}
