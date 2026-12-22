// The live view as a list: each user with their speed (all servers and protocols, counted once), and under
// them each address once, with its protocols and speeds. Users glide to their places as the order changes;
// one who goes offline says so for a moment before the others close up.
import { useMemo, useRef } from 'preact/hooks'
import { SpeedView, bits } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { mergeByAddress } from '../livegroup'
import { Rolling, useBusiest, useGlide, useStay } from '../motion'
import { Ago, Empty, More, useShown } from '../ui'
import type { LiveRow } from './LiveGraph'
import { Where } from './Records'

export const updown = (d: number, u: number) => (
  <>
    <Rolling value={d} say={(v) => '↓ ' + bits(v)} title={t('Download')} /> <Rolling class="faint" value={u} say={(v) => '↑ ' + bits(v)} title={t('Upload')} />
  </>
)

interface Group {
  id: number
  name: string
  up: number
  down: number
  rows: LiveRow[]
}

export function LiveList(props: { rows: LiveRow[]; speed?: SpeedView; any: boolean; term: string; onBlock: (r: LiveRow) => void }) {
  const [most, showMore] = useShown([props.term])
  const body = useRef<HTMLTableSectionElement>(null)
  const speeds = useMemo(() => new Map((props.speed?.users || []).map((u) => [u.user_id, u])), [props.speed])
  const groups = useMemo(() => {
    const m = new Map<number, Group>()
    for (const r of props.rows) {
      const g = m.get(r.user_id)
      if (g) g.rows.push(r)
      else m.set(r.user_id, { id: r.user_id, name: r.user, up: speeds.get(r.user_id)?.up || 0, down: speeds.get(r.user_id)?.down || 0, rows: [r] })
    }
    return m
  }, [props.rows, speeds])
  const order = useBusiest([...groups.values()], props.speed, props.term, false)
  const list = useStay(
    order.slice(0, most).map((id) => groups.get(id)!),
    (id) => !props.term && !groups.has(id),
  )
  useGlide(body)
  if (!list.length) return <Empty title={props.any ? t('Nothing matches') : t('Nobody is connected right now')} />
  return (
    <div class="table-wrap">
      <table class="t live-t">
        <thead>
          <tr>
            <th>{t('User · address')}</th>
            <th>{t('Location')}</th>
            <th class="hide-sm">{t('Server · protocol')}</th>
            <th class="right">{t('Speed now')}</th>
            <th class="hide-sm">{t('Connected')}</th>
            <th />
          </tr>
        </thead>
        <tbody ref={body}>
          {list
            .filter((x) => x.state !== 'fade')
            .map(({ item: g, state }) => {
              const r0 = g.rows[0]!
              const here = state === 'on'
              const u = here ? speeds.get(g.id) : undefined
              const overLimit = here && r0.ip_limit > 0 && r0.user_ips > r0.ip_limit
              const ipText = tCount(r0.user_ips, '{n} IP', '{n} IPs')
              return [
                <tr class={'group' + (here ? '' : ' off')} key={'u' + g.id} data-flip={'u' + g.id}>
                  <td colSpan={3}>
                    <a class="cell-main" href={`/users/${g.id}`}>
                      {r0.user}
                    </a>
                    <span class={'cell-sub' + (overLimit ? ' crit-ink' : '')} style="margin-left:8px">
                      {!here ? t('offline') : r0.ip_limit > 0 ? t('{ips} of {limit} allowed', { ips: ipText, limit: r0.ip_limit }) : ipText}
                    </span>
                  </td>
                  <td class="right nowrap num live-total" title={t('This user now: all their servers and protocols, counted once')}>
                    {u ? (
                      <>
                        <Rolling value={u.down} say={(v) => '↓ ' + bits(v)} title={t('Download')} />
                        <Rolling class="lt-up" value={u.up} say={(v) => '↑ ' + bits(v)} title={t('Upload')} />
                      </>
                    ) : (
                      <span class="faint">{here ? t('idle') : ''}</span>
                    )}
                  </td>
                  <td class="hide-sm" />
                  <td />
                </tr>,
                ...mergeByAddress(g.rows, u?.ips || []).map((a) => {
                  const r = a.first
                  return (
                    <tr class={here ? '' : 'off'} key={g.id + '/' + a.ip} data-flip={g.id + '/' + a.ip}>
                      <td class="mono" style="padding-left:24px">
                        {a.ip}
                        {a.shared > 0 && (
                          <span
                            class="badge warn"
                            style="margin-left:6px"
                            title={tCount(
                              a.shared,
                              '{n} other user is online from this address: its speed is theirs too',
                              '{n} other users are online from this address: its speed is theirs too',
                            )}
                          >
                            {t('shared')}
                          </span>
                        )}
                      </td>
                      <td>
                        <Where country={r.country} city={r.city} org={r.org} asn={r.asn} />
                      </td>
                      <td class="hide-sm">
                        <div class="live-conns">
                          {a.conns.map((c) => {
                            const n = u?.protocols.find((x) => x.node_id === c.node_id && x.server_id === c.server_id)
                            return (
                              <span class="live-conn" key={c.server_id + ':' + c.node_id}>
                                <a href={`/servers/${c.server_id}`}>{c.server}</a> <span class="faint">· {c.protocol}</span>
                                {n && (
                                  <span class="num lc-speed" title={t('This user on this protocol, all their addresses')}>
                                    {updown(n.down, n.up)}
                                  </span>
                                )}
                              </span>
                            )
                          })}
                        </div>
                      </td>
                      <td class="right nowrap num" title={t('This address, every protocol, all that crossed the network')}>
                        {a.up || a.down ? updown(a.down, a.up) : <span class="faint">—</span>}
                      </td>
                      <td class="hide-sm nowrap muted">
                        <Ago ts={a.since} />
                      </td>
                      <td class="actions">
                        <button class="btn sm ghost" disabled={!here} onClick={() => props.onBlock(r)} title={t('Block {ip}', { ip: a.ip })}>
                          <Icon name="ban" size="sm" />
                          <span class="hide-sm">{t('Block')}</span>
                        </button>
                      </td>
                    </tr>
                  )
                }),
              ]
            })}
        </tbody>
      </table>
      <More onMore={showMore} done={most >= order.length} at={most} />
    </div>
  )
}
