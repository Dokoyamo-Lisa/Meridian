import { useState } from 'preact/hooks'
import { AccessView, PanelEvent, Forward, Place, Server, bits, bytes, size, date, del, duration, flag, get, patch, pct, post } from '../api'
import { intlLocale, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { AreaChart, Ago, Check, Code, Crumb, Empty, ErrorBox, Field, Loading, Menu, Meter, Modal, PageHead, Seg, Toggle, ask, errText, run, toast, useAsync, usePoll, SECONDARY, EVENTS, Defer, Skeleton, useResource } from '../ui'
import { useLivePace } from '../session'
import { EventList } from './events'
import { HealthCard } from './Health'
import { ProtocolCard, waitAction } from './Protocols'
import { StatusWord, portsHint } from './Servers'
import { ScanButton, ServerSetup } from './Setup'
import { CountryPicker, countryName } from './Access'
import { RouteNotes } from './RouteNotes'
import { PanelLinkCard } from './PanelLink'
import { DynamicDNSCard, DynamicDNSFields, isName, confirmCloudflare } from './DynamicDNS'
import { openConsole } from './consoleStore'
import { ShareCodeBox, SharingPanel } from './Sharing'
import { SecurityModePanel } from './SecurityMode'
import { ServerAllowlistPanel } from './Allowlist'
import { ServerPolicyPanel } from './PortPolicy'
import { PrepSummary, PrepareCard, ReinstallDialog, SetupScriptPanel } from './ServerPrep'

interface Metric {
  t: number
  cpu: number
  mem: number
  disk: number
  load: number
  rx: number
  tx: number
  tcp: number
  online: number
}

const disruptive = (what: string, who = t('Everyone connected through Xray on this server')) => (
  <>
    <p style="margin-top:0">{what}</p>
    <div class="callout warn">
      <Icon name="alert" size="sm" />
      <div>{t('{who} is disconnected for a moment and their apps reconnect by themselves.', { who })}</div>
    </div>
  </>
)

// ConnectedIPs: how many addresses were connected over the last day - fetched once it is scrolled to.
function ConnectedIPs(props: { id: number }) {
  const metrics = useResource<Metric[]>(`/api/servers/${props.id}/metrics?hours=24`)
  usePoll(() => void metrics.reload(), SECONDARY, [props.id])
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">04</span>
        <h2 class="h">{t('Connected IPs')}</h2>
        <span class="pm">{t('last 24 h')}</span>
      </div>
      {metrics.data ? (
        <AreaChart
          points={metrics.data.map((x) => ({ t: x.t, a: x.online }))}
          fmt={(v) => String(Math.round(v))}
          labels={[t('Online')]}
          tfmt={(ts) => new Date(ts * 1000).toLocaleTimeString(intlLocale(), { hour: '2-digit', minute: '2-digit' })}
        />
      ) : (
        <Skeleton height={150} />
      )}
    </section>
  )
}

// ServerActivity: the server's latest events - fetched once it is scrolled to.
function ServerActivity(props: { id: number }) {
  const events = useResource<PanelEvent[]>(`/api/events?server=${props.id}&limit=15`)
  usePoll(() => void events.reload(), EVENTS, [props.id])
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">10</span>
        <h2 class="h">{t('Activity')}</h2>
        <a class="pm" href={`/monitor?tab=events&server=${props.id}`}>
          {t('All events')}
        </a>
      </div>
      {events.data ? events.data.length ? <EventList events={events.data} /> : <Empty title={t('No activity yet')} /> : <Skeleton lines={5} />}
    </section>
  )
}

export function ServerPage(props: { id: number }) {
  const loc = useLocation()
  const res = useAsync(() => get<{ server: Server; install: string; share_code?: string }>(`/api/servers/${props.id}`), [props.id])
  const [editing, setEditing] = useState(false)
  const [fwdModal, setFwdModal] = useState<{ fwd?: Forward } | null>(null)
  const [install, setInstall] = useState('')
  const [shareCode, setShareCode] = useState('')
  const [reinstall, setReinstall] = useState<'' | 'keep' | 'clean'>('')
  usePoll(() => void res.reload(), useLivePace(10000), [props.id])

  if (!res.data) return res.error ? <><Crumb href="/servers" label={t('Servers')} /><ErrorBox error={res.error} retry={res.reload} /></> : <Loading />
  const srv = res.data.server
  const sys = srv.sys
  const xray = srv.cores?.xray

  const action = async (kind: string, title: string, body: preact.ComponentChildren, label: string, danger = false) => {
    if (!(await ask({ title, body, confirm: label, danger }))) return
    try {
      const r = await post<{ id: number }>(`/api/servers/${srv.id}/actions`, { kind })
      toast(t('Sent to the server'))
      const out = await waitAction(r.id, 180000)
      if (out.status === 'done') toast(out.output || t('Done'))
      else toast((out.status === 'failed' ? t('Failed: ') : '') + (out.output || out.status))
      void res.reload()
    } catch (e) {
      toast(errText(e))
    }
  }

  const rotate = async () => {
    if (srv.guest) {
      const ok = await ask({
        title: t('Make a new share code?'),
        body: <p style="margin-top:0">{t('The old code - and the share its owner made with it - stop working: they must share {name} with you again, with the new code.', { name: srv.name })}</p>,
        confirm: t('New share code'),
        danger: true,
      })
      if (!ok) return
      await run(async () => {
        const r = await post<{ share_code: string }>(`/api/servers/${srv.id}/rotate-token`)
        setShareCode(r.share_code)
      })
      return
    }
    const ok = await ask({
      title: t('Rotate the agent token?'),
      body: (
        <p style="margin-top:0">
          {t('The agent on {name} stops being able to talk to the panel until you run the new install command on it. Traffic keeps flowing in the meantime - only management pauses. Use this if the old command leaked.', { name: srv.name })}
        </p>
      ),
      confirm: t('Rotate token'),
      danger: true,
    })
    if (!ok) return
    await run(async () => {
      const r = await post<{ install: string }>(`/api/servers/${srv.id}/rotate-token`)
      setInstall(r.install)
    })
  }

  const remove = async () => {
    if (srv.guest) {
      const ok = await ask({
        title: t('Leave {name}?', { name: srv.name }),
        body: (
          <p style="margin-top:0">
            {t("Everything this panel runs on {name} - your protocols, users and forwards there - is removed, and your users on it are disconnected. The server stays its owner's; to use it again they must share it with you again.", { name: srv.name })}
          </p>
        ),
        confirm: t('Leave server'),
        danger: true,
        typed: srv.name,
      })
      if (ok && (await run(() => del(`/api/servers/${srv.id}`), t('You left {name}', { name: srv.name })))) navigate('/servers')
      return
    }
    const ok = await ask({
      title: t('Delete {name}?', { name: srv.name }),
      body: (
        <p style="margin-top:0">
          {t('The agent removes everything Rosélune set up on the server (protocols, forwards, firewall rules) and uninstalls itself. Everyone using this server is disconnected. History stays in the panel.')}
        </p>
      ),
      confirm: t('Delete server'),
      danger: true,
      typed: srv.name,
    })
    if (ok && (await run(() => del(`/api/servers/${srv.id}`), t('{name} deleted', { name: srv.name })))) navigate('/servers')
  }

  const rates = (srv.rates || []).map((r) => ({ t: r.t, a: r.tx, b: r.rx }))

  return (
    <>
      <PageHead
        crumb={<Crumb href="/servers" label={t('Servers')} />}
        title={srv.name}
        sub={
          <span class="row wrap" style="gap:14px">
            <StatusWord status={srv.status} />
            {srv.country && (
              <span>
                {flag(srv.country)} {[srv.city, srv.country].filter(Boolean).join(', ')}
              </span>
            )}
            <span class="mono">{srv.address || srv.ipv4 || srv.ipv6 || '—'}</span>
            {srv.guest && (
              <span class="badge accent" title={t("Its owner's panel keeps the console, the upgrades, the country rule and relaying")}>
                {t('shared with you')}
              </span>
            )}
          </span>
        }
        actions={
          <>
            {srv.status === 'online' && srv.caps?.console && (
              <button class="btn" onClick={() => openConsole({ id: srv.id, name: srv.name })} title={t('A root shell on this server, in the panel')}>
                <Icon name="terminal" size="sm" />
                {t('Console')}
              </button>
            )}
            <button class="btn" onClick={() => setEditing(true)}>
              <Icon name="edit" size="sm" />
              {t('Edit')}
            </button>
            <Menu label={t('More actions')}>
              {srv.status === 'online' && (
                <>
                  <button onClick={() => action('restart_xray', t('Restart Xray?'), disruptive(t('Xray restarts on {name}. Only needed when the panel says a restart is pending.', { name: srv.name })), t('Restart Xray'), true)}>
                    <Icon name="refresh" size="sm" />
                    {t('Restart Xray…')}
                  </button>
                  {!srv.guest && (
                    <button
                      disabled={!srv.caps?.restart_all}
                      title={srv.caps?.restart_all ? undefined : t('Needs agent 1.3.1 or later - upgrade the agent first (nobody is disconnected by that)')}
                      onClick={() =>
                        action(
                          'restart_all',
                          t('Restart everything on {name}?', { name: srv.name }),
                          disruptive(
                            t("Xray, Hysteria2, every user's own server (mieru, Snell, AnyTLS) and the realm forwards restart once - with everything that waited for a restart - and then the agent restarts too. Use it after upgrading the agent, so strict mode counts long connections as they happen."),
                            t('Everyone connected to this server'),
                          ),
                          t('Restart everything'),
                          true,
                        )
                      }
                    >
                      <Icon name="refresh" size="sm" />
                      {t('Restart everything…')}
                    </button>
                  )}
                  {!srv.guest && (
                  <button onClick={() => action('upgrade_xray', t('Upgrade Xray?'), disruptive(t('{name} switches to the Xray version set in Settings. Xray restarts once.', { name: srv.name })), t('Upgrade Xray'), true)}>
                    <Icon name="download" size="sm" />
                    {t('Upgrade Xray…')}
                  </button>
                  )}
                  {!srv.guest && srv.nodes.some((n) => n.kind === 'hysteria2') && (
                    <button
                      onClick={() =>
                        action(
                          'upgrade_hysteria',
                          t('Upgrade Hysteria?'),
                          disruptive(t('{name} switches to the Hysteria version set in Settings. Each Hysteria2 protocol restarts once.', { name: srv.name }), t('Everyone connected through Hysteria2 on this server')),
                          t('Upgrade Hysteria'),
                          true,
                        )
                      }
                    >
                      <Icon name="download" size="sm" />
                      {t('Upgrade Hysteria…')}
                    </button>
                  )}
                  {!srv.guest && srv.nodes.some((n) => n.kind === 'mieru' || n.kind === 'snell' || n.kind === 'anytls') && (
                    <button
                      disabled={!srv.caps?.upgrade_solo}
                      title={srv.caps?.upgrade_solo ? undefined : t('Needs agent 1.5.3 or later - upgrade the agent first (nobody is disconnected by that)')}
                      onClick={() =>
                        action(
                          'upgrade_solo',
                          t("Upgrade the users' own servers?"),
                          disruptive(
                            t("{name} switches mieru, Snell and AnyTLS to the versions set in Settings. Each user's own server of a program that changes restarts once; one already on that version is left alone.", { name: srv.name }),
                            t('Everyone connected through mieru, Snell or AnyTLS on this server'),
                          ),
                          t('Upgrade them'),
                          true,
                        )
                      }
                    >
                      <Icon name="download" size="sm" />
                      {t('Upgrade mieru, Snell, AnyTLS…')}
                    </button>
                  )}
                  {!srv.guest && srv.forwards.some((f) => f.engine === 'realm') && (
                    <button
                      onClick={() =>
                        action(
                          'upgrade_realm',
                          t('Upgrade realm?'),
                          disruptive(t('{name} switches to the realm version set in Settings. Each realm forward restarts once.', { name: srv.name }), t('Every connection through a realm forward')),
                          t('Upgrade realm'),
                          true,
                        )
                      }
                    >
                      <Icon name="download" size="sm" />
                      {t('Upgrade realm…')}
                    </button>
                  )}
                  {!srv.guest && (
                  <button
                    onClick={() =>
                      action(
                        'upgrade_agent',
                        t('Upgrade the agent?'),
                        <p style="margin-top:0">{t("The agent replaces itself with the panel's version and restarts. Cores keep running - nobody is disconnected.")}</p>,
                        t('Upgrade agent'),
                      )
                    }
                  >
                    <Icon name="download" size="sm" />
                    {t('Upgrade agent')}
                  </button>
                  )}
                  {!srv.guest && (
                    <>
                      <button
                        disabled={!srv.caps?.reinstall}
                        title={srv.caps?.reinstall ? t('Download the cores again and set every proxy up again from the panel') : t('Needs agent 1.4 or later - upgrade the agent first (nobody is disconnected by that)')}
                        onClick={() => setReinstall('keep')}
                      >
                        <Icon name="refresh" size="sm" />
                        {t('Reinstall…')}
                      </button>
                      <button
                        class="danger-item"
                        disabled={!srv.caps?.reinstall}
                        title={srv.caps?.reinstall ? t('Start the server over as if just added') : t('Needs agent 1.4 or later - upgrade the agent first (nobody is disconnected by that)')}
                        onClick={() => setReinstall('clean')}
                      >
                        <Icon name="trash" size="sm" />
                        {t('Clean reinstall…')}
                      </button>
                    </>
                  )}
                  <div class="sep" />
                </>
              )}
              <button onClick={rotate}>
                <Icon name="key" size="sm" />
                {srv.guest ? t('New share code…') : t('Rotate agent token…')}
              </button>
              <button onClick={remove} class="danger-item">
                <Icon name="trash" size="sm" />
                {srv.guest ? t('Leave server…') : t('Delete server…')}
              </button>
            </Menu>
          </>
        }
      />

      {srv.guest
        ? (srv.status === 'pending' || shareCode) && (res.data.share_code || shareCode) && <ShareCodeBox server={srv} code={shareCode || res.data.share_code!} />
        : (srv.status === 'pending' || loc.query.get('setup') === '1') && <ServerSetup server={srv} install={install || res.data.install} onDone={() => setQuery('setup', null)} />}
      {install && srv.status !== 'pending' && (
        <div class="callout warn">
          <Icon name="key" size="sm" />
          <div class="grow">
            {t('New token issued. Run this on {name} to reconnect the agent:', { name: srv.name })}
            <div style="margin-top:8px">
              <Code text={install} label={t('Copy install command')} />
            </div>
          </div>
        </div>
      )}
      {srv.status === 'offline' && (
        <div class="callout crit">
          <Icon name="alert" size="sm" />
          <div>
            {t('The panel has not heard from this server since ')}
            <Ago ts={srv.last_seen_at} />
            {t('. Its protocols keep running if the server itself is up - only reporting stopped. Check that the server is reachable and that ')}
            <span class="mono">meridian-agent</span>
            {t(' is running.')}
          </div>
        </div>
      )}
      {srv.pending_restart && (
        <div class="callout warn">
          <Icon name="refresh" size="sm" />
          <div class="grow">
            {t('Waiting for a restart: ')}
            <b>{srv.pending_restart}</b>
            {t('. Nothing restarts until you say so.')}
          </div>
          <button class="btn sm" onClick={() => action('restart_pending', t('Restart now?'), disruptive(t('Only what waits restarts: {what}', { what: srv.pending_restart }), t('Everyone connected through it')), t('Restart now'), true)}>
            {t('Restart now')}
          </button>
        </div>
      )}
      {srv.apply_errors && (
        <div class="callout crit">
          <Icon name="alert" size="sm" />
          <div class="grow">
            {t('The server could not apply the latest configuration. It keeps running the last working one.')}
            <pre class="code" style="margin-top:8px;max-height:160px">{srv.apply_errors}</pre>
          </div>
        </div>
      )}
      {srv.limits?.map((l) => (
        <div class="callout warn">
          <Icon name="info" size="sm" />
          <div class="grow">{l}</div>
        </div>
      ))}
      <RouteNotes notes={srv.route_notes} />
      <DynamicDNSCard server={srv} />
      {srv.status !== 'pending' && <PrepareCard server={srv} onChanged={res.reload} />}

      {sys && (
        <div class="kpis">
          <div class="kpi">
            <div class="v">
              {sys.cpu.toFixed(0)}
              <span class="unit">{t('% CPU')}</span>
            </div>
            <div class="l">{t('load {load} · {cores}', { load: sys.load1.toFixed(2), cores: tCount(srv.cpu_cores, '{n} core', '{n} cores') })}</div>
            <Meter pct={sys.cpu} label={t('CPU')} />
          </div>
          <div class="kpi">
            <div class="v">
              {pct(sys.mem_used, sys.mem_total).toFixed(0)}
              <span class="unit">{t('% memory')}</span>
            </div>
            <div class="l">
              {t('{used} of {total} · disk {pct}%', { used: bytes(sys.mem_used), total: bytes(sys.mem_total), pct: pct(sys.disk_used, sys.disk_total).toFixed(0) })}
            </div>
            <Meter pct={pct(sys.mem_used, sys.mem_total)} label={t('Memory')} />
          </div>
          <div class="kpi">
            <div class="v">{bits(sys.tx_rate)}</div>
            <div class="l">{t('out now · in {rate}', { rate: bits(sys.rx_rate) })}</div>
            <div class="s">
              {t('{ips} IPs of {users} users', { ips: srv.online_ips, users: srv.online_subs })}
            </div>
          </div>
          <div class="kpi">
            <div class="v">{bytes(srv.bw_used)}</div>
            <div class="l">
              {srv.bw_limit > 0
                ? t('this cycle of {limit} · resets day {day}', { limit: size(srv.bw_limit), day: srv.bw_reset_day || 1 })
                : t('this cycle · resets day {day}', { day: srv.bw_reset_day || 1 })}
            </div>
            {srv.bw_limit > 0 && <Meter pct={pct(srv.bw_used, srv.bw_limit)} label={t('Bandwidth')} />}
          </div>
        </div>
      )}
      <HealthCard server={srv} />

      <section class="panel">
        <div class="ph">
          <span class="pn">01</span>
          <h2 class="h">{t('Protocols')}</h2>
          <span class="pm row" style="gap:8px">
            {srv.status === 'online' && !srv.guest && <ScanButton server={srv} />}
            <button class="btn sm" onClick={() => navigate(`/protocols?add=1&server=${srv.id}`)}>
              <Icon name="plus" size="sm" />
              {t('Add protocol')}
            </button>
          </span>
        </div>
        {srv.nodes.length === 0 ? (
          <Empty title={t('No protocols yet')} action={<button class="btn primary" onClick={() => navigate(`/protocols?add=1&server=${srv.id}`)}>{t('Add a protocol')}</button>}>
            {t('VLESS with REALITY for most people, Hysteria2 for long or lossy routes, WireGuard for laptops and office networks.')}
          </Empty>
        ) : (
          <div class="protos">
            {srv.nodes.map((n) => (
              <ProtocolCard key={n.id} node={n} server={srv} onEdit={() => navigate(`/protocols?edit=${n.id}&server=${srv.id}`)} onChanged={res.reload} />
            ))}
          </div>
        )}
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('Port forwards')}</h2>
          <span class="pm">
            <button class="btn sm" onClick={() => setFwdModal({})}>
              <Icon name="plus" size="sm" />
              {t('Add forward')}
            </button>
          </span>
        </div>
        {srv.forwards.length === 0 ? (
          <p class="muted" style="margin:0 0 6px">
            {t('Forward a port on this server to another host - for relaying to a server that is hard to reach directly, or for any TCP/UDP service. Bytes are counted per forward.')}
          </p>
        ) : (
          <ForwardTable server={srv} onEdit={(f) => setFwdModal({ fwd: f })} onChanged={res.reload} />
        )}
      </section>

      {!srv.guest && srv.status !== 'pending' && (srv.caps?.share || (srv.shares || []).length > 0) && <SharingPanel server={srv} onChanged={res.reload} />}

      <div class="grid two">
        <section class="panel">
          <div class="ph">
            <span class="pn">03</span>
            <h2 class="h">{t('Network')}</h2>
            <span class="pm">{t('last 30 min')}</span>
          </div>
          <AreaChart points={rates} fmt={bits} labels={[t('Out'), t('In')]} />
        </section>
        <Defer height={220}>{() => <ConnectedIPs id={srv.id} />}</Defer>
      </div>

      <div class="grid two">
        <section class="panel">
          <div class="ph">
            <span class="pn">05</span>
            <h2 class="h">{t('System')}</h2>
          </div>
          <dl class="kv">
            <dt>{t('Host')}</dt>
            <dd>{srv.hostname || '—'}</dd>
            <dt>{t('OS')}</dt>
            <dd>
              {srv.os || '—'}
              {srv.kernel && <span class="faint"> · {t('kernel {kernel}', { kernel: srv.kernel })}</span>}
            </dd>
            <dt>{t('CPU')}</dt>
            <dd>
              {srv.cpu_model || '—'} {srv.cpu_cores ? <>· {tCount(srv.cpu_cores, '{n} core', '{n} cores')}</> : ''} {srv.arch && <span class="faint">· {srv.arch}</span>}
            </dd>
            <dt>{t('Memory')}</dt>
            <dd>{bytes(srv.mem_total)}</dd>
            <dt>{t('Disk')}</dt>
            <dd>{bytes(srv.disk_total)}</dd>
            <dt>IPv4</dt>
            <dd class="mono">{srv.ipv4 || '—'}</dd>
            <dt>IPv6</dt>
            <dd class="mono">{srv.ipv6 || '—'}</dd>
            <dt>{t('Up for')}</dt>
            <dd>{sys ? duration(sys.uptime) : '—'}</dd>
            <dt>{t('Agent')}</dt>
            <dd>
              {srv.agent_version || '—'} {srv.agent_started_at > 0 && <span class="faint">· {t('started')} <Ago ts={srv.agent_started_at} /></span>}
            </dd>
            {srv.prepare && (
              <>
                <dt>{t('Prepared')}</dt>
                <dd>
                  <PrepSummary prep={srv.prepare} />
                </dd>
              </>
            )}
            {srv.addrs?.length ? (
              <>
                <dt>{t('Addresses')}</dt>
                <dd>
                  <span class="mono">{srv.addrs.map((a) => (srv.addr_public?.[a] ? `${a} → ${srv.addr_public[a]}` : a)).join(', ')}</span>
                  {srv.ip_version ? <span class="faint"> · {srv.ip_version === 'ipv4' ? t('IPv4 only') : t('IPv6 only')}</span> : srv.caps?.no_ipv6 ? <span class="faint"> · {t('IPv6 is off in the kernel')}</span> : null}
                </dd>
              </>
            ) : null}
            {srv.public_ports ? (
              <>
                <dt>{t('From the provider')}</dt>
                <dd>
                  <span class="mono">{srv.public_ports}</span> <span class="faint">· {t('the only ports that reach this server')}</span>
                </dd>
              </>
            ) : null}
            {srv.caps?.api_port ? (
              <>
                <dt>{t('Local ports')}</dt>
                <dd>
                  <span class="mono">
                    {srv.caps.api_port}, {srv.caps.api_port + 1}
                  </span>{' '}
                  <span class="faint">· {t("the agent's, on this server only (Xray API, Hysteria2)")}</span>
                </dd>
              </>
            ) : null}
            <dt>Xray</dt>
            <dd>
              {xray ? (
                <>
                  <span class={'dot ' + (xray.running ? 'good' : 'crit')} /> {xray.version || srv.xray_version} {xray.running && xray.since ? <span class="faint">· {t('running')} <Ago ts={xray.since} /></span> : xray.error ? <span class="crit-ink"> · {xray.error}</span> : null}
                </>
              ) : (
                <span class="faint">{t('not installed (no Xray protocol yet)')}</span>
              )}
            </dd>
            {Object.entries(srv.cores || {})
              .filter(([k]) => k !== 'xray')
              .sort(([a], [b]) => a.localeCompare(b, undefined, { numeric: true }))
              .map(([k, c]) => {
                // "hysteria-12": the Hysteria2 server of protocol 12
                const id = k.startsWith('hysteria-') ? Number(k.slice('hysteria-'.length)) : 0
                const node = id ? srv.nodes.find((n) => n.id === id) : undefined
                return (
                  <>
                    <dt>{id ? 'Hysteria2' : k}</dt>
                    <dd>
                      <span class={'dot ' + (c.running ? 'good' : 'crit')} /> {c.version || ''}{' '}
                      {id > 0 && <span class="faint">· {node ? node.name || t('port {port}', { port: node.port }) : t('protocol {id}', { id })} </span>}
                      {c.error && <span class="crit-ink">· {c.error}</span>}
                    </dd>
                  </>
                )
              })}
          </dl>
        </section>
        <section class="panel">
          <div class="ph">
            <span class="pn">06</span>
            <h2 class="h">{t('Plan')}</h2>
            <span class="pm">
              <button class="btn sm ghost" onClick={() => setEditing(true)}>
                {t('Edit')}
              </button>
            </span>
          </div>
          <dl class="kv">
            <dt>{t('Bandwidth')}</dt>
            <dd>
              {srv.bw_limit > 0 ? t('{size} per month', { size: size(srv.bw_limit) }) : t('Unlimited')}
              <span class="faint">
                {' '}
                ·{' '}
                {t('counts {mode}', {
                  mode: ({ both: t('in + out'), up: t('out only'), down: t('in only'), max: t('the larger direction') } as Record<string, string>)[srv.bw_mode || 'both'],
                })}
              </span>
            </dd>
            <dt>{t('Resets')}</dt>
            <dd>{t('on day {day} of each month', { day: srv.bw_reset_day || 1 })}</dd>
            <dt>{t('Price')}</dt>
            <dd>
              {srv.price > 0
                ? t('{price} {currency} per {cycle}', {
                    price: srv.price,
                    currency: srv.currency || '',
                    cycle: ({ month: t('month'), quarter: t('quarter'), half: t('half'), year: t('year') } as Record<string, string>)[srv.billing_cycle || 'month'] || srv.billing_cycle || t('month'),
                  })
                : '—'}
            </dd>
            <dt>{t('Renews')}</dt>
            <dd>{srv.expires_on || '—'}</dd>
            <dt>{t('Added')}</dt>
            <dd>{date(srv.created_at)}</dd>
            {srv.note && (
              <>
                <dt>{t('Note')}</dt>
                <dd style="white-space:pre-wrap">{srv.note}</dd>
              </>
            )}
          </dl>
        </section>
      </div>

      <div class="grid two">
        <StatusPagePanel server={srv} onChanged={res.reload} />
        <CountryRulePanel server={srv} onChanged={res.reload} />
      </div>

      <CodePanel server={srv} onSaved={res.reload} />

      <Defer height={200}>{() => <ServerActivity id={srv.id} />}</Defer>
      <PanelLinkCard server={srv} onChanged={res.reload} n="11" />
      {!srv.guest && srv.status !== 'pending' && <SecurityModePanel server={srv} onChanged={res.reload} />}
      {!srv.guest && srv.status !== 'pending' && <SetupScriptPanel server={srv} n="13" onChanged={res.reload} />}
      {!srv.guest && srv.status !== 'pending' && <ServerAllowlistPanel server={srv} n="14" onChanged={res.reload} />}
      {!srv.guest && srv.status !== 'pending' && <ServerPolicyPanel server={srv} n="15" onChanged={res.reload} />}
      {reinstall && (
        <ReinstallDialog
          server={srv}
          clean={reinstall === 'clean'}
          onClose={() => setReinstall('')}
          onDone={() => {
            setReinstall('')
            void res.reload()
          }}
        />
      )}

      {editing && (
        <EditServer
          server={srv}
          onClose={() => setEditing(false)}
          onSaved={() => {
            setEditing(false)
            void res.reload()
          }}
        />
      )}
      {fwdModal && (
        <ForwardModal
          server={srv}
          fwd={fwdModal.fwd}
          onClose={() => setFwdModal(null)}
          onSaved={() => {
            setFwdModal(null)
            void res.reload()
          }}
        />
      )}
    </>
  )
}

// ---------------------------------------------------------------- forwards

function ForwardTable(props: { server: Server; onEdit: (f: Forward) => void; onChanged: () => void }) {
  const toggle = (f: Forward, on: boolean) =>
    run(async () => {
      if (!on && !(await ask({ title: t('Stop forwarding :{port}?', { port: f.listen_port }), body: <p style="margin-top:0">{t('Open connections through this forward are closed.')}</p>, confirm: t('Stop'), danger: true })))
        return
      await patch(`/api/forwards/${f.id}`, { enabled: on })
      props.onChanged()
    })
  const remove = async (f: Forward) => {
    if (await ask({ title: t('Remove forward :{port} → {target}?', { port: f.listen_port, target: f.target }), body: <p style="margin-top:0">{t('Open connections through it are closed.')}</p>, confirm: t('Remove'), danger: true }))
      await run(() => del(`/api/forwards/${f.id}`), t('Forward removed')).then(props.onChanged)
  }
  return (
    <div class="table-wrap">
      <table class="t">
        <thead>
          <tr>
            <th>{t('Listen')}</th>
            <th>{t('Target')}</th>
            <th class="hide-sm">{t('Engine')}</th>
            <th class="right">{t('Traffic')}</th>
            <th class="right">{t('On')}</th>
            <th />
          </tr>
        </thead>
        <tbody>
          {props.server.forwards.map((f) => (
            <tr>
              <td>
                <span class="mono">:{f.listen_port}</span> <span class="faint">{f.network}</span>
                {f.public_port ? <div class="cell-sub">{t('devices use port {port}', { port: f.public_port })}</div> : null}
                {f.name && <div class="cell-sub">{f.name}</div>}
                {f.grant_id ? (
                  <div class="cell-sub">
                    <span class="badge accent">{t('user')}</span> {f.enabled ? t("{owner}'s rule", { owner: f.owner ?? '' }) : t("{owner}'s rule · turned off by them", { owner: f.owner ?? '' })}
                  </div>
                ) : null}
              </td>
              <td class="mono">{f.target}</td>
              <td class="hide-sm">
                {f.engine === 'realm' ? 'realm' : 'nftables'}
                {f.proxy_protocol && <span class="faint"> · PROXY</span>}
              </td>
              <td class="right nowrap">
                ↓ {bytes(f.down_total)} · ↑ {bytes(f.up_total)}
              </td>
              <td class="right">
                <Toggle on={f.grant_id ? !f.locked : f.enabled} onChange={(v) => toggle(f, v)} label={f.grant_id ? t("Allow this user's rule") : t('Forward enabled')} />
              </td>
              <td class="actions">
                {!f.grant_id && (
                  <button class="icon-btn sm" aria-label={t('Edit forward')} onClick={() => props.onEdit(f)}>
                    <Icon name="edit" size="sm" />
                  </button>
                )}{' '}
                <button class="icon-btn sm" aria-label={t('Remove forward')} onClick={() => remove(f)}>
                  <Icon name="trash" size="sm" />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ForwardModal(props: { server: Server; fwd?: Forward; onClose: () => void; onSaved: () => void }) {
  const f = props.fwd
  const [name, setName] = useState(f?.name || '')
  const [port, setPort] = useState(f ? String(f.listen_port) : '')
  const [target, setTarget] = useState(f?.target || '')
  const [network, setNetwork] = useState(f?.network || 'tcp+udp')
  // the kernel engine needs nftables: a server that reported it has none starts with realm
  const noNft = props.server.status !== 'pending' && !props.server.caps?.nftables
  const [engine, setEngine] = useState(f?.engine || (noNft ? 'realm' : 'nft'))
  const [pp, setPp] = useState(!!f?.proxy_protocol)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const body: Record<string, unknown> = { name: name.trim(), target: target.trim(), network, engine, proxy_protocol: engine === 'realm' && pp }
      if (port.trim()) body.listen_port = Number(port)
      if (f) await patch(`/api/forwards/${f.id}`, body)
      else await post(`/api/servers/${props.server.id}/forwards`, body)
      toast(f ? t('Forward saved') : t('Forward added'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={f ? t('Edit forward :{port}', { port: f.listen_port }) : t('Add port forward')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="fwd-form" disabled={busy || !target.trim()}>
            {busy ? <span class="spin" /> : f ? t('Save') : t('Add forward')}
          </button>
        </>
      }
    >
      <form id="fwd-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <div class="inline-fields">
          <Field label={t('Listen port')} hint={props.server.public_ports ? t('On this server, one of the ports from the provider ({ports}). Empty = pick a free one.', { ports: props.server.public_ports }) : t('On this server. Empty = pick a free one.')}>
            <input class="input mono" inputMode="numeric" value={port} placeholder={t('auto')} onInput={(e) => setPort(e.currentTarget.value.replace(/[^0-9]/g, ''))} />
          </Field>
          <Field label={t('Name')} hint={t('Optional.')}>
            <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} />
          </Field>
        </div>
        <Field label={t('Target')} hint={t('Where to send it, as host:port - e.g. 203.0.113.7:443 or [2001:db8::1]:443. The kernel engine needs an IP address.')}>
          <input class="input mono" value={target} placeholder="203.0.113.7:443" onInput={(e) => setTarget(e.currentTarget.value)} autoComplete="off" spellcheck={false} required />
        </Field>
        <Field label={t('Network')}>
          <Seg
            value={network}
            onChange={setNetwork}
            options={[
              ['tcp+udp', 'TCP + UDP'],
              ['tcp', 'TCP'],
              ['udp', 'UDP'],
            ]}
          />
        </Field>
        <div class="label" style="margin:4px 0 8px">
          {t('Engine')}
        </div>
        <div class="pick">
          <label class={(engine === 'nft' ? 'on' : '') + (noNft ? ' off' : '')}>
            <input type="radio" name="engine" checked={engine === 'nft'} disabled={noNft} onChange={() => setEngine('nft')} />
            <span>
              <b>{t('Kernel (nftables)')}</b>
              <span class="hint">
                {noNft
                  ? t('Not on this server: nftables is not installed (apk add nftables on Alpine, apt install nftables on Debian or Ubuntu).')
                  : t('Fastest: packets are forwarded inside the kernel, no extra process, exact byte counts. Recommended.')}
              </span>
            </span>
          </label>
          <label class={engine === 'realm' ? 'on' : ''}>
            <input type="radio" name="engine" checked={engine === 'realm'} onChange={() => setEngine('realm')} />
            <span>
              <b>realm</b>
              <span class="hint">{t("A small relay program. Use it for domain targets or to pass the client's IP on (PROXY protocol).")}</span>
            </span>
          </label>
        </div>
        {engine === 'realm' && <Check checked={pp} onChange={setPp} label={t('Send PROXY protocol v2')} hint={t('Only if the target expects it (e.g. nginx with proxy_protocol) - otherwise connections fail.')} />}
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- edit server

function EditServer(props: { server: Server; onClose: () => void; onSaved: () => void }) {
  const v = props.server
  const [name, setName] = useState(v.name)
  const [address, setAddress] = useState(v.address)
  const [ports, setPorts] = useState(v.public_ports || '')
  const [ipv, setIpv] = useState<string>(v.ip_version || '')
  const [cf, setCf] = useState(!!v.ddns_cloudflare)
  const [note, setNote] = useState(v.note)
  const [limit, setLimit] = useState(v.bw_limit ? String(Math.round(v.bw_limit / 1024 ** 3)) : '')
  const [mode, setMode] = useState(v.bw_mode || 'both')
  const [reset, setReset] = useState(String(v.bw_reset_day || 1))
  const [price, setPrice] = useState(v.price ? String(v.price) : '')
  const [currency, setCurrency] = useState(v.currency || 'USD')
  const [cycle, setCycle] = useState(v.billing_cycle || 'month')
  const [expires, setExpires] = useState(v.expires_on || '')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const hy2 = v.nodes.filter((n) => n.kind === 'hysteria2').length
  const save = async (e: Event) => {
    e.preventDefault()
    if (ipv !== (v.ip_version || '') && hy2 > 0) {
      const ok = await ask({
        title: t('Restart Hysteria2?'),
        body: (
          <p style="margin-top:0">
            {tCount(
              hy2,
              'A new IP version reaches Xray live, but the Hysteria2 protocol on {name} restart once to take it: their devices drop for a moment and reconnect by themselves.',
              'A new IP version reaches Xray live, but the {n} Hysteria2 protocols on {name} restart once to take it: their devices drop for a moment and reconnect by themselves.',
              { name: v.name },
            )}
          </p>
        ),
        confirm: t('Save and restart'),
      })
      if (!ok) return
    }
    if (cf && isName(address.trim()) && (!v.ddns_cloudflare || address.trim() !== v.address) && !(await confirmCloudflare(address.trim()))) return
    if (ports.trim() !== (v.public_ports || '') && (v.nodes.length > 0 || v.forwards.length > 0)) {
      const ok = await ask({
        title: t('Change the ports from the provider?'),
        body: <p style="margin-top:0">{t('Links carry the ports the provider forwards: where a number changes, devices must refresh their subscription (most apps do that by themselves within hours). Nothing on the server restarts. Protocols on ports the list leaves out are shown on this page.')}</p>,
        confirm: t('Save'),
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      const body: Record<string, unknown> = {
        name: name.trim(),
        address: address.trim(),
        public_ports: ports.trim(),
        ip_version: ipv,
        ddns_cloudflare: cf && isName(address.trim()),
        note,
        bw_limit: Math.round((Number(limit) || 0) * 1024 ** 3),
        bw_mode: mode,
        bw_reset_day: Number(reset) || 1,
        price: Number(price) || 0,
        currency: currency.trim(),
        billing_cycle: cycle,
        expires_on: expires,
      }
      await patch(`/api/servers/${v.id}`, body)
      toast(t('Saved'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={t('Edit {name}', { name: v.name })}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="edit-server" disabled={busy}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </>
      }
    >
      <form id="edit-server" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <div class="inline-fields">
          <Field label={t('Name')}>
            <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} required />
          </Field>
          <Field label={t('Address clients connect to')} hint={t('Empty = {addr}. An IP here also places the server on the map (DB-IP), unless you set its location by hand.', { addr: v.ipv4 || v.ipv6 || t('the IP the agent reports') })}>
            <input class="input mono" value={address} onInput={(e) => setAddress(e.currentTarget.value)} autoComplete="off" spellcheck={false} />
          </Field>
        </div>
        <DynamicDNSFields address={address} cloudflare={cf} setCloudflare={setCf} />
        <Field label={t('Ports from the provider')} hint={<>{t('Only for servers whose provider decides their ports (NAT servers, LXC and Incus containers) - empty = every port.')} {portsHint()}</>}>
          <input class="input mono" value={ports} placeholder={t('every port')} onInput={(e) => setPorts(e.currentTarget.value)} autoComplete="off" spellcheck={false} />
        </Field>
        <Field
          label={t('IP version')}
          hint={
            ipv === 'ipv4'
              ? t('Protocols reach sites over IPv4 only, links use the IPv4 address, and WireGuard tunnels carry no IPv6. Xray takes it live; Hysteria2 protocols restart once.')
              : ipv === 'ipv6'
                ? t('Protocols reach sites over IPv6 only and links use the IPv6 address. Xray takes it live; Hysteria2 protocols restart once.')
                : v.caps?.no_ipv6
                  ? t('IPv6 is turned off in this server’s kernel, so it is used as IPv4 only.')
                  : ipv !== (v.ip_version || '') && hy2 > 0
                    ? t('Protocols reach sites over either; links use the IPv4 address when there is one. Xray takes it live; Hysteria2 protocols restart once.')
                    : t('Protocols reach sites over either; links use the IPv4 address when there is one.')
          }
        >
          <Seg
            value={ipv}
            onChange={setIpv}
            options={[
              ['', t('IPv4 and IPv6')],
              ['ipv4', t('IPv4 only')],
              ['ipv6', t('IPv6 only')],
            ]}
          />
        </Field>
        <div class="label" style="margin:6px 0 8px">
          {t('Bandwidth plan')}
        </div>
        <div class="inline-fields">
          <Field label={t('Monthly limit (GB)')} hint={t('0 or empty = unlimited. Only used for alerts - nothing is cut off.')}>
            <input class="input" inputMode="numeric" value={limit} placeholder={t('unlimited')} onInput={(e) => setLimit(e.currentTarget.value.replace(/[^0-9]/g, ''))} />
          </Field>
          <Field label={t('Resets on day')}>
            <input class="input" inputMode="numeric" value={reset} onInput={(e) => setReset(e.currentTarget.value.replace(/[^0-9]/g, ''))} />
          </Field>
        </div>
        <Field label={t('Counts')}>
          <Seg
            value={mode}
            onChange={setMode}
            options={[
              ['both', t('In + out')],
              ['up', t('Out')],
              ['down', t('In')],
              ['max', t('Larger')],
            ]}
          />
        </Field>
        <div class="label" style="margin:6px 0 8px">
          {t('Billing (for your records)')}
        </div>
        <div class="inline-fields">
          <Field label={t('Price')}>
            <input class="input" inputMode="decimal" value={price} onInput={(e) => setPrice(e.currentTarget.value.replace(/[^0-9.]/g, ''))} />
          </Field>
          <Field label={t('Currency')}>
            <input class="input" value={currency} maxLength={3} onInput={(e) => setCurrency(e.currentTarget.value.toUpperCase())} />
          </Field>
          <Field label={t('Every')}>
            <select class="input" value={cycle} onChange={(e) => setCycle(e.currentTarget.value)}>
              <option value="month">{t('Month')}</option>
              <option value="quarter">{t('Quarter')}</option>
              <option value="half">{t('Half year')}</option>
              <option value="year">{t('Year')}</option>
            </select>
          </Field>
          <Field label={t('Renews on')}>
            <input class="input" type="date" value={expires} onInput={(e) => setExpires(e.currentTarget.value)} />
          </Field>
        </div>
        <Field label={t('Note')}>
          <textarea class="input" value={note} maxLength={2000} onInput={(e) => setNote(e.currentTarget.value)} />
        </Field>
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- status page and location

function StatusPagePanel(props: { server: Server; onChanged: () => void }) {
  const srv = props.server
  const [editing, setEditing] = useState(false)
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">07</span>
        <h2 class="h">{t('On the status page')}</h2>
        <span class="pm">
          <button class="btn sm ghost" onClick={() => setEditing(true)}>
            {t('Edit')}
          </button>
        </span>
      </div>
      <dl class="kv">
        <dt>{t('Shown')}</dt>
        <dd>{srv.status_hidden ? t('No - left off the status page') : t('Yes')}</dd>
        <dt>{t('Name users see')}</dt>
        <dd>{srv.public_name || srv.name}</dd>
        <dt>{t('Location')}</dt>
        <dd>
          {srv.city || srv.country ? `${flag(srv.country)} ${[srv.city, srv.country].filter(Boolean).join(', ')}` : t('unknown')}
          <span class="faint"> · {srv.loc_manual ? t('set by hand') : srv.loc_from ? t('from DB-IP for {ip}', { ip: srv.loc_from }) : t('from the IP database')}</span>
        </dd>
      </dl>
      {!srv.loc_manual && (
        <p class="faint" style="font-size:11.5px;margin:6px 0 0">{t("IP databases often place data-centre addresses at the provider's office. If the globe shows the wrong city, set it by hand.")}</p>
      )}
      {editing && <StatusEdit server={srv} onClose={() => setEditing(false)} onSaved={() => { setEditing(false); props.onChanged() }} />}
    </section>
  )
}

function StatusEdit(props: { server: Server; onClose: () => void; onSaved: () => void }) {
  const v = props.server
  const places = useAsync(() => get<Place[]>('/api/places'))
  const [shown, setShown] = useState(!v.status_hidden)
  const [name, setName] = useState(v.public_name)
  const [manual, setManual] = useState(v.loc_manual)
  const [q, setQ] = useState('')
  const [city, setCity] = useState(v.loc_manual ? v.city : '')
  const [cc, setCc] = useState(v.loc_manual ? v.country : '')
  const [lat, setLat] = useState(v.loc_manual && v.lat != null ? String(v.lat) : '')
  const [lon, setLon] = useState(v.loc_manual && v.lon != null ? String(v.lon) : '')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const hits = q.trim()
    ? (places.data || []).filter((p) => p.name.toLowerCase().includes(q.trim().toLowerCase()) || p.cc.toLowerCase() === q.trim().toLowerCase()).slice(0, 8)
    : []
  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const body: Record<string, unknown> = { public_name: name.trim(), status_hidden: !shown }
      if (manual) body.location = { city: city.trim(), cc: cc.trim().toUpperCase(), lat: Number(lat), lon: Number(lon) }
      else if (v.loc_manual) body.auto_location = true
      await patch(`/api/servers/${v.id}`, body)
      toast(t('Saved'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('{name} on the status page', { name: v.name })}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="status-edit" disabled={busy}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </>
      }
    >
      <form id="status-edit" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <Check checked={shown} onChange={setShown} label={t('Show this server on the status page')} />
        <Field label={t('Name users see')} hint={t("On the status page, on users' own pages and in their apps. Empty = “{name}”.", { name: v.name })}>
          <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} />
        </Field>
        <Check checked={manual} onChange={setManual} label={t('Set the location by hand')} hint={t('Used for the globe, the flag and local time.')} />
        {manual && (
          <>
            <Field label={t('Find a city')}>
              <input class="input" value={q} placeholder={t('e.g. Seattle, Tokyo, Frankfurt')} onInput={(e) => setQ(e.currentTarget.value)} />
            </Field>
            {hits.length > 0 && (
              <div class="cc-pick">
                {hits.map((p) => (
                  <button
                    type="button"
                    onClick={() => {
                      setCity(p.name)
                      setCc(p.cc)
                      setLat(String(p.lat))
                      setLon(String(p.lon))
                      setQ('')
                    }}
                  >
                    {flag(p.cc)} {p.name} <span class="faint">· {countryName(p.cc)}</span>
                  </button>
                ))}
              </div>
            )}
            <div class="inline-fields">
              <Field label={t('City')}>
                <input class="input" value={city} maxLength={60} onInput={(e) => setCity(e.currentTarget.value)} required />
              </Field>
              <Field label={t('Country code')}>
                <input class="input mono" value={cc} maxLength={2} onInput={(e) => setCc(e.currentTarget.value.toUpperCase())} required />
              </Field>
              <Field label={t('Latitude')}>
                <input class="input mono" value={lat} inputMode="decimal" onInput={(e) => setLat(e.currentTarget.value)} required />
              </Field>
              <Field label={t('Longitude')}>
                <input class="input mono" value={lon} inputMode="decimal" onInput={(e) => setLon(e.currentTarget.value)} required />
              </Field>
            </div>
          </>
        )}
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- country rule

function CountryRulePanel(props: { server: Server; onChanged: () => void }) {
  const srv = props.server
  const acc = useAsync(() => get<AccessView>('/api/access'))
  const [editing, setEditing] = useState(false)
  const g = acc.data?.servers
  const mine = acc.data?.server_rules.find((x) => x.server_id === srv.id)
  const desc = (mode: string, ccs: string[]) =>
    mode === 'off'
      ? t('None - every country can connect')
      : mode === 'block'
        ? t('Blocks {list}', { list: ccs.map((c) => countryName(c)).join(', ') })
        : t('Allows only {list}', { list: ccs.map((c) => countryName(c)).join(', ') })
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">08</span>
        <h2 class="h">{t('Country rule')}</h2>
        <span class="pm">
          <button class="btn sm ghost" onClick={() => setEditing(true)}>
            {t('Edit')}
          </button>
        </span>
      </div>
      {!acc.data ? (
        <Loading />
      ) : (
        <dl class="kv">
          <dt>{t('Follows')}</dt>
          <dd>{srv.country_mode === '' ? t('the rule for all servers') : srv.country_mode === 'off' ? t('no rule') : t('its own rule')}</dd>
          <dt>{t('In effect')}</dt>
          <dd>{mine ? desc(mine.mode, mine.countries) : '—'}</dd>
          <dt>{t('Refused today')}</dt>
          <dd>{mine ? t('{count} packets', { count: mine.dropped_today.toLocaleString(intlLocale()) }) : '—'}</dd>
        </dl>
      )}
      {editing && g && (
        <CountryRuleEdit
          server={srv}
          global={desc(g.mode, g.countries)}
          onClose={() => setEditing(false)}
          onSaved={() => {
            setEditing(false)
            void acc.reload()
            props.onChanged()
          }}
        />
      )}
    </section>
  )
}

function CountryRuleEdit(props: { server: Server; global: string; onClose: () => void; onSaved: () => void }) {
  const v = props.server
  const [follow, setFollow] = useState<'' | 'off' | 'own'>(v.country_mode === '' ? '' : v.country_mode === 'off' ? 'off' : 'own')
  const [mode, setMode] = useState<'block' | 'allow'>(v.country_mode === 'allow' ? 'allow' : 'block')
  const [ccs, setCcs] = useState<string[]>(v.countries || [])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    if (follow === 'own' && mode === 'allow' && ccs.length > 0) {
      const ok = await ask({
        title: t('Allow only these countries?'),
        body: <p style="margin-top:0">{t('Everyone connecting from any other country is refused on {name}, and their open connections are cut.', { name: v.name })}</p>,
        confirm: t('Save rule'),
        danger: true,
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      await patch(`/api/servers/${v.id}`, { country_mode: follow === 'own' ? mode : follow, countries: follow === 'own' ? ccs : [] })
      toast(t('Saved - the server applies it within seconds'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Country rule for {name}', { name: v.name })}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="cc-edit" disabled={busy || (follow === 'own' && ccs.length === 0)}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </>
      }
    >
      <form id="cc-edit" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <Seg<'' | 'off' | 'own'>
          value={follow}
          onChange={setFollow}
          options={[
            ['', t('Follow the rule for all servers')],
            ['off', t('No rule on this server')],
            ['own', t('Its own rule')],
          ]}
        />
        <p class="muted">
          {follow === ''
            ? t('The rule for all servers: {rule}. Change it on the Access page.', { rule: props.global })
            : follow === 'off'
              ? t('Every country can connect to this server.')
              : ''}
        </p>
        {follow === 'own' && (
          <>
            <Field label={t('This server')}>
              <Seg<'block' | 'allow'>
                value={mode}
                onChange={setMode}
                options={[
                  ['block', t('Blocks these countries')],
                  ['allow', t('Allows only these countries')],
                ]}
              />
            </Field>
            <CountryPicker value={ccs} onChange={setCcs} />
          </>
        )}
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- configuration as code

const codeExample = () =>
  t(`{
  // Merged on top of what the panel generates. Comments are fine.
  // Send some sites through your own outbound:
  "outbounds": [
    { "tag": "warp", "protocol": "wireguard", "settings": { /* ... */ } }
  ],
  "routing": {
    "rules": [ { "domain": ["geosite:openai"], "outboundTag": "warp" } ]
  }
  // Change one protocol by its tag (on its card), e.g.
  // "inbounds": [ { "tag": "n12", "sniffing": { "enabled": false } } ]
}`)

function CodePanel(props: { server: Server; onSaved: () => void }) {
  const srv = props.server
  const [code, setCode] = useState(srv.xray_code || '')
  const [open, setOpen] = useState(!!srv.xray_code)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [shown, setShown] = useState<string | null>(null)
  const xrayNodes = srv.nodes.filter((n) => !['hysteria2', 'wireguard'].includes(n.kind))

  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      await patch(`/api/servers/${srv.id}`, { xray_code: code })
      toast(code.trim() ? t('Saved - the server applies it within seconds') : t('Removed'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const show = async () => {
    try {
      const v = await get<{ xray: unknown }>(`/api/servers/${srv.id}/config`)
      setShown(JSON.stringify(v.xray, null, 2))
    } catch (e) {
      toast(errText(e))
    }
  }

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">09</span>
        <h2 class="h">{t('Configuration as code')}</h2>
        <span class="pm">
          <button class="btn sm ghost" onClick={show}>
            {t('What the server gets')}
          </button>
          <button class="btn sm ghost" onClick={() => setOpen(!open)} aria-expanded={open}>
            {open ? t('Hide') : srv.xray_code ? t('Edit') : t('Write')}
          </button>
        </span>
      </div>
      {!open ? (
        <p class="muted" style="margin:0">
          {srv.xray_code ? t('Your own Xray configuration is merged on top of what the panel generates.') : t('For what the forms do not offer: your own Xray configuration, merged on top of what the panel generates.')}
        </p>
      ) : (
        <>
          <p class="muted" style="margin-top:0">
            {t("For the whole server's Xray - one protocol's own settings are in its window (Advanced settings, on the right). JSON (comments allowed), merged on top of the generated Xray configuration: ")}
            <span class="mono">outbounds</span>
            {t(' are added (or replace one with the same tag), ')}
            <span class="mono">routing.rules</span>
            {t(" come before the panel's, ")}
            <span class="mono">inbounds</span>
            {t(' change a protocol by its tag or add your own, other sections (')}
            <span class="mono">dns</span>
            {t(', …) are merged. Only the syntax is checked here - Xray decides the rest: what it refuses is shown on this page and the running configuration stays. Outbounds and rules apply live; other sections wait for “Restart Xray”.')}
          </p>
          {xrayNodes.length > 0 && (
            <p class="faint" style="font-size:11.5px;margin:-4px 0 8px">
              {t('Tags: {tags}', { tags: xrayNodes.map((n) => `n${n.id} = ${n.name || n.label}`).join(' · ') })}
            </p>
          )}
          {err && <ErrorBox error={err} />}
          <textarea class="input mono code-edit" rows={14} value={code} placeholder={codeExample()} onInput={(e) => setCode(e.currentTarget.value)} spellcheck={false} />
          <div class="row" style="justify-content:flex-end;gap:8px;margin-top:8px">
            {srv.xray_code && (
              <button class="btn ghost" onClick={() => setCode(srv.xray_code)} disabled={busy || code === srv.xray_code}>
                {t('Undo changes')}
              </button>
            )}
            <button class="btn primary" onClick={save} disabled={busy || code === (srv.xray_code || '')}>
              {busy ? <span class="spin" /> : t('Save')}
            </button>
          </div>
        </>
      )}
      {shown !== null && (
        <Modal title={t('What {name} gets (Xray)', { name: srv.name })} onClose={() => setShown(null)} wide>
          <p class="muted" style="margin-top:0">
            {t('Generated, with your code merged in. Users are managed live and left out; the agent adds its own api, stats, log and policy.')}
          </p>
          <Code text={shown} pre />
        </Modal>
      )}
    </section>
  )
}
