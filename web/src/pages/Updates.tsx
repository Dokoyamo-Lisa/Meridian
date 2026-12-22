import { useEffect, useState } from 'preact/hooks'
import { AgentsUpgraded, Settings as PanelSettings, dateTime, get, post, put } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { loadSession } from '../session'
import { Ago, Check, ErrorBox, Loading, ask, errText, toast, useAsync } from '../ui'
import { upgradedText } from './agentUpgrades'

// Updates: the panel's version, the newest release, and the agents that are older than the panel.
// The panel downloads a release, checks its signature and installs it through the updater service;
// proxies keep running throughout.

interface UpdateView {
  current: string
  latest: string
  newer: boolean
  url: string
  published: number
  notes: string
  checked_at: number
  check_error: string
  auto_update: boolean
  agent_auto_upgrade: boolean
  ready: boolean
  not_ready: string
  state: 'idle' | 'downloading' | 'installing'
  error: string
  /** The proxy software: the version in Settings and the newest release of each. */
  cores: {
    name: string
    version: string
    latest: string
    url: string
    published: number
    error: string
    behind: number
    skipped: string
    skip_why: string
    follows: boolean
  }[]
  cores_checked_at: number
  core_auto_upgrade: boolean
  outdated_agents: { id: number; name: string; version: string; online: boolean }[]
  /** The database the panel keeps its data in, e.g. PostgreSQL 18.6 or SQLite 3.53.4. */
  database: string
}

export function Updates() {
  const v = useAsync(() => get<UpdateView>('/api/update'))
  const [busy, setBusy] = useState('')
  const [agents, setAgents] = useState(true)
  const [err, setErr] = useState('')
  const [notes, setNotes] = useState(false)
  const state = v.data?.state

  // while an update installs, the panel restarts: keep asking until it answers with the new version
  useEffect(() => {
    if (state !== 'downloading' && state !== 'installing') return
    const from = v.data?.current
    const timer = setInterval(async () => {
      try {
        const next = await get<UpdateView>('/api/update')
        if (next.current !== from) {
          toast(t('Rosélune {version} is installed', { version: next.current }))
          void loadSession()
        }
        v.set(next)
      } catch {
        // restarting: the next try reaches the new panel
      }
    }, 3000)
    return () => clearInterval(timer)
  }, [state])

  if (!v.data) return v.error ? <ErrorBox error={v.error} retry={v.reload} /> : <Loading />
  const u = v.data

  const act = async (what: string, fn: () => Promise<void>) => {
    setErr('')
    setBusy(what)
    try {
      await fn()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy('')
    }
  }
  const check = () => act('check', async () => v.set(await post<UpdateView>('/api/update/check')))
  const install = async () => {
    const ok = await ask({
      title: t('Install Rosélune {version}?', { version: u.latest }),
      body: (
        <>
          <p style="margin-top:0">
            {t("The panel downloads it, checks that it carries Rosélune's release signature, backs up its database and installs it. The panel restarts once - this page reconnects by itself.")}
          </p>
          <p>
            {t('Proxies keep running: nobody is disconnected.')}{' '}
            {agents ? t("Afterwards every server's agent is upgraded too (the proxies keep running then as well).") : t('The agents stay as they are until you upgrade them.')}
          </p>
        </>
      ),
      confirm: t('Install {version}', { version: u.latest }),
    })
    if (ok) await act('install', async () => v.set(await post<UpdateView>('/api/update/install', { agents })))
  }
  const upgradeAgents = async () => {
    const n = u.outdated_agents.length
    const ok = await ask({
      title: tCount(n, 'Upgrade the agent on {n} server?', 'Upgrade the agent on {n} servers?'),
      body: (
        <p style="margin-top:0">
          {t("Each agent downloads Rosélune {version}'s agent from this panel and restarts itself. The proxies keep running and nobody is disconnected. Offline servers upgrade as soon as they connect.", { version: u.current })}
        </p>
      ),
      confirm: t('Upgrade agents'),
    })
    if (ok)
      await act('agents', async () => {
        toast(upgradedText(await post<AgentsUpgraded>('/api/agents/upgrade')))
        v.set(await get<UpdateView>('/api/update'))
      })
  }
  const setAuto = (on: boolean) =>
    act('auto', async () => {
      const cur = await get<PanelSettings>('/api/settings')
      await put<PanelSettings>('/api/settings', { ...cur, auto_update: on })
      v.set({ ...u, auto_update: on })
      toast(on ? t('New releases install by themselves at night') : t('Automatic updates are off'))
    })

  const setCoreAuto = async (on: boolean) => {
    if (
      on &&
      !(await ask({
        title: t('Let the proxy software update itself?'),
        body: (
          <>
            <p style="margin-top:0">
              {t('The panel looks on GitHub once a day. New releases of Xray, Hysteria, realm, mieru and sing-box install between 03:00 and 05:00 (panel time), one server at a time.')}
            </p>
            <div class="callout warn" style="margin-bottom:0">
              <Icon name="alert" size="sm" />
              <div>{t('Each program that upgrades restarts once: the people connected through it drop for a moment and their apps reconnect by themselves.')}</div>
            </div>
          </>
        ),
        confirm: t('Turn on'),
      }))
    )
      return
    await act('auto', async () => {
      const cur = await get<PanelSettings>('/api/settings')
      await put<PanelSettings>('/api/settings', { ...cur, core_auto_upgrade: on })
      v.set({ ...u, core_auto_upgrade: on })
      toast(on ? t('The proxy software follows its releases') : t('The proxy software now waits for you'))
    })
  }

  const setAgentAuto = (on: boolean) =>
    act('auto', async () => {
      const cur = await get<PanelSettings>('/api/settings')
      await put<PanelSettings>('/api/settings', { ...cur, agent_auto_upgrade: on })
      v.set({ ...u, agent_auto_upgrade: on })
      toast(on ? t('Agents follow the panel by themselves') : t('Agents now wait for you'))
    })

  const working = u.state === 'downloading' || u.state === 'installing'
  return (
    <>
      {err && <ErrorBox error={err} />}
      <section class="panel">
        <div class="ph">
          <span class="pn">01</span>
          <h2 class="h">Rosélune</h2>
          <span class="pm">
            <button type="button" class="btn sm ghost" onClick={() => void check()} disabled={busy !== '' || working}>
              {busy === 'check' ? <span class="spin" /> : t('Check now')}
            </button>
          </span>
        </div>
        <div class="kv-list">
          <div>
            <span class="muted">{t('This panel')}</span> <b>{u.current}</b>
            {u.database && <span class="faint" title={t("meridian db to-postgres / to-sqlite on the panel's host move its data")}> · {t('data in {db}', { db: u.database })}</span>}
          </div>
          <div>
            <span class="muted">{t('Newest release')}</span>{' '}
            {u.latest ? (
              <>
                <b>{u.latest}</b>
                {u.published > 0 && <span class="faint"> · {dateTime(u.published)}</span>}
                {u.url && (
                  <>
                    {' '}
                    ·{' '}
                    <a href={u.url} target="_blank" rel="noopener noreferrer">
                      {t('release page')}
                    </a>
                  </>
                )}
              </>
            ) : (
              <span class="faint">{t('not looked up yet')}</span>
            )}
          </div>
          <div class="faint" style="font-size:12px">
            {u.check_error ? <span class="crit-ink">{u.check_error}</span> : u.checked_at ? <>{t('Looked on GitHub')} <Ago ts={u.checked_at} /></> : t('The panel looks every few hours.')}
          </div>
        </div>
        {working ? (
          <div class="callout" style="margin-top:12px">
            <span class="spin" />
            <div>
              {u.state === 'downloading' ? t('Downloading and checking Rosélune {version}…', { version: u.latest }) : t('Installing Rosélune {version} - the panel restarts in a moment; this page reconnects by itself.', { version: u.latest })}
            </div>
          </div>
        ) : u.newer ? (
          <>
            <div class="callout warn" style="margin-top:12px">
              <Icon name="download" size="sm" />
              <div class="grow">
                {t('Rosélune {version} is available.', { version: u.latest })}{' '}
                {u.notes && (
                  <button type="button" class="linkish" onClick={() => setNotes(!notes)}>
                    {notes ? t('Hide what is new') : t('What is new')}
                  </button>
                )}
              </div>
            </div>
            {notes && <pre class="code" style="max-height:280px;white-space:pre-wrap">{u.notes}</pre>}
            {u.ready ? (
              <div class="row wrap" style="gap:12px;align-items:center;margin-top:12px">
                <button type="button" class="btn primary" onClick={() => void install()} disabled={busy !== ''}>
                  {busy === 'install' ? <span class="spin" /> : <Icon name="download" size="sm" />}
                  {t('Update now')}
                </button>
                <Check checked={agents} onChange={setAgents} label={t("Then upgrade every server's agent")} />
              </div>
            ) : (
              <p class="muted" style="margin-bottom:0">{u.not_ready}</p>
            )}
          </>
        ) : (
          u.latest && <p class="muted" style="margin-bottom:0">{t('This panel runs the newest release.')}</p>
        )}
        {u.error && !working && (
          <div class="callout crit" style="margin-top:12px">
            <Icon name="alert" size="sm" />
            <div>{t('The last update did not go through: {err}', { err: u.error })}</div>
          </div>
        )}
      </section>
      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('Automatic updates')}</h2>
        </div>
        <Check
          checked={u.auto_update}
          disabled={busy !== '' || !u.ready}
          onChange={(on) => void setAuto(on)}
          label={t('Install new releases by themselves')}
          hint={
            u.ready
              ? t('Looked for every few hours, installed between 03:00 and 05:00 (panel time), then every agent follows. Each release must carry Rosélune’s signature; the database is backed up first. Proxies keep running.')
              : u.not_ready
          }
        />
      </section>
      <section class="panel">
        <div class="ph">
          <span class="pn">03</span>
          <h2 class="h">{t('Proxy software')}</h2>
          {u.cores_checked_at > 0 && (
            <span class="pm faint" style="font-size:12px">
              {t('Looked on GitHub')} <Ago ts={u.cores_checked_at} />
            </span>
          )}
        </div>
        <div class="table-wrap">
          <table class="t">
            <tbody>
              {u.cores.map((c) => (
                <tr key={c.name}>
                  <td class="cell-main">{c.name}</td>
                  <td class="mono">{c.version}</td>
                  <td class="right">
                    {!c.follows ? (
                      <span class="faint">{t('closed source, not on GitHub')}</span>
                    ) : c.error ? (
                      <span class="crit-ink">{c.error}</span>
                    ) : c.latest && c.latest === c.skipped ? (
                      <span class="warn-ink" title={c.skip_why}>
                        {t('{version} did not run and is left out', { version: c.skipped })}
                      </span>
                    ) : c.latest && c.latest !== c.version ? (
                      <a href={c.url} target="_blank" rel="noopener noreferrer">
                        {t('newest: {version}', { version: c.latest })}
                      </a>
                    ) : c.behind > 0 ? (
                      <span class="faint">{tCount(c.behind, '{n} server still older', '{n} servers still older')}</span>
                    ) : c.latest ? (
                      <span class="good-ink">{t('up to date')}</span>
                    ) : (
                      <span class="faint">{t('not looked up yet')}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <Check
          checked={u.core_auto_upgrade}
          disabled={busy !== ''}
          onChange={(on) => void setCoreAuto(on)}
          label={t('Follow the releases on GitHub')}
          hint={t('Looked for once a day, installed between 03:00 and 05:00 (panel time), one server at a time. Each program restarts once. A version that does not run is taken back and left out.')}
        />
      </section>
      <section class="panel">
        <div class="ph">
          <span class="pn">04</span>
          <h2 class="h">{t('Agents')}</h2>
          {u.outdated_agents.length > 0 && (
            <span class="pm">
              <button type="button" class="btn sm primary" onClick={() => void upgradeAgents()} disabled={busy !== ''}>
                {busy === 'agents' ? <span class="spin" /> : t('Upgrade all agents')}
              </button>
            </span>
          )}
        </div>
        {u.outdated_agents.length === 0 ? (
          <p class="muted" style="margin:0 0 12px">{t("Every server runs this panel's agent ({version}).", { version: u.current })}</p>
        ) : (
          <>
            <p class="muted" style="margin-top:0">
              {tCount(u.outdated_agents.length, '{n} server runs an older agent. Upgrading never disconnects anyone.', '{n} servers run an older agent. Upgrading never disconnects anyone.')}
              {u.agent_auto_upgrade ? ' ' + t('Online servers catch up by themselves within a few minutes.') : ''}
            </p>
            <div class="table-wrap">
              <table class="t">
                <tbody>
                  {u.outdated_agents.map((s) => (
                    <tr>
                      <td>
                        <a class="cell-main" href={`/servers/${s.id}`}>
                          {s.name}
                        </a>
                      </td>
                      <td class="mono">{s.version}</td>
                      <td class="right">{s.online ? <span class="good-ink">{t('online')}</span> : <span class="faint">{t('offline - upgrades when it connects')}</span>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
        <Check
          checked={u.agent_auto_upgrade}
          disabled={busy !== ''}
          onChange={(on) => void setAgentAuto(on)}
          label={t('Upgrade agents by themselves')}
          hint={t('When an agent is older than the panel, it is upgraded without asking: within minutes, at any hour, a server that was offline when it comes back. The proxies keep running, so nobody is disconnected. It is noted in the timeline. Servers another panel shares with you follow that panel.')}
        />
      </section>
    </>
  )
}
