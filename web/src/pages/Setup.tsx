import { useState } from 'preact/hooks'
import { ScanView, Server, User, get, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate } from '../router'
import { Ago, Check, Code, ErrorBox, Loading, Modal, ask, errText, toast, useAsync } from '../ui'
import { waitAction } from '../action'
import { PrepSteps, prepTrouble, preparing } from './ServerPrep'
import { NewUsers } from './Users'

// ServerSetup walks an admin through getting a new server ready, step by step, and follows the
// agent live. It stays useful later too: the troubleshooting covers an agent that stopped reporting.
export function ServerSetup(props: { server: Server; install: string; onDone: () => void }) {
  const s = props.server
  const connected = s.first_seen_at > 0
  const coresUp = Object.values(s.cores || {}).some((c) => c.running)
  const hasProtocols = s.nodes.length > 0
  const panelURL = location.origin
  const waitingLong = !connected && Date.now() / 1000 - s.created_at > 120
  // preparing the server (agents 1.4 and later): the cores from their official releases, and what the host offers
  const prepStep = !!s.caps?.prepare || !!s.prepare
  const prepDone = !!s.prepare && !preparing(s.prepare) && !prepTrouble(s.prepare).failed.length
  const step = !connected ? 2 : prepStep && !prepDone ? 3 : !hasProtocols ? (prepStep ? 4 : 3) : prepStep ? 5 : 4
  const nProto = prepStep ? 4 : 3

  return (
    <section class="panel">
      <div class="ph">
        <h2 class="h">{t('Set up {name}', { name: s.name })}</h2>
        <span class="pm">
          <button class="btn sm ghost" onClick={props.onDone}>
            {t('Hide the guide')}
          </button>
        </span>
      </div>
      <div class="setup">
        <div class={'setup-step ' + (connected ? 'done' : '')}>
          <span class="n">{connected ? <Icon name="check" size="sm" /> : 1}</span>
          <h3>{t('Check the server')}</h3>
          <div class="body">
            <ul>
              <li>{t('Linux with systemd (Debian 11+, Ubuntu 20.04+, AlmaLinux / Rocky 8+, Fedora, Arch) or Alpine Linux (OpenRC) - 64-bit, amd64 or arm64.')}</li>
              <li>
                {t('On Alpine the proxies (Xray, Hysteria2) work as they are. WireGuard, kernel port forwards, country rules and IP blocks also need')}{' '}
                <span class="mono">apk add nftables iproute2</span>
                {t(" - the server's page says when they are missing.")}
              </li>
              <li>{t('You can log in as root (or use sudo) over SSH.')}</li>
              <li>
                {t('The server can reach this panel: ')}
                <span class="mono">{panelURL}</span>
                {t('. Nothing needs to reach the server from the panel.')}
              </li>
              <li>{t("The server's clock is right (it is checked when the agent signs its messages).")}</li>
            </ul>
          </div>
        </div>

        <div class={'setup-step ' + (connected ? 'done' : 'now')}>
          <span class="n">{connected ? <Icon name="check" size="sm" /> : 2}</span>
          <h3>{t('Paste this command on the server')}</h3>
          <div class="body">
            {!connected ? (
              <>
                <p style="margin:0 0 8px">{t('Log in to the server, then paste this as root. It checks the download, installs the agent as a service, and connects it to this panel.')}</p>
                {props.install ? <Code text={props.install} label={t('Copy install command')} /> : <p class="muted">{t('Use a full-access session to see the install command.')}</p>}
                <div class="callout" style="margin-top:10px">
                  <Icon name="lock" size="sm" />
                  <div>{t("The command contains this server's secret. Treat it like a password; if it leaks, issue a new one from More actions → Rotate agent token.")}</div>
                </div>
              </>
            ) : null}
            {!connected ? (
              <div class="row" style="gap:10px;margin-top:6px">
                <span class="spin" />
                <span>{t('Waiting for the server to connect - this page updates by itself.')}</span>
              </div>
            ) : (
              <p style="margin:0">
                {t('Connected ')}
                <Ago ts={s.first_seen_at} />
                {t(' from ')}
                <b>{s.hostname || s.ipv4}</b>
                {s.os ? ` (${s.os}${s.arch ? ', ' + s.arch : ''})` : ''}
                {t('.')}
              </p>
            )}
            {!connected && (
              <details class="trouble" open={waitingLong}>
                <summary>{waitingLong ? t('It is taking long - what to check') : t('If nothing happens')}</summary>
                <ul>
                  <li>
                    {t('Did the command finish without an error? Run it again - it is safe to repeat. ')}
                    <span class="mono">curl: (6)</span>
                    {t(' or ')}
                    <span class="mono">(7)</span>
                    {t(' means the server cannot reach ')}
                    <span class="mono">{panelURL}</span>
                    {t(': check its firewall and DNS.')}
                  </li>
                  <li>
                    {t('Is the agent running? ')}
                    <Code text="systemctl status meridian-agent --no-pager" />
                    {t(' and its log: ')}
                    <Code text="journalctl -u meridian-agent -n 50 --no-pager" />
                    {t(' - on Alpine: ')}
                    <Code text="rc-service meridian-agent status" />
                    {t(' and ')}
                    <Code text="grep meridian-agent /var/log/messages | tail -50" />
                  </li>
                  <li>
                    {t('“clock skew” in the log: set the time, e.g. ')}
                    <Code text="timedatectl set-ntp true" />
                  </li>
                  <li>{t('“panel refused this agent”: the token was rotated - copy the command above again.')}</li>
                  <li>
                    {t("The panel's address must be the one the server can reach. If this page shows ")}
                    <span class="mono">localhost</span>
                    {t(' or a private address, set the public address in Settings first.')}
                  </li>
                </ul>
              </details>
            )}
          </div>
        </div>

        {prepStep && (
          <div class={'setup-step ' + (prepDone ? 'done' : connected ? 'now' : '')}>
            <span class="n">{prepDone ? <Icon name="check" size="sm" /> : 3}</span>
            <h3>{t('Preparing the server')}</h3>
            <div class="body">
              {!s.prepare ? (
                <p style="margin:0">
                  {connected ? (
                    <span class="row" style="gap:8px">
                      <span class="spin" /> {t('Starting - the agent puts the cores in place and looks at what the server offers.')}
                    </span>
                  ) : (
                    t('Once connected, the agent puts the cores in place from their official releases on GitHub - each checked against its published checksum - and looks at what the server offers. This page follows it.')
                  )}
                </p>
              ) : (
                <>
                  <p style="margin:0 0 8px">
                    {preparing(s.prepare)
                      ? t('The agent puts the cores in place from their official releases on GitHub - each checked against its published checksum - and looks at what the server offers.')
                      : prepTrouble(s.prepare).failed.length
                        ? t('Something failed - it is tried again every few minutes by itself. You can add protocols in the meantime.')
                        : t('Ready. What is missing below only matters for the protocols that need it.')}
                  </p>
                  <PrepSteps prep={s.prepare} />
                </>
              )}
            </div>
          </div>
        )}

        <div class={'setup-step ' + (hasProtocols ? 'done' : step === nProto ? 'now' : '')}>
          <span class="n">{hasProtocols ? <Icon name="check" size="sm" /> : nProto}</span>
          <h3>{t('Add protocols')}</h3>
          <div class="body">
            <p style="margin:0 0 8px">
              {t('Protocols are how users connect. VLESS with REALITY suits most people and needs no domain; add Hysteria2 for long or lossy routes. Only combinations that work can be saved, and you see which apps support each one.')}
            </p>
            <div class="row wrap" style="gap:8px">
              <button class="btn primary" disabled={!connected && step < 2} onClick={() => navigate(`/protocols?add=1&server=${s.id}`)}>
                <Icon name="plus" size="sm" />
                {t('Add a protocol')}
              </button>
              {connected && <ScanButton server={s} />}
            </div>
            {hasProtocols && (
              <p class="muted" style="margin:8px 0 0">
                {s.nodes.map((n) => n.label).join(', ')} {coresUp ? t('- running.') : t('- starting up.')}
              </p>
            )}
          </div>
        </div>

        <div class={'setup-step ' + (step === nProto + 1 ? 'now' : '')}>
          <span class="n">{nProto + 1}</span>
          <h3>{t('Give people access')}</h3>
          <div class="body">
            <p style="margin:0 0 8px">{t('Add users: each gets a link for their apps and a sign-in to see their own usage. Existing users pick up the new server when their apps refresh.')}</p>
            <div class="row wrap" style="gap:8px">
              <a class="btn" href="/users?add=1">
                <Icon name="plus" size="sm" />
                {t('Add a user')}
              </a>
              <a class="btn ghost" href="/security?tab=countries">
                {t('Country rules')}
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}

// ScanButton looks for proxy software already on the server and offers to import it.
export function ScanButton(props: { server: Server }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button class="btn" onClick={() => setOpen(true)} disabled={props.server.status !== 'online'} title={t('Find Xray, V2Ray, 3x-ui, x-ui, sing-box or Hysteria2 already on the server')}>
        <Icon name="search" size="sm" />
        {t('Import existing setup')}
      </button>
      {open && <ImportModal server={props.server} onClose={() => setOpen(false)} />}
    </>
  )
}

export function ImportModal(props: { server: Server; onClose: () => void }) {
  const s = props.server
  const scan = useAsync(() => get<ScanView>(`/api/servers/${s.id}/scan`), [s.id])
  const [scanning, setScanning] = useState(false)
  const [picked, setPicked] = useState<string[]>([])
  const [takeOver, setTakeOver] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [created, setCreated] = useState<User[] | null>(null)

  const start = async () => {
    setScanning(true)
    setErr('')
    try {
      const r = await post<{ id: number }>(`/api/servers/${s.id}/scan`)
      const out = await waitAction(r.id, 120000)
      if (out.status !== 'done') setErr(out.output || t('The scan did not finish'))
      await scan.reload()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setScanning(false)
    }
  }

  const key = (config: string, tag: string, port: number) => `${config}#${tag}#${port}`
  const submit = async () => {
    const items = (scan.data?.found || []).flatMap((f) => f.inbounds.filter((i) => picked.includes(key(f.config, i.tag, i.port))).map((i) => ({ config: f.config, tag: i.tag, port: i.port })))
    if (takeOver) {
      const units = Array.from(new Set((scan.data?.found || []).filter((f) => f.running && f.inbounds.some((i) => picked.includes(key(f.config, i.tag, i.port)))).map((f) => f.unit || f.software)))
      const ok = await ask({
        title: t('Take over from the old service?'),
        body: (
          <>
            <p style="margin-top:0">
              <b>{units.join(', ')}</b>
              {t(' will be stopped and disabled on {name}. Rosélune then serves the same ports with the same keys and passwords, so devices keep working after reconnecting - their connections drop for a moment.', { name: s.name })}
            </p>
            <p>{t('Everything else that service ran stops too. Only continue if Rosélune should replace it completely.')}</p>
          </>
        ),
        confirm: t('Stop it and take over'),
        danger: true,
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      const r = await post<{ users: User[]; notes: string[]; matched: number; nodes: unknown[] }>(`/api/servers/${s.id}/import`, { items, take_over: takeOver, confirm: takeOver })
      const protoPart = tCount(r.nodes.length, 'Imported {n} protocol', 'Imported {n} protocols')
      toast(r.matched ? t('{imported}, {n} user(s) matched by name', { imported: protoPart, n: r.matched }) : protoPart)
      for (const n of r.notes || []) toast(n)
      if ((r.users || []).length) setCreated(r.users)
      else props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  if (created) return <NewUsers users={created} onClose={props.onClose} />
  const found = scan.data?.found || []
  return (
    <Modal
      title={t('Import from {name}', { name: s.name })}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn" onClick={start} disabled={scanning}>
            {scanning ? <span class="spin" /> : <Icon name="refresh" size="sm" />}
            {scan.data?.at ? t('Scan again') : t('Scan the server')}
          </button>
          <button class="btn primary" disabled={busy || picked.length === 0} onClick={submit}>
            {busy ? <span class="spin" /> : picked.length ? t('Import {n}', { n: picked.length }) : t('Import')}
          </button>
        </>
      }
    >
      {err && <ErrorBox error={err} />}
      <p class="muted" style="margin-top:0">
        {t('The agent looks for Xray, V2Ray, 3x-ui, x-ui, sing-box and Hysteria2 and reads their protocols - it changes nothing. Imported protocols keep their keys, and each user keeps their password or ID, so devices that use them keep working.')}
      </p>
      {!scan.data ? (
        <Loading />
      ) : !scan.data.at ? (
        <p>{t('Not scanned yet.')}</p>
      ) : found.length === 0 ? (
        <div class="callout">
          <Icon name="info" size="sm" />
          <div>
            {t('No other proxy software was found (scanned ')}
            <Ago ts={scan.data.at} />
            {t(').')}
          </div>
        </div>
      ) : (
        <>
          {found.map((f) => (
            <div class="subsection">
              <b>
                {f.software} <span class="faint mono">{f.config}</span>
              </b>
              <span class="muted">{f.running ? (f.unit ? t('running as {unit}', { unit: f.unit }) : t('running')) : t('installed, not running')}</span>
              {f.error && <span class="crit-ink">{f.error}</span>}
              {f.inbounds.map((i) => {
                const userList = i.users.slice(0, 8).join(', ') + (i.users.length > 8 ? '…' : '')
                const usersHint = tCount(i.users.length, '{n} user: {list}', '{n} users: {list}', { list: userList })
                return (
                  <Check
                    disabled={!i.importable || i.imported}
                    checked={picked.includes(key(f.config, i.tag, i.port))}
                    onChange={(v) => setPicked(v ? [...picked, key(f.config, i.tag, i.port)] : picked.filter((x) => x !== key(f.config, i.tag, i.port)))}
                    label={
                      <>
                        {i.label || i.protocol} <span class="mono">:{i.port}</span> <span class="faint">· {i.tag}</span>
                      </>
                    }
                    hint={i.imported ? t('Already imported.') : i.importable ? (i.why ? `${usersHint} - ${i.why}` : usersHint) : i.why}
                  />
                )
              })}
            </div>
          ))}
          <Check
            checked={takeOver}
            onChange={setTakeOver}
            label={t('Take over: stop the old service and use the same ports')}
            hint={t('Devices keep working without any change. Without this, nothing is stopped: the import uses new ports where the old ones are busy, and users need their new links.')}
          />
        </>
      )}
    </Modal>
  )
}
