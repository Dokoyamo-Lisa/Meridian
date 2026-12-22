import '../drawbridge.css' // the route map's styles and the chips and tiles that share them: with the pages that use them
import { useEffect, useMemo, useRef, useState } from 'preact/hooks'
import { ApiError, AppSupport, Cert, ExtNode, NodeView, ProtocolCatalog, ProtocolCheck, Server, User, del, get, patch, post } from '../api'
import { covers as coversName, sharedName } from '../certname'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate, setQuery, useLocation } from '../router'
import { lazyPage } from '../lazy'
import { failedText, inTurn } from '../many'
import { Check, Code, Empty, ErrorBox, Field, Loading, Menu, Modal, PageHead, Search, Seg, Toggle, ask, errText, run, toast, useAsync, usePoll, SECONDARY, useResource, Tabs } from '../ui'
import { AccessDialog, accessOf, accessText, setNodeUsers } from './ProtoAccess'
import { AddCategory } from './BlockPage'
import { DIRECT, Entry, nodeTitle } from './BridgeEditor'
import { ProtoModern } from './ProtoModern'
import { ProtoList, ServerHead } from './ProtoList'
import { ServerPick } from './ServerPick'
import { waitAction } from '../action'

let catalogCache: Promise<ProtocolCatalog> | null = null
export function catalog(): Promise<ProtocolCatalog> {
  if (!catalogCache) catalogCache = get<ProtocolCatalog>('/api/protocols').catch((e) => {
    catalogCache = null
    throw e
  })
  return catalogCache
}

const transportNames: Record<string, string> = {
  raw: 'TCP',
  ws: 'WebSocket',
  grpc: 'gRPC',
  httpupgrade: 'HTTPUpgrade',
  xhttp: 'XHTTP',
}

const securityName = (s: string) => (s === 'none' ? t('None') : s === 'tls' ? 'TLS' : s === 'reality' ? 'REALITY' : s)

// how VLESS Encryption makes the traffic look, and how the server proves itself
function encLooks(): [string, string][] {
  return [
    ['native', t('Native - with TLS or REALITY')],
    ['xorpub', t('Native with the key disguised')],
    ['random', t('Random - looks like random data, the choice without TLS')],
  ]
}
function encAuthNames(): [string, string][] {
  return [
    ['x25519', t('X25519 - short links')],
    ['mlkem768', t('ML-KEM-768 - post-quantum too, links about 1.6 KB longer')],
  ]
}

// ---------------------------------------------------------------- the page

const kindNames: Record<string, string> = {
  vless: 'VLESS',
  vmess: 'VMess',
  trojan: 'Trojan',
  shadowsocks: 'Shadowsocks',
  hysteria2: 'Hysteria2',
  wireguard: 'WireGuard',
  socks: 'SOCKS5',
  http: 'HTTP',
}

// the page's look: one list to change everything in, cards per server, or the board of chips
type Look = 'list' | 'cards' | 'modern'
function savedLook(): Look {
  try {
    const v = localStorage.getItem('meridian.protocols.look')
    return v === 'cards' || v === 'modern' ? v : 'list'
  } catch {
    return 'list'
  }
}

// Folding servers on the Protocols page: d is whether a server starts folded (null: folded once there
// are many protocols, FOLD_FROM), o what the person chose for single servers since.
type Folding = { d: boolean | null; o: Record<number, boolean> }
const FOLD_FROM = 24

function savedFolding(): Folding {
  try {
    const v = JSON.parse(localStorage.getItem('meridian.protocols.fold') || 'null')
    if (v && typeof v === 'object' && typeof v.o === 'object') return { d: typeof v.d === 'boolean' ? v.d : null, o: v.o }
  } catch {
    /* a convenience only */
  }
  return { d: null, o: {} }
}

// kindSummary says what a server runs in one line: "VLESS 3 · Hysteria2 · WireGuard"
function kindSummary(nodes: NodeView[]): string {
  const n = new Map<string, number>()
  for (const x of nodes) n.set(x.kind, (n.get(x.kind) || 0) + 1)
  return [...n].map(([k, c]) => (kindNames[k] || k) + (c > 1 ? ` ${c}` : '')).join(' · ')
}

const Routing = lazyPage(() => import('./Routing'), 'Routing')
const Lines = lazyPage(() => import('./DrawBridge'), 'Lines')

type Tab = 'protocols' | 'lines' | 'routing'

/** The protocols, the lines between servers (DrawBridge), and what traffic goes where (Routing). */
export function Protocols() {
  const tab = useLocation().query.get('tab')
  if (tab !== 'routing' && tab !== 'lines') return <ProtocolList />
  return (
    <>
      <PageHead title={t('Protocols')} sub={tab === 'lines' ? t('Servers joined into lines, and what takes over when one stops') : t('Traffic splitting, load balancers and external nodes')} />
      <ProtocolTabs tab={tab} />
      {tab === 'lines' ? <Lines /> : <Routing />}
    </>
  )
}

function ProtocolTabs(props: { tab: Tab }) {
  return (
    <Tabs<Tab>
      value={props.tab}
      onChange={(tab) => navigate('/protocols' + (tab === 'protocols' ? '' : `?tab=${tab}`), { replace: true })}
      tabs={[
        ['protocols', t('Protocols')],
        ['lines', t('Server lines')],
        ['routing', t('Routing')],
      ]}
    />
  )
}

/** What of the protocols is shown: '' = all of them. */
type Which = '' | 'passing' | 'nobackup' | 'trouble' | 'off'
const passes = (n: NodeView) => !!(n.pass_node || n.pass_ext)
const is: Record<Exclude<Which, ''>, (s: Server, n: NodeView) => boolean> = {
  passing: (_, n) => passes(n),
  nobackup: (_, n) => n.pass_node > 0 && !(n.pass_backups || []).length,
  trouble: (s, n) => !!n.pass_broken || (n.enabled && s.status === 'offline'),
  off: (_, n) => !n.enabled,
}

function ProtocolList() {
  const loc = useLocation()
  const list = useResource<Server[]>('/api/servers')
  const users = useResource<User[]>('/api/users')
  usePoll(() => void list.reload(), SECONDARY)
  const only = Number(loc.query.get('server') || 0)
  const forUser = Number(loc.query.get('user') || 0)
  const adding = loc.query.get('add') === '1'
  const addOn = Number(loc.query.get('on') || 0)
  const editId = Number(loc.query.get('edit') || 0)
  const [q, setQ] = useState('')
  const [kind, setKind] = useState('')
  const [has, setHas] = useState<'all' | 'yes' | 'no'>('all')
  const [access, setAccess] = useState<{ n: NodeView; s: Server } | null>(null)
  const [copying, setCopying] = useState<Entry[] | null>(null)
  const [which, setWhich] = useState<Which>('')
  const [look, setLookState] = useState<Look>(savedLook)
  const setLook = (v: Look) => {
    setLookState(v)
    try {
      localStorage.setItem('meridian.protocols.look', v)
    } catch {
      /* a convenience only */
    }
  }
  const modern = look === 'modern' && !forUser
  const grid = look === 'list' && !forUser
  const [folding, setFoldingState] = useState<Folding>(savedFolding)
  const setFolding = (f: Folding) => {
    setFoldingState(f)
    try {
      localStorage.setItem('meridian.protocols.fold', JSON.stringify(f))
    } catch {
      /* a convenience only */
    }
  }
  // the server the page is at now, for the jump bar
  const [at, setAt] = useState(0)
  const servers = list.data || []
  const people = users.data || []
  const user = forUser ? people.find((u) => u.id === forUser) : undefined
  const editing = editId ? servers.flatMap((s) => s.nodes.map((n) => ({ s, n }))).find((x) => x.n.id === editId) : undefined
  const count = servers.reduce((a, s) => a + s.nodes.length, 0)
  const kinds = [...new Set(servers.flatMap((s) => s.nodes.map((n) => n.kind)))]
  const w = q.trim().toLowerCase()
  const shows = (s: Server, n: NodeView) =>
    (!kind || n.kind === kind) &&
    (!which || is[which](s, n)) &&
    (!w || [n.name, n.label, String(n.port), String(n.public_port || ''), s.name, s.country || '', n.pass_name || ''].some((x) => x.toLowerCase().includes(w))) &&
    (!user || has === 'all' || (has === 'yes') === (accessOf(user, n) !== 'none' && !n.pass_only))
  const shown = servers.filter((s) => !only || s.id === only).map((s) => ({ s, nodes: s.nodes.filter((n) => shows(s, n)) }))
  const total = shown.reduce((a, x) => a + x.nodes.length, 0)
  const filtered = !!(w || kind || which || (user && has !== 'all'))
  const reload = () => {
    void list.reload()
    void users.reload()
  }
  const toggleFor = async (s: Server, n: NodeView, on: boolean): Promise<boolean> => {
    if (!user) return false
    const ok = await setNodeUsers(n, s, on ? [user] : [], on ? [] : [user])
    if (ok) reload()
    return ok
  }
  const userCan = user ? servers.reduce((a, s) => a + s.nodes.filter((n) => !n.pass_only && accessOf(user, n) !== 'none').length, 0) : 0
  // folding: never while finding something, choosing for a user or looking at one server
  const foldsByDefault = folding.d ?? count >= FOLD_FROM
  const canFold = !filtered && !user && !only && servers.length > 1
  const isFolded = (id: number) => canFold && (folding.o[id] ?? foldsByDefault)
  const toggleFold = (id: number) => setFolding({ d: folding.d, o: { ...folding.o, [id]: !isFolded(id) } })
  const anyOpen = shown.some((x) => x.s.nodes.length > 0 && !isFolded(x.s.id))
  const jumpTo = (id: number) => {
    if (isFolded(id)) setFolding({ d: folding.d, o: { ...folding.o, [id]: false } })
    setAt(id)
    requestAnimationFrame(() => document.getElementById(`srv-${id}`)?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' }))
  }
  const back = only ? `/protocols?server=${only}` : '/protocols'
  const add = (id: number) => navigate(`${back}${only ? '&' : '?'}add=1&on=${id}`)
  const amount = (k: Exclude<Which, ''>) => servers.reduce((a, s) => a + s.nodes.filter((n) => is[k](s, n)).length, 0)
  const jumpBar = useRef<HTMLDivElement>(null)
  // the jump bar follows the page: the server whose section is at the top
  useEffect(() => {
    if (modern || grid || !list.data || shown.length < 2) return
    const io = new IntersectionObserver(
      (es) => {
        const top = es.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0]
        if (top) setAt(Number((top.target as HTMLElement).dataset.server))
      },
      { rootMargin: '-120px 0px -60% 0px' },
    )
    for (const el of document.querySelectorAll<HTMLElement>('section[data-server]')) io.observe(el)
    return () => io.disconnect()
  }, [modern, grid, list.data, shown.map((x) => x.s.id).join(), look])
  // keep the current server's chip in view in the bar
  useEffect(() => {
    const el = jumpBar.current?.querySelector<HTMLElement>(`[data-jump="${at}"]`)
    if (el && jumpBar.current) jumpBar.current.scrollTo({ left: el.offsetLeft - 40, behavior: 'smooth' })
  }, [at])

  return (
    <>
      <PageHead
        title={t('Protocols')}
        sub={list.data ? t('{protocols} on {servers}', { protocols: tCount(count, '{n} protocol', '{n} protocols'), servers: tCount(servers.length, '{n} server', '{n} servers') }) : ' '}
        actions={
          <>
            <Seg
              value={look}
              onChange={setLook}
              label={t('Layout')}
              options={[
                ['list', t('List')],
                ['cards', t('Cards')],
                ['modern', t('Board')],
              ]}
            />
            <button class="btn primary" disabled={servers.length === 0} onClick={() => setQuery('add', '1')}>
              <Icon name="plus" size="sm" />
              {t('Add protocol')}
            </button>
          </>
        }
      />
      <ProtocolTabs tab="protocols" />
      {list.error && !list.data && <ErrorBox error={list.error} retry={list.reload} />}
      {!list.data && !list.error && <Loading />}
      {list.data && servers.length === 0 && (
        <Empty title={t('Add a server first')} action={<a class="btn primary" href="/servers?add=1">{t('Add server')}</a>}>
          {t('Protocols run on your servers. Add one, then come back here.')}
        </Empty>
      )}
      {modern && list.data && servers.length > 0 && (
          <ProtoModern servers={only ? servers.filter((s) => s.id === only) : servers} onEdit={(n) => setQuery('edit', String(n.id))} onAdd={(s) => add(s.id)} />
      )}
      {!modern && list.data && count > 0 && (
        <div class="proto-tools">
          <Search value={q} onInput={setQ} placeholder={t('Find by name, port or server')} />
          {kinds.length > 1 && (
            <select class="input" value={kind} onChange={(e) => setKind(e.currentTarget.value)} aria-label={t('Protocol')}>
              <option value="">{t('Every protocol')}</option>
              {kinds.map((k) => (
                <option value={k}>{kindNames[k] || k}</option>
              ))}
            </select>
          )}
          {servers.length > 1 && (
            <select class="input" value={only} onChange={(e) => setQuery('server', Number(e.currentTarget.value) ? e.currentTarget.value : null)} aria-label={t('Server')}>
              <option value={0}>{t('Every server')}</option>
              {servers.map((s) => (
                <option value={s.id}>{s.name}</option>
              ))}
            </select>
          )}
          {people.length > 0 && (
            <select
              class="input"
              value={forUser}
              onChange={(e) => {
                setHas('all')
                setQuery('user', Number(e.currentTarget.value) ? e.currentTarget.value : null)
              }}
              aria-label={t('Users')}
            >
              <option value={0}>{t('For every user')}</option>
              {people.map((u) => (
                <option value={u.id}>{t('What {name} can use', { name: u.name })}</option>
              ))}
            </select>
          )}
          {!user &&
            ([
              ['passing', t('Passing on')],
              ['nobackup', t('No backup')],
              ['trouble', t('Need a look')],
              ['off', t('Turned off')],
            ] as [Exclude<Which, ''>, string][])
              .map(([k, label]): [typeof k, string, number] => [k, label, amount(k)])
              .filter(([k, , n]) => n > 0 || which === k)
              .map(([k, label, n]) => (
                <button type="button" key={k} class={'chip-pick' + (which === k ? ' on' : '')} aria-pressed={which === k} onClick={() => setWhich(which === k ? '' : k)}>
                  {label} <small>{n}</small>
                </button>
              ))}
          {grid && canFold && (
            <button type="button" class="btn sm ghost proto-foldall" onClick={() => setFolding({ d: anyOpen, o: {} })}>
              {anyOpen ? t('Fold all') : t('Unfold all')}
            </button>
          )}
        </div>
      )}
      {!modern && !grid && list.data && shown.length > 1 && (
        <nav class="proto-jump" aria-label={t('Go to a server')}>
          <div class="proto-jump-list" ref={jumpBar}>
          {shown.map(({ s, nodes }) =>
            filtered && nodes.length === 0 ? null : (
              <button type="button" data-jump={s.id} class={'chip-pick proto-jump-s' + (at === s.id ? ' on' : '') + (s.status === 'offline' ? ' off' : '')} onClick={() => jumpTo(s.id)}>
                <span class={'dot ' + (s.status === 'online' ? 'good' : s.status === 'offline' ? 'crit' : 'warn')} />
                {s.name}
                <small>{filtered ? nodes.length : s.nodes.length}</small>
              </button>
            ),
          )}
          </div>
          {canFold && (
            <button type="button" class="btn sm ghost proto-jump-fold" onClick={() => setFolding({ d: anyOpen, o: {} })}>
              <Icon name="chevron" size="sm" />
              {anyOpen ? t('Fold all') : t('Unfold all')}
            </button>
          )}
        </nav>
      )}
      {user && (
        <div class="proto-user">
          <div class="grow">
            <b>{user.name}</b>{' '}
            {!user.scope?.none && !user.scope?.servers?.length && !user.scope?.protocols?.length
              ? t('can use {can} of {total} - everything, new servers included. Tick a protocol to give it to {name}, untick it to take it - applied live.', {
                  can: userCan,
                  total: tCount(count, '{n} protocol', '{n} protocols'),
                  name: user.name,
                })
              : t('can use {can} of {total}. Tick a protocol to give it to {name}, untick it to take it - applied live.', {
                  can: userCan,
                  total: tCount(count, '{n} protocol', '{n} protocols'),
                  name: user.name,
                })}
          </div>
          <Seg
            value={has}
            onChange={setHas}
            options={[
              ['all', t('Every protocol')],
              ['yes', t('Can use')],
              ['no', t('Cannot use')],
            ]}
          />
          <button class="btn sm ghost" onClick={() => setQuery('user', null)}>
            {t('Done')}
          </button>
        </div>
      )}
      {!modern && filtered && list.data && (
        <p class="muted" style="margin:-6px 0 14px">
          {total === 0 ? t('No protocol matches.') : t('{protocols} shown.', { protocols: tCount(total, '{n} protocol', '{n} protocols') })}{' '}
          <button
            class="linkish"
            onClick={() => {
              setQ('')
              setKind('')
              setWhich('')
              setHas('all')
            }}
          >
            {t('Show all')}
          </button>
        </p>
      )}
      {grid && list.data && servers.length > 0 && (
        <ProtoList
          servers={servers}
          shown={shown
            .filter((x) => !filtered || x.nodes.length > 0)
            .map(({ s, nodes }) => ({
              s,
              nodes,
              folded: isFolded(s.id),
              head: <ServerHead s={s} folded={isFolded(s.id)} canFold={canFold && s.nodes.length > 0} summary={kindSummary(s.nodes)} onFold={() => toggleFold(s.id)} onAdd={() => add(s.id)} />,
            }))}
          users={people}
          href={(id) => `${back}${only ? '&' : '?'}edit=${id}`}
          onEdit={(id) => setQuery('edit', String(id))}
          onAccess={setAccess}
          onCopy={setCopying}
          onChanged={reload}
          deps={[q, kind, which, only]}
        />
      )}
      {(modern || grid ? [] : shown).map(({ s, nodes }) =>
        filtered && nodes.length === 0 ? null : (
          <section class={'panel proto-srv' + (isFolded(s.id) ? ' folded' : '')} id={`srv-${s.id}`} data-server={s.id}>
            <div class="ph">
              {canFold && s.nodes.length > 0 && (
                <button type="button" class="proto-fold" onClick={() => toggleFold(s.id)} aria-expanded={!isFolded(s.id)} aria-label={isFolded(s.id) ? t('Show the protocols of {name}', { name: s.name }) : t('Fold {name}', { name: s.name })}>
                  <Icon name="chevron" size="sm" />
                </button>
              )}
              <h2 class="h">
                <a href={`/servers/${s.id}`}>{s.name}</a>
              </h2>
              {isFolded(s.id) && (
                <button type="button" class="proto-sum" onClick={() => toggleFold(s.id)}>
                  {kindSummary(s.nodes)}
                  {s.nodes.some((n) => n.pass_broken) && <span class="badge crit">{t('needs a look')}</span>}
                </button>
              )}
              <span class="pm">
                {s.status === 'pending'
                  ? t('waiting for its agent - protocols start once it connects')
                  : s.status === 'offline'
                    ? t('offline')
                    : tCount(s.nodes.length, '{n} protocol', '{n} protocols')}
                <button class="btn sm" style="margin-left:10px" onClick={() => add(s.id)}>
                  <Icon name="plus" size="sm" />
                  {t('Add')}
                </button>
              </span>
            </div>
            {isFolded(s.id) ? null : s.nodes.length === 0 ? (
              <p class="muted" style="margin:0 0 8px">
                {t('No protocols yet. VLESS with REALITY is the best start - it needs no domain and looks like a visit to a big website.')}
              </p>
            ) : look !== 'cards' ? (
              <ProtoTable
                server={s}
                nodes={nodes}
                users={people}
                user={user}
                onToggleFor={(n, on) => toggleFor(s, n, on)}
                onEdit={(n) => setQuery('edit', String(n.id))}
                onAccess={(n) => setAccess({ n, s })}
                onChanged={reload}
              />
            ) : (
              <div class="protos">
                {nodes.map((n) => (
                  <ProtocolCard
                    key={n.id}
                    node={n}
                    server={s}
                    users={users.data}
                    forUser={user ? { user, onToggle: (on) => toggleFor(s, n, on) } : undefined}
                    onAccess={() => setAccess({ n, s })}
                    onEdit={() => setQuery('edit', String(n.id))}
                    onChanged={reload}
                  />
                ))}
              </div>
            )}
          </section>
        ),
      )}
      {(adding || editing) && list.data && (
        <ProtocolEditor
          servers={servers}
          server={editing ? editing.s : servers.find((s) => s.id === (addOn || only))}
          node={editing?.n}
          onClose={() => navigate(back, { replace: true })}
          onSaved={() => {
            navigate(back, { replace: true })
            void list.reload()
          }}
        />
      )}
      {copying && <CopyProtocol list={copying} onClose={() => setCopying(null)} onDone={reload} />}
      {access && (
        <AccessDialog
          node={access.n}
          server={access.s}
          users={people}
          onClose={() => setAccess(null)}
          onSaved={() => {
            setAccess(null)
            reload()
          }}
        />
      )}
    </>
  )
}

// ProtoTable is the list view: one row per protocol.
function ProtoTable(props: {
  server: Server
  nodes: NodeView[]
  users: User[]
  user?: User
  onToggleFor: (n: NodeView, on: boolean) => Promise<boolean>
  onEdit: (n: NodeView) => void
  onAccess: (n: NodeView) => void
  onChanged: () => void
}) {
  const toggle = async (n: NodeView, on: boolean) => {
    if (
      !on &&
      !(await ask({
        title: t('Turn off {label}?', { label: n.label }),
        body: <p style="margin-top:0">{t('Everyone connected through this protocol on {server} is disconnected and it stops accepting connections until you turn it back on.', { server: props.server.name })}</p>,
        confirm: t('Turn off'),
        danger: true,
      }))
    )
      return
    await run(async () => {
      await patch(`/api/nodes/${n.id}`, { enabled: on })
      props.onChanged()
    }, on ? t('{label} turned on', { label: n.label }) : t('{label} turned off', { label: n.label }))
  }
  return (
    <div class="table-wrap">
      <table class="t proto-table">
        <tbody>
          {props.nodes.map((n) => {
            const can = props.users.filter((u) => accessOf(u, n) !== 'none').length
            const a = props.user ? accessOf(props.user, n) : 'none'
            return (
              <tr class={n.enabled ? '' : 'faint'}>
                {props.user && (
                  <td style="width:28px">
                    <input
                      type="checkbox"
                      class="check-box"
                      checked={a !== 'none'}
                      disabled={n.pass_only}
                      title={n.pass_only ? t('It serves only proxy passes') : accessText(a)}
                      aria-label={t('{user} can use {node}', { user: props.user.name, node: n.name || n.label })}
                      onChange={(e) => {
                        const el = e.currentTarget
                        const want = el.checked
                        void props.onToggleFor(n, want).then((ok) => {
                          if (!ok) el.checked = !want // asked and cancelled, or refused: as it was
                        })
                      }}
                    />
                  </td>
                )}
                <td>
                  <span class="badge accent">{n.label}</span> <b>{n.name}</b>
                  <div class="cell-sub">
                    {t('port')} <span class="mono">{n.public_port || n.port}</span> {n.net === 'both' ? 'tcp+udp' : n.net}
                    {n.pass_broken ? <span class="crit-ink"> · {t('proxy pass blocked')}</span> : n.pass_name ? ` · ${t('through {name}', { name: n.pass_name })}` : ''}
                    {fallbackNote(n) && <span class="faint"> · {fallbackNote(n)}</span>}
                  </div>
                </td>
                <td class="hide-sm">
                  {n.pass_only ? (
                    <span class="faint">{t('only proxy passes')}</span>
                  ) : (
                    <button class="linkish" onClick={() => props.onAccess(n)} title={t('Who can use it')}>
                      {can === props.users.length && props.users.length ? t('every user') : t('{can} of {total}', { can, total: tCount(props.users.length, '{n} user', '{n} users') })}
                    </button>
                  )}
                </td>
                <td class="faint hide-sm nowrap">{t('{n} online', { n: n.online })}</td>
                <td class="actions">
                  <Toggle on={n.enabled} onChange={(v) => void toggle(n, v)} label={t('{label} enabled', { label: n.label })} />
                  <button class="btn sm" onClick={() => props.onEdit(n)}>
                    {t('Edit')}
                  </button>
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

// ---------------------------------------------------------------- one protocol

// fallbackNote says how a protocol's proxy pass is backed up ('' = not at all)
export function fallbackNote(n: NodeView): string {
  const bk = n.pass_backups || []
  const lines = bk.filter((b) => b !== DIRECT).length
  if (!lines) return bk.includes(DIRECT) ? t('leaves directly if the exit fails') : ''
  return tCount(lines, '{n} fallback', '{n} fallbacks')
}

export function AppDots(props: { apps: AppSupport[] }) {
  const ok = props.apps.filter((a) => a.ok)
  return (
    <span class="apps-inline" title={props.apps.map((a) => `${a.ok ? '✓' : '✗'} ${a.name}${a.why ? ' - ' + a.why : ''}`).join('\n')}>
      {ok.length === props.apps.length ? t('Works in every app') : t('Works in {ok} of {total} app families', { ok: ok.length, total: props.apps.length })}
    </span>
  )
}

export function ProtocolCard(props: {
  node: NodeView
  server: Server
  onEdit: () => void
  onChanged: () => void
  users?: User[]
  onAccess?: () => void
  forUser?: { user: User; onToggle: (on: boolean) => Promise<boolean> }
}) {
  const n = props.node
  const st = n.settings || {}
  const [testing, setTesting] = useState(false)
  const [result, setResult] = useState<{ target: string; addr?: string; ok: boolean; ms?: number; error?: string }[] | null>(null)
  const [copying, setCopying] = useState(false)
  // its own address: devices reach a private one at the public address its traffic leaves with
  const own = n.bind_ip ? props.server.addr_choices?.find((c) => c.addr === n.bind_ip)?.public || n.bind_ip : ''
  const host = n.host || own || props.server.address || props.server.ipv4 || props.server.ipv6

  const entries = n.pass_entries || []
  const rules = n.route_uses || []
  // protocols on other servers that leave the internet through this one, and traffic rules that send traffic there
  const passedThrough = (what: string, forRules = what) => (
    <>
      {entries.length > 0 && (
        <p>
          {tCount(entries.length, 'One protocol passes through it:', '{n} protocols pass through it:')} <b>{entries.join(', ')}</b>. {what}
        </p>
      )}
      {rules.length > 0 && (
        <p>
          {tCount(rules.length, 'A traffic rule sends traffic through it:', '{n} traffic rules send traffic through it:')} <b>{rules.join(', ')}</b>. {forRules}
        </p>
      )}
    </>
  )

  const toggle = async (on: boolean) => {
    // ask first: a cancelled question changes nothing and says nothing
    if (
      !on &&
      !(await ask({
        title: t('Turn off {label}?', { label: n.label }),
        body: (
          <>
            <p style="margin-top:0">{t('Everyone connected through this protocol on {server} is disconnected and it stops accepting connections until you turn it back on.', { server: props.server.name })}</p>
            {passedThrough(
              t('Their traffic is blocked while this one is off - nobody leaves from their own servers instead.'),
              t('That traffic is blocked while this one is off - it never leaves directly instead.'),
            )}
          </>
        ),
        confirm: t('Turn off'),
        danger: true,
      }))
    )
      return
    await run(async () => {
      await patch(`/api/nodes/${n.id}`, { enabled: on })
      props.onChanged()
    }, on ? t('{label} turned on', { label: n.label }) : t('{label} turned off', { label: n.label }))
  }

  const regen = async () => {
    const ok = await ask({
      title: t('New keys for {label}?', { label: n.label }),
      body: <p style="margin-top:0">{t('The protocol gets fresh keys (and a new self-signed certificate where it has one). Every device using it stops working until it refreshes its subscription. Use this if keys leaked.')}</p>,
      confirm: t('Regenerate keys'),
      danger: true,
    })
    if (ok) await run(() => post(`/api/nodes/${n.id}/regenerate`), t('New keys issued - devices must refresh')).then(props.onChanged)
  }

  const remove = async () => {
    const ok = await ask({
      title: t('Remove {label} from {server}?', { label: n.label, server: props.server.name }),
      body: (
        <>
          <p style="margin-top:0">{t("Everyone connected through it is disconnected, and it disappears from every user's link the next time their apps refresh.")}</p>
          {passedThrough(
            t('Their traffic is blocked until you choose another exit (or Off) for them - nobody leaves from their own servers instead.'),
            t('That traffic is blocked until you send those rules elsewhere - it never leaves directly instead.'),
          )}
        </>
      ),
      confirm: t('Remove protocol'),
      danger: true,
    })
    if (ok) await run(() => del(`/api/nodes/${n.id}`), t('{label} removed', { label: n.label })).then(props.onChanged)
  }

  const test = async () => {
    setTesting(true)
    setResult(null)
    try {
      const r = await post<{ id: number }>(`/api/nodes/${n.id}/test-target`, { auto: false })
      const out = await waitAction(r.id)
      if (out.status === 'done' || out.status === 'failed') {
        try {
          setResult(JSON.parse(out.output).results || [])
        } catch {
          toast(out.output)
        }
      } else toast(out.output)
    } catch (e) {
      toast(errText(e))
    } finally {
      setTesting(false)
    }
  }

  const facts: [string, preact.ComponentChildren][] = [
    [
      t('Port'),
      <span class="mono">
        {n.port} <span class="faint">{n.net === 'both' ? 'tcp+udp' : n.net}</span>
        {n.public_port ? <span class="faint"> · {t('devices use {port}', { port: n.public_port })}</span> : null}
      </span>,
    ],
  ]
  facts.push([
    t('Address'),
    <span class="mono ellipsis">
      {st.cdn ? `${st.cdn_host}:${st.cdn_port} (CDN)` : host || '—'}
      {n.bind_ip ? <span class="faint"> · {t('its own')}{own !== n.bind_ip ? ` (${n.bind_ip})` : ''}</span> : null}
    </span>,
  ])
  if (st.security === 'reality') facts.push([t('Camouflage'), <span class="ellipsis">{st.own_site ? t('your site {sni} ({target})', { sni: st.sni, target: st.target }) : st.sni}</span>])
  if (st.security === 'tls' || n.kind === 'hysteria2' || n.kind === 'anytls')
    facts.push([
      t('Certificate'),
      <span class="ellipsis">
        {st.sni}{' '}
        <span class="faint">
          · {({ self: t('self-signed, pinned'), acme: "Let's Encrypt", custom: t('your own'), shared: t('shared') } as Record<string, string>)[st.cert_mode] || st.cert_mode}
        </span>
      </span>,
    ])
  if (st.path) facts.push([t('Path'), <span class="mono ellipsis">{st.path}</span>])
  if (st.service_name) facts.push([t('Service'), <span class="mono ellipsis">{st.service_name}</span>])
  if (st.encryption)
    facts.push([
      t('Encryption'),
      <span class="ellipsis">
        VLESS Encryption · {st.encryption}
        {st.enc_auth === 'mlkem768' ? ' · ML-KEM-768' : ''}
      </span>,
    ])
  if (st.hop_ports) facts.push([t('Port hopping'), <span class="mono ellipsis">UDP {st.hop_ports}</span>])
  if (n.kind === 'shadowsocks') facts.push([t('Cipher'), <span class="ellipsis">{st.method}</span>])
  if (n.kind === 'wireguard') facts.push([t('Network'), <span class="mono ellipsis">{st.subnet4}</span>])
  if (solo(n.kind))
    facts.push([
      t("Users' ports"),
      <span class="mono ellipsis">
        {n.port} - {n.port + (Number(st.users) || 50) - 1}
        <span class="faint"> · {n.kind === 'snell' ? t('TCP and UDP') : n.kind === 'anytls' ? 'TCP' : String(st.transport || 'tcp').toUpperCase()} · {t('one each')}</span>
      </span>,
    ])
  if (n.pass_node > 0 || n.pass_ext > 0)
    facts.push([
      t('Proxy pass'),
      <span class={'ellipsis' + (n.pass_broken ? ' crit-ink' : '')}>
        {n.pass_name || (n.pass_ext ? t('external node #{id}', { id: n.pass_ext }) : t('protocol #{id}', { id: n.pass_node }))}
        {n.pass_broken ? ` · ${t('blocked')}` : ''}
        {fallbackNote(n) && <span class="faint"> · {fallbackNote(n)}</span>}
      </span>,
    ])
  if (n.blocked_sites?.length) {
    const sites = n.blocked_sites
    facts.push([t('Blocks'), <span class="ellipsis" title={sites.join(', ')}>{sites.length > 2 ? `${sites.slice(0, 2).join(', ')} +${sites.length - 2}` : sites.join(', ')}</span>])
  }
  if (n.pass_only) facts.push([t('Users'), <span class="ellipsis">{t('only through proxy passes')}</span>])
  else if (props.users && props.onAccess) {
    const can = props.users.filter((u) => accessOf(u, n) !== 'none').length
    facts.push([
      t('Users'),
      <button class="linkish ellipsis" style="font-size:12px;text-align:left" onClick={props.onAccess} title={t('Who can use it')}>
        {props.users.length === 0 ? t('no users yet') : can === props.users.length ? t('every user ({n})', { n: can }) : t('{can} of {total}', { can, total: props.users.length })}
      </button>,
    ])
  }
  if (n.code) facts.push([t('Settings'), <span class="ellipsis">{t('advanced, as code')}{n.kind !== 'hysteria2' ? <span class="faint"> · {t('tag n{id}', { id: n.id })}</span> : null}</span>])
  facts.push([t('Online'), <span>{t('{n} IPs', { n: n.online })}</span>])

  return (
    <div class={'proto' + (n.enabled ? '' : ' off') + (n.pass_broken ? ' broken' : '') + (props.forUser && accessOf(props.forUser.user, n) !== 'none' && !n.pass_only ? ' chosen' : '')}>
      {props.forUser && (
        <label class="proto-for" title={n.pass_only ? t('It serves only proxy passes') : accessText(accessOf(props.forUser.user, n))}>
          <input
            type="checkbox"
            class="check-box"
            checked={accessOf(props.forUser.user, n) !== 'none' && !n.pass_only}
            disabled={n.pass_only}
            onChange={(e) => {
              const el = e.currentTarget
              const want = el.checked
              void props.forUser!.onToggle(want).then((ok) => {
                if (!ok) el.checked = !want // asked and cancelled, or refused: as it was
              })
            }}
          />
          {n.pass_only
            ? t('only proxy passes')
            : (() => {
                const acc = accessOf(props.forUser.user, n)
                return acc === 'none'
                  ? t('{name} cannot use it', { name: props.forUser.user.name })
                  : acc === 'protocol'
                    ? t('{name} can use it', { name: props.forUser.user.name })
                    : t('{name} can use it ({scope})', { name: props.forUser.user.name, scope: acc === 'all' ? t('everything') : t('whole server') })
              })()}
        </label>
      )}
      <div class="head">
        <span class="badge accent">{n.label}</span>
        <b class="grow ellipsis">{n.name || ''}</b>
        <Toggle on={n.enabled} onChange={toggle} label={t('{label} enabled', { label: n.label })} />
      </div>
      <div class="kv">
        {facts.map(([k, v]) => (
          <>
            <span>{k}</span>
            {v}
          </>
        ))}
      </div>
      {n.pass_broken && (
        <p class="crit-ink" style="font-size:11.5px;margin:8px 0 0;line-height:1.45">
          {t('Proxy pass does not work: {err}. Its traffic is blocked until the exit is back - or choose another exit (or Off) in its settings.', { err: n.pass_broken })}
        </p>
      )}
      {n.apps && n.apps.length > 0 && (
        <div class="apps-row">
          <AppDots apps={n.apps} />
        </div>
      )}
      {result && (
        <div class="test-results">
          {result.map((r) => (
            <div class="row" style="gap:8px">
              <span class={'dot ' + (r.ok ? 'good' : 'crit')} />
              <span class="grow ellipsis">{r.target}</span>
              <span class="muted nowrap">{r.ok ? `${r.ms} ms` : r.error || t('failed')}</span>
            </div>
          ))}
        </div>
      )}
      <div class="foot">
        <button class="btn sm" onClick={props.onEdit}>
          <Icon name="edit" size="sm" />
          {t('Edit')}
        </button>
        {st.security === 'reality' && (
          <button class="btn sm" onClick={test} disabled={testing || props.server.status !== 'online'} title={t('Check the camouflage from the server')}>
            {testing ? <span class="spin" /> : <Icon name="zap" size="sm" />}
            {t('Test from server')}
          </button>
        )}
        <span class="grow" />
        <Menu label={t('Protocol actions')}>
          {!props.forUser && (
            <button onClick={() => setCopying(true)}>
              <Icon name="copy" size="sm" />
              {t('Copy to other servers…')}
            </button>
          )}
          <button onClick={regen}>
            <Icon name="key" size="sm" />
            {t('Regenerate keys…')}
          </button>
          <button onClick={remove}>
            <Icon name="trash" size="sm" />
            {t('Remove…')}
          </button>
        </Menu>
      </div>
      {copying && <CopyProtocol list={[{ n, s: props.server }]} onClose={() => setCopying(false)} onDone={props.onChanged} />}
    </div>
  )
}

/** Sets a protocol up on another server: on the port asked for where it is free there, else on a free one. */
async function putOn(server: number, body: Record<string, unknown>, port: number): Promise<number> {
  const add = (b: Record<string, unknown>) => post<{ port: number }>(`/api/servers/${server}/nodes`, b)
  if (!port) return (await add(body)).port
  try {
    return (await add({ ...body, port })).port
  } catch (e) {
    // the port is taken there (or not one the provider forwards)
    if (!(e instanceof ApiError) || (e.status !== 409 && !/port/i.test(e.message))) throw e
    return (await add(body)).port
  }
}

// CopyProtocol sets protocols up on other servers too: the same settings, with keys of their own
function CopyProtocol(props: { list: Entry[]; onClose: () => void; onDone: () => void }) {
  const { list } = props
  const one = list.length === 1 ? list[0] : undefined
  const servers = useResource<Server[]>('/api/servers')
  const [pick, setPick] = useState<Set<number>>(new Set())
  const [busy, setBusy] = useState(false)
  const [out, setOut] = useState<{ name: string; ok: boolean; text: string }[]>([])
  const others = (servers.data || []).filter((x) => !x.guest && list.some((e) => e.s.id !== x.id))
  // its own domain and certificate belong to its server: elsewhere the domain must point at that server too
  const own = list.filter(({ n }) => {
    const st = n.settings || {}
    return (st.security === 'tls' || n.kind === 'hysteria2' || n.kind === 'anytls') && st.cert_mode && st.cert_mode !== 'self' && !st.cdn
  })
  const domains = [...new Set(own.map((e) => e.n.settings?.sni).filter(Boolean))].join(', ')
  const go = async () => {
    setBusy(true)
    const results: { name: string; ok: boolean; text: string }[] = []
    for (const x of others.filter((o) => pick.has(o.id)))
      for (const { n } of list.filter((e) => e.s.id !== x.id)) {
        const name = one ? x.name : `${x.name} · ${nodeTitle(n)}`
        try {
          const port = await putOn(x.id, { kind: n.kind, settings: settingsFor(n.kind, draftFrom(n.kind, n.settings || {}), false) }, n.port)
          results.push({ name, ok: true, text: port === n.port ? t('on port {port}', { port }) : t('on port {port} ({old} is taken there)', { port, old: n.port }) })
        } catch (e) {
          results.push({ name, ok: false, text: errText(e) })
        }
      }
    setOut(results)
    setBusy(false)
    if (results.some((r) => r.ok)) props.onDone()
  }
  return (
    <Modal
      title={one ? t('Copy {label} to other servers', { label: one.n.label }) : t('Copy {n} protocols to other servers', { n: list.length })}
      onClose={props.onClose}
      footer={
        out.length ? (
          <button class="btn primary" onClick={props.onClose}>
            {t('Done')}
          </button>
        ) : (
          <>
            <button class="btn ghost" onClick={props.onClose} disabled={busy}>
              {t('Cancel')}
            </button>
            <button class="btn primary" onClick={() => void go()} disabled={busy || !pick.size}>
              {busy ? <span class="spin" /> : pick.size ? tCount(pick.size, 'Copy to {n} server', 'Copy to {n} servers') : t('Copy to servers')}
            </button>
          </>
        )
      }
    >
      {out.length ? (
        <div class="list">
          {out.map((r) => (
            <div class="li">
              <span class={'dot ' + (r.ok ? 'good' : 'crit')} />
              <span class="grow">
                <b>{r.name}</b> - {r.ok ? t('added {where}', { where: r.text }) : r.text}
              </span>
            </div>
          ))}
        </div>
      ) : (
        <>
          <p style="margin-top:0">
            {t('The same settings on each server you pick, with keys of its own, on the same port where it is free. Names, addresses and where traffic goes on to are not copied.')}
          </p>
          {own.length > 0 && (
            <div class="callout warn">
              <Icon name="alert" size="sm" />
              <div>
                {domains
                  ? t('It uses its own domain ({sni}) and certificate: on another server they work only where that domain points at that server too.', { sni: domains })
                  : t('It uses its own domain and certificate: on another server they work only where that domain points at that server too.')}
              </div>
            </div>
          )}
          {servers.error && <ErrorBox error={servers.error} retry={servers.reload} />}
          {!servers.data && !servers.error && <Loading />}
          {servers.data && others.length === 0 && <p class="muted">{t('There is no other server of yours to copy it to.')}</p>}
          {others.length > 0 && (
            <ServerPick
              servers={others}
              value={pick}
              onChange={setPick}
              hint={(x) =>
                [
                  x.status === 'offline' ? t('offline - it gets the protocol when it is back') : x.status === 'pending' ? t('waiting for its agent') : '',
                  one && x.nodes.some((o) => o.kind === one.n.kind && o.port === one.n.port) ? t('port {port} is in use there', { port: one.n.port }) : '',
                ]
                  .filter(Boolean)
                  .join(' · ')
              }
            />
          )}
        </>
      )}
    </Modal>
  )
}

// ---------------------------------------------------------------- the builder

interface Draft {
  transport: string
  security: string
  flow: string
  sni: string
  fingerprint: string
  target: string
  own_site: boolean
  cert_mode: string
  cert_pem: string
  key_pem: string
  cert_id: number
  path: string
  host_header: string
  service_name: string
  xhttp_mode: string
  cdn: boolean
  cdn_host: string
  cdn_port: string
  method: string
  udp: boolean
  obfs: boolean
  up_mbps: string
  down_mbps: string
  mtu: string
  dns_logging: boolean
  full_tunnel: boolean
  keepalive: string
  ipv6: boolean
  encryption: string // VLESS Encryption's look, '' = off
  enc_auth: string
  hop: boolean
  hop_ports: string
  users: string // mieru, Snell, AnyTLS: how many users it has room for (a port each)
  mtransport: 'tcp' | 'udp' // mieru
}

function draftFrom(kind: string, st: Record<string, any> | undefined): Draft {
  const s = st || {}
  return {
    transport: s.transport || 'raw',
    security: s.security || (kind === 'vless' ? 'reality' : kind === 'trojan' ? 'tls' : 'none'),
    // a stored protocol has the flow it has (none when left out); a new one starts with Vision
    flow: st ? s.flow || '' : kind === 'vless' ? 'xtls-rprx-vision' : '',
    sni: s.sni || '',
    fingerprint: s.fingerprint || 'chrome',
    target: s.target || '',
    own_site: !!s.own_site,
    cert_mode: s.cert_mode || 'self',
    cert_pem: s.cert_mode === 'custom' ? s.cert_pem || '' : '', // a self-signed certificate is not one's own
    key_pem: '',
    cert_id: s.cert_id || 0,
    path: s.path || '',
    host_header: s.host_header || '',
    service_name: s.service_name || '',
    xhttp_mode: s.xhttp_mode || 'auto',
    cdn: !!s.cdn,
    cdn_host: s.cdn_host || '',
    cdn_port: s.cdn_port ? String(s.cdn_port) : '443',
    method: s.method || '2022-blake3-aes-128-gcm',
    udp: s.udp ?? true,
    obfs: !!s.obfs,
    up_mbps: s.up_mbps ? String(s.up_mbps) : '',
    down_mbps: s.down_mbps ? String(s.down_mbps) : '',
    mtu: s.mtu ? String(s.mtu) : '1420',
    dns_logging: s.dns_logging ?? true,
    full_tunnel: s.full_tunnel ?? true,
    keepalive: s.keepalive !== undefined ? String(s.keepalive) : '25',
    ipv6: !!s.ipv6,
    encryption: s.encryption || '',
    enc_auth: s.enc_auth || 'x25519',
    hop: !!s.hop_ports,
    hop_ports: s.hop_ports || '20000-30000',
    users: s.users ? String(s.users) : '50',
    mtransport: kind === 'mieru' && s.transport === 'udp' ? 'udp' : 'tcp',
  }
}

// solo says whether a protocol runs one small server per user, each on their own port (mieru, Snell, AnyTLS).
// canBlock: the protocol can tell sites apart (Snell and WireGuard carry traffic without knowing)
function canBlock(kind: string) {
  return !!kind && kind !== 'snell' && kind !== 'wireguard'
}

function solo(kind: string) {
  return kind === 'mieru' || kind === 'snell' || kind === 'anytls'
}

// vision says whether the Vision flow can work: VLESS over raw TCP with TLS or REALITY, or VLESS Encryption
function vision(kind: string, d: Draft) {
  return kind === 'vless' && (!!d.encryption || (d.transport === 'raw' && !d.cdn && d.security !== 'none'))
}

// settingsFor is what the API gets for a draft - only the fields this protocol uses.
function settingsFor(kind: string, d: Draft, editing: boolean): Record<string, unknown> {
  if (kind === 'wireguard') return { mtu: Number(d.mtu) || 1420, dns_logging: d.dns_logging, full_tunnel: d.full_tunnel, keepalive: Number(d.keepalive) || 0, ipv6: d.ipv6 }
  if (kind === 'mieru') return { users: Number(d.users) || 50, transport: d.mtransport }
  if (kind === 'snell') return { users: Number(d.users) || 50 }
  if (kind === 'anytls') {
    const o: Record<string, unknown> = { users: Number(d.users) || 50, sni: d.sni.trim(), cert_mode: d.cert_mode }
    if (d.cert_mode === 'custom' && (d.cert_pem || !editing)) o.cert_pem = d.cert_pem
    if (d.cert_mode === 'custom' && d.key_pem) o.key_pem = d.key_pem
    if (d.cert_mode === 'shared') o.cert_id = d.cert_id
    return o
  }
  if (kind === 'hysteria2') {
    const o: Record<string, unknown> = {
      sni: d.sni.trim(),
      cert_mode: d.cert_mode,
      obfs: d.obfs,
      up_mbps: Number(d.up_mbps) || 0,
      down_mbps: Number(d.down_mbps) || 0,
      hop_ports: d.hop ? d.hop_ports.trim() : '',
    }
    if (d.cert_mode === 'custom' && (d.cert_pem || !editing)) o.cert_pem = d.cert_pem
    if (d.cert_mode === 'custom' && d.key_pem) o.key_pem = d.key_pem
    if (d.cert_mode === 'shared') o.cert_id = d.cert_id
    return o
  }
  const o: Record<string, unknown> = { transport: d.transport, security: d.cdn ? 'none' : d.security }
  if (['ws', 'httpupgrade', 'xhttp'].includes(d.transport)) {
    if (d.path.trim()) o.path = d.path.trim()
    o.host_header = d.host_header.trim()
  }
  if (d.transport === 'grpc' && d.service_name.trim()) o.service_name = d.service_name.trim()
  if (d.transport === 'xhttp') o.xhttp_mode = d.xhttp_mode
  // the flow only where it can work (the box is shown only there)
  if (kind === 'vless') o.flow = vision(kind, d) ? d.flow : ''
  if (kind === 'vless') {
    o.encryption = d.encryption || 'none'
    if (d.encryption) o.enc_auth = d.enc_auth
  }
  if (d.security === 'reality' && !d.cdn) {
    if (d.sni.trim()) o.sni = d.sni.trim()
    o.own_site = d.own_site
    if (d.target.trim()) o.target = d.target.trim()
  }
  if (d.security === 'tls' && !d.cdn) {
    o.sni = d.sni.trim()
    o.cert_mode = d.cert_mode
    if (d.cert_mode === 'custom' && (d.cert_pem || !editing)) o.cert_pem = d.cert_pem
    if (d.cert_mode === 'custom' && d.key_pem) o.key_pem = d.key_pem
    if (d.cert_mode === 'shared') o.cert_id = d.cert_id
  }
  if (d.security !== 'none' || d.cdn) o.fingerprint = d.fingerprint
  if (['vless', 'vmess', 'trojan'].includes(kind)) {
    o.cdn = d.cdn
    if (d.cdn) {
      o.cdn_host = d.cdn_host.trim()
      o.cdn_port = Number(d.cdn_port) || 443
    }
  }
  if (kind === 'shadowsocks') o.method = d.method
  if (kind === 'socks') o.udp = d.udp
  return o
}

function presets(): { id: string; title: string; text: string; kind: string; d: Partial<Draft> }[] {
  return [
    { id: 'reality', title: 'VLESS · REALITY', text: t('Best default. No domain needed; looks like a visit to a big website.'), kind: 'vless', d: { transport: 'raw', security: 'reality', flow: 'xtls-rprx-vision' } },
    { id: 'hy2', title: 'Hysteria2', text: t('Fast on long or lossy routes (UDP).'), kind: 'hysteria2', d: {} },
    { id: 'cdn', title: 'VLESS · WebSocket · CDN', text: t('Hides the server behind Cloudflare or another CDN. Needs a domain on the CDN.'), kind: 'vless', d: { transport: 'ws', security: 'none', cdn: true, flow: '' } },
    { id: 'vision', title: 'VLESS · TLS · Vision', text: t('A real domain and certificate, with the Vision flow. Looks like an HTTPS website.'), kind: 'vless', d: { transport: 'raw', security: 'tls', flow: 'xtls-rprx-vision', cert_mode: 'acme' } },
    { id: 'vmess', title: 'VMess · WebSocket · TLS', text: t('Works in almost every app, including Surge.'), kind: 'vmess', d: { transport: 'ws', security: 'tls' } },
    { id: 'trojan', title: 'Trojan · TLS', text: t('Looks like an HTTPS server. Best with a real domain.'), kind: 'trojan', d: { transport: 'raw', security: 'tls' } },
    { id: 'ss', title: 'Shadowsocks 2022', text: t('Simple and supported everywhere. TCP + UDP.'), kind: 'shadowsocks', d: {} },
    { id: 'wg', title: 'WireGuard', text: t('A full VPN for laptops and phones.'), kind: 'wireguard', d: {} },
    { id: 'socks', title: t('SOCKS5 / HTTP proxy'), text: t('For apps that only speak a plain proxy.'), kind: 'socks', d: {} },
    { id: 'mieru', title: 'mieru', text: t('Looks like random data. Each user gets their own port. mihomo apps, Stash, Shadowrocket, Loon and Quantumult X.'), kind: 'mieru', d: { mtransport: 'tcp', users: '50' } },
    { id: 'snell', title: 'Snell', text: t("Surge's own protocol. Each user gets their own port. Surge, Stash, mihomo apps, sing-box, Loon."), kind: 'snell', d: { users: '50' } },
    {
      id: 'anytls',
      title: 'AnyTLS',
      text: t('TLS that hides the TLS-inside-TLS pattern. Each user gets their own port. mihomo apps, sing-box, Surge, Loon and Quantumult X; with a domain also Stash, Hiddify and Shadowrocket.'),
      kind: 'anytls',
      d: { users: '50', cert_mode: 'self' },
    },
  ]
}

export function ProtocolEditor(props: { servers: Server[]; server?: Server; node?: NodeView; onClose: () => void; onSaved: () => void }) {
  const editing = !!props.node
  const n = props.node
  const cat = useAsync(() => catalog())
  const [serverId, setServerId] = useState(props.server?.id || props.servers[0]?.id || 0)
  const server = props.servers.find((s) => s.id === serverId)
  const [kind, setKind] = useState(n?.kind || '')
  const [d, setD] = useState<Draft>(draftFrom(n?.kind || 'vless', n?.settings))
  const [name, setName] = useState(n?.name || '')
  const [port, setPort] = useState(n ? String(n.port) : '')
  const [host, setHost] = useState(n?.host || '')
  const [bindIP, setBindIP] = useState(n?.bind_ip || '')
  const [blockedText, setBlockedText] = useState((n?.blocked_sites || []).join('\n'))
  const [code, setCode] = useState(n?.code || '')
  // advanced settings in use: they take precedence, so the form's own settings are locked
  const [adv, setAdv] = useState(!!n?.code?.trim())
  const codeBox = useRef<HTMLTextAreaElement>(null)
  const [passNode, setPassNode] = useState(n?.pass_node || 0)
  const [passExt, setPassExt] = useState(n?.pass_ext || 0)
  // fallback routes: other exits tried in order while the main one does not answer, and whether
  // traffic finally leaves directly from this server (DIRECT, always last)
  const [backups, setBackups] = useState<number[]>((n?.pass_backups || []).filter((b) => b !== DIRECT))
  const [directLast, setDirectLast] = useState((n?.pass_backups || []).includes(DIRECT))
  const extNodes = useAsync(() => get<ExtNode[]>('/api/external-nodes'))
  const [passOnly, setPassOnly] = useState(!!n?.pass_only)
  // whether users may also connect to the chosen exit directly (a setting of the exit)
  const exitOf = (id: number) => props.servers.flatMap((x) => x.nodes).find((e) => e.id === id)
  const [exitDirect, setExitDirect] = useState(!exitOf(n?.pass_node || 0)?.pass_only)
  const [check, setCheck] = useState<ProtocolCheck | null>(null)
  const [checking, setChecking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [also, setAlso] = useState<Set<number>>(new Set()) // a new protocol: other servers that get it too
  const [sitePick, setSitePick] = useState<'list' | 'other' | 'own'>(n?.settings?.own_site ? 'own' : n?.settings?.sni && cat.data && !cat.data.reality_sites.includes(n.settings.sni) ? 'other' : 'list')
  const set = (patch: Partial<Draft>) => setD((x) => ({ ...x, ...patch }))
  const k = cat.data?.kinds.find((x) => x.kind === kind)
  // a stored site of one's own choosing shows as such once the list of well-known ones is known
  useEffect(() => {
    const sni = n?.settings?.sni
    if (cat.data && sni && !n?.settings?.own_site && !cat.data.reality_sites.includes(sni)) setSitePick('other')
  }, [cat.data])

  // ask the panel, as the draft changes, whether it works and where - with the checks saving runs
  // (as a change to this protocol when editing: what is left empty keeps its stored value)
  const body = useMemo(() => (kind ? settingsFor(kind, d, editing) : null), [kind, d, editing])
  // editing: the port, addresses and own settings go along, so the answer says what saving does to
  // the protocol's devices (refresh, restart)
  const runCheck = () =>
    post<ProtocolCheck>('/api/protocols/check', {
      kind,
      settings: body,
      ...(editing && n
        ? { node_id: n.id, ...(Number(port) > 0 ? { port: Number(port) } : {}), bind_ip: bindIP, host: host.trim(), ...(kind !== 'wireguard' ? { code: adv ? code : '' } : {}) }
        : serverId
          ? { server_id: serverId, bind_ip: bindIP, host: host.trim() }
          : {}),
    }).catch((e): ProtocolCheck => ({ valid: false, error: errText(e) }))
  const seq = useRef(0) // answers to older drafts are dropped
  // editing: the red warnings the protocol already had when the window opened (only new ones pop up)
  const hadWarnings = useRef<string[] | null>(editing ? null : [])
  useEffect(() => {
    if (!kind || !body) return
    const my = ++seq.current
    setChecking(true)
    const timer = window.setTimeout(() => {
      void runCheck().then((c) => {
        if (my !== seq.current) return
        if (hadWarnings.current === null && c.valid) hadWarnings.current = c.warnings || []
        setCheck(c)
        setChecking(false)
      })
    }, 250)
    return () => window.clearTimeout(timer)
  }, [kind, JSON.stringify(body), serverId, port, bindIP, host, adv, code])
  const blocked = !!kind && !!check && !check.valid
  const warning = useRef<HTMLDivElement>(null)
  const showWarning = () =>
    window.setTimeout(() => {
      const el = warning.current
      if (!el) return
      el.scrollIntoView({ block: 'center', behavior: 'smooth' })
      el.classList.remove('flash')
      void el.offsetWidth // restart the animation
      el.classList.add('flash')
    }, 30)

  const locked = adv && !!kind && kind !== 'wireguard'
  const switchAdv = async (on: boolean) => {
    if (!on && code.trim()) {
      const ok = await ask({
        title: t('Turn advanced settings off?'),
        body: <p style="margin-top:0">{t('They are removed when you save, and the settings on the left decide this protocol again.')}</p>,
        confirm: t('Turn off'),
      })
      if (!ok) return
    }
    setAdv(on)
    if (on) window.setTimeout(() => codeBox.current?.focus(), 30)
  }

  const presetList = presets()
  const choose = (p: (typeof presetList)[number]) => {
    setCode('')
    setKind(p.kind)
    setD({ ...draftFrom(p.kind, undefined), ...p.d } as Draft)
    setSitePick('list')
  }

  const save = async (e: Event) => {
    e.preventDefault()
    if (!server || !kind || busy) return
    setErr('')
    // only what works is saved: a draft whose check has not come back yet is checked now
    let c = check
    if (checking || !c) {
      const my = ++seq.current
      c = await runCheck()
      if (my === seq.current) {
        setCheck(c)
        setChecking(false)
      }
    }
    if (!c.valid) {
      showWarning()
      return
    }
    // a name behind Cloudflare: saving works, after a red warning about the risk
    const risks = (c.warnings || []).filter((w) => !(hadWarnings.current || []).includes(w))
    if (risks.length) {
      const ok = await ask({
        title: t('Behind Cloudflare - a risk of abuse'),
        body: (
          <>
            <div class="callout crit" role="alert">
              <Icon name="alert" size="sm" />
              <div>
                {risks.map((w, i) => (
                  <p style={i ? 'margin:8px 0 0' : 'margin:0'}>{w}</p>
                ))}
              </div>
            </div>
            <p class="muted" style="margin:0">{t('You can save it anyway - Rosélune does not block it - but the risk is yours.')}</p>
          </>
        ),
        confirm: t('Save anyway'),
        danger: true,
      })
      if (!ok) {
        showWarning()
        return
      }
    }
    // what saving does to the protocol's devices comes with the check (the server compares it with
    // what it runs)
    const changes = (editing && c.refresh) || []
    const blocked = blockedText.split(/[\s,]+/).filter(Boolean)
    const blockedChanged = blocked.join() !== (n?.blocked_sites || []).join()
    const restarts = !!(editing && (c.restarts || (blockedChanged && k?.engine === 'hysteria')))
    if (changes.length) {
      const ok = await ask({
        title: t('Devices must refresh'),
        body: (
          <p style="margin-top:0">
            {t('This changes how apps connect ({changes}). Devices using this protocol stop working until they refresh their subscription - most apps do that by themselves within hours, or when the user taps refresh.', {
              changes: changes.join(', '),
            })}
            {restarts && ' ' + t('Hysteria2 also restarts once to take it.')}
          </p>
        ),
        confirm: t('Save'),
      })
      if (!ok) return
    } else if (restarts) {
      const ok = await ask({
        title: t('Restart this protocol?'),
        body: <p style="margin-top:0">{t('Hysteria2 takes this change by restarting once: its devices drop for a moment and reconnect by themselves.')}</p>,
        confirm: t('Save and restart'),
      })
      if (!ok) return
    }
    // serving only proxy passes cuts a protocol's own users off: this one's, or the chosen exit's
    const cutOff: string[] = []
    if (kind !== 'wireguard' && editing && passOnly && !n?.pass_only) cutOff.push(`${server.name} · ${check?.label || k?.label || kind}`)
    const exitNow = passNode ? exitOf(passNode) : undefined
    if (exitNow && !exitDirect && !exitNow.pass_only) {
      const xs = props.servers.find((x) => x.id === exitNow.server_id)
      cutOff.push(`${xs?.name || t('the exit')} · ${exitNow.label}`)
    }
    if (cutOff.length) {
      const ok = await ask({
        title: t('Serve only proxy passes?'),
        body: (
          <p style="margin-top:0">
            {t('Users can no longer connect to')} <b>{cutOff.join(t(' and '))}</b>{' '}
            {t('directly, and it leaves their links: it serves only the protocols on other servers that pass through it. Its users who connect now are disconnected.')}
          </p>
        ),
        confirm: t('Make it pass-only'),
        danger: true,
      })
      if (!ok) return
    }
    setBusy(true)
    try {
      const req: Record<string, unknown> = { name: name.trim(), host: host.trim(), settings: body, bind_ip: bindIP }
      if (port.trim()) req.port = Number(port)
      if (k?.engine === 'xray') {
        req.pass_node = passNode
        req.pass_ext = passExt
        // fallbacks need a main exit that is a protocol here; without one there are none
        req.pass_backups = passNode > 0 ? [...backups.filter((b) => b !== passNode), ...(directLast ? [DIRECT] : [])] : []
      }
      if (kind !== 'wireguard') req.pass_only = passOnly
      if (canBlock(kind)) req.blocked_sites = blocked
      if (kind !== 'wireguard') req.code = adv ? code : ''
      if (editing && n) await patch(`/api/nodes/${n.id}`, req)
      else {
        const made = await post<{ port: number }>(`/api/servers/${server.id}/nodes`, { ...req, kind })
        const { host: _h, bind_ip: _b, port: _p, ...rest } = req
        const failed = await inTurn(
          props.servers.filter((s) => also.has(s.id) && s.id !== server.id),
          (s) => putOn(s.id, { ...rest, kind }, made.port),
        )
        if (failed.length) toast(failedText(failed))
      }
      const exit = passNode ? exitOf(passNode) : undefined
      if (exit && !!exit.pass_only === exitDirect) await patch(`/api/nodes/${exit.id}`, { pass_only: !exitDirect })
      toast(
        !editing
          ? t('Protocol added - the server sets it up in a few seconds')
          : restarts
            ? t('Saved - Hysteria2 restarts once, its devices reconnect by themselves')
            : blockedChanged && k?.engine === 'solo'
              ? t('Saved - the blocked sites take effect when you click Restart now on the server')
              : t('Saved - applied without restarting anything'),
      )
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  // a chain has two passes at most, each to another server: an exit may pass on once more (a relay)
  // while nothing passes through this protocol, and a chain never leads back to a server it passed
  const allNodes = props.servers.flatMap((x) => x.nodes)
  const entriesInto = (id: number) => allNodes.filter((e) => e.pass_node === id)
  const mine = editing && n ? entriesInto(n.id) : [] // protocols that pass through this one
  const tooDeep = mine.some((e) => entriesInto(e.id).length > 0) // and protocols through those
  const exits = tooDeep
    ? []
    : props.servers
        .filter((x) => x.id !== serverId)
        .flatMap((x) =>
          x.nodes
            .filter((e) => e.kind !== 'wireguard' && !solo(e.kind) && e.id !== n?.id && !mine.some((m) => m.server_id === x.id))
            .flatMap((e) => {
              if (!e.pass_node) return [{ srv: x, node: e, then: '' }]
              const next = exitOf(e.pass_node)
              const ns = next && props.servers.find((y) => y.id === next.server_id)
              if (mine.length || !next || !ns || next.pass_node || !next.enabled || ns.id === serverId) return []
              return [{ srv: x, node: e, then: `${ns.name} · ${next.label}` }]
            }),
        )
  const xray = k?.engine === 'xray'
  // the addresses a protocol can have to itself (public ones, and private ones whose public address is known)
  const choices = server?.addr_choices || []
  const transports = k?.transports || []
  const securities = k?.securities || []
  const cdnable = !!k?.cdn && ['ws', 'httpupgrade', 'xhttp'].includes(d.transport)

  if (!cat.data) return <Modal title={t('Add protocol')} onClose={props.onClose}>{cat.error ? <ErrorBox error={cat.error} retry={cat.reload} /> : <Loading />}</Modal>

  return (
    <Modal
      title={editing ? t('Edit {label}', { label: n?.label || '' }) : t('Add protocol')}
      onClose={props.onClose}
      wide
      class="proto-modal"
      footer={
        <>
          {blocked && (
            <button type="button" class="left linkish faint" onClick={showWarning}>
              {t('Does not work yet - see why')}
            </button>
          )}
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button
            class="btn primary"
            form="proto-form"
            disabled={busy || !kind}
            aria-disabled={blocked || undefined}
            title={blocked ? t('This combination does not work - fix what the warning says first') : undefined}
          >
            {busy ? <span class="spin" /> : editing ? t('Save') : t('Add protocol')}
          </button>
        </>
      }
    >
      <form id="proto-form" onSubmit={save} class="builder">
        {err && <ErrorBox error={err} />}
        <div class="proto-cols">
          <div class="proto-main">
            {!editing && props.servers.length > 1 && (
              <Field label={t('Server')}>
                <select class="input" value={serverId} onChange={(e) => setServerId(Number(e.currentTarget.value))}>
                  {props.servers.map((s) => (
                    <option value={s.id}>{s.name}</option>
                  ))}
                </select>
              </Field>
            )}
            {!editing && props.servers.length > 1 && (
              <details class="adv">
                <summary>{also.size ? tCount(also.size, 'Also on {n} other server', 'Also on {n} other servers') : t('Also on other servers')}</summary>
                <ServerPick servers={props.servers.filter((s) => s.id !== serverId && !s.guest)} value={also} onChange={setAlso} />
                <p class="faint">{t('The same settings with keys of their own, on the same port where it is free. An address of its own stays with the first server.')}</p>
              </details>
            )}
            {locked && (
              <div class="callout lock-note">
                <Icon name="info" size="sm" />
                <div>
                  <b>{t('Advanced settings are in use.')}</b>{' '}
                  {t('They take precedence over this form, so its settings are locked. Turn advanced settings off to use the form again; port, name, address and proxy pass stay yours to change.')}
                </div>
              </div>
            )}
            {!editing && (
              <fieldset class="lockable" disabled={locked}>
                <div class="label">{t('Start from')}</div>
                <div class="presets">
                  {presetList.map((p) => (
                    <button type="button" class={'preset' + (kind === p.kind && JSON.stringify({ ...draftFrom(p.kind, undefined), ...p.d }) === JSON.stringify(d) ? ' on' : '')} onClick={() => choose(p)}>
                      <b>{p.title}</b>
                      <span>{p.text}</span>
                    </button>
                  ))}
                </div>
                <Field label={t('Protocol')}>
                  <Seg
                    value={kind}
                    onChange={(v) => {
                      setCode('')
                      setKind(v)
                      setD(draftFrom(v, undefined))
                    }}
                    options={cat.data.kinds.map((x) => [x.kind, x.short] as [string, string])}
                  />
                </Field>
                {k && <p class="muted" style="margin:-4px 0 12px">{k.blurb}</p>}
              </fieldset>
            )}

            {kind && (
              <div class="inline-fields">
                <Field
                  label={t('Port')}
                  hint={
                    server?.public_ports
                      ? t('On this server: one of the ports from the provider ({ports}). Empty = pick a free one.', { ports: server.public_ports })
                      : check?.ports?.length
                        ? t('Empty = a free one of {ports}.', { ports: check.ports.slice(0, 4).join(', ') })
                        : t('Empty = pick a free one.')
                  }
                >
                  <input class="input mono" inputMode="numeric" value={port} placeholder={t('auto')} onInput={(e) => setPort(e.currentTarget.value.replace(/[^0-9]/g, ''))} />
                </Field>
                <Field label={t('Name')} hint={t('Optional: apps list the protocol by this name alone. Empty = the server’s name and the protocol.')}>
                  <input class="input" value={name} maxLength={40} placeholder={server ? `${server.name} · ${check?.label || k?.label || kind}` : ''} onInput={(e) => setName(e.currentTarget.value)} />
                </Field>
              </div>
            )}
            {kind && (choices.length > 1 || (bindIP && !choices.some((c) => c.addr === bindIP))) && (
              <Field
                label={t('Server address')}
                hint={
                  (kind === 'wireguard'
                    ? t('One of the server’s addresses for this protocol alone: devices’ traffic leaves from there and links use it.')
                    : t('One of the server’s addresses for this protocol alone: it listens there, its traffic leaves from there, and links use it.')) +
                  ' ' +
                  t('Protocols on different addresses can share a port.') +
                  (choices.some((c) => c.addr !== c.public)
                    ? ' ' + t('A private address is reached at the public one its traffic leaves with (→) - where the provider forwards that address to the server, as most clouds do.')
                    : '')
                }
              >
                <select class="input mono" value={bindIP} onChange={(e) => setBindIP(e.currentTarget.value)}>
                  <option value="">{t('All of the server’s addresses')}</option>
                  {choices.map((c) => (
                    <option value={c.addr}>{c.addr === c.public ? c.addr : `${c.addr} → ${c.public}`}</option>
                  ))}
                  {bindIP && !choices.some((c) => c.addr === bindIP) && <option value={bindIP}>{t('{ip} - not one the server offers now', { ip: bindIP })}</option>}
                </select>
              </Field>
            )}

            <fieldset class="lockable" disabled={locked}>
              {kind && xray && (
                <>
                  {transports.length > 1 && (
                    <Field label={t('Transport')} hint={t('How the traffic travels. TCP is fastest; WebSocket, HTTPUpgrade and XHTTP pass through CDNs; gRPC suits HTTP/2 networks.')}>
                      <Seg value={d.transport} onChange={(v) => set({ transport: v })} options={transports.map((tr) => [tr, transportNames[tr] || tr] as [string, string])} />
                    </Field>
                  )}
                  {cdnable && (
                    <Check
                      checked={d.cdn}
                      onChange={(v) => set({ cdn: v, security: v ? 'none' : d.security === 'none' && kind !== 'vmess' ? 'tls' : d.security })}
                      label={t('Behind a CDN (Cloudflare, Gcore, …)')}
                      hint={t("Users connect to the CDN with HTTPS; the CDN passes requests on to this server. Hides the server's address.")}
                    />
                  )}
                  {!d.cdn && securities.length > 1 && (
                    <Field
                      label={t('Security')}
                      hint={
                        kind === 'vless'
                          ? t('REALITY needs no domain. TLS needs a certificate. Without either, VLESS needs VLESS Encryption (below).')
                          : kind === 'trojan'
                            ? t('TLS looks like an ordinary HTTPS server; REALITY needs no domain and borrows a well-known site.')
                            : undefined
                      }
                    >
                      <Seg value={d.security} onChange={(v) => set({ security: v, sni: '' })} options={securities.map((s) => [s, securityName(s)] as [string, string])} />
                    </Field>
                  )}
                </>
              )}

              {kind && d.cdn && (
                <div class="inline-fields">
                  <Field label={t('CDN domain')} hint={t('The domain that points at the CDN, e.g. cdn.example.com. Apps connect to it.')}>
                    <input class="input mono" value={d.cdn_host} placeholder="cdn.example.com" onInput={(e) => set({ cdn_host: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
                  </Field>
                  <Field label={t('CDN port')} hint={t('Usually 443.')}>
                    <input class="input mono" inputMode="numeric" value={d.cdn_port} onInput={(e) => set({ cdn_port: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                  </Field>
                </div>
              )}

              {kind && xray && !d.cdn && d.security === 'reality' && (
                <RealitySite d={d} set={set} sites={cat.data.reality_sites} pick={sitePick} setPick={setSitePick} server={server} />
              )}

              {kind && ((xray && !d.cdn && d.security === 'tls') || kind === 'hysteria2' || kind === 'anytls') && <CertFields d={d} set={set} kind={kind} editing={editing} keepKey={editing && n?.settings?.cert_mode === 'custom'} server={server} />}

              {kind && xray && ['ws', 'httpupgrade', 'xhttp'].includes(d.transport) && (
                <div class="inline-fields">
                  <Field label={t('Path')} hint={t('Empty = a random one.')}>
                    <input class="input mono" value={d.path} placeholder={t('random')} onInput={(e) => set({ path: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
                  </Field>
                  <Field label={t('Host header')} hint={d.cdn ? t('Empty = the CDN domain.') : t('Optional.')}>
                    <input class="input mono" value={d.host_header} placeholder={d.cdn ? d.cdn_host || t('the CDN domain') : t('none')} onInput={(e) => set({ host_header: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
                  </Field>
                  {d.transport === 'xhttp' && (
                    <Field label={t('XHTTP mode')}>
                      <select class="input" value={d.xhttp_mode} onChange={(e) => set({ xhttp_mode: e.currentTarget.value })}>
                        {cat.data.xhttp_modes.map((m) => (
                          <option value={m}>{m}</option>
                        ))}
                      </select>
                    </Field>
                  )}
                </div>
              )}
              {kind && xray && d.transport === 'grpc' && (
                <Field label={t('Service name')} hint={t('Empty = a random one.')}>
                  <input class="input mono" value={d.service_name} placeholder={t('random')} onInput={(e) => set({ service_name: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
                </Field>
              )}
              {kind === 'vless' && (
                <>
                  <Check
                    checked={!!d.encryption}
                    onChange={(v) =>
                      set({ encryption: v ? (d.security === 'none' && !d.cdn ? 'random' : 'native') : '', flow: v || vision(kind, { ...d, encryption: '' }) ? 'xtls-rprx-vision' : '' })
                    }
                    label={t('VLESS Encryption (post-quantum)')}
                    hint={t(
                      'VLESS encrypts by itself, with a key exchange quantum computers cannot break: it works without TLS, and behind a CDN the CDN cannot read the traffic. The Xray-based apps, Clash Meta apps (Clash Verge Rev, FlClash, Mihomo Party), Stash, Shadowrocket, Surge and Loon support it.',
                    )}
                  />
                  {d.encryption && (
                    <div class="inline-fields">
                      <Field label={t('How the traffic looks')}>
                        <select class="input" value={d.encryption} onChange={(e) => set({ encryption: e.currentTarget.value })}>
                          {encLooks().map(([v, l]) => (
                            <option value={v}>{l}</option>
                          ))}
                        </select>
                      </Field>
                      <Field label={t('How the server proves itself')}>
                        <select class="input" value={d.enc_auth} onChange={(e) => set({ enc_auth: e.currentTarget.value })}>
                          {encAuthNames().map(([v, l]) => (
                            <option value={v}>{l}</option>
                          ))}
                        </select>
                      </Field>
                    </div>
                  )}
                </>
              )}
              {vision(kind, d) && (
                <Check
                  checked={d.flow === 'xtls-rprx-vision'}
                  onChange={(v) => set({ flow: v ? 'xtls-rprx-vision' : '' })}
                  label={t('Vision flow')}
                  hint={
                    d.encryption && !['raw', 'xhttp'].includes(d.transport)
                      ? t('Harder to fingerprint. With VLESS Encryption over this transport, Stash cannot use it - turn it off for Stash users.')
                      : t('Recommended: faster and harder to fingerprint. Every common app supports it.')
                  }
                />
              )}
              {kind === 'shadowsocks' && (
                <Field label={t('Cipher')} hint={t('2022 ciphers are faster and safer; the others are for old apps.')}>
                  <select class="input" value={d.method} onChange={(e) => set({ method: e.currentTarget.value })}>
                    {(k?.methods || []).map((m) => (
                      <option value={m}>{m}</option>
                    ))}
                  </select>
                </Field>
              )}
              {kind === 'socks' && <Check checked={d.udp} onChange={(v) => set({ udp: v })} label={t('Allow UDP')} hint={t('Games, calls and DNS over UDP work through the proxy.')} />}
              {kind === 'hysteria2' && (
                <>
                  <Check checked={d.obfs} onChange={(v) => set({ obfs: v })} label={t('Obfuscate (Salamander)')} hint={t('Hides that the traffic is QUIC, where QUIC is throttled.')} />
                  <Check
                    checked={d.hop}
                    onChange={(v) => set({ hop: v })}
                    label={t('Port hopping')}
                    hint={t(
                      "Apps change the UDP port they send to every half minute, within a range the server redirects to this protocol's port - it gets past networks that slow down one long UDP flow. Apps that cannot hop use the port itself. Needs nftables on the server.",
                    )}
                  />
                  {d.hop && (
                    <Field label={t('Port range')} hint={t("UDP ports from 1024 that no other program on the server uses; best below 32768. Open them in the provider's firewall too.")}>
                      <input class="input mono" value={d.hop_ports} placeholder="20000-30000" onInput={(e) => set({ hop_ports: e.currentTarget.value.replace(/[^0-9-]/g, '') })} />
                    </Field>
                  )}
                  <div class="inline-fields">
                    <Field label={t('Server upload limit (Mbps)')} hint={t('0 = let apps decide.')}>
                      <input class="input" inputMode="numeric" value={d.up_mbps} placeholder="0" onInput={(e) => set({ up_mbps: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                    </Field>
                    <Field label={t('Server download limit (Mbps)')}>
                      <input class="input" inputMode="numeric" value={d.down_mbps} placeholder="0" onInput={(e) => set({ down_mbps: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                    </Field>
                  </div>
                </>
              )}
              {solo(kind) && (
                <>
                  {kind === 'mieru' && (
                    <Field label={t('Runs over')} hint={t('TCP works everywhere. UDP can be faster on long or lossy routes, where networks let UDP through.')}>
                      <Seg<'tcp' | 'udp'>
                        value={d.mtransport}
                        onChange={(v) => set({ mtransport: v })}
                        label={t('mieru runs over')}
                        options={[
                          ['tcp', 'TCP'],
                          ['udp', 'UDP'],
                        ]}
                      />
                    </Field>
                  )}
                  <Field
                    label={t('Room for (users)')}
                    hint={t("Each user gets their own port and a small process on the server: {n} ports from this protocol's port on. Open them for {proto} in the provider's firewall. 1-1000.", {
                      n: Number(d.users) || 50,
                      proto: kind === 'snell' ? t('TCP and UDP') : kind === 'anytls' ? 'TCP' : d.mtransport.toUpperCase(),
                    })}
                  >
                    <input class="input" inputMode="numeric" value={d.users} onInput={(e) => set({ users: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                  </Field>
                </>
              )}
              {kind === 'wireguard' && (
                <>
                  <Check checked={d.full_tunnel} onChange={(v) => set({ full_tunnel: v })} label={t('Route all traffic')} hint={t('Off: devices only reach the VPN subnet (a company network); everything else goes out directly.')} />
                  <Check checked={d.dns_logging} onChange={(v) => set({ dns_logging: v })} label={t('Log the names devices look up')} hint={t("Devices use the server's resolver, so destinations show as names.")} />
                  <Check
                    checked={d.ipv6}
                    onChange={(v) => set({ ipv6: v })}
                    disabled={(server?.ip_version === 'ipv4' || !!server?.caps?.no_ipv6) && !d.ipv6 /* it can always be turned off */}
                    label={t('IPv6 through the tunnel')}
                    hint={
                      server?.ip_version === 'ipv4' || server?.caps?.no_ipv6
                        ? d.ipv6
                          ? t('This server does not use IPv6 any more - untick this.')
                          : t('This server does not use IPv6.')
                        : t('Devices get an IPv6 address inside and reach IPv6 sites through the server (needs agent 0.6). Off: IPv4 only, and devices keep their own IPv6.')
                    }
                  />
                  <div class="inline-fields">
                    <Field label="MTU">
                      <input class="input" inputMode="numeric" value={d.mtu} onInput={(e) => set({ mtu: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                    </Field>
                    <Field label={t('Keepalive (seconds)')} hint={t('0 = off.')}>
                      <input class="input" inputMode="numeric" value={d.keepalive} onInput={(e) => set({ keepalive: e.currentTarget.value.replace(/[^0-9]/g, '') })} />
                    </Field>
                  </div>
                </>
              )}

              {kind && xray && (d.security !== 'none' || d.cdn) && (
                <Field label={t('Browser fingerprint')} hint={t('What the TLS handshake of apps looks like.')}>
                  <select class="input" value={d.fingerprint} onChange={(e) => set({ fingerprint: e.currentTarget.value })}>
                    {cat.data.fingerprints.map((f) => (
                      <option value={f}>{f}</option>
                    ))}
                  </select>
                </Field>
              )}
            </fieldset>

            {kind && (
              <div ref={warning}>
                <CheckPanel check={check} checking={checking} />
              </div>
            )}

            {canBlock(kind) ? (
              <details class="adv" open={!!n?.blocked_sites?.length}>
                <summary>
                  {blockedText.trim() ? t('Blocked sites ({n})', { n: blockedText.split(/[\s,]+/).filter(Boolean).length }) : t('Blocked sites')}
                </summary>
                <Field
                  label={t('Sites this protocol does not reach')}
                  hint={t(
                    'One per line or separated by commas, such as anthropic.com - its subdomains are blocked too. This protocol alone: traffic rules cannot get around it. {when} An app that connects by address, without naming the site, is not stopped.',
                    {
                      when: xray
                        ? t('Applied at once, for new connections.')
                        : solo(kind)
                          ? t('Takes effect when you click Restart now on the server: each user reconnects once.')
                          : t('Saving restarts Hysteria2 once.'),
                    },
                  )}
                >
                  <textarea
                    class="input mono"
                    rows={4}
                    value={blockedText}
                    placeholder={'anthropic.com\ngoogle.com'}
                    spellcheck={false}
                    aria-label={t('Blocked sites')}
                    onInput={(e) => setBlockedText(e.currentTarget.value)}
                  />
                </Field>
                <AddCategory text={blockedText} onChange={setBlockedText} />
              </details>
            ) : (
              kind && <p style="font-size:12px;margin:14px 0 0;color:var(--ink-3)">{t('{label} cannot block single sites: it carries traffic without knowing which site it is for.', { label: k?.label || kind })}</p>
            )}

            {kind && (xray || (kind !== 'wireguard' && !solo(kind))) && (
              <details class="adv" open={!!(n?.pass_node || n?.pass_ext)}>
                <summary>{xray ? t('Proxy pass, address override and more') : t('More')}</summary>
                {xray && !d.cdn && (
                  <Field label={t('Address override')} hint={t("A different domain or IP in links for this protocol only. Empty = its own address, or the server's.")}>
                    <input class="input mono" value={host} placeholder={bindIP || server?.address || server?.ipv4 || ''} onInput={(e) => setHost(e.currentTarget.value)} autoComplete="off" spellcheck={false} />
                  </Field>
                )}
                {xray && (
                  <Field
                    label={t('Proxy pass')}
                    hint={
                      tooDeep
                        ? t('{list} pass through this one - a chain has two passes at most, so it cannot pass on.', {
                            list: mine
                              .filter((e) => entriesInto(e.id).length)
                              .map((e) => `${props.servers.find((y) => y.id === e.server_id)?.name || ''} · ${e.name || e.label}`)
                              .join(', '),
                          })
                        : mine.length
                          ? t('{list} pass through this protocol: its exit must leave the internet itself - a chain has two passes at most.', {
                              list: (n?.pass_entries || []).join(', '),
                            })
                          : t("Traffic arriving here leaves through a protocol on another server: users connect nearby and appear at the exit's location. An exit that passes on once more (a relay) makes a chain of two passes, the most there can be.")
                    }
                  >
                    <select
                      class="input"
                      disabled={passNode === 0 && passExt === 0 && tooDeep}
                      value={passExt ? `x${passExt}` : `n${passNode}`}
                      onChange={(e) => {
                        const v = e.currentTarget.value
                        const id = Number(v.slice(1))
                        if (v[0] === 'x') {
                          setPassExt(id)
                          setPassNode(0)
                        } else {
                          setPassExt(0)
                          setPassNode(id)
                          setExitDirect(!exitOf(id)?.pass_only)
                        }
                      }}
                    >
                      <option value="n0">{t('Off - leave directly from {server}', { server: server?.name || t('this server') })}</option>
                      {passNode > 0 && !exitOf(passNode) && (
                        // its exit was removed: the traffic is blocked until another exit (or Off) is chosen
                        <option value={`n${passNode}`}>{t('{name} - cannot be used, traffic blocked', { name: n?.pass_name || t('A removed protocol') })}</option>
                      )}
                      {exits.map((x) => (
                        <option value={`n${x.node.id}`}>
                          {x.srv.name} · {x.node.label} :{x.node.port}
                          {x.then && ` → ${x.then}`}
                        </option>
                      ))}
                      {!tooDeep && (extNodes.data || []).length > 0 && (
                        <optgroup label={t('External nodes')}>
                          {(extNodes.data || []).map((x) => (
                            <option value={`x${x.id}`}>
                              {x.name} · {x.label}
                              {x.enabled ? '' : ` (${t('turned off - traffic blocked')})`}
                            </option>
                          ))}
                        </optgroup>
                      )}
                      {passExt > 0 && extNodes.data && !extNodes.data.some((x) => x.id === passExt) && (
                        <option value={`x${passExt}`}>{t('{name} - cannot be used, traffic blocked', { name: n?.pass_name || t('A removed external node') })}</option>
                      )}
                    </select>
                  </Field>
                )}
                {xray && passNode > 0 && (
                  <FallbackRoutes
                    list={backups.filter((b) => b !== passNode)}
                    setList={setBackups}
                    direct={directLast}
                    setDirect={setDirectLast}
                    choices={exits.filter((x) => x.node.id !== passNode)}
                    nameOf={(id) => {
                      const e = exitOf(id)
                      const xs = e && props.servers.find((y) => y.id === e.server_id)
                      return e && xs ? `${xs.name} · ${e.label}` : t('A removed protocol')
                    }}
                    server={server?.name || t('this server')}
                    first={!(n?.pass_backups || []).length}
                  />
                )}
                {xray && passNode > 0 && (
                  <Check
                    checked={exitDirect}
                    onChange={setExitDirect}
                    label={t('Users can also connect to the exit directly')}
                    hint={exitDirect ? t('The exit stays in users’ links as its own entry.') : t('The exit serves only proxy passes: it leaves users’ links and accepts only the pass.')}
                  />
                )}
                {kind && kind !== 'wireguard' && !solo(kind) && (
                  <Check
                    checked={passOnly}
                    onChange={setPassOnly}
                    label={t('Only for proxy passes')}
                    hint={
                      passNode > 0
                        ? t('Users cannot connect to this protocol directly and it is left out of their links - a relay: it passes the protocols that pass through it on to its own exit.')
                        : t('Users cannot connect to this protocol directly and it is left out of their links - it serves protocols on other servers that pass through it.')
                    }
                  />
                )}
              </details>
            )}
          </div>
          <AdvancedPanel
            kind={kind}
            xray={xray}
            on={adv}
            onSwitch={(v) => void switchAdv(v)}
            code={code}
            setCode={setCode}
            box={codeBox}
            tag={editing && n ? `n${n.id}` : ''}
            serverId={editing && n ? serverId : 0}
          />
        </div>
      </form>
    </Modal>
  )
}

// FallbackRoutes is the protocol window's list of backup exits: other exits tried in order while the
// main one does not answer, and optionally leaving directly from this server as the last resort. Xray
// checks every line each minute and switches by itself, so users keep the same link and never pick
// another node. (DrawBridge's route editor can also build a new way through several servers.)
function FallbackRoutes(props: {
  list: number[]
  setList: (v: number[]) => void
  direct: boolean
  setDirect: (v: boolean) => void
  choices: { srv: Server; node: NodeView; then: string }[]
  nameOf: (id: number) => string
  server: string
  first: boolean // no fallback yet: the first one costs one Xray restart, on a click
}) {
  const { list, setList } = props
  const free = props.choices.filter((x) => !list.includes(x.node.id))
  const move = (i: number, by: number) => {
    const v = [...list]
    ;[v[i], v[i + by]] = [v[i + by], v[i]]
    setList(v)
  }
  const on = list.length > 0 || props.direct
  return (
    <div class="fallback">
      <div class="fallback-head">
        <b>{t('Fallback routes')}</b>
        <small class="muted">
          {t('While the main exit does not answer, traffic takes the first fallback that does, and comes back by itself once the main exit answers again. Every route is checked each minute. Users keep the same link: nobody has to switch nodes.')}
        </small>
      </div>
      {list.length > 0 && (
        <ol class="fallback-list">
          {list.map((id, i) => (
            <li key={id}>
              <span class="fallback-rank">{i + 1}</span>
              <span class="ellipsis">{props.nameOf(id)}</span>
              <button type="button" class="icon-btn sm" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('Earlier')} title={t('Try it earlier')}>
                ↑
              </button>
              <button type="button" class="icon-btn sm" disabled={i === list.length - 1} onClick={() => move(i, 1)} aria-label={t('Later')} title={t('Try it later')}>
                ↓
              </button>
              <button type="button" class="icon-btn sm" onClick={() => setList(list.filter((x) => x !== id))} aria-label={t('Delete')} title={t('Remove this fallback')}>
                <Icon name="close" size="sm" />
              </button>
            </li>
          ))}
        </ol>
      )}
      {free.length > 0 ? (
        <select
          class="input"
          value=""
          aria-label={t('Add a fallback route')}
          onChange={(e) => {
            const id = Number(e.currentTarget.value)
            if (id) setList([...list, id])
            e.currentTarget.value = ''
          }}
        >
          <option value="">{list.length ? t('+ Add another fallback') : t('+ Add a fallback route')}</option>
          {free.map((x) => (
            <option value={x.node.id}>
              {x.srv.name} · {x.node.label} :{x.node.port}
              {x.then && ` → ${x.then}`}
            </option>
          ))}
        </select>
      ) : (
        !list.length && <small class="muted">{t('No other exit can take over: add a protocol on another server first.')}</small>
      )}
      <Check
        checked={props.direct}
        onChange={props.setDirect}
        label={t('As a last resort, leave directly from {server}', { server: props.server })}
        hint={t('When no route answers, traffic reaches sites from this server instead of being blocked. Sites then see this server’s address.')}
      />
      {on && props.first && <small class="muted">{t('Checking routes may need one Xray restart on this server. It is shown as a restart needed and waits for your click.')}</small>}
    </div>
  )
}

// AdvancedPanel is the right-hand side of the protocol window: the protocol's own configuration as
// code. It takes precedence over the form, which is locked while it is on.
function AdvancedPanel(props: {
  kind: string
  xray: boolean
  on: boolean
  onSwitch: (v: boolean) => void
  code: string
  setCode: (v: string) => void
  box: { current: HTMLTextAreaElement | null }
  tag: string
  serverId: number
}) {
  const { kind, xray } = props
  const usable = !!kind && kind !== 'wireguard' && !solo(kind)
  return (
    <aside class={'proto-adv' + (usable && props.on ? ' on' : '')}>
      <div class="adv-head">
        <div>
          <b>{t('Advanced settings')}</b>
          <div class="faint">{kind === 'hysteria2' ? 'Hysteria2 · YAML' : xray ? t('Xray · JSON, comments allowed') : t('Configuration as code')}</div>
        </div>
        {usable && <Toggle on={props.on} onChange={props.onSwitch} label={t('Use advanced settings')} />}
      </div>
      {!kind ? (
        <p class="muted">{t('Choose a protocol first.')}</p>
      ) : !usable ? (
        <p class="muted">
          {kind === 'wireguard'
            ? t('WireGuard runs in the Linux kernel and has no advanced settings: everything is in the form.')
            : t('mieru, Snell and AnyTLS run one small server per user, set up by the agent: they have no advanced settings: everything is in the form.')}
        </p>
      ) : !props.on ? (
        <p class="muted">
          {t("For what the form does not offer: write this protocol's configuration yourself. Advanced settings take precedence - whatever they set overrides the form, and the form is locked while they are on.")}
        </p>
      ) : (
        <>
          <textarea
            ref={props.box}
            class="input mono code-edit"
            value={props.code}
            placeholder={
              kind === 'hysteria2'
                ? 'quic:\n  maxIdleTimeout: 60s\noutbounds:\n  - name: direct\n    type: direct'
                : '{\n  // e.g. turn sniffing off and send one site through your own outbound\n  "sniffing": { "enabled": false },\n  "outbounds": [ { "tag": "warp", "protocol": "wireguard", "settings": { } } ],\n  "rules": [ { "domain": ["geosite:openai"], "outboundTag": "warp" } ]\n}'
            }
            onInput={(e) => props.setCode(e.currentTarget.value)}
            spellcheck={false}
            aria-label={t('Advanced settings')}
          />
          {kind === 'hysteria2' ? (
            <ul class="adv-hint">
              <li>
                {t('Merged on top of what the panel writes, and it wins;')} <span class="mono">auth</span> {t('and')} <span class="mono">trafficStats</span> {t("stay Rosélune's.")}
              </li>
              <li>{t('Saving restarts this protocol; its devices reconnect by themselves.')}</li>
              <li>{t("Apps' links come from the form - settings that change how apps connect make them stop working.")}</li>
              <li>{t("Only the syntax is checked: Hysteria decides the rest, and what it refuses shows on the server's page.")}</li>
            </ul>
          ) : (
            <ul class="adv-hint">
              <li>
                {t("Fields of this protocol's inbound (")}
                <span class="mono">sniffing</span>, <span class="mono">streamSettings</span>, <span class="mono">fallbacks</span>
                {t(', …) override the form’s; its tag')}
                {props.tag ? <span class="mono"> {props.tag}</span> : null}
                {t(", port and users stay the panel's.")}
              </li>
              <li>
                <span class="mono">outbounds</span> {t('of your own (own tags) and')} <span class="mono">rules</span>{' '}
                {t("for this protocol's traffic only - they come before its proxy pass; private addresses stay blocked.")}
              </li>
              <li>{t("Apps' links come from the form - settings that change how apps connect (transport, security, keys) make them stop working.")}</li>
              <li>{t("Only the syntax is checked: Xray decides the rest, and what it refuses shows on the server's page with the running configuration kept. Saving re-opens this protocol.")}</li>
            </ul>
          )}
        </>
      )}
      {xray && props.serverId > 0 && props.tag && <RunsNow serverId={props.serverId} tag={props.tag} />}
    </aside>
  )
}

// RunsNow shows what the server runs for one protocol (as saved; users left out), loaded when opened.
function RunsNow(props: { serverId: number; tag: string }) {
  const [text, setText] = useState<string | null>(null)
  const [err, setErr] = useState('')
  const load = () => {
    if (text !== null) return
    get<{ xray: { inbounds?: Record<string, unknown>[] } }>(`/api/servers/${props.serverId}/config`)
      .then((c) => {
        const ib = (c.xray.inbounds || []).find((x) => x.tag === props.tag)
        setText(ib ? JSON.stringify(ib, null, 2) : t('Not on the server yet - it is added when you save.'))
      })
      .catch((e) => setErr(errText(e)))
  }
  return (
    <details class="runs-now" onToggle={(e) => (e.currentTarget as HTMLDetailsElement).open && load()}>
      <summary>{t('What the server runs for it (as saved)')}</summary>
      {err ? <ErrorBox error={err} /> : text === null ? <Loading /> : <Code pre text={text} />}
    </details>
  )
}

function RealitySite(props: { d: Draft; set: (p: Partial<Draft>) => void; sites: string[]; pick: 'list' | 'other' | 'own'; setPick: (p: 'list' | 'other' | 'own') => void; server?: Server }) {
  const { d, set, pick } = props
  const ip = props.server?.ipv4 || props.server?.address || t('this server')
  return (
    <div class="subsection">
      <Field label={t('Camouflage')} hint={t('People who are not your users, and anyone probing the server, see this site.')}>
        <Seg
          value={pick}
          onChange={(v) => {
            props.setPick(v)
            // to "Another site" the domain and the forward address stay (only an own website's loopback address goes)
            set(v === 'own' ? { own_site: true, sni: '', target: '127.0.0.1:8443' } : { own_site: false, sni: v === 'list' ? '' : d.sni, target: v === 'other' && !d.own_site ? d.target : '' })
          }}
          options={[
            ['list', t('A well-known site')],
            ['other', t('Another site')],
            ['own', t('My own website on this server')],
          ]}
        />
      </Field>
      {pick === 'list' && (
        <Field label={t('Site')} hint={t('Empty = the first one that works from the server, tested after saving.')}>
          <select class="input" value={d.sni} onChange={(e) => set({ sni: e.currentTarget.value, target: '' })}>
            <option value="">{t('Pick automatically (fastest from the server)')}</option>
            {props.sites.map((site) => (
              <option value={site}>{site}</option>
            ))}
          </select>
        </Field>
      )}
      {pick === 'other' && (
        <>
          <div class="inline-fields">
            <Field label={t("Site's domain")} hint={t('It becomes the server name apps send.')}>
              <input class="input mono" value={d.sni} placeholder="www.example.com" onInput={(e) => set({ sni: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
            </Field>
            <Field label={t('Forward visitors to')} hint={t('Empty = the same domain on port 443.')}>
              <input class="input mono" value={d.target} placeholder={(d.sni || 'www.example.com') + ':443'} onInput={(e) => set({ target: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
            </Field>
          </div>
          <div class="callout">
            <Icon name="info" size="sm" />
            <div>
              <b>{t('What makes a good camouflage site:')}</b>{' '}
              {t('it serves TLS 1.3 and HTTP/2, it is reachable from the server (and not blocked where your users are), it does not redirect its front page, and ideally it is hosted near the server. Avoid sites behind your own CDN. After saving, press')}{' '}
              <b>{t('Test from server')}</b> {t('- it performs a real REALITY handshake.')}
            </div>
          </div>
        </>
      )}
      {pick === 'own' && (
        <>
          <div class="inline-fields">
            <Field label={t('Your domain')} hint={t('Its DNS record must point at this server.')}>
              <input class="input mono" value={d.sni} placeholder="www.your-domain.com" onInput={(e) => set({ sni: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
            </Field>
            <Field label={t('Where your website listens')} hint={t("On this server's loopback, e.g. 127.0.0.1:8443.")}>
              <input class="input mono" value={d.target} placeholder="127.0.0.1:8443" onInput={(e) => set({ target: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
            </Field>
          </div>
          <div class="callout">
            <Icon name="info" size="sm" />
            <div>
              <b>{t('Set up your own site in three steps:')}</b>
              <ol style="margin:6px 0 0;padding-left:18px">
                <li>
                  {t('Point')} <span class="mono">{d.sni || t('your domain')}</span> {t('(an A record) at')} <span class="mono">{ip}</span>.
                </li>
                <li>
                  {t('Run a website with a valid certificate for that domain on')} <span class="mono">{d.target || '127.0.0.1:8443'}</span> {t('(loopback only). For example, get a certificate with')}{' '}
                  <span class="mono">certbot certonly --standalone -d {d.sni || 'your-domain.com'}</span> {t('(TCP port 80 must be free for a moment), then let nginx or Caddy serve HTTPS on')}{' '}
                  <span class="mono">{d.target || '127.0.0.1:8443'}</span> {t('with it. Keep port 443 free for this protocol.')}
                </li>
                <li>
                  {t('Save, then press')} <b>{t('Test from server')}</b>
                  {t('. Visitors who are not your users see your website; your users connect through it.')}
                </li>
              </ol>
            </div>
          </div>
        </>
      )}
    </div>
  )
}

function CertFields(props: { d: Draft; set: (p: Partial<Draft>) => void; kind: string; editing: boolean; keepKey?: boolean; server?: Server }) {
  const { d, set } = props
  const certs = useAsync(() => get<Cert[]>('/api/certs'))
  // certificates added in another tab (Manage certificates opens one) show up on coming back
  useEffect(() => {
    const back = () => void certs.reload()
    window.addEventListener('focus', back)
    return () => window.removeEventListener('focus', back)
  }, [])
  const covers = (c: Cert, name: string) => coversName(c.domains, name)
  // choosing a certificate fills in its name (certname.ts), unless the name there is one it covers
  const pick = (id: number) => {
    const c = (certs.data || []).find((x) => x.id === id)
    const name = d.sni.trim()
    set({ cert_id: id, ...(c && !(name && covers(c, name)) ? { sni: sharedName(c.domains, props.server) } : {}) })
  }
  const chosen = (certs.data || []).find((x) => x.id === d.cert_id)
  // switching to Shared certificate with one chosen before (or only one there): its name too
  useEffect(() => {
    if (d.cert_mode !== 'shared' || !certs.data) return
    const only = certs.data.length === 1 ? certs.data[0] : undefined
    if (!d.cert_id && only) pick(only.id)
    else if (chosen && !(d.sni.trim() && covers(chosen, d.sni.trim()))) set({ sni: sharedName(chosen.domains, props.server) })
  }, [d.cert_mode, certs.data])
  return (
    <div class="subsection">
      <Field label={t('Certificate')}>
        <Seg
          value={d.cert_mode}
          onChange={(v) => set({ cert_mode: v })}
          options={[
            ['self', t('Self-signed (no domain)')],
            ['acme', t("Let's Encrypt (free, automatic)")],
            ['custom', t('My own certificate')],
            ['shared', t('Shared certificate')],
          ]}
        />
      </Field>
      {d.cert_mode === 'shared' && (
        <Field
          label={t('Shared certificate')}
          hint={
            <>
              {t('Kept once in Settings › Certificates and replaced there once for every server that uses it.')}{' '}
              <a href="/settings?tab=certs" target="_blank" rel="noopener noreferrer">
                {t('Manage certificates')}
              </a>{' '}
              {t('(opens in a new tab - this window keeps your draft)')}
            </>
          }
        >
          <select class="input" value={d.cert_id} onChange={(e) => pick(Number(e.currentTarget.value))}>
            <option value={0}>{t('Choose…')}</option>
            {(certs.data || []).map((c) => (
              <option value={c.id}>
                {c.name} · {c.domains.join(', ')}
                {d.sni.trim() && !covers(c, d.sni.trim()) ? ` (${t('not for this domain')})` : ''}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field
        label={d.cert_mode === 'self' ? t('Name in the certificate') : t('Domain')}
        hint={
          d.cert_mode === 'self'
            ? t('Any name. Apps that can check a pinned certificate do so; apps that cannot are left out of their subscription - see below.')
            : d.cert_mode === 'acme'
              ? t('A domain whose DNS record points at this server. TCP port 80 must be free: the agent gets the certificate there and renews it by itself.')
              : d.cert_mode === 'shared'
                ? chosen
                  ? t('Filled in from the certificate ({domains}). Any other name it covers works too.', { domains: chosen.domains.join(', ') })
                  : t('Filled in from the certificate you choose.')
                : t('The domain the certificate is for.')
        }
      >
        <input class="input mono" value={d.sni} placeholder={d.cert_mode === 'self' ? 'www.bing.com' : 'proxy.your-domain.com'} onInput={(e) => set({ sni: e.currentTarget.value })} autoComplete="off" spellcheck={false} />
      </Field>
      {d.cert_mode === 'custom' && (
        <div class="inline-fields">
          <Field label={t('Certificate chain (PEM)')}>
            <textarea class="input mono" rows={4} value={d.cert_pem} placeholder="-----BEGIN CERTIFICATE-----" onInput={(e) => set({ cert_pem: e.currentTarget.value })} spellcheck={false} />
          </Field>
          <Field label={t('Private key (PEM)')} hint={props.keepKey ? t('Leave empty to keep the current key.') : undefined}>
            <textarea class="input mono" rows={4} value={d.key_pem} placeholder="-----BEGIN PRIVATE KEY-----" onInput={(e) => set({ key_pem: e.currentTarget.value })} spellcheck={false} />
          </Field>
        </div>
      )}
    </div>
  )
}

// sentence starts a message from the panel with a capital letter.
function sentence(s?: string) {
  return s ? s[0].toUpperCase() + s.slice(1) : ''
}

function CheckPanel(props: { check: ProtocolCheck | null; checking: boolean }) {
  const c = props.check
  if (!c) return <div class="check-panel">{props.checking ? <span class="spin" /> : null}</div>
  if (!c.valid)
    return (
      <div class="check-panel bad">
        <div class="row" style="gap:8px">
          <Icon name="alert" size="sm" />
          <b>{t('This combination does not work')}</b>
        </div>
        <p style="margin:6px 0 0">{sentence(c.error)}</p>
      </div>
    )
  const works = (c.apps || []).filter((a) => a.ok)
  const risks = c.warnings || []
  return (
    <>
      {risks.length > 0 && (
        <div class="check-panel bad" role="alert">
          <div class="row" style="gap:8px">
            <Icon name="alert" size="sm" />
            <b>{t('Behind Cloudflare - a risk of abuse')}</b>
          </div>
          {risks.map((w) => (
            <p style="margin:6px 0 0">{w}</p>
          ))}
        </div>
      )}
      <div class="check-panel good">
        <div class="row wrap" style="gap:8px">
          <Icon name="check" size="sm" />
          <b>{t('Works')}</b>
          <span class="muted">
            {t('apps show it as')} <b>{c.label}</b> · {c.net === 'both' ? 'TCP + UDP' : (c.net || '').toUpperCase()} · {t('{ok} of {total} app families', { ok: works.length, total: (c.apps || []).length })}
          </span>
          {props.checking && <span class="spin" />}
        </div>
        <div class="app-grid">
          {(c.apps || []).map((a) => (
            <div class={'app-cell ' + (a.ok ? 'ok' : 'no')} title={a.why || ''}>
              <span>{a.ok ? '✓' : '✗'}</span>
              <span class="grow">{a.name}</span>
              {!a.ok && <span class="faint mini">{a.why}</span>}
            </div>
          ))}
        </div>
        {(c.notes || []).length > 0 && (
          <ul class="notes">
            {(c.notes || []).map((x) => (
              <li>{x}</li>
            ))}
          </ul>
        )}
      </div>
    </>
  )
}
