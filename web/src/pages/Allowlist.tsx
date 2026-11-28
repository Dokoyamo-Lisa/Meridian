// The IP allowlist: the servers' own ports - SSH and whatever else runs on them besides Rosélune -
// let in only the addresses listed. What Rosélune serves stays open to users everywhere. One list
// applies to every server (Settings › Security); each server can add entries and open ports of its own
// or be left out (its page). Turning it on, changing it and turning it off need this browser and a
// confirmation; an API token can only move a named entry to a new address (a cron job).
import { Fragment } from 'preact'
import { useEffect, useState } from 'preact/hooks'
import { AllowEntry, AllowlistView, Server, ServerAllow, ago, get, post, put, until } from '../api'
import { Icon } from '../icons'
import { Check, Code, ErrorBox, Loading, ask, errText, toast, useAsync } from '../ui'

const blank = (): AllowEntry => ({ name: '', addr: '', note: '' })

const sameEntries = (a: AllowEntry[], b: AllowEntry[]) =>
  a.length === b.length && a.every((e, i) => e.name === b[i].name && e.addr === b[i].addr && e.note === b[i].note)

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

function EntryList(props: { entries: AllowEntry[]; onChange: (e: AllowEntry[]) => void; you?: string; disabled?: boolean; full?: boolean }) {
  const { entries, onChange } = props
  const set = (i: number, k: keyof AllowEntry, v: string) => onChange(entries.map((e, j) => (j === i ? { ...e, [k]: k === 'name' ? v.toLowerCase() : v } : e)))
  const hasYou = !!props.you && entries.some((e) => e.addr === props.you)
  return (
    <fieldset class="lockable" disabled={props.disabled}>
      {entries.length > 0 && (
        <div style="display:grid;grid-template-columns:minmax(90px,1fr) minmax(150px,1.6fr) minmax(120px,2fr) auto;gap:6px 8px;align-items:center">
          <span class="faint" style="font-size:11.5px">Name</span>
          <span class="faint" style="font-size:11.5px">Address or network</span>
          <span class="faint" style="font-size:11.5px">Note</span>
          <span />
          {entries.map((e, i) => (
            <Fragment key={i}>
              <input class="input mono" aria-label={`Name of entry ${i + 1}`} value={e.name} placeholder="home" maxLength={32} spellcheck={false} autoComplete="off" onInput={(ev) => set(i, 'name', ev.currentTarget.value)} />
              <span>
                <input class="input mono" aria-label={`Address of entry ${i + 1}`} value={e.addr} placeholder="203.0.113.10" spellcheck={false} autoComplete="off" onInput={(ev) => set(i, 'addr', ev.currentTarget.value)} />
                {!!e.updated && (
                  <span class="cell-sub">
                    {e.by ? `${e.by}, ` : ''}
                    {ago(e.updated)}
                  </span>
                )}
              </span>
              <input class="input" aria-label={`Note for entry ${i + 1}`} value={e.note} placeholder="my router" maxLength={200} onInput={(ev) => set(i, 'note', ev.currentTarget.value)} />
              <button class="btn ghost sm" title="Remove" aria-label={`Remove ${e.name || 'this entry'}`} onClick={() => onChange(entries.filter((_, j) => j !== i))}>
                <Icon name="trash" size="sm" />
              </button>
            </Fragment>
          ))}
        </div>
      )}
      <div class="row" style="gap:8px;margin-top:8px;flex-wrap:wrap">
        <button class="btn sm" disabled={props.full} title={props.full ? 'The limit of addresses per server is reached' : undefined} onClick={() => onChange([...entries, blank()])}>
          <Icon name="plus" size="sm" /> Add an address
        </button>
        {props.you && looksPublic(props.you) && !hasYou && (
          <button class="btn sm" disabled={props.full} onClick={() => onChange([...entries, { name: freeName(entries, 'me'), addr: props.you!, note: 'the address I set this up from' }])}>
            <Icon name="plus" size="sm" /> Add the address I’m using now ({props.you})
          </button>
        )}
      </div>
    </fieldset>
  )
}

/** The shared allowlist and the switch for it (Settings › Security). */
export function AllowlistSettings(props: { n: string }) {
  const res = useAsync(() => get<AllowlistView>('/api/allowlist'), [])
  const [draft, setDraft] = useState<AllowEntry[] | null>(null)
  const [maxDraft, setMaxDraft] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [, tick] = useState(0)
  const v = res.data
  const l = v?.allowlist
  const trial = !!l?.on && l.until > 0
  // the trial's countdown, and the page follows when it ends
  useEffect(() => {
    if (!trial) return
    const t = window.setInterval(() => {
      tick((x) => x + 1)
      if (l && l.until * 1000 <= Date.now()) void res.reload()
    }, 15000)
    return () => window.clearInterval(t)
  }, [trial, l?.until])

  if (!v || !l)
    return (
      <section class="panel">
        <div class="ph">
          <span class="pn">{props.n}</span>
          <h2 class="h">IP allowlist</h2>
        </div>
        {res.error ? <ErrorBox error={res.error} retry={res.reload} /> : <Loading />}
      </section>
    )

  const entries = draft || l.entries
  const max = maxDraft ?? l.max
  const changed = (!!draft && !sameEntries(draft, l.entries)) || max !== l.max
  const over = entries.length > max
  const youIn = !looksPublic(v.you) || entries.some((e) => e.addr === v.you || (e.addr.includes('/') && cidrHas(e.addr, v.you)))

  const send = async (on: boolean, okMsg: string) => {
    setBusy(true)
    setErr('')
    try {
      res.set(await put<AllowlistView>('/api/allowlist', { on, entries: entries.filter((e) => e.name || e.addr), max, confirm: true }))
      setDraft(null)
      setMaxDraft(null)
      toast(okMsg)
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const turnOn = async () => {
    const ok = await ask({
      title: 'Turn the IP allowlist on?',
      body: (
        <>
          <p style="margin-top:0">
            {v.servers === 0 ? 'On each server with agent 1.5.4 or later' : v.servers === 1 ? 'On your server' : `On your ${v.servers} servers`}, SSH and every other port Rosélune does not serve then let in only{' '}
            {entries.length === 1 ? 'this address' : `these ${entries.length} addresses`} and the panel’s own. To everyone else they look closed.
          </p>
          <ul style="margin:0 0 10px;padding-left:18px">
            <li>Your users are not affected: protocols, WireGuard, forwards and relays stay open to everyone.</li>
            <li>Connections already open stay open.</li>
            <li>
              It starts as a <b>10-minute trial</b>: open a new SSH connection to check you still get in, then press <b>Keep it on</b>. If you do not, the servers turn
              it off by themselves - even if they cannot reach the panel.
            </li>
          </ul>
          <p class="muted" style="margin-bottom:0">Locked out anyway? The server’s console on its page still works: it goes through the agent, not SSH.</p>
        </>
      ),
      confirm: 'Start the trial',
    })
    if (ok) await send(true, 'The IP allowlist is on for a 10-minute trial')
  }

  const turnOff = async () => {
    const ok = await ask({
      title: 'Turn the IP allowlist off?',
      body: <p style="margin-top:0">SSH and the servers’ other own ports are open to every address again, as they were before. The list is kept for next time.</p>,
      confirm: 'Turn it off',
      danger: true,
    })
    if (ok) await send(false, 'The IP allowlist is off')
  }

  const save = async () => {
    if (l.on) {
      const ok = await ask({
        title: 'Change the IP allowlist?',
        body: <p style="margin-top:0">Every server applies the new list within a second. Addresses you removed can no longer open new connections to SSH and the servers’ other own ports.</p>,
        confirm: 'Save',
      })
      if (!ok) return
    }
    await send(l.on, 'The IP allowlist was saved')
  }

  const keep = async () => {
    const ok = await ask({
      title: 'Keep the IP allowlist on?',
      body: <p style="margin-top:0">Did a new SSH connection to your servers get in? Then it stays on until you turn it off here.</p>,
      confirm: 'Keep it on',
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      res.set(await post<AllowlistView>('/api/allowlist/keep', { confirm: true }))
      toast('The IP allowlist stays on')
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const named = l.entries.find((e) => e.name)?.name || 'home'
  const cron = `curl -fsS -X PUT ${location.origin}/api/allowlist/entries/${named} \\\n  -H "Authorization: Bearer $ROSELUNE_TOKEN" -H "Content-Type: application/json" \\\n  -d '{"ip":"auto"}'`

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">IP allowlist</h2>
        <span class="pm">{!l.on ? <span class="badge">Off</span> : trial ? <span class="badge warn">Trial · ends {until(l.until)}</span> : <span class="badge good">On</span>}</span>
      </div>
      <p class="muted" style="margin-top:0">
        Only the addresses here can reach SSH and the other ports of your servers that Rosélune does not serve; to everyone else those look closed. Your users connect as
        before - protocols, WireGuard, forwards and relays stay open everywhere. Each server can add addresses, keep ports open or be left out on its own page.
      </p>
      {v.waiting.length > 0 && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>
            Not on {v.waiting.join(', ')}: the allowlist needs agent 1.5.4 or later there - upgrade the agent first (nobody is disconnected by that).
          </div>
        </div>
      )}
      {trial && (
        <div class="callout warn">
          <Icon name="clock" size="sm" />
          <div>
            Trial: it turns off by itself {until(l.until)}. Open a new SSH connection to a server now - if you get in, press <b>Keep it on</b>.
          </div>
        </div>
      )}
      {err && <ErrorBox error={err} />}
      <div class="row" style="gap:8px;align-items:center;margin-bottom:10px;flex-wrap:wrap">
        <label class="row" style="gap:8px;align-items:center">
          <span>Each server lets in at most</span>
          <select class="input" style="width:auto" value={max} disabled={busy} onChange={(e) => setMaxDraft(Number(e.currentTarget.value))}>
            {Array.from({ length: 26 }, (_, i) => i + 5).map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
          <span>addresses</span>
        </label>
        <span class={over ? 'warn-ink' : 'faint'} style="font-size:12px">
          the shared list uses {entries.length} of them; each server’s own entries count too, the panel’s own addresses do not
        </span>
      </div>
      <EntryList entries={entries} onChange={setDraft} you={v.you} disabled={busy} full={entries.length >= max} />
      {!youIn && (
        <p class="warn-ink" style="font-size:12.5px;margin:8px 0 0">
          The list leaves out {v.you}, the address you are using now - add it, or the panel will not turn the allowlist on.
        </p>
      )}
      <div class="row" style="gap:8px;margin-top:12px;flex-wrap:wrap">
        {changed && (
          <>
            <button class="btn primary" disabled={busy} onClick={() => void save()}>
              {busy ? <span class="spin" /> : 'Save'}
            </button>
            <button
              class="btn ghost"
              disabled={busy}
              onClick={() => {
                setDraft(null)
                setMaxDraft(null)
              }}
            >
              Cancel
            </button>
          </>
        )}
        {!l.on && (
          <button class="btn primary" disabled={busy || entries.length === 0 || !youIn || over} onClick={() => void turnOn()}>
            Turn on (10-minute trial)
          </button>
        )}
        {trial && (
          <button class="btn primary" disabled={busy || changed} onClick={() => void keep()}>
            Keep it on
          </button>
        )}
        {l.on && (
          <button class="btn ghost" disabled={busy} onClick={() => void turnOff()}>
            Turn off
          </button>
        )}
      </div>
      {l.at > 0 && (
        <p class="faint" style="font-size:11.5px;margin:8px 0 0">
          Last changed by {l.by} {ago(l.at)} · the panel’s own addresses are always let in
        </p>
      )}
      <details style="margin-top:14px">
        <summary>Move an entry when your address changes (cron)</summary>
        <p class="muted" style="font-size:12.5px">
          A machine whose address changes can move its entry itself, by name, with an API token of full access (Settings › API). With <span class="mono">"ip":"auto"</span>{' '}
          the entry takes the address the request comes from. A token can only move an entry that is here - it cannot add one, remove one or turn the allowlist off. Run
          it every five minutes with cron:
        </p>
        <Code pre text={cron} />
        <p class="faint" style="font-size:11.5px">
          A server’s own entry moves the same way with <span class="mono">"server_id"</span> added. A ready-made script: <span class="mono">deploy/allowlist-client.sh</span>.
        </p>
      </details>
    </section>
  )
}

// cidrHas: the IPv4 network holds the address (IPv6 networks are left to the panel's check).
function cidrHas(cidr: string, ip: string): boolean {
  const [net, bits] = cidr.split('/')
  const n = Number(bits)
  const toNum = (s: string) => s.split('.').reduce((a, x) => a * 256 + Number(x), 0)
  if (!/^\d+\.\d+\.\d+\.\d+$/.test(net) || !/^\d+\.\d+\.\d+\.\d+$/.test(ip) || !(n >= 0 && n <= 32)) return ip.includes(':') && net.includes(':')
  const size = 2 ** (32 - n)
  return Math.floor(toNum(net) / size) === Math.floor(toNum(ip) / size)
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

/** What one server adds to the allowlist (its page). */
export function ServerAllowlistPanel(props: { server: Server; n: string; onChanged: () => void }) {
  const s = props.server
  const cur: ServerAllow = s.allowlist || { skip: false, entries: [], tcp: [], udp: [] }
  const [entries, setEntries] = useState<AllowEntry[]>(cur.entries)
  const [tcp, setTcp] = useState(portsText(cur.tcp))
  const [udp, setUdp] = useState(portsText(cur.udp))
  const [skip, setSkip] = useState(cur.skip)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const key = JSON.stringify(s.allowlist)
  useEffect(() => {
    setEntries(cur.entries)
    setTcp(portsText(cur.tcp))
    setUdp(portsText(cur.udp))
    setSkip(cur.skip)
  }, [key])
  const can = !!s.caps?.host_allow
  const shared = useAsync(() => get<AllowlistView>('/api/allowlist'), [])
  const sl = shared.data?.allowlist
  const room = sl ? sl.max - sl.entries.length : undefined
  const tcpList = parsePorts(tcp)
  const udpList = parsePorts(udp)
  const changed =
    skip !== cur.skip || !sameEntries(entries, cur.entries) || portsText(tcpList || []) !== portsText(cur.tcp) || portsText(udpList || []) !== portsText(cur.udp) || !tcpList || !udpList

  const save = async () => {
    if (!tcpList || !udpList) {
      setErr('Ports are numbers from 1 to 65535, separated by commas.')
      return
    }
    const ok = await ask({
      title: `Change the IP allowlist of ${s.name}?`,
      body: skip ? (
        <p style="margin-top:0">{s.name} is left out of the allowlist: its ports stay as they are, open to every address.</p>
      ) : (
        <p style="margin-top:0">
          While the allowlist is on, {s.name} lets in the shared list
          {entries.length ? ` and ${entries.length === 1 ? 'this address' : `these ${entries.length} addresses`}` : ''}
          {tcpList.length + udpList.length ? `, and keeps ${[...tcpList.map((p) => `TCP ${p}`), ...udpList.map((p) => `UDP ${p}`)].join(', ')} open to everyone` : ''}. It applies
          the change within a second.
        </p>
      ),
      confirm: 'Save',
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      await put(`/api/servers/${s.id}/allowlist`, { skip, entries: entries.filter((e) => e.name || e.addr), tcp: tcpList, udp: udpList, confirm: true })
      toast('Saved')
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
        <h2 class="h">IP allowlist</h2>
        <span class="pm">
          {cur.skip ? <span class="badge">Left out</span> : cur.entries.length + cur.tcp.length + cur.udp.length ? <span class="badge">Own entries</span> : null}{' '}
          <a href="/settings?tab=security">The shared list</a>
        </span>
      </div>
      <p class="muted" style="margin-top:0">
        While the allowlist is on (Settings › Security), SSH and this server’s other ports that Rosélune does not serve let in only the shared list and what you add here.
        Keep ports open to everyone for what else this server offers - a website, or the panel itself when it runs here.
      </p>
      {!can && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>The IP allowlist needs agent 1.5.4 or later on this server - upgrade its agent first (nobody is disconnected by that).</div>
        </div>
      )}
      {err && <ErrorBox error={err} />}
      <Check checked={skip} onChange={setSkip} disabled={busy} label="Leave this server out" hint="Its ports stay as they are, open to every address, whatever the allowlist says." />
      {!skip && (
        <>
          {room !== undefined && (
            <p class={entries.length > room ? 'warn-ink' : 'faint'} style="font-size:12px;margin:0 0 8px">
              {room > 0
                ? `It can add ${room} of its own: each server lets in at most ${sl!.max} addresses, and the shared list uses ${sl!.entries.length}.`
                : `The shared list already uses all ${sl!.max} addresses a server lets in - raise the limit in Settings › Security to add any here.`}
            </p>
          )}
          <EntryList entries={entries} onChange={setEntries} disabled={busy} full={room !== undefined && entries.length >= room} />
          <div class="row" style="gap:12px;margin-top:12px;flex-wrap:wrap">
            <label style="flex:1;min-width:180px">
              <span class="faint" style="font-size:11.5px">TCP ports open to everyone</span>
              <input class="input mono" value={tcp} placeholder="8443, 2053" disabled={busy} onInput={(e) => setTcp(e.currentTarget.value)} />
            </label>
            <label style="flex:1;min-width:180px">
              <span class="faint" style="font-size:11.5px">UDP ports open to everyone</span>
              <input class="input mono" value={udp} placeholder="" disabled={busy} onInput={(e) => setUdp(e.currentTarget.value)} />
            </label>
          </div>
        </>
      )}
      {changed && (
        <div class="row" style="gap:8px;margin-top:12px">
          <button class="btn primary" disabled={busy} onClick={() => void save()}>
            {busy ? <span class="spin" /> : 'Save'}
          </button>
          <button
            class="btn ghost"
            disabled={busy}
            onClick={() => {
              setEntries(cur.entries)
              setTcp(portsText(cur.tcp))
              setUdp(portsText(cur.udp))
              setSkip(cur.skip)
              setErr('')
            }}
          >
            Cancel
          </button>
        </div>
      )}
    </section>
  )
}
