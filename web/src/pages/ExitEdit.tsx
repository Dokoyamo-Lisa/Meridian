// Where protocols send their traffic, set for one or many at once: click servers in the order they are
// to be tried - the first is the main way, the ones after it are backups. The panel picks the protocol
// that takes the traffic there, or makes one; another can be chosen.

import { useMemo, useState } from 'preact/hooks'
import { ExtNode, NodeView, Server, del, flag, get, patch, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { failedText, inTurn } from '../many'
import { Check, Field, Search, Seg, toast, useAsync } from '../ui'
import { DIRECT, Entry, PRESETS, XRAY, canExit, downstream, nodeMap, nodeTitle, pathFrom, removedText, tidy, wayText } from './BridgeEditor'
import { EditModal, shared } from './EditGrid'
import { MANY, finds } from './ServerPick'

interface Stop {
  server: number
  node: number // 0: a new one, made for passing on only
}

/** Only Xray protocols can send their traffic on. */
export const canPass = (kind: string) => XRAY.includes(kind)

export function ExitEdit(props: { rows: Entry[]; servers: Server[]; part: 'route' | 'backups'; onClose: () => void; onSaved: () => void }) {
  const { servers } = props
  const byNode = useMemo(() => nodeMap(servers), [servers])
  const rows = useMemo(() => props.rows.filter((r) => canPass(r.n.kind)), [])
  const passing = rows.filter((r) => r.n.pass_node > 0)
  // a backup needs a main way: where none has one, the whole way is chosen
  const [part, setPart] = useState(props.part === 'backups' && passing.length > 0 ? 'backups' : 'route')
  const backupsOnly = part === 'backups'
  const exts = useAsync(() => get<ExtNode[]>('/api/external-nodes'))

  const stopsOf = (ids: number[]): Stop[] => ids.flatMap((id) => (byNode.has(id) ? [{ server: byNode.get(id)!.s.id, node: id }] : []))
  const start = useMemo(() => {
    const backups = (n: NodeView) => (n.pass_backups || []).filter((b) => b !== DIRECT)
    const of = (r: Entry) => JSON.stringify([backupsOnly ? 0 : [r.n.pass_node, r.n.pass_ext], r.n.pass_backups || []])
    const among = backupsOnly ? passing : rows
    const same = among.length > 0 && shared(among, of) !== undefined
    const n = among[0]?.n
    return {
      same,
      stops: same ? stopsOf([...(backupsOnly || !n.pass_node ? [] : [n.pass_node]), ...backups(n)]) : [],
      last: same && (n.pass_backups || []).includes(DIRECT),
      how: (same && !n.pass_node && !n.pass_ext ? 'direct' : same && n.pass_ext ? 'ext' : 'way') as 'direct' | 'way' | 'ext',
      ext: same ? n.pass_ext : 0,
    }
  }, [part])
  const [how, setHow] = useState(start.how)
  const [stops, setStops] = useState<Stop[]>(start.stops)
  const [last, setLast] = useState(start.last)
  const [ext, setExt] = useState(start.ext)
  const [clean, setClean] = useState(true)
  const [q, setQ] = useState('')

  const fits = (r: Entry, x: Stop) => r.s.id !== x.server && (!x.node || !pathFrom(byNode, x.node).some((e) => e.s.id === r.s.id))
  const usable = (s: Server) => s.nodes.filter((n) => canExit(n.kind) && n.enabled && rows.some((r) => fits(r, { server: s.id, node: n.id })))
  const best = (s: Server) => {
    const free = usable(s).filter((n) => !n.pass_node && !n.pass_ext)
    return (free.find((n) => n.pass_only) || free.find((n) => canPass(n.kind)) || free[0])?.id || 0
  }
  const toggle = (s: Server) => setStops(stops.some((x) => x.server === s.id) ? stops.filter((x) => x.server !== s.id) : [...stops, { server: s.id, node: best(s) }])
  const move = (i: number, by: number) => {
    const v = [...stops]
    ;[v[i], v[i + by]] = [v[i + by], v[i]]
    setStops(v)
  }

  const among = backupsOnly ? passing : rows
  const choices = servers.filter((s) => among.some((r) => r.s.id !== s.id) && finds(q, s.name, s.country, s.city, ...s.nodes.map(nodeTitle)))
  const way = how === 'way' || backupsOnly
  const alone = way && stops.length ? among.filter((r) => !stops.some((x) => fits(r, x))) : []
  const first = way && among.some((r) => !(r.n.pass_backups || []).length) && (stops.length > (backupsOnly ? 0 : 1) || last)
  // protocols made only for the ways these leave
  const old = downstream(byNode, among.flatMap((r) => [...(backupsOnly ? [] : [r.n.pass_node]), ...(r.n.pass_backups || [])]).filter((id) => id > 0))
  const freed = old.filter((id) => byNode.get(id)?.n.pass_only && !(way && stops.some((x) => x.node > 0 && pathFrom(byNode, x.node).some((e) => e.n.id === id))))
  const ready = among.length > 0 && (backupsOnly ? !start.same || JSON.stringify([stops, last]) !== JSON.stringify([start.stops, start.last]) : how === 'direct' ? true : how === 'ext' ? ext > 0 : stops.length > 0)

  const save = async () => {
    const made: number[] = []
    let failed
    try {
      const ids: number[] = []
      for (const x of way ? stops : []) {
        if (!x.node) made.push((await post<NodeView>(`/api/servers/${x.server}/nodes`, { kind: PRESETS[0].kind, settings: PRESETS[0].settings, pass_only: true })).id)
        ids.push(x.node || made[made.length - 1])
      }
      failed = await inTurn(
        among.map((r) => ({ name: `${r.s.name} · ${nodeTitle(r.n)}`, r })),
        ({ r }) => {
          const own = ids.filter((_, i) => fits(r, stops[i]))
          const end = last ? [DIRECT] : []
          if (backupsOnly) return patch(`/api/nodes/${r.n.id}`, { pass_backups: [...own.filter((id) => id !== r.n.pass_node), ...end] })
          if (how === 'direct') return patch(`/api/nodes/${r.n.id}`, { pass_node: 0, pass_ext: 0, pass_backups: [], pass_ip: '' })
          if (how === 'ext') return patch(`/api/nodes/${r.n.id}`, { pass_node: 0, pass_ext: ext, pass_backups: [], pass_ip: '' })
          if (!own.length) throw new Error(t('it is on the server chosen'))
          return patch(`/api/nodes/${r.n.id}`, { pass_node: own[0], pass_ext: 0, pass_backups: [...own.slice(1), ...end] })
        },
      )
    } catch (e) {
      for (const id of made) await del(`/api/nodes/${id}`).catch(() => undefined)
      throw e
    }
    if (failed.length === among.length) {
      for (const id of made) await del(`/api/nodes/${id}`).catch(() => undefined)
      throw new Error(failedText(failed))
    }
    const gone = clean && freed.length ? await tidy(freed).catch(() => []) : []
    toast((failed.length ? failedText(failed) : t('Saved - applied live')) + (gone.length ? '.' + removedText(gone) : ''))
    props.onSaved()
  }

  return (
    <EditModal
      what={backupsOnly ? t('Backup routes') : t('Goes out')}
      rows={among.length ? among.map((r) => ({ name: `${r.s.name} · ${nodeTitle(r.n)}` })) : props.rows.map((r) => ({ name: nodeTitle(r.n) }))}
      many={tCount(among.length, '{n} protocol', '{n} protocols')}
      ready={ready}
      save={save}
      onClose={props.onClose}
      wide
    >
      {!rows.length ? (
        <p class="muted">{t('Only VLESS, VMess, Trojan, Shadowsocks, SOCKS5 and HTTP can send their traffic on through another server.')}</p>
      ) : (
        <>
          {rows.length < props.rows.length && <p class="muted">{t('Left as they are, since they cannot send traffic on: {list}', { list: props.rows.filter((r) => !canPass(r.n.kind)).map((r) => `${r.s.name} · ${nodeTitle(r.n)}`).join(', ') })}</p>}
          {props.part === 'backups' && passing.length > 0 && passing.length < rows.length && (
            <p class="muted">{tCount(rows.length - passing.length, '{n} of them goes out directly and needs no backup.', '{n} of them go out directly and need no backup.')}</p>
          )}
          {!backupsOnly && (
            <Seg
              value={how}
              onChange={setHow}
              options={[
                ['direct', t('Directly')],
                ['way', t('Through other servers')],
                ...((exts.data?.length ? [['ext', t('Through an external node')]] : []) as ['ext', string][]),
              ]}
            />
          )}
          {!backupsOnly && how === 'direct' && <p class="muted">{t('Traffic reaches sites from the server users connect to.')}</p>}
          {!backupsOnly && how === 'ext' && (
            <Field label={t('External node')} class="xe-ext">
              <select class="input" value={ext} onChange={(e) => setExt(Number(e.currentTarget.value))}>
                <option value={0}>{t('Choose…')}</option>
                {(exts.data || []).map((x) => (
                  <option value={x.id} disabled={!x.enabled}>
                    {x.name}
                  </option>
                ))}
              </select>
            </Field>
          )}
          {way && (
            <>
              {!start.same && <p class="muted">{t('They differ now. What you choose here replaces it for all of them.')}</p>}
              <ol class="xe-way">
                {stops.map((x, i) => {
                  const s = servers.find((y) => y.id === x.server)
                  if (!s) return null
                  const rank = backupsOnly ? i + 1 : i
                  const on = x.node ? pathFrom(byNode, x.node).slice(1) : []
                  return (
                    <li key={x.server} class={rank ? 'backup' : ''}>
                      <i>{rank ? t('Backup {n}', { n: rank }) : t('Main')}</i>
                      <b>
                        {flag(s.country)} {s.name}
                        {on.length > 0 && <small>{t('then {way}', { way: wayText(on) })}</small>}
                      </b>
                      <select
                        class="input sm"
                        value={x.node}
                        aria-label={t('Protocol on {name}', { name: s.name })}
                        onChange={(e) => setStops(stops.map((y, k) => (k === i ? { ...y, node: Number(e.currentTarget.value) } : y)))}
                      >
                        {usable(s).map((n) => (
                          <option value={n.id}>
                            {nodeTitle(n)} · {n.port}
                          </option>
                        ))}
                        <option value={0}>{t('A new one, only for this')}</option>
                      </select>
                      <span class="xe-acts">
                        <button type="button" class="icon-btn sm" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('Earlier')} title={t('Try it earlier')}>
                          ↑
                        </button>
                        <button type="button" class="icon-btn sm" disabled={i === stops.length - 1} onClick={() => move(i, 1)} aria-label={t('Later')} title={t('Try it later')}>
                          ↓
                        </button>
                        <button type="button" class="icon-btn sm" onClick={() => toggle(s)} aria-label={t('Remove')} title={t('Remove')}>
                          <Icon name="close" size="sm" />
                        </button>
                      </span>
                    </li>
                  )
                })}
                {!stops.length && <li class="none">{backupsOnly ? t('No backup: while the main way does not answer, traffic is blocked.') : t('Click the server traffic goes out from. The ones you click after it are its backups.')}</li>}
              </ol>
              {servers.length > MANY && <Search value={q} onInput={setQ} placeholder={t('Find a server, protocol or country')} />}
              <div class="xe-srvs">
                {choices.map((s) => {
                  const at = stops.findIndex((x) => x.server === s.id)
                  return (
                    <button type="button" key={s.id} aria-pressed={at >= 0} onClick={() => toggle(s)}>
                      <span class={'dot ' + (s.status === 'online' ? 'good' : s.status === 'offline' ? 'crit' : 'warn')} />
                      <span class="ellipsis">
                        {flag(s.country)} {s.name}
                      </span>
                      {at >= 0 && <small>{at + (backupsOnly ? 1 : 0) || t('Main')}</small>}
                    </button>
                  )
                })}
              </div>
              <Check checked={last} onChange={setLast} label={t('If none answers, go out directly')} hint={t('Sites then see the address of the server users connect to. Otherwise the traffic is blocked meanwhile.')} />
              {alone.length > 0 && <div class="callout warn">{t('Not changed, since they are on the server chosen: {list}', { list: alone.map((r) => `${r.s.name} · ${nodeTitle(r.n)}`).join(', ') })}</div>}
            </>
          )}
          {freed.length > 0 && <Check checked={clean} onChange={setClean} label={t('Remove protocols made only for the old way, if nothing else uses them')} />}
          <p class="faint" style="margin-bottom:0">
            {t('Users stay connected; what they open next takes the new way.')}
            {first && ' ' + t('The first backup of a server starts checking after one Xray restart there; it shows as "restart needed" on its page and waits for your click.')}
          </p>
          {backupsOnly && (
            <button
              type="button"
              class="linkish"
              onClick={() => {
                setPart('route')
                setStops([])
              }}
            >
              {t('Change the main way too')}
            </button>
          )}
        </>
      )}
    </EditModal>
  )
}
