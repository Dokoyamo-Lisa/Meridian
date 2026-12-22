// The Protocols page as one list: every protocol on a line under its server, each value a button that
// changes it - for one protocol, or for all the ticked ones.

import { ComponentChildren } from 'preact'
import { useMemo, useState } from 'preact/hooks'
import { NodeView, Server, User, del, flag, patch, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { failedText, inTurn } from '../many'
import { Field, Seg, ask, run, toast } from '../ui'
import { AddCategory } from './BlockPage'
import { DIRECT, Entry, nodeMap, nodeTitle, pathFrom, wayText } from './BridgeEditor'
import { Column, EditGrid, EditModal, Group, shared } from './EditGrid'
import { ExitEdit, canPass } from './ExitEdit'
import { accessOf } from './ProtoAccess'

interface Row extends Entry {
  id: number
  name: string
}
type Key = 'users' | 'out' | 'backups' | 'sites' | 'on'

const canBlock = (kind: string) => kind !== 'wireguard' && kind !== 'snell'
const count = (n: number) => tCount(n, '{n} protocol', '{n} protocols')
const names = (l: Entry[]) => l.map((x) => `${x.s.name} · ${nodeTitle(x.n)}`)

/** What is said before protocols other traffic passes through are turned off or removed. */
function carried(l: Entry[]): ComponentChildren {
  const via = [...new Set(l.flatMap((x) => [...(x.n.pass_entries || []), ...(x.n.route_uses || [])]))]
  return via.length > 0 && <p>{t('Traffic of these passes through and is blocked meanwhile: {list}', { list: via.join(', ') })}</p>
}

async function forAll(l: Entry[], what: (x: Entry) => Promise<unknown>, done: string) {
  const failed = await inTurn(
    l.map((x) => ({ name: `${x.s.name} · ${nodeTitle(x.n)}`, x })),
    ({ x }) => what(x),
  )
  toast(failed.length ? failedText(failed) : done)
}

async function turn(l: Entry[], on: boolean): Promise<boolean> {
  const change = l.filter((x) => x.n.enabled !== on)
  if (!change.length) return false
  if (
    !on &&
    !(await ask({
      title: change.length === 1 ? t('Turn off {label}?', { label: nodeTitle(change[0].n) }) : t('Turn off {n} protocols?', { n: change.length }),
      body: (
        <>
          <p style="margin-top:0">{names(change).join(', ')}</p>
          <p>{t('Everyone connected through them is disconnected, until you turn them on again.')}</p>
          {carried(change)}
        </>
      ),
      confirm: t('Turn off'),
      danger: true,
    }))
  )
    return false
  await forAll(change, (x) => patch(`/api/nodes/${x.n.id}`, { enabled: on }), on ? t('Turned on') : t('Turned off'))
  return true
}

async function remove(l: Entry[]): Promise<boolean> {
  const ok = await ask({
    title: l.length === 1 ? t('Remove {label} from {server}?', { label: nodeTitle(l[0].n), server: l[0].s.name }) : t('Remove {n} protocols?', { n: l.length }),
    body: (
      <>
        <p style="margin-top:0">{names(l).join(', ')}</p>
        <p>{t("Everyone connected through them is disconnected, and they disappear from every user's link the next time their apps refresh.")}</p>
        {carried(l)}
      </>
    ),
    confirm: t('Remove'),
    danger: true,
  })
  if (ok) await forAll(l, (x) => del(`/api/nodes/${x.n.id}`), t('Removed'))
  return ok
}

async function newKeys(x: Entry): Promise<boolean> {
  const ok = await ask({
    title: t('New keys for {label}?', { label: nodeTitle(x.n) }),
    body: <p style="margin-top:0">{t('The protocol gets fresh keys (and a new self-signed certificate where it has one). Every device using it stops working until it refreshes its subscription. Use this if keys leaked.')}</p>,
    confirm: t('Regenerate keys'),
    danger: true,
  })
  return ok && !!(await run(() => post(`/api/nodes/${x.n.id}/regenerate`), t('New keys issued - devices must refresh')))
}

export function ProtoList(props: {
  servers: Server[] // all of them, for ways through others
  shown: { s: Server; nodes: NodeView[]; folded: boolean; head: ComponentChildren }[]
  users: User[]
  href: (id: number) => string
  onEdit: (id: number) => void
  onAccess: (x: Entry) => void
  onCopy: (l: Entry[]) => void
  onChanged: () => void
  deps: unknown[]
}) {
  const byNode = useMemo(() => nodeMap(props.servers), [props.servers])
  const [picked, setPicked] = useState<Set<number>>(new Set())
  const [edit, setEdit] = useState<{ key: 'out' | 'backups' | 'sites'; rows: Entry[] } | null>(null)
  const groups: Group<Row>[] = props.shown.map(({ s, nodes, folded, head }) => ({ id: s.id, head, folded, rows: nodes.map((n) => ({ id: n.id, name: nodeTitle(n), n, s })) }))
  const rows = groups.flatMap((g) => g.rows)

  const columns: Column<Row, Key>[] = [
    {
      key: 'users',
      label: t('Users'),
      one: true,
      value: ({ n }) => {
        if (n.pass_only) return null
        const can = props.users.filter((u) => accessOf(u, n) !== 'none').length
        return can === props.users.length ? t('All') : `${can} / ${props.users.length}`
      },
      sub: ({ n }) => (n.pass_only ? t('chains only') : n.online ? t('{n} online', { n: n.online }) : ''),
    },
    {
      key: 'out',
      label: t('Goes out'),
      value: ({ n }) => (n.pass_node ? byNode.get(n.pass_node)?.s.name || t('a removed protocol') : n.pass_ext ? n.pass_name || t('External node') : canPass(n.kind) ? t('Directly') : null),
      sub: ({ n }) => {
        if (n.pass_broken) return t('blocked')
        const on = n.pass_node ? pathFrom(byNode, n.pass_node).slice(1) : []
        return on.length ? t('then {way}', { way: wayText(on) }) : ''
      },
      warn: ({ n }) => !!n.pass_broken,
    },
    {
      key: 'backups',
      label: t('Backup routes'),
      value: ({ n }) => {
        const b = n.pass_backups || []
        return b.length ? b.map((id) => (id === DIRECT ? t('Directly') : byNode.get(id)?.s.name || '?')).join(', ') : null
      },
    },
    {
      key: 'sites',
      label: t('Blocked sites'),
      value: ({ n }) => (n.blocked_sites?.length ? tCount(n.blocked_sites.length, '{n} site', '{n} sites') : null),
      sub: ({ n }) => n.blocked_sites?.slice(0, 2).join(', '),
    },
    { key: 'on', label: t('State'), value: ({ n }) => (n.enabled ? t('On') : t('Off')), warn: ({ n }) => !n.enabled },
  ]
  const after = async (p: Promise<boolean>) => {
    if (await p) props.onChanged()
  }

  return (
    <>
      <EditGrid<Row, Key>
        rows={rows}
        groups={groups}
        columns={columns}
        head={t('Protocol')}
        href={(r) => props.href(r.id)}
        note={({ n }) => `${n.name ? n.label + ' · ' : ''}${n.public_port || n.port} ${n.net === 'both' ? 'tcp+udp' : n.net}`}
        picked={picked}
        onPick={setPicked}
        onEdit={(key, l) => {
          if (key === 'on') void after(turn(l, l.every((x) => !x.n.enabled)))
          else if (key === 'users') l[0].n.pass_only ? props.onEdit(l[0].id) : props.onAccess(l[0])
          else setEdit({ key, rows: l })
        }}
        actions={(l) => (
          <>
            {l.some((x) => !x.n.enabled) && (
              <button type="button" class="btn sm" onClick={() => void after(turn(l, true))}>
                {t('Turn on')}
              </button>
            )}
            {l.some((x) => x.n.enabled) && (
              <button type="button" class="btn sm" onClick={() => void after(turn(l, false))}>
                {t('Turn off')}
              </button>
            )}
            <button type="button" class="btn sm" onClick={() => props.onCopy(l)}>
              {t('Copy to other servers…')}
            </button>
            <button type="button" class="btn sm" onClick={() => void after(remove(l))}>
              {t('Remove…')}
            </button>
          </>
        )}
        menu={(r) => (
          <>
            <button onClick={() => props.onEdit(r.id)}>
              <Icon name="edit" size="sm" />
              {t('Edit')}
            </button>
            <button onClick={() => props.onCopy([r])}>
              <Icon name="copy" size="sm" />
              {t('Copy to other servers…')}
            </button>
            <button onClick={() => void after(newKeys(r))}>
              <Icon name="key" size="sm" />
              {t('Regenerate keys…')}
            </button>
            <button onClick={() => void after(remove([r]))}>
              <Icon name="trash" size="sm" />
              {t('Remove…')}
            </button>
          </>
        )}
        deps={props.deps}
      />
      {edit && edit.key !== 'sites' && (
        <ExitEdit
          rows={edit.rows}
          servers={props.servers}
          part={edit.key === 'out' ? 'route' : 'backups'}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null)
            props.onChanged()
          }}
        />
      )}
      {edit?.key === 'sites' && (
        <SitesEdit
          rows={edit.rows}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null)
            props.onChanged()
          }}
        />
      )}
    </>
  )
}

/** The heading of a server's protocols in the list. */
export function ServerHead(props: { s: Server; folded: boolean; canFold: boolean; summary: string; onFold: () => void; onAdd: () => void }) {
  const { s } = props
  return (
    <>
      <button type="button" class="proto-fold" disabled={!props.canFold} onClick={props.onFold} aria-expanded={!props.folded} aria-label={props.folded ? t('Show the protocols of {name}', { name: s.name }) : t('Fold {name}', { name: s.name })}>
        <Icon name="chevron" size="sm" />
      </button>
      <span class={'dot ' + (s.status === 'online' ? 'good' : s.status === 'offline' ? 'crit' : 'warn')} />
      <a href={`/servers/${s.id}`}>
        {flag(s.country)} {s.name}
      </a>
      <small>{!s.nodes.length ? t('no protocols yet') : props.folded ? props.summary : count(s.nodes.length)}</small>
      <button type="button" class="btn sm ghost" onClick={props.onAdd}>
        <Icon name="plus" size="sm" />
        {t('Add')}
      </button>
    </>
  )
}

const sitesOf = (text: string) => text.split(/[\s,]+/).filter(Boolean)

function SitesEdit(props: { rows: Entry[]; onClose: () => void; onSaved: () => void }) {
  const rows = props.rows.filter((r) => canBlock(r.n.kind))
  const same = rows.length > 0 && shared(rows, (r) => (r.n.blocked_sites || []).join()) !== undefined
  const had = same ? rows[0].n.blocked_sites || [] : []
  const [how, setHow] = useState<'add' | 'remove' | 'replace'>(rows.length === 1 ? 'replace' : 'add')
  const [text, setText] = useState(had.join('\n'))
  const sites = sitesOf(text)
  const save = async () => {
    const failed = await inTurn(
      rows.map((r) => ({ name: `${r.s.name} · ${nodeTitle(r.n)}`, r })),
      ({ r }) => {
        const now = r.n.blocked_sites || []
        const next = how === 'replace' ? sites : how === 'add' ? [...new Set([...now, ...sites])] : now.filter((x) => !sites.includes(x))
        return next.join() === now.join() ? Promise.resolve() : patch(`/api/nodes/${r.n.id}`, { blocked_sites: next })
      },
    )
    if (failed.length === rows.length) throw new Error(failedText(failed))
    toast(failed.length ? failedText(failed) : t('Saved'))
    props.onSaved()
  }
  return (
    <EditModal
      what={t('Blocked sites')}
      rows={rows.length ? rows.map((r) => ({ name: `${r.s.name} · ${nodeTitle(r.n)}` })) : props.rows.map((r) => ({ name: nodeTitle(r.n) }))}
      many={count(rows.length)}
      ready={rows.length > 0 && (how === 'replace' ? !same || sites.join() !== had.join() : sites.length > 0)}
      save={save}
      onClose={props.onClose}
      wide
    >
      {rows.length > 1 && (
        <Field label={t('Their lists')}>
          <Seg
            value={how}
            onChange={setHow}
            options={[
              ['add', t('Add these')],
              ['remove', t('Remove these')],
              ['replace', t('Replace with these')],
            ]}
          />
        </Field>
      )}
      <Field label={t('Sites nobody reaches through it')} hint={t('One per line, such as anthropic.com. Its subdomains are included.')}>
        <textarea class="input mono" rows={6} value={text} placeholder={'anthropic.com\ngoogle.com'} spellcheck={false} onInput={(e) => setText(e.currentTarget.value)} />
      </Field>
      <AddCategory text={text} onChange={setText} />
      <p class="faint" style="margin-bottom:0">
        {rows.some((r) => r.n.kind === 'hysteria2') && t('Hysteria2 restarts once to take it: its devices drop for a moment.') + ' '}
        {rows.some((r) => r.n.kind === 'mieru' || r.n.kind === 'anytls') && t('mieru and AnyTLS take it when you click Restart now on their server.') + ' '}
        {rows.length < props.rows.length && t('Snell and WireGuard cannot block sites.')}
      </p>
    </EditModal>
  )
}
