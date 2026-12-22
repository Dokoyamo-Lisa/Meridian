// Turtle shell: a server's own ports (SSH and the like) let in only the supervisor's other servers and the
// panel. For one server or many: a 10-minute trial first, then kept - or it ends by itself.
import { useState } from 'preact/hooks'
import { Server, get, post, put, until } from '../api'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { failedText, inTurn } from '../many.ts'
import { Check, ErrorBox, Modal, ask, errText, run, toast } from '../ui'

export const inShell = (s: Server) => (s.access?.shell || 'off') !== 'off'
const onTrial = (s: Server) => s.access?.shell === 'trial'

/** Why a server cannot go into a shell (empty: it can). */
const cannot = (s: Server) => (s.guest ? t('its owner decides about that') : s.status === 'pending' ? t('not connected yet') : !s.caps?.host_allow ? t('needs agent 1.5.5 or later') : '')

export async function putShell(servers: Server[], on: boolean) {
  const failed = await inTurn(servers, (s) => put(`/api/servers/${s.id}/shell`, { on, confirm: true }))
  if (failed.length === servers.length) throw failed[0].error
  if (failed.length) toast(failedText(failed))
  else toast(on ? t('In the shell, on trial for 10 minutes') : t('Out of the shell'))
}

export async function keepShell(servers: Server[]): Promise<boolean> {
  const many = servers.length > 1
  const ok = await ask({
    title: many ? t('Keep {n} servers in their shells?', { n: servers.length }) : t('Keep {name} in its shell?', { name: servers[0].name }),
    body: <p style="margin-top:0">{t('Did you get in over one of your other servers, or do you use the panel’s console? Then it stays until you take it out.')}</p>,
    confirm: t('Keep it on'),
  })
  if (!ok) return false
  return !!(await run(async () => {
    const failed = await inTurn(servers, (s) => post(`/api/servers/${s.id}/shell/keep`, { confirm: true }))
    if (failed.length) throw new Error(failedText(failed))
  }, t('Kept')))
}

/** The window for one server or several; all are the servers there are, for the way in. */
export function ShellDialog(props: { servers: Server[]; all: Server[]; onClose: () => void; onChanged: () => void }) {
  const can = props.servers.filter((s) => !cannot(s))
  const [on, setOn] = useState(can.length > 0 && can.every(inShell))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const change = can.filter((s) => inShell(s) !== on)
  const ways = props.all.filter((s) => !s.guest && s.status === 'online' && !inShell(s) && !(on && change.some((x) => x.id === s.id)))
  const stuck = on && change.length > 0 && !ways.length
  const trial = props.servers.filter(onTrial)
  const name = props.servers.length > 1 ? t('{n} servers', { n: props.servers.length }) : props.servers[0].name
  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      await putShell(change, on)
      props.onChanged()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
      setBusy(false)
    }
  }
  return (
    <Modal
      title={`${t('Turtle shell')} · ${name}`}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          {trial.length > 0 && !change.length && (
            <button class="btn" disabled={busy} onClick={() => void keepShell(trial).then((ok) => ok && (props.onChanged(), props.onClose()))}>
              {t('Keep it on')}
            </button>
          )}
          <button class="btn primary" disabled={busy || !change.length || stuck} onClick={() => void save()}>
            {busy ? <span class="spin" /> : on ? t('Start its trial') : t('Take it out')}
          </button>
        </>
      }
    >
      {err && <ErrorBox error={err} />}
      <Check
        checked={on}
        onChange={setOn}
        disabled={busy || !can.length}
        label={t('Only my other servers get in')}
        hint={t('SSH and the server’s other own ports look closed to everyone else, your own computer included. Its proxies and users are not affected.')}
      />
      <ul class="sh-notes">
        <li>{t('Your way in: over one of your other servers, or the panel’s console.')}</li>
        <li>{t('It starts with a 10-minute trial and ends by itself unless you keep it.')}</li>
        <li>{t('Open SSH sessions stay. Ports kept open to everyone in its IP allowlist stay open.')}</li>
      </ul>
      {on && change.length > 0 && ways.length > 0 && (
        <p class="muted" style="margin-bottom:0">
          {t('Outside, as your way in: {list}', { list: ways.slice(0, 6).map((s) => s.name).join(t(', ')) + (ways.length > 6 ? ' …' : '') })}
        </p>
      )}
      {stuck && (
        <div class="callout warn" style="margin-bottom:0">
          <Icon name="alert" size="sm" />
          <div>{t('Leave at least one server that is online outside - it is your way in to the others.')}</div>
        </div>
      )}
      {props.servers.filter(cannot).map((s) => (
        <p class="faint" style="margin-bottom:0">
          {s.name}: {cannot(s)}
        </p>
      ))}
    </Modal>
  )
}

/** The shell on the server's page, in Access control: where it stands, and the window to change it. */
export function ShellRow(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  const [all, setAll] = useState<Server[] | null>(null)
  return (
    <div class="sh-row">
      <span>
        <b>{t('Turtle shell')}</b>
        <small>{inShell(s) ? t('SSH and its other own ports let in only your other servers.') : t('Let only your other servers reach SSH and its other own ports.')}</small>
      </span>
      <button type="button" class="btn sm" onClick={() => void run(async () => setAll(await get<Server[]>('/api/servers')))}>
        {inShell(s) ? t('Change settings') : t('Turn on')}
      </button>
      {all && <ShellDialog servers={[s]} all={all} onClose={() => setAll(null)} onChanged={props.onChanged} />}
    </div>
  )
}

/** The trial's reminder on the server's page. */
export function ShellNote(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  if (!onTrial(s)) return null
  return (
    <div class="callout warn tn-move">
      <Icon name="shield" size="sm" />
      <div class="grow">
        <b>{t('In its shell on trial · ends {time}', { time: until(s.allowlist?.shell_until || 0) })}</b>
        <div>{t('Try to sign in over one of your other servers. If you get in, keep it on.')}</div>
      </div>
      <button class="btn sm" onClick={() => void keepShell([s]).then((ok) => ok && props.onChanged())}>
        {t('Keep it on')}
      </button>
    </div>
  )
}
