// The user's port forwarding (GET/POST/PATCH/DELETE /api/portal/forwards): the servers their
// administrator lets them forward on, what is left of each, and their rules - with where devices
// connect, how each rule runs and its traffic. Plain DOM; all text through textContent.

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
    throw new Error(msg || (r.status >= 500 ? 'The server had a problem - try again in a moment' : 'Something went wrong - try again'))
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

const netLabel = (n: string) => (n === 'tcp+udp' ? 'TCP and UDP' : n.toUpperCase())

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
  setText($('#meFwdMeta'), `${rules} ${rules === 1 ? 'rule' : 'rules'} on ${v.grants.length} ${v.grants.length === 1 ? 'server' : 'servers'}`)
  const host = clear($('#meFwd'))
  host.append(
    h(
      'p.muted',
      { style: { marginTop: '0' } },
      'Forward a port of a server to a host and port of your choice: devices connect to the server, and the server passes everything on. Your data and speed here are separate from your link.',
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
    deps.toast(e instanceof Error ? e.message : 'Something went wrong - try again')
  } finally {
    busy = false
    await loadForwards(deps)
  }
}

function meter(g: FwdGrant): HTMLElement {
  if (g.quota <= 0) return h('small.muted', `${bytes(g.used)} used this cycle · no data limit`)
  const pct = Math.min(100, (g.used / g.quota) * 100)
  const sev = pct >= 100 ? 'crit' : pct >= 80 ? 'warn' : ''
  return h(
    'div',
    { style: { margin: '6px 0' } },
    h(
      'div',
      { role: 'progressbar', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(Math.round(pct)), 'aria-label': `Forwarding data used on ${g.server}`, style: { height: '6px', borderRadius: '3px', background: 'var(--hover)', overflow: 'hidden' } },
      h('div', { style: { width: `${pct}%`, height: '100%', background: sev ? `var(--${sev})` : 'var(--accent)' } }),
    ),
    h('small.muted', `${bytes(g.used)} of ${bytes(g.quota)} used · ${bytes(g.left)} left${g.next_reset ? ` · starts over ${panelDate(g.next_reset)}` : ''}`),
  )
}

function grantBlock(g: FwdGrant): HTMLElement {
  const [sev, label] = STATE[g.state] || ['', g.state]
  const facts = [
    `${netLabel(g.network)}`,
    `ports ${g.ports}`,
    g.mbps ? `${g.mbps} Mbit/s shared` : 'no speed limit',
    `${g.rules.length} of ${g.max_rules} rules`,
    g.expires_at ? `until ${panelDate(g.expires_at)}` : '',
  ].filter(Boolean)
  const box = h('div', { style: { borderTop: '1px solid var(--line)', paddingTop: '10px', marginTop: '10px' } })
  const parts: HTMLElement[] = [
    h(
      'div',
      { style: { display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' } },
      h('b', g.server),
      h(`span.chip${sev ? '.' + sev : ''}`, label),
      g.online ? null : h('span.chip.warn', 'Offline'),
      h('small.muted', facts.join(' · ')),
    ),
  ]
  if (g.message) parts.push(h('p.muted', { style: { margin: '6px 0' } }, g.message))
  parts.push(meter(g))
  box.append(...parts)
  const list = h('div.mini-list')
  if (!g.rules.length) list.append(h('div.empty', 'No rules yet'))
  for (const r of g.rules) list.append(ruleRow(g, r))
  box.append(list)
  const formHost = h('div')
  if (g.can_add) {
    box.append(
      h('button.btn.sm', { type: 'button', style: { marginTop: '8px' }, onclick: () => openForm(formHost, g, null) }, icon('plus', 'sm'), 'Add a rule'),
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
        h(`span.chip${sev ? '.' + sev : ''}`, label),
        h('span.chip', netLabel(r.network)),
      ),
      h('small', [r.name, r.message].filter(Boolean).join(' · ')),
      h(
        'small',
        `Today ${bytes(r.today)} · ${r.conns_today} ${r.conns_today === 1 ? 'connection' : 'connections'} · all time ${bytes(r.up + r.down)}` +
          (r.resolved.length && r.status === 'running' ? ` · leads to ${r.resolved.join(', ')}` : '') +
          ` · added ${ago(r.created_at)}`,
      ),
      r.sources.length ? h('small', `Only from ${r.sources.join(', ')}`) : null,
    ),
    h(
      'div',
      { style: { display: 'flex', gap: '6px', flexWrap: 'wrap' } },
      r.address ? h('button.btn.sm', { type: 'button', 'aria-label': `Copy ${r.address}`, onclick: () => deps.copy(r.address, `${r.address} copied`) }, icon('copy', 'sm'), 'Copy') : null,
      r.locked
        ? null
        : h(
            'button.btn.sm',
            {
              type: 'button',
              onclick: () =>
                act(() => call('PATCH', path, { enabled: !r.enabled }), r.enabled ? 'Rule turned off - its connections ended' : 'Rule turned on'),
            },
            r.enabled ? 'Turn off' : 'Turn on',
          ),
      h('button.btn.sm', { type: 'button', onclick: () => openForm(editHost, g, r) }, 'Edit'),
      h(
        'button.btn.sm',
        {
          type: 'button',
          'aria-label': `Remove the rule on port ${r.listen_port}`,
          onclick: () => {
            if (confirm(`Remove the rule ${r.address || ':' + r.listen_port} → ${r.target}? Its open connections end. The data it used stays counted.`))
              void act(() => call('DELETE', path), 'Rule removed')
          },
        },
        icon('close', 'sm'),
        'Remove',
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
  const name = h('input', { name: 'name', maxlength: '64', value: r?.name || '', placeholder: 'e.g. game server' }) as HTMLInputElement
  const target = h('input', { name: 'target', required: true, value: r?.target || '', placeholder: 'example.com:443 or 203.0.113.7:443', spellcheck: 'false' }) as HTMLInputElement
  const port = h('input', { name: 'port', inputmode: 'numeric', value: r ? String(r.listen_port) : '', placeholder: `free port in ${g.ports}` }) as HTMLInputElement
  const net = h('select', { name: 'network' }, ...nets.map((n) => h('option', { value: n, selected: (r?.network || g.network) === n }, netLabel(n)))) as HTMLSelectElement
  const sources = h('input', { name: 'sources', value: (r?.sources || []).join(', '), placeholder: 'everyone (or e.g. 198.51.100.0/24, 2001:db8::1)', spellcheck: 'false' }) as HTMLInputElement
  const err = h('p.err', { role: 'alert' })
  const form = h(
    'form',
    { style: { display: 'grid', gap: '8px', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', marginTop: '8px', width: '100%' } },
    h('label.field', 'Destination (host:port)', target),
    h('label.field', 'Server port', port),
    h('label.field', 'Network', net),
    h('label.field', 'Name', name),
    h('label.field', { style: { gridColumn: '1 / -1' } }, 'Who may connect', sources),
    h('div', { style: { gridColumn: '1 / -1' } }, err),
    h(
      'div.row-end',
      { style: { gridColumn: '1 / -1' } },
      h('button.btn.ghost', { type: 'button', onclick: () => openForm(host, g, r) }, 'Cancel'),
      h('button.btn.primary', { type: 'submit' }, r ? 'Save' : 'Add rule'),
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
      setText(err, 'The server port is a number - or leave it empty for a free one')
      return
    }
    body.listen_port = p ? Number(p) : 0
    try {
      if (r) await call('PATCH', `/api/portal/forwards/${r.id}`, body)
      else await call('POST', '/api/portal/forwards', { ...body, grant_id: g.id })
    } catch (ex) {
      setText(err, ex instanceof Error ? ex.message : 'Something went wrong - try again')
      return
    }
    busy = false
    deps.toast(r ? 'Rule saved' : 'Rule added - the server applies it in a few seconds')
    await loadForwards(deps)
  })
  clear(host).append(form)
  target.focus()
}
