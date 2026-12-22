// The one-click setup: BBR + fq, fail2ban, SSH on a high port and by keys only, for one server or many -
// with what is so already skipped. Offered when a server is added, in Audit › Servers and on a server's page.
// The dialog says what will happen and is the confirmation; then it shows each server's steps as they go.
import { useEffect, useState } from 'preact/hooks'
import { Server, get, post } from '../api'
import { waitAction } from '../action'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { inTurn } from '../many.ts'
import { STEPS, StepKey, Standing, doneCount, randomPort, standingOf, stepHint, stepLabel } from '../tuning.ts'
import { Field, Modal, ask, errText, run, usePoll } from '../ui'
import { ServerPick } from './ServerPick'

export interface TuneChoice {
  on: Record<StepKey, boolean>
  port: string
  key: string
}

export const allSteps = (): TuneChoice => ({ on: { bbr: true, fail2ban: true, ssh_port: true, keys_only: true }, port: String(randomPort()), key: '' })

const portOf = (c: TuneChoice) => (/^\d{4,5}$/.test(c.port) && Number(c.port) >= 1024 && Number(c.port) <= 65535 ? Number(c.port) : 0)

/** What can be asked for as it stands. */
export const tuneReady = (c: TuneChoice) => STEPS.some((k) => c.on[k]) && (!c.on.ssh_port || portOf(c) > 0)

const bodyOf = (c: TuneChoice, off: StepKey[] = []) => {
  const on = (k: StepKey) => c.on[k] && !off.includes(k)
  return {
    bbr: on('bbr'),
    fail2ban: on('fail2ban'),
    ssh_port: on('ssh_port') ? portOf(c) : 0,
    keys_only: on('keys_only'),
    ssh_key: on('keys_only') ? c.key.trim() : '',
    confirm: true,
  }
}

export const startTune = (id: number, c: TuneChoice) => post<{ steps: StepResult[]; action: number }>(`/api/servers/${id}/tune`, bodyOf(c))

/** The four steps to tick, each with where the servers stand on it. */
export function TuneSteps(props: { value: TuneChoice; onChange: (v: TuneChoice) => void; servers?: Server[]; disabled?: boolean }) {
  const { value: v, servers = [] } = props
  const set = (x: Partial<TuneChoice>) => props.onChange({ ...v, ...x })
  const many = servers.length > 1
  const noKey = !servers.length || servers.some((s) => s.host_now && !s.host_now.key)
  return (
    <div class="tn">
      {STEPS.map((k) => {
        const at = servers.map((s) => standingOf(s, k))
        const n = (x: Standing) => at.filter((y) => y === x).length
        const left = servers.length ? n('todo') : 1
        const why =
          !servers.length || n('todo') === servers.length
            ? ''
            : n('so') === servers.length
              ? t('Already so - skipped')
              : !left
                ? n('moving')
                  ? t('On its way to a new port')
                  : t('Upgrade its agent first')
                : [n('so') && t('{n} already so', { n: n('so') }), n('old') && t('{n} need a newer agent', { n: n('old') })].filter(Boolean).join(' · ')
        return (
          <div class={'tn-step' + (left ? '' : n('so') === servers.length ? ' off so' : ' off')} key={k}>
            <label>
              <input type="checkbox" checked={left ? v.on[k] : n('so') === servers.length} disabled={props.disabled || !left} onChange={(e) => set({ on: { ...v.on, [k]: e.currentTarget.checked } })} />
              <span>
                <b>{stepLabel(k)}</b>
                <small>{stepHint(k)}</small>
              </span>
            </label>
            {why && <em>{!many && !left && n('so') ? t('Already so - skipped') : why}</em>}
            {k === 'ssh_port' && left > 0 && v.on.ssh_port && (
              <div class="tn-more">
                <input class="input mono" inputMode="numeric" maxLength={5} aria-label={t('New SSH port')} value={v.port} disabled={props.disabled} onInput={(e) => set({ port: e.currentTarget.value.replace(/\D/g, '') })} />
                <button type="button" class="btn sm" disabled={props.disabled} onClick={() => set({ port: String(randomPort()) })}>
                  {t('Another')}
                </button>
                {!portOf(v) && <span class="crit-ink">{t('1024 to 65535')}</span>}
              </div>
            )}
            {k === 'keys_only' && left > 0 && v.on.keys_only && noKey && (
              <div class="tn-more">
                <input class="input mono" value={v.key} placeholder={t('Your public key, if none is there yet (ssh-ed25519 …)')} aria-label={t('Your public key')} disabled={props.disabled} autoComplete="off" spellcheck={false} onInput={(e) => set({ key: e.currentTarget.value })} />
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

interface StepResult {
  key: string
  state: 'skipped' | 'done' | 'waiting' | 'queued' | 'failed'
  detail?: string
}

const ORDER = ['bbr', 'fail2ban', 'ssh_port', 'keys_only', 'ssh_key']

/** What one server's steps came to; busy while its agent works. */
interface Row {
  steps: StepResult[]
  busy: boolean
  error?: string
}

function wordOf(x: StepResult): string {
  switch (x.state) {
    case 'skipped':
      return t('It was so already')
    case 'done':
      return t('Done')
    case 'queued':
      return x.detail ? t('Once it is connected') : t('Working…')
    case 'failed':
      return x.detail || t('Failed')
  }
  if (x.key === 'keys_only') return t('Once a key has signed in')
  return t('Checking the new port from outside')
}

/** The setup of one server or several; with pick, which ones is chosen here. */
export function TuneDialog(props: { servers: Server[]; pick?: boolean; onClose: () => void; onChanged?: () => void }) {
  const [v, setV] = useState(allSteps)
  const own = props.servers.filter((s) => !s.guest)
  const [ids, setIds] = useState<Set<number>>(() => new Set(own.map((s) => s.id)))
  const servers = own.filter((s) => ids.has(s.id))
  const [rows, setRows] = useState<Record<number, Row> | null>(null)
  const [now, setNow] = useState<Record<number, Server>>({})
  const todo = servers.some((s) => STEPS.some((k) => v.on[k] && standingOf(s, k) === 'todo')) || !!v.key.trim()
  const working = !!rows && servers.some((s) => rows[s.id]?.busy)

  const start = async (e: Event) => {
    e.preventDefault()
    setRows(Object.fromEntries(servers.map((s) => [s.id, { steps: [], busy: true }])))
    const put = (id: number, r: Row) => setRows((x) => ({ ...x, [id]: r }))
    // every server is told first, and works at once; what came of it is then read one after the other
    const sent: { id: number; name: string; action: number; steps: StepResult[] }[] = []
    await inTurn(servers, async (s) => {
      try {
        const r = await startTune(s.id, v)
        const steps = [...r.steps].sort((a, b) => ORDER.indexOf(a.key) - ORDER.indexOf(b.key))
        const busy = r.action > 0 && s.status === 'online'
        put(s.id, { steps, busy })
        if (busy) sent.push({ id: s.id, name: s.name, action: r.action, steps })
      } catch (e) {
        put(s.id, { steps: [], busy: false, error: errText(e) })
      }
    })
    await inTurn(sent, async (s) => {
      try {
        const a = await waitAction(s.action, 360000)
        let told: StepResult[] = []
        try {
          told = JSON.parse(a.output).steps || []
        } catch {
          told = s.steps.filter((x) => x.state === 'queued').map((x) => ({ key: x.key, state: 'failed', detail: a.output }))
        }
        put(s.id, { steps: s.steps.map((x) => told.find((y) => y.key === x.key) || x), busy: false })
      } catch (e) {
        put(s.id, { steps: s.steps, busy: false, error: errText(e) })
      }
    })
    props.onChanged?.()
  }

  // a new SSH port is proved from outside after the steps are through: followed while this is open
  const moving = !!rows && !working && servers.some((s) => rows[s.id]?.steps.some((x) => x.key === 'ssh_port' && x.state === 'waiting'))
  usePoll(
    () => {
      if (moving) void get<Server[]>('/api/servers').then((l) => setNow(Object.fromEntries(l.map((s) => [s.id, s]))), () => {})
    },
    5000,
    [moving],
  )
  const seen = (s: Server, x: StepResult): [StepResult, string] => {
    const n = now[s.id]
    if (x.key === 'ssh_port' && x.state === 'waiting' && n?.host_now) {
      if (!n.ssh_move && n.host_now.ssh_ports?.includes(portOf(v))) return [{ ...x, state: 'done' }, t('On port {port}', { port: portOf(v) })]
      if (n.ssh_move && n.ssh_move.state !== 'checking') return [x, n.ssh_move.state === 'closed' ? t('Closed from outside - open port {port} at the provider', { port: n.ssh_move.port }) : t('Sign in on port {port}, then finish on its page', { port: n.ssh_move.port })]
    }
    return [x, wordOf(x)]
  }

  return (
    <Modal
      title={t('One-click setup')}
      onClose={props.onClose}
      dismissable={!rows}
      footer={
        rows ? (
          <button class="btn primary" onClick={props.onClose}>
            {working ? t('Carry on in the background') : t('Close')}
          </button>
        ) : (
          <>
            <button class="btn ghost" onClick={props.onClose}>
              {t('Cancel')}
            </button>
            <button class="btn primary" form="tune" disabled={!servers.length || !tuneReady(v) || !todo}>
              {servers.length > 1 ? t('Set up {n} servers', { n: servers.length }) : t('Set up')}
            </button>
          </>
        )
      }
    >
      {rows ? (
        <div class="tn-rows" aria-live="polite">
          {servers.map((s) => {
            const r = rows[s.id]
            return (
              <section key={s.id}>
                <h3>
                  <a href={`/servers/${s.id}`}>{s.name}</a>
                  {r?.busy && <span class="spin" />}
                </h3>
                {r?.error && <p class="crit-ink">{r.error}</p>}
                {r?.steps.map((x) => {
                  const [y, word] = seen(s, x)
                  return (
                    <div class={'tn-res ' + y.state} key={x.key}>
                      <i>
                        <Icon name={y.state === 'failed' ? 'close' : y.state === 'waiting' || y.state === 'queued' ? 'clock' : 'check'} size="sm" />
                      </i>
                      <b>{stepLabel(x.key)}</b>
                      <span>{word}</span>
                    </div>
                  )
                })}
              </section>
            )
          })}
          {servers.some((s) => rows[s.id]?.steps.some((x) => x.key === 'ssh_port' && (x.state === 'waiting' || x.state === 'queued'))) && (
            <p class="muted">{t('From now on, sign in over SSH with port {port} (ssh -p {port}). The old port stays open until the new one is proven.', { port: portOf(v) })}</p>
          )}
        </div>
      ) : (
        <form id="tune" onSubmit={start}>
          {props.pick ? (
            <Field label={t('Servers')}>
              <ServerPick servers={own} value={ids} onChange={setIds} hint={(s) => t('{n} of {all} done', { n: doneCount(s), all: STEPS.length })} />
            </Field>
          ) : (
            <p class="lm-who">
              {servers.slice(0, 8).map((s) => s.name).join(', ')}
              {servers.length > 8 && ' ' + tCount(servers.length - 8, 'and {n} more', 'and {n} more')}
            </p>
          )}
          <TuneSteps value={v} onChange={setV} servers={servers} />
          <p class="faint" style="margin-bottom:0">{t('What a server has already is skipped. Connected users and open SSH sessions are not affected.')}</p>
        </form>
      )}
    </Modal>
  )
}

/** SSH answers on two ports: what the panel found, and the way on or back. */
export function SSHMoveNote(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  const m = s.ssh_move
  const [sent, setSent] = useState(false)
  useEffect(() => setSent(false), [m?.port])
  if (!m) return null
  const old = m.old.join(', ')
  const end = async (finish: boolean) => {
    const ok = await ask({
      title: finish ? t('Close the old SSH port?') : t('Go back to the old SSH port?'),
      body: (
        <p style="margin-top:0">
          {finish
            ? t('Did a new SSH connection to {name} on port {port} get in? Then port {old} is closed and SSH answers on {port} only.', { name: s.name, port: m.port, old })
            : t('SSH on {name} answers on port {old} only, as before. Open sessions stay.', { name: s.name, old })}
        </p>
      ),
      confirm: finish ? t('Close port {old}', { old }) : t('Go back'),
      danger: finish,
    })
    if (!ok) return
    if (await run(() => post(`/api/servers/${s.id}/tune/port`, { finish, confirm: true }), t('Sent to the server'))) {
      setSent(true)
      props.onChanged()
    }
  }
  return (
    <div class="callout warn tn-move">
      <Icon name="key" size="sm" />
      <div class="grow">
        <b>{t('SSH answers on port {port}, and still on {old}', { port: m.port, old })}</b>
        <div>
          {m.state === 'closed'
            ? t('The new port does not answer from outside: open it in the provider’s firewall. The panel keeps trying and then closes the old one.')
            : m.state === 'yourself'
              ? t('The panel cannot try it from outside. Sign in with ssh -p {port}, then close the old port here.', { port: m.port })
              : m.state === 'kept'
                ? t('The new port works, but the server could not close the old one. It is tried again once a day; the server’s events say why.')
                : t('The panel is trying the new port from outside, and then closes the old one.')}
        </div>
      </div>
      <span class="row wrap" style="gap:6px">
        <button class="btn sm ghost" disabled={sent} onClick={() => void end(false)}>
          {t('Go back')}
        </button>
        <button class="btn sm" disabled={sent} onClick={() => void end(true)}>
          {t('It works - finish')}
        </button>
      </span>
    </div>
  )
}

