// The user's port forwarding (GET/POST/PATCH/DELETE /api/portal/forwards): the servers their
// administrator lets them forward on, what is left of each, and their rules - with where devices
// connect, how each rule runs and its traffic. Plain DOM; all text through textContent.

import { t, tCount } from '../i18n.ts'
import { $, clear, h, icon, setText } from './dom'
import { ago, bytes, panelDate } from './fmt'

export interface FwdRule {
  id: number
  grant_id: number
  name: string
  listen_port: number
  public_port?: number
  address: string
  network: string
  target: string
  sources: string[]
  enabled: boolean
  locked: boolean
  status: 'running' | 'starting' | 'error' | 'offline' | 'off' | 'stopped'
  message: string
  resolved: string[]
  up: number
  down: number
  today: number
  conns_today: number
  created_at: number
}

export interface FwdGrant {
  id: number
  server: string
  country: string
  online: boolean
  network: string
  ports: string
  max_rules: number
  rules_left: number
  quota: number
  used: number
  used_total: number
  left: number
  mbps: number
  expires_at: number
  next_reset: number
  state: string
  message: string
  can_add: boolean
  rules: FwdRule[]
  days: { day: string; bytes: number; conns: number }[]
}

type Deps = { toast: (msg: string) => void; copy: (text: string, done: string) => void }

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'X-Meridian': '1' }
  const init: RequestInit = { method, credentials: 'same-origin', headers }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
    headers['Content-Type'] = 'application/json'
  }
  const r = await fetch(path, init)
  let d: unknown = null
  try {
    d = await r.json()
  } catch {
    d = null
  }
  if (!r.ok) {
    const msg = d && typeof d === 'object' && 'error' in d ? String((d as { error: unknown }).error) : ''
    throw new Error(msg || (r.status >= 500 ? t('The server had a problem - try again in a moment') : t('Something went wrong - try again')))
  }
  return d as T
}

const STATUS: Record<FwdRule['status'], [string, string]> = {
  running: ['good', 'Running'],
  starting: ['accent', 'Starting'],
  error: ['crit', 'Not working'],
  offline: ['warn', 'Server offline'],
  off: ['', 'Off'],
  stopped: ['warn', 'Stopped'],
}

const STATE: Record<string, [string, string]> = {
  active: ['good', 'Active'],
  disabled: ['crit', 'Turned off'],
  expired: ['crit', 'Ended'],
  out_of_data: ['warn', 'Data used up'],
  user_paused: ['warn', 'Paused'],
  unsupported: ['warn', 'Not available yet'],
}

const netLabel = (n: string) => (n === 'tcp+udp' ? t('TCP and UDP') : n.toUpperCase())

let busy = false // a form is open or a request runs: the 15-second refresh waits
let deps: Deps

// loadForwards shows the section, or hides it when the user may not forward anywhere.
export async function loadForwards(d: Deps) {
  deps = d
  if (busy) return
  let v: { grants: FwdGrant[] }
  try {
    v = await call<{ grants: FwdGrant[] }>('GET', '/api/portal/forwards')
  } catch {
    return
  }
  const panel = $('#meFwdPanel')
  if (!panel) return
  if (!v.grants.length) {
    panel.classList.add('hidden')
    return
  }
  panel.classList.remove('hidden')
  const rules = v.grants.reduce((n, g) => n + g.rules.length, 0)
  setText(
    $('#meFwdMeta'),
    t('{rules} on {servers}', {
      rules: tCount(rules, '{n} rule', '{n} rules'),
      servers: tCount(v.grants.length, '{n} server', '{n} servers'),
    }),
  )
  const host = clear($('#meFwd'))
  host.append(
    h(
      'p.muted',
      { style: { marginTop: '0' } },
      t('Forward a port of a server to a host and port of your choice: devices connect to the server, and the server passes everything on. Your data and speed here are separate from your link.'),
    ),
  )
  for (const g of v.grants) host.append(grantBlock(g))
}

async function act(fn: () => Promise<unknown>, done: string) {
  busy = true
  try {
    await fn()
    deps.toast(done)
  } catch (e) {
    deps.toast(e instanceof Error ? e.message : t('Something went wrong - try again'))
  } finally {
    busy = false
    await loadForwards(deps)
  }
}

function meter(g: FwdGrant): HTMLElement {
  if (g.quota <= 0) return h('small.muted', t('{used} used this cycle · no data limit', { used: bytes(g.used) }))
  const pct = Math.min(100, (g.used / g.quota) * 100)
  const sev = pct >= 100 ? 'crit' : pct >= 80 ? 'warn' : ''
  return h(
    'div',
    { style: { margin: '6px 0' } },
    h(
      'div',
      { role: 'progressbar', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(Math.round(pct)), 'aria-label': t('Forwarding data used on {server}', { server: g.server }), style: { height: '6px', borderRadius: '3px', background: 'var(--hover)', overflow: 'hidden' } },
      h('div', { style: { width: `${pct}%`, height: '100%', background: sev ? `var(--${sev})` : 'var(--accent)' } }),
    ),
    h(
      'small.muted',
      t('{used} of {quota} used · {left} left', { used: bytes(g.used), quota: bytes(g.quota), left: bytes(g.left) }) +
        (g.next_reset ? ` · ${t('starts over {date}', { date: panelDate(g.next_reset) })}` : ''),
    ),
  )
}

function grantBlock(g: FwdGrant): HTMLElement {
  const [sev, label] = STATE[g.state] || ['', g.state]
  const facts = [
    `${netLabel(g.network)}`,
    t('ports {ports}', { ports: g.ports }),
    g.mbps ? t('{mbps} Mbit/s shared', { mbps: g.mbps }) : t('no speed limit'),
    t('{used} of {max} rules', { used: g.rules.length, max: g.max_rules }),
    g.expires_at ? t('until {date}', { date: panelDate(g.expires_at) }) : '',
  ].filter(Boolean)
  const box = h('div', { style: { borderTop: '1px solid var(--line)', paddingTop: '10px', marginTop: '10px' } })
  const parts: HTMLElement[] = [
    h(
      'div',
      { style: { display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' } },
      h('b', g.server),
      h(`span.chip${sev ? '.' + sev : ''}`, t(label)),
      g.online ? null : h('span.chip.warn', t('Offline')),
      h('small.muted', facts.join(' · ')),
    ),
  ]
  if (g.message) parts.push(h('p.muted', { style: { margin: '6px 0' } }, g.message))
  parts.push(meter(g))
  box.append(...parts)
  const list = h('div.mini-list')
  if (!g.rules.length) list.append(h('div.empty', t('No rules yet')))
  for (const r of g.rules) list.append(ruleRow(g, r))
  box.append(list)
  const formHost = h('div')
  if (g.can_add) {
    box.append(
      h('button.btn.sm', { type: 'button', style: { marginTop: '8px' }, onclick: () => openForm(formHost, g, null) }, icon('plus', 'sm'), t('Add a rule')),
    )
  }
  box.append(formHost)
  return box
}

function ruleRow(g: FwdGrant, r: FwdRule): HTMLElement {
  const [sev, label] = STATUS[r.status] || ['', r.status]
  const path = `/api/portal/forwards/${r.id}`
  const editHost = h('div')
  const row = h(
    'div.mini-row',
    { style: { flexWrap: 'wrap', alignItems: 'flex-start' } },
    h(
      'div',
      { style: { minWidth: '0', flex: '1 1 260px' } },
      h(
        'div',
        { style: { display: 'flex', gap: '6px', alignItems: 'center', flexWrap: 'wrap' } },
        h('b.mono', r.address || `:${r.listen_port}`),
        h('span', '→'),
        h('b.mono', r.target),
        h(`span.chip${sev ? '.' + sev : ''}`, t(label)),
        h('span.chip', netLabel(r.network)),
      ),
      h('small', [r.name, r.message].filter(Boolean).join(' · ')),
      h(
        'small',
        [
          t('Today {bytes}', { bytes: bytes(r.today) }),
          tCount(r.conns_today, '{n} connection', '{n} connections'),
          t('all time {bytes}', { bytes: bytes(r.up + r.down) }),
          r.resolved.length && r.status === 'running' ? t('leads to {list}', { list: r.resolved.join(', ') }) : '',
          t('added {ago}', { ago: ago(r.created_at) }),
        ]
          .filter(Boolean)
          .join(' · '),
      ),
      r.sources.length ? h('small', t('Only from {sources}', { sources: r.sources.join(', ') })) : null,
    ),
    h(
      'div',
      { style: { display: 'flex', gap: '6px', flexWrap: 'wrap' } },
      r.address ? h('button.btn.sm', { type: 'button', 'aria-label': t('Copy {addr}', { addr: r.address }), onclick: () => deps.copy(r.address, t('{addr} copied', { addr: r.address })) }, icon('copy', 'sm'), t('Copy')) : null,
      r.locked
        ? null
        : h(
            'button.btn.sm',
            {
              type: 'button',
              onclick: () =>
                act(() => call('PATCH', path, { enabled: !r.enabled }), r.enabled ? t('Rule turned off - its connections ended') : t('Rule turned on')),
            },
            r.enabled ? t('Turn off') : t('Turn on'),
          ),
      h('button.btn.sm', { type: 'button', onclick: () => openForm(editHost, g, r) }, t('Edit')),
      h(
        'button.btn.sm',
        {
          type: 'button',
          'aria-label': t('Remove the rule on port {port}', { port: r.listen_port }),
          onclick: () => {
            if (confirm(t('Remove the rule {src} → {dst}? Its open connections end. The data it used stays counted.', { src: r.address || ':' + r.listen_port, dst: r.target })))
              void act(() => call('DELETE', path), t('Rule removed'))
          },
        },
        icon('close', 'sm'),
        t('Remove'),
      ),
    ),
    editHost,
  )
  return row
}

// openForm adds a rule (r null) or changes one, below the button that opened it.
function openForm(host: HTMLElement, g: FwdGrant, r: FwdRule | null) {
  if (host.children.length) {
    clear(host)
    busy = false
    return
  }
  busy = true
  const nets = g.network === 'tcp+udp' ? ['tcp+udp', 'tcp', 'udp'] : [g.network]
  const name = h('input', { name: 'name', maxlength: '64', value: r?.name || '', placeholder: t('e.g. game server') }) as HTMLInputElement
  const target = h('input', { name: 'target', required: true, value: r?.target || '', placeholder: t('example.com:443 or 203.0.113.7:443'), spellcheck: 'false' }) as HTMLInputElement
  const port = h('input', { name: 'port', inputmode: 'numeric', value: r ? String(r.listen_port) : '', placeholder: t('free port in {ports}', { ports: g.ports }) }) as HTMLInputElement
  const net = h('select', { name: 'network' }, ...nets.map((n) => h('option', { value: n, selected: (r?.network || g.network) === n }, netLabel(n)))) as HTMLSelectElement
  const sources = h('input', { name: 'sources', value: (r?.sources || []).join(', '), placeholder: t('everyone (or e.g. 198.51.100.0/24, 2001:db8::1)'), spellcheck: 'false' }) as HTMLInputElement
  const err = h('p.err', { role: 'alert' })
  const form = h(
    'form',
    { style: { display: 'grid', gap: '8px', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', marginTop: '8px', width: '100%' } },
    h('label.field', t('Destination (host:port)'), target),
    h('label.field', t('Server port'), port),
    h('label.field', t('Network'), net),
    h('label.field', t('Name'), name),
    h('label.field', { style: { gridColumn: '1 / -1' } }, t('Who may connect'), sources),
    h('div', { style: { gridColumn: '1 / -1' } }, err),
    h(
      'div.row-end',
      { style: { gridColumn: '1 / -1' } },
      h('button.btn.ghost', { type: 'button', onclick: () => openForm(host, g, r) }, t('Cancel')),
      h('button.btn.primary', { type: 'submit' }, r ? t('Save') : t('Add rule')),
    ),
  ) as HTMLFormElement
  form.addEventListener('submit', async (e) => {
    e.preventDefault()
    setText(err, '')
    const body: Record<string, unknown> = {
      name: name.value,
      target: target.value.trim(),
      network: net.value,
      sources: sources.value.split(/[\s,]+/).filter(Boolean),
    }
    const p = port.value.trim()
    if (p && !/^\d+$/.test(p)) {
      setText(err, t('The server port is a number - or leave it empty for a free one'))
      return
    }
    body.listen_port = p ? Number(p) : 0
    try {
      if (r) await call('PATCH', `/api/portal/forwards/${r.id}`, body)
      else await call('POST', '/api/portal/forwards', { ...body, grant_id: g.id })
    } catch (ex) {
      setText(err, ex instanceof Error ? ex.message : t('Something went wrong - try again'))
      return
    }
    busy = false
    deps.toast(r ? t('Rule saved') : t('Rule added - the server applies it in a few seconds'))
    await loadForwards(deps)
  })
  clear(host).append(form)
  target.focus()
}
