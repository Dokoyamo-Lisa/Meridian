// The IP allowlist: a server's own ports - SSH and whatever else runs on it besides Rosélune - let in
// only the addresses listed. It is turned on server by server (each server's page). Proxies, the
// agents' link to the panel and the panel's own ports are never touched. The shared list and the limit
// of addresses per server are in Security › IP allowlist; each server adds entries and open ports of its
// own. Like po0's firewall, a machine can register its address from cron with an API token, and a full
// list makes way by removing its oldest entry that is not pinned.
import { Fragment } from 'preact'
import { useEffect, useState } from 'preact/hooks'
import { AllowEntry, AllowServerRow, AllowlistView, Server, ServerAllow, ago, get, post, put, until } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Check, Code, ErrorBox, Loading, ask, errText, toast, useAsync } from '../ui'

const blank = (): AllowEntry => ({ name: '', addr: '', note: '', pinned: false })

const sameEntries = (a: AllowEntry[], b: AllowEntry[]) =>
  a.length === b.length && a.every((e, i) => e.name === b[i].name && e.addr === b[i].addr && e.note === b[i].note && !!e.pinned === !!b[i].pinned)

// a name for the address in use now: "me", then "me-2", "me-3" ...
function freeName(entries: AllowEntry[], base: string): string {
  if (!entries.some((e) => e.name === base)) return base
  for (let i = 2; ; i++) if (!entries.some((e) => e.name === `${base}-${i}`)) return `${base}-${i}`
}

// looksPublic: the panel's check applies to this address (private ones are not checked).
function looksPublic(ip: string): boolean {
  if (!ip || ip === 'unknown') return false
  if (ip.includes(':')) return !/^(::1$|f[cd]|fe[89ab])/i.test(ip)
  const [a, b] = ip.split('.').map(Number)
  return !(a === 10 || a === 127 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 100 && b >= 64 && b <= 127) || a === 169)
}

// makeRoom: the list with one more entry, as po0's firewall does - when it is full, the entry seen
// longest ago that is not pinned makes way (one not saved yet counts as the newest). Null when every
// entry is pinned.
function makeRoom(entries: AllowEntry[], add: AllowEntry, room: number | undefined): { list: AllowEntry[]; removed?: AllowEntry } | null {
  if (room === undefined || entries.length < room) return { list: [...entries, add] }
  let oldest = -1
  entries.forEach((e, i) => {
    if (e.pinned) return
    if (oldest < 0 || (e.updated ?? Infinity) < (entries[oldest].updated ?? Infinity)) oldest = i
  })
  if (oldest < 0) return null
  return { list: [...entries.filter((_, i) => i !== oldest), add], removed: entries[oldest] }
}

function EntryList(props: { entries: AllowEntry[]; onChange: (e: AllowEntry[]) => void; you?: string; disabled?: boolean; room?: number }) {
  const { entries, onChange } = props
  const [note, setNote] = useState('')
  const set = (i: number, k: keyof AllowEntry, v: string | boolean) =>
    onChange(entries.map((e, j) => (j === i ? { ...e, [k]: k === 'name' && typeof v === 'string' ? v.toLowerCase() : v } : e)))
  const hasYou = !!props.you && entries.some((e) => e.addr === props.you)
  const full = props.room !== undefined && entries.length >= props.room
  const allPinned = full && entries.every((e) => e.pinned)
  const add = (e: AllowEntry) => {
    const r = makeRoom(entries, e, props.room)
    if (!r) return
    setNote(
      r.removed
        ? t('The list was full: {name} ({addr}), the oldest entry not pinned, makes way - Save to keep it so.', {
            name: r.removed.name || r.removed.addr,
            addr: r.removed.addr,
          })
        : '',
    )
    onChange(r.list)
  }
  return (
    <fieldset class="lockable" disabled={props.disabled}>
      {entries.length > 0 && (
        <div style="display:grid;grid-template-columns:minmax(90px,1fr) minmax(150px,1.6fr) minmax(120px,2fr) auto auto;gap:6px 8px;align-items:center">
          <span class="faint" style="font-size:11.5px">{t('Name')}</span>
          <span class="faint" style="font-size:11.5px">{t('Address or network')}</span>
          <span class="faint" style="font-size:11.5px">{t('Note')}</span>
          <span class="faint" style="font-size:11.5px" title={t('A pinned entry is never removed to make room')}>{t('Pinned')}</span>
          <span />
          {entries.map((e, i) => (
            <Fragment key={i}>
              <input class="input mono" aria-label={t('Name of entry {n}', { n: i + 1 })} value={e.name} placeholder={t('home')} maxLength={32} spellcheck={false} autoComplete="off" onInput={(ev) => set(i, 'name', ev.currentTarget.value)} />
              <span>
                <input class="input mono" aria-label={t('Address of entry {n}', { n: i + 1 })} value={e.addr} placeholder="203.0.113.10" spellcheck={false} autoComplete="off" onInput={(ev) => set(i, 'addr', ev.currentTarget.value)} />
                {!!e.updated && (
                  <span class="cell-sub">
                    {e.by ? `${e.by}, ` : ''}
                    {ago(e.updated)}
                  </span>
                )}
              </span>
              <input class="input" aria-label={t('Note for entry {n}', { n: i + 1 })} value={e.note} placeholder={t('my router')} maxLength={200} onInput={(ev) => set(i, 'note', ev.currentTarget.value)} />
              <input type="checkbox" aria-label={t('Pin entry {n}: never removed to make room', { n: i + 1 })} title={t('Never removed to make room')} checked={!!e.pinned} onChange={(ev) => set(i, 'pinned', ev.currentTarget.checked)} />
              <button class="btn ghost sm" title={t('Remove')} aria-label={t('Remove {name}', { name: e.name || t('this entry') })} onClick={() => onChange(entries.filter((_, j) => j !== i))}>
                <Icon name="trash" size="sm" />
              </button>
            </Fragment>
          ))}
        </div>
      )}
      {note && (
        <p class="warn-ink" style="font-size:12px;margin:6px 0 0">
          {note}
        </p>
      )}
      <div class="row" style="gap:8px;margin-top:8px;flex-wrap:wrap">
        <button class="btn sm" disabled={allPinned} title={allPinned ? t('The list is full and every entry is pinned') : full ? t('The list is full: the oldest entry not pinned makes way') : undefined} onClick={() => add(blank())}>
          <Icon name="plus" size="sm" /> {t('Add an address')}
        </button>
        {props.you && looksPublic(props.you) && !hasYou && (
          <button class="btn sm" disabled={allPinned} onClick={() => add({ name: freeName(entries, 'me'), addr: props.you!, note: t('the address I set this up from'), pinned: true })}>
            <Icon name="plus" size="sm" /> {t('Add the address I’m using now ({ip})', { ip: props.you })}
          </button>
        )}
      </div>
    </fieldset>
  )
}

/** The shared list, the limit and where the allowlist is on (Security › IP allowlist). */
export function AllowlistSettings(props: { n: string }) {
  const res = useAsync(() => get<AllowlistView>('/api/allowlist'), [])
  const [draft, setDraft] = useState<AllowEntry[] | null>(null)
  const [maxDraft, setMaxDraft] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const v = res.data
  const l = v?.allowlist

  if (!v || !l)
    return (
      <section class="panel">
        <div class="ph">
          <span class="pn">{props.n}</span>
          <h2 class="h">{t('IP allowlist')}</h2>
        </div>
        {res.error ? <ErrorBox error={res.error} retry={res.reload} /> : <Loading />}
      </section>
    )

  const entries = draft || l.entries
  const max = maxDraft ?? l.max
  const changed = (!!draft && !sameEntries(draft, l.entries)) || max !== l.max
  const own = Math.max(0, ...v.list.filter((r) => r.on).map((r) => r.own))
  const used = v.list.filter((r) => r.on)

  const save = async () => {
    const ok = await ask({
      title: t('Save the IP allowlist?'),
      body: (
        <p style="margin-top:0">
          {used.length
            ? tCount(
                used.length,
                '{servers} applies the new list within a second. Addresses you removed can no longer open new connections to SSH and their other own ports.',
                '{servers} apply the new list within a second. Addresses you removed can no longer open new connections to SSH and their other own ports.',
                { servers: used.map((r) => r.name).join(', ') },
              )
            : t('No server uses the allowlist yet - turn it on on a server’s page.')}
          {max !== l.max ? ` ${t('Each server lets in at most {max} addresses from now on.', { max })}` : ''}
        </p>
      ),
      confirm: t('Save'),
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      res.set(await put<AllowlistView>('/api/allowlist', { entries: entries.filter((e) => e.name || e.addr), max, confirm: true }))
      setDraft(null)
      setMaxDraft(null)
      toast(t('The IP allowlist was saved'))
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const cron = `curl -fsS -X POST ${location.origin}/api/allowlist/entries \\\n  -H "Authorization: Bearer $ROSELUNE_TOKEN" -H "Content-Type: application/json" \\\n  -d '{"ip":"auto"}'`

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{t('IP allowlist')}</h2>
        <span class="pm">{used.length ? <span class="badge good">{tCount(used.length, 'On for {n} server', 'On for {n} servers')}</span> : <span class="badge">{t('Off everywhere')}</span>}</span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('On a server where you turn it on (its page), only the addresses here and its own can reach SSH and the other ports Rosélune does not serve; to everyone else those look closed. Nothing else changes: users connect as before, the server keeps its link to the panel, and the panel’s own server keeps the panel’s ports open.')}
      </p>
      <div class="callout">
        <Icon name="info" size="sm" />
        <div>{t('This is the older way. On servers with agent 1.6.0 or later, use the port policy instead (each server’s page › Access control › Management ports): its entries take fixed addresses like these, and it can move a server’s allowlist there in one click.')}</div>
      </div>
      {v.waiting.length > 0 && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('Not yet on {servers}: the allowlist needs agent 1.5.5 or later there - upgrade the agent (nobody is disconnected by that).', { servers: v.waiting.join(', ') })}</div>
        </div>
      )}
      {err && <ErrorBox error={err} />}
      <div class="row" style="gap:8px;align-items:center;margin-bottom:10px;flex-wrap:wrap">
        <label class="row" style="gap:8px;align-items:center">
          <span>{t('Each server lets in at most')}</span>
          <select class="input" style="width:auto" value={max} disabled={busy} onChange={(e) => setMaxDraft(Number(e.currentTarget.value))}>
            {Array.from({ length: 26 }, (_, i) => i + 5).map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
          <span>{t('addresses')}</span>
        </label>
        <span class={entries.length + own > max ? 'warn-ink' : 'faint'} style="font-size:12px">
          {t('the shared list uses {n}; each server’s own entries count too, the panel’s own addresses do not. When it is full, a new address replaces the oldest one not pinned.', { n: entries.length })}
        </span>
      </div>
      <EntryList entries={entries} onChange={setDraft} you={v.you} disabled={busy} room={max - own} />
      {changed && (
        <div class="row" style="gap:8px;margin-top:12px">
          <button class="btn primary" disabled={busy} onClick={() => void save()}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
          <button
            class="btn ghost"
            disabled={busy}
            onClick={() => {
              setDraft(null)
              setMaxDraft(null)
            }}
          >
            {t('Cancel')}
          </button>
        </div>
      )}
      {l.at > 0 && (
        <p class="faint" style="font-size:11.5px;margin:8px 0 0">
          {t('Last changed by {by} {when} · the panel’s own addresses are always let in', { by: l.by, when: ago(l.at) })}
        </p>
      )}
      <ServerList list={v.list} />
      <details style="margin-top:14px">
        <summary>{t('Register an address when it changes (cron)')}</summary>
        <p class="muted" style="font-size:12.5px">
          {t('A machine whose address changes can register it itself with an API token of full access (Settings › API), as po0’s firewall does. With ')}
          <span class="mono">"ip":"auto"</span>
          {t(' it registers the address the request comes from: one already listed is just confirmed; a new one is added, and when the list is full the entry seen longest ago that is not pinned is removed to make room. A token cannot turn the allowlist on or off. Run it every five minutes:')}
        </p>
        <Code pre text={cron} />
        <p class="faint" style="font-size:11.5px">
          {t('Add ')}
          <span class="mono">"name":"laptop"</span>
          {t(' to keep one entry per machine, or ')}
          <span class="mono">"server_id"</span>
          {t(' for a server’s own list. A ready-made script: ')}
          <span class="mono">deploy/allowlist-client.sh</span>
          {t('.')}
        </p>
      </details>
    </section>
  )
}

// ServerList: where the allowlist is on - each server turns it on or off on its own page.
function ServerList(props: { list: AllowServerRow[] }) {
  return (
    <div style="margin-top:16px">
      <h3 style="font-size:13px;margin:0 0 6px">{t('Servers')}</h3>
      {props.list.length === 0 ? (
        <p class="faint" style="font-size:12.5px;margin:0">{t('No servers yet.')}</p>
      ) : (
        <div class="list">
          {props.list.map((r) => (
            <div class="li" key={r.id}>
              <a class="grow" href={`/servers/${r.id}`}>
                {r.name}
              </a>
              {r.own > 0 && <span class="faint" style="font-size:12px">{t('+{n} of its own', { n: r.own })}</span>}
              {!r.on ? (
                <span class="badge">{t('Off')}</span>
              ) : !r.ready ? (
                <span class="badge warn">{t('needs agent 1.5.5')}</span>
              ) : r.until > 0 ? (
                <span class="badge warn">{t('Trial · ends {time}', { time: until(r.until) })}</span>
              ) : (
                <span class="badge good">{t('On')}</span>
              )}
            </div>
          ))}
        </div>
      )}
      <p class="faint" style="font-size:11.5px;margin:6px 0 0">{t('Turn it on or off on each server’s page (IP allowlist).')}</p>
    </div>
  )
}

const portsText = (p: number[]) => p.join(', ')
function parsePorts(s: string): number[] | null {
  const out: number[] = []
  for (const x of s.split(/[\s,]+/).filter(Boolean)) {
    const n = Number(x)
    if (!Number.isInteger(n) || n < 1 || n > 65535) return null
    out.push(n)
  }
  return out
}

/** Whether one server uses the allowlist, and what it adds (its page). */
export function ServerAllowlistPanel(props: { server: Server; n: string; onChanged: () => void; part?: 'ports' }) {
  const s = props.server
  const cur: ServerAllow = s.allowlist || { on: false, users: false, until: 0, entries: [], tcp: [], udp: [] }
  const [entries, setEntries] = useState<AllowEntry[]>(cur.entries)
  const [tcp, setTcp] = useState(portsText(cur.tcp))
  const [udp, setUdp] = useState(portsText(cur.udp))
  const [on, setOn] = useState(cur.on)
  const [users, setUsers] = useState(!!cur.users)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const key = JSON.stringify(s.allowlist)
  const reset = () => {
    setEntries(cur.entries)
    setTcp(portsText(cur.tcp))
    setUdp(portsText(cur.udp))
    setOn(cur.on)
    setUsers(!!cur.users)
    setErr('')
  }
  useEffect(reset, [key])
  const can = !!s.caps?.host_allow
  const shared = useAsync(() => get<AllowlistView>('/api/allowlist'), [])
  const sl = shared.data?.allowlist
  const room = sl ? sl.max - sl.entries.length : undefined
  const trial = cur.on && cur.until > 0
  const tcpList = parsePorts(tcp)
  const udpList = parsePorts(udp)
  const changed =
    on !== cur.on ||
    users !== !!cur.users || !sameEntries(entries, cur.entries) || portsText(tcpList || []) !== portsText(cur.tcp) || portsText(udpList || []) !== portsText(cur.udp) || !tcpList || !udpList

  const save = async () => {
    if (!tcpList || !udpList) {
      setErr(t('Ports are numbers from 1 to 65535, separated by commas.'))
      return
    }
    const starts = on && !cur.on
    if (users !== !!cur.users) {
      const fine = await ask({
        title: users ? t('Let only registered addresses reach {name}’s protocols?', { name: s.name }) : t('Let every address reach {name}’s protocols again?', { name: s.name }),
        body: users ? (
          <>
            <p style="margin-top:0">
              {t('From now on {name}’s protocols, WireGuard and forwards take new connections only from addresses your users registered - on their own page, or by themselves with the Loon plugin or the Surge / Shadowrocket module - plus your allowlist and the panel’s addresses.', { name: s.name })}
            </p>
            <p class="muted" style="margin-bottom:0">
              <b>{t('Users who registered no address are cut off on {name}', { name: s.name })}</b>
              {t(' until they do. Connections already open stay. SSH and the panel’s link are not affected.')}
            </p>
          </>
        ) : (
          <p style="margin-top:0">{t('Anyone with a link can connect to {name} again; the addresses users registered are kept for next time.', { name: s.name })}</p>
        ),
        confirm: users ? t('Registered addresses only') : t('Let everyone in'),
        danger: users,
      })
      if (!fine) return
      if (on === cur.on && sameEntries(entries, cur.entries) && portsText(tcpList) === portsText(cur.tcp) && portsText(udpList) === portsText(cur.udp)) {
        setBusy(true)
        setErr('')
        try {
          await put(`/api/servers/${s.id}/allowlist`, { on, users, entries: entries.filter((e) => e.name || e.addr), tcp: tcpList, udp: udpList, confirm: true })
          toast(t('Saved'))
          props.onChanged()
        } catch (e) {
          setErr(errText(e))
        } finally {
          setBusy(false)
        }
        return
      }
    }
    const allowedTargets = entries.length === 0 ? t('only the shared list') : entries.length === 1 ? t('only the shared list and this address') : t('only the shared list and these {n} addresses', { n: entries.length })
    const openPorts =
      tcpList.length + udpList.length
        ? t('; {ports} stay open to everyone', { ports: [...tcpList.map((p) => `TCP ${p}`), ...udpList.map((p) => `UDP ${p}`)].join(', ') })
        : ''
    const ok = await ask({
      title: on ? t('Use the IP allowlist on {name}?', { name: s.name }) : cur.on ? t('Stop using the IP allowlist on {name}?', { name: s.name }) : t('Save the IP allowlist of {name}?', { name: s.name }),
      body: !on ? (
        <p style="margin-top:0">
          {cur.on
            ? t('SSH and the other own ports of {name} are open to every address again. Its own entries are kept for next time.', { name: s.name })
            : t('SSH and the other own ports of {name} are open to every address. Its own entries are kept for next time.', { name: s.name })}
        </p>
      ) : (
        <p style="margin-top:0">
          {t('SSH and the other ports of {name} that Rosélune does not serve let in {targets}{ports}. Its users and its link to the panel are not affected.', {
            name: s.name,
            targets: allowedTargets,
            ports: openPorts,
          })}
          {starts && (
            <>
              {t(' It starts as a ')}
              <b>{t('10-minute trial')}</b>
              {t(': open a new SSH connection, then press ')}
              <b>{t('Keep it on')}</b>
              {t(' here.')}
            </>
          )}
        </p>
      ),
      confirm: starts ? t('Start its trial') : on ? t('Save') : cur.on ? t('Stop using it') : t('Save'),
      danger: !on && cur.on,
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      await put(`/api/servers/${s.id}/allowlist`, { on, users, entries: entries.filter((e) => e.name || e.addr), tcp: tcpList, udp: udpList, confirm: true })
      toast(t('Saved'))
      props.onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const keep = async () => {
    const ok = await ask({
      title: t('Keep {name} on the IP allowlist?', { name: s.name }),
      body: <p style="margin-top:0">{t('Did a new SSH connection to {name} get in? Then it stays on the allowlist until you take it off.', { name: s.name })}</p>,
      confirm: t('Keep it on'),
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      await post(`/api/servers/${s.id}/allowlist/keep`, { confirm: true })
      toast(t('{name} stays on the IP allowlist', { name: s.name }))
      props.onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{t('IP allowlist')}</h2>
        <span class="pm">
          {!cur.on ? (
            <span class="badge">{t('Not used')}</span>
          ) : trial ? (
            <span class="badge warn">{t('Trial · ends {time}', { time: until(cur.until) })}</span>
          ) : (
            <span class="badge good">{t('On')}</span>
          )}{' '}
          <a href="/security?tab=allowlist">{t('The shared list')}</a>
        </span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('Used here, SSH and this server’s other ports that Rosélune does not serve let in only the shared list (Security › IP allowlist) and what you add here. Its users, its link to the panel and - when the panel runs here - the panel’s ports are not affected. Keep ports open to everyone for anything else it offers, like a website.')}
      </p>
      {!can && cur.on && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('The IP allowlist needs agent 1.5.5 or later on this server - it applies here once its agent is upgraded (nobody is disconnected by that).')}</div>
        </div>
      )}
      {trial && (
        <div class="callout warn">
          <Icon name="clock" size="sm" />
          <div>
            {t('Trial: {name} leaves the allowlist by itself {until}. Open a new SSH connection to it now - if you get in, press ', { name: s.name, until: until(cur.until) })}
            <b>{t('Keep it on')}</b>
            {t('.')}
          </div>
        </div>
      )}
      {err && <ErrorBox error={err} />}
      {props.part !== 'ports' && (
      <Check
        checked={users}
        onChange={setUsers}
        disabled={busy || (!s.caps?.user_allow && !cur.users)}
        label={t('Users must register their address (protocols)')}
        hint={t('Its protocols, WireGuard and forwards let in only addresses users registered - from their page, or by themselves with the Loon plugin or the Surge / Shadowrocket module - like po0. How many each user may register is set per user and plan. Needs agent 1.5.5.')}
      />
      )}
      <Check
        checked={on}
        onChange={setOn}
        disabled={busy}
        label={t('Use the IP allowlist on this server (SSH and other own ports)')}
        hint={t('Off, its ports stay as they are, open to every address, whatever the allowlist says.')}
      />
      {on && (
        <>
          {room !== undefined && (
            <p class={entries.length > room ? 'warn-ink' : 'faint'} style="font-size:12px;margin:0 0 8px">
              {room > 0
                ? t('It can add {room} of its own: each server lets in at most {max} addresses, and the shared list uses {used}.', { room, max: sl!.max, used: sl!.entries.length })
                : t('The shared list already uses all {max} addresses a server lets in - raise the limit in Security › IP allowlist to add any here.', { max: sl!.max })}
            </p>
          )}
          <EntryList entries={entries} onChange={setEntries} disabled={busy} room={room} />
          <div class="row" style="gap:12px;margin-top:12px;flex-wrap:wrap">
            <label style="flex:1;min-width:180px">
              <span class="faint" style="font-size:11.5px">{t('TCP ports open to everyone')}</span>
              <input class="input mono" value={tcp} placeholder="8443, 2053" disabled={busy} onInput={(e) => setTcp(e.currentTarget.value)} />
            </label>
            <label style="flex:1;min-width:180px">
              <span class="faint" style="font-size:11.5px">{t('UDP ports open to everyone')}</span>
              <input class="input mono" value={udp} placeholder="" disabled={busy} onInput={(e) => setUdp(e.currentTarget.value)} />
            </label>
          </div>
        </>
      )}
      <div class="row" style="gap:8px;margin-top:12px">
        {changed && (
          <>
            <button class="btn primary" disabled={busy} onClick={() => void save()}>
              {busy ? <span class="spin" /> : t('Save')}
            </button>
            <button class="btn ghost" disabled={busy} onClick={reset}>
              {t('Cancel')}
            </button>
          </>
        )}
        {trial && !changed && (
          <button class="btn primary" disabled={busy} onClick={() => void keep()}>
            {t('Keep it on')}
          </button>
        )}
      </div>
    </section>
  )
}


// UsersMustRegister is whether a server's protocols, WireGuard and forwards take only the addresses its
// users registered (userips.go) - a setting stored with the server's IP allowlist, shown on its own in
// the server's Access control.
export function UsersMustRegister(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  const cur: ServerAllow = s.allowlist || { on: false, users: false, until: 0, entries: [], tcp: [], udp: [] }
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const can = !!s.caps?.user_allow
  const change = async (users: boolean) => {
    const ok = await ask({
      title: users ? t('Let only registered addresses reach {name}’s protocols?', { name: s.name }) : t('Let every address reach {name}’s protocols again?', { name: s.name }),
      body: users ? (
        <>
          <p style="margin-top:0">
            {t('From now on {name}’s protocols, WireGuard and forwards take new connections only from addresses your users registered - on their own page, or by themselves with the Loon plugin or the Surge / Shadowrocket module - plus your allowlist and the panel’s addresses.', { name: s.name })}
          </p>
          <p class="muted" style="margin-bottom:0">
            <b>{t('Users who registered no address are cut off on {name}', { name: s.name })}</b>
            {t(' until they do. Connections already open stay. SSH and the panel’s link are not affected.')}
          </p>
        </>
      ) : (
        <p style="margin-top:0">{t('Anyone with a link can connect to {name} again; the addresses users registered are kept for next time.', { name: s.name })}</p>
      ),
      confirm: users ? t('Registered addresses only') : t('Let everyone in'),
      danger: users,
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      await put(`/api/servers/${s.id}/allowlist`, { on: cur.on, users, entries: cur.entries, tcp: cur.tcp, udp: cur.udp, confirm: true })
      toast(t('Saved'))
      props.onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div>
      {err && <ErrorBox error={err} />}
      <p class="muted" style="margin-top:0">
        {t('By default anyone with a user’s link can connect. Turn this on and {name}’s protocols, WireGuard and forwards take only the addresses users registered - like po0. SSH and the panel are set under Management ports.', { name: s.name })}
      </p>
      <Check
        checked={!!cur.users}
        onChange={(v) => void change(v)}
        disabled={busy || (!can && !cur.users)}
        label={t('Users must register their address')}
        hint={
          can
            ? t('Users register from their own page, or by themselves with the Loon plugin or the Surge / Shadowrocket module. How many each user may register is set per user and plan.')
            : t('Needs agent 1.5.5 or later on this server - upgrade it on this page (nobody is disconnected by that).')
        }
      />
    </div>
  )
}
