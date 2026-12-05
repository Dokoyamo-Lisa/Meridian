import { useMemo, useState } from 'preact/hooks'
import { ApiError, NodeView, Plan, Server, User, get, put } from '../api'
import { t, tCount } from '../i18n.ts'
import { Check, ErrorBox, Modal, Search, Seg, ask, errText, toast, useAsync } from '../ui'

// Who can use a protocol: worked out from each user's access (everything, whole servers, single
// protocols), changed here for many users at once or, on the Protocols page, for one user at a time.

export type Access = 'all' | 'server' | 'protocol' | 'none'

export function accessOf(u: User, n: NodeView): Access {
  const sc = u.scope || {}
  if (!sc.none && !sc.servers?.length && !sc.protocols?.length) return 'all'
  if (sc.servers?.includes(n.server_id)) return 'server'
  if (sc.protocols?.includes(n.id)) return 'protocol'
  return 'none'
}

export function accessText(a: Access): string {
  switch (a) {
    case 'all':
      return t('has everything, new servers included')
    case 'server':
      return t('has the whole server, new protocols included')
    case 'protocol':
      return t('has this protocol')
    case 'none':
      return t('does not have it')
  }
}

interface SetResult {
  given: string[]
  taken: string[]
  split: string[]
}

/** Gives a protocol to some users and takes it from others; asks first when someone loses
 * everything-access or whole-server access to it. Returns false when nothing was done. */
export async function setNodeUsers(n: NodeView, server: Server, give: User[], take: User[]): Promise<boolean> {
  const wide = take.filter((u) => accessOf(u, n) === 'all' || accessOf(u, n) === 'server')
  let split = false
  if (wide.length) {
    const through = wide.every((u) => accessOf(u, n) === 'server') ? t('the whole server {name}', { name: server.name }) : t('everything, or a whole server')
    split = await ask({
      title: t('Take {node} from {who}?', { node: n.name || n.label, who: wide.length === 1 ? wide[0].name : tCount(wide.length, '{n} user', '{n} users') }),
      body: (
        <>
          <p style="margin-top:0">
            <b>{wide.map((u) => u.name).join(', ')}</b>{' '}
            {wide.length === 1 ? t('has it through {through}.', { through }) : t('have it through {through}.', { through })}
          </p>
          <p>
            {t(
              'Their access is written out as the servers and protocols they have now, less this one: they keep everything else, but no longer get new servers or protocols by themselves. Their devices connected through this protocol are disconnected.',
            )}
          </p>
        </>
      ),
      confirm: t('Take it'),
      danger: true,
    })
    if (!split) return false
  } else if (take.length) {
    const ok = await ask({
      title: t('Take {node} from {who}?', { node: n.name || n.label, who: take.length === 1 ? take[0].name : tCount(take.length, '{n} user', '{n} users') }),
      body: <p style="margin-top:0">{t('Their devices connected through it on {server} are disconnected, and it leaves their links the next time their apps refresh.', { server: server.name })}</p>,
      confirm: t('Take it'),
      danger: true,
    })
    if (!ok) return false
  }
  try {
    const r = await put<SetResult>(`/api/nodes/${n.id}/users`, { give: give.map((u) => u.id), take: take.map((u) => u.id), split })
    const parts = [
      r.given.length && t('given to {who}', { who: r.given.length === 1 ? r.given[0] : tCount(r.given.length, '{n} user', '{n} users') }),
      r.taken.length && t('taken from {who}', { who: r.taken.length === 1 ? r.taken[0] : tCount(r.taken.length, '{n} user', '{n} users') }),
    ].filter(Boolean)
    toast(parts.length ? t('{node}: {changes} - applied live', { node: n.name || n.label, changes: parts.join(', ') }) : t('Nothing changed'))
    return true
  } catch (e) {
    toast(errText(e))
    return false
  }
}

/** Who can use one protocol: everyone with how they have it, ticked to give or take it. */
export function AccessDialog(props: { node: NodeView; server: Server; users: User[]; onClose: () => void; onSaved: () => void }) {
  const n = props.node
  const plans = useAsync(() => get<Plan[]>('/api/plans').catch((e) => (e instanceof ApiError && e.status === 403 ? [] : Promise.reject(e))))
  const [q, setQ] = useState('')
  const [plan, setPlan] = useState(0)
  const [show, setShow] = useState<'all' | 'have' | 'lack'>('all')
  const start = useMemo(() => new Map(props.users.map((u) => [u.id, accessOf(u, n) !== 'none'])), [])
  const [want, setWant] = useState<Map<number, boolean>>(() => new Map(start))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const list = props.users.filter((u) => {
    if (q && !u.name.toLowerCase().includes(q.toLowerCase())) return false
    if (plan && u.plan_id !== plan) return false
    if (show === 'have' && !want.get(u.id)) return false
    if (show === 'lack' && want.get(u.id)) return false
    return true
  })
  const set = (ids: number[], on: boolean) => {
    const m = new Map(want)
    ids.forEach((id) => m.set(id, on))
    setWant(m)
  }
  const give = props.users.filter((u) => want.get(u.id) && !start.get(u.id))
  const take = props.users.filter((u) => !want.get(u.id) && start.get(u.id))
  const have = props.users.filter((u) => want.get(u.id)).length

  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      if (await setNodeUsers(n, props.server, give, take)) props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={t('Who can use {name}', { name: n.name || n.label })}
      onClose={props.onClose}
      wide
      footer={
        <>
          <span class="muted grow" style="font-size:12px">
            {give.length || take.length
              ? [
                  give.length && t('{users} get it', { users: tCount(give.length, '{n} user', '{n} users') }),
                  take.length && t('{users} lose it', { users: tCount(take.length, '{n} user', '{n} users') }),
                ]
                  .filter(Boolean)
                  .join(' · ')
              : t('{have} of {total} can use it', { have, total: tCount(props.users.length, '{n} user', '{n} users') })}
          </span>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" disabled={busy || (!give.length && !take.length)} onClick={() => void save()}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </>
      }
    >
      {err && <ErrorBox error={err} />}
      <p class="muted" style="margin-top:0">
        {t('{label} on {server}, port {port}.', { label: n.label, server: props.server.name, port: n.public_port || n.port })}
        {n.pass_only ? ' ' + t('It serves only proxy passes: users cannot connect to it directly, whatever is ticked here.') : ''}
      </p>
      <div class="access-tools">
        <Search value={q} onInput={setQ} placeholder={t('Find a user')} />
        {(plans.data || []).length > 0 && (
          <select class="input" value={plan} onChange={(e) => setPlan(Number(e.currentTarget.value))} aria-label={t('Plan')}>
            <option value={0}>{t('Every plan')}</option>
            {(plans.data || []).map((p) => (
              <option value={p.id}>{p.name}</option>
            ))}
          </select>
        )}
        <Seg
          value={show}
          onChange={setShow}
          options={[
            ['all', t('Everyone')],
            ['have', t('Has it')],
            ['lack', t('Does not')],
          ]}
        />
      </div>
      <div class="access-bulk">
        <button class="linkish" onClick={() => set(list.map((u) => u.id), true)}>
          {list.length === props.users.length ? t('Tick the whole list') : t('Tick the {users} shown', { users: tCount(list.length, '{n} user', '{n} users') })}
        </button>
        <button class="linkish" onClick={() => set(list.map((u) => u.id), false)}>
          {t('Untick them')}
        </button>
        {(give.length > 0 || take.length > 0) && (
          <button class="linkish" onClick={() => setWant(new Map(start))}>
            {t('Undo my changes')}
          </button>
        )}
      </div>
      <div class="access-list">
        {list.map((u) => {
          const a = accessOf(u, n)
          const on = !!want.get(u.id)
          const hint =
            on === start.get(u.id)
              ? accessText(a)
              : on
                ? t('gets it when you save')
                : a === 'all' || a === 'server'
                  ? t('loses it when you save - the rest of their access is written out')
                  : t('loses it when you save')
          return <Check checked={on} onChange={(v) => set([u.id], v)} label={u.name + (u.paused ? ` (${t('paused')})` : '')} hint={hint} />
        })}
        {list.length === 0 && <p class="muted">{props.users.length ? t('No user matches.') : t('There are no users yet.')}</p>}
      </div>
    </Modal>
  )
}
