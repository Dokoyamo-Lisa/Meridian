// auditwords turns a change-log record (the API route it went through, its method and the ids its
// path named) into a plain sentence for the Audit page: "Changed protocol #12 · Tokyo" rather than
// "PATCH /api/nodes/{id}". The record keeps ids, not names; servers are named when known.

import { intlLocale, t } from './i18n.ts'

// the things a route's path names, by the path segment that holds them
function nouns(): Record<string, string> {
  return {
    servers: t('server'),
    nodes: t('protocol'),
    users: t('user'),
    plans: t('plan'),
    certs: t('certificate'),
    tokens: t('API token'),
    forwards: t('port forward'),
    'forward-grants': t('forwarding authorization'),
    'external-nodes': t('external node'),
    'external-sources': t('external source'),
    'ping-monitors': t('ping monitor'),
    blocks: t('site block'),
    rules: t('traffic rule'),
    balancers: t('load balancer'),
    allowlist: t('allowlist'),
    entries: t('entry'),
    policy: t('port policy'),
    captures: t('traffic capture'),
    favorites: t('favorite'),
    imports: t('import'),
    lists: t('list'),
    passkeys: t('passkey'),
    shares: t('sharing'),
    plugins: t('plugin'),
    links: t('Telegram link'),
    telegram: t('Telegram link'),
    risks: t('health finding'),
    protections: t('protective step'),
    backups: t('backups'),
    settings: t('settings'),
    logo: t('logo'),
    css: t('custom style'),
    notify: t('notifications'),
    cloudflare: t('Cloudflare settings'),
    turnstile: t('sign-in check'),
    access: t('access'),
    guard: t('server guard'),
    netmon: t('network monitor'),
    setup: t('server setup'),
    ports: t('ports'),
    site: t('site rule'),
    order: t('order of traffic rules'),
    'telegram-chats': t('Telegram chats'),
    credential: t('credential'),
    registered: t('registered devices'),
    ip: t('IP addresses'),
    ips: t('IP addresses'),
    'ip-limit': t('device limit'),
    sessions: t('sign-ins'),
    totp: t('two-step sign-in'),
    password: t('password'),
    limits: t("several users' limits"),
  }
}

// what a route does when its last segment is a deed rather than a thing
function deeds(): Record<string, string> {
  return {
    'restart-all': t('Restarted everything'),
    upgrade: t('Upgraded agents'),
    regenerate: t('Made new keys'),
    'test-target': t('Tested the camouflage site'),
    check: t('Checked'),
    refresh: t('Refreshed'),
    'reset-usage': t('Reset the usage'),
    'revoke-others': t('Signed out other sessions'),
    disable: t('Turned off'),
    enable: t('Turned on'),
    run: t('Ran a backup'),
    test: t('Sent a test'),
    download: t('Downloaded a backup'),
    restore: t('Restored a backup'),
    reinstall: t('Reinstalled'),
    'rotate-token': t('Renewed the agent key'),
    scan: t('Scanned'),
    import: t('Imported'),
    stop: t('Stopped'),
    undo: t('Undid'),
    decide: t('Decided on'),
    protect: t('Took a protective step on'),
    copy: t('Copied'),
    keep: t('Kept the current state of'),
    recommended: t('Applied the recommended'),
    install: t('Installed the update'),
    login: t('Signed in'),
    logout: t('Signed out'),
    begin: t('Started'),
    finish: t('Finished'),
    remove: t('Removed'),
    actions: t('Ran an action on'),
    console: t('Opened the console of'),
    report: t('Sent a report'),
    code: t('Asked for a code'),
    key: t('Made a new key'),
    session: t('Linked Telegram'),
    pause: t('Paused'),
    resume: t('Resumed'),
    reset: t('Reset'),
    renew: t('Renewed'),
  }
}

// humanize: a slug the lists above do not know, as words ("test-target" -> "Test target")
const humanize = (s: string) => (s.charAt(0).toUpperCase() + s.slice(1)).replace(/[-_]/g, ' ')

export interface ChangeWords {
  what: string // the sentence: "Changed protocol #12"
  where: string // the server it concerns, when the path names one ("" = none)
}

// describe says what a change did. route is the API pattern ("/api/nodes/{id}"), resources what its
// wildcards were ({"node": "12"}), serverName names a server id when it is known.
export function describe(method: string, route: string, resources: Record<string, string>, serverName?: (id: number) => string | undefined): ChangeWords {
  const parts = route.replace(/^\/?api\//, '').split('/').filter(Boolean)
  if (parts[0] === 'portal' || parts[0] === 'me') parts.shift() // a user's own page, the supervisor's own account
  const N = nouns()
  const D = deeds()
  // walk the path: each thing with its id, and a deed at the end
  const things: { noun: string; id: string }[] = []
  let deed = ''
  parts.forEach((p, i) => {
    const wild = /^\{(\w+)\}$/.exec(p)
    if (wild) {
      // the change log names an {id} after the segment before it, as the panel does (servers -> server)
      const prev = parts[i - 1] || ''
      const key = wild[1] === 'id' && i > 0 ? (prev === 'users' ? 'user' : prev.replace(/s$/, '').replace(/e$/, '')) : wild[1]
      const v = resources[key] || resources[prev.replace(/s$/, '')] || ''
      if (wild[1] === 'action') deed = D[v] || humanize(v)
      else if (things.length) things[things.length - 1].id = v
      return
    }
    const last = i === parts.length - 1
    if (last && D[p] && !N[p]) deed = D[p]
    else things.push({ noun: N[p] || humanize(p), id: '' })
  })
  let where = ''
  let server: { noun: string; id: string } | undefined
  if (parts[0] === 'servers' && things[0]?.id) {
    const id = Number(things[0].id)
    where = serverName?.(id) || t('server #{id}', { id })
    server = things.shift() // the server is said once, as where
  }
  const name = (x: { noun: string; id: string }) => (x.id ? `${x.noun} ${/^\d+$/.test(x.id) ? '#' + x.id : '“' + x.id + '”'}` : x.noun)
  const top = things[things.length - 1]
  // a deed names the thing it was done to only when the path names one (not a whole collection)
  if (deed) return { what: top?.id ? `${deed} · ${name(top)}` : deed, where }
  const thing = top ? name(top) : server ? name(server) : ''
  const m = method.toUpperCase()
  if (m === 'DELETE') return { what: t('Removed {thing}', { thing }), where }
  if (m === 'POST' && !top?.id) return { what: t('Added {thing}', { thing }), where }
  return { what: t('Changed {thing}', { thing }), where }
}

// outcome sums up what the servers did with a change: one word and its color
export function outcome(status: number, servers: { outcome: string; server: string }[]): { label: string; tone: string } {
  if (status >= 400) return { label: t('Refused'), tone: 'crit' }
  if (!servers.length) return { label: t('Done'), tone: 'good' }
  const has = (k: string) => servers.filter((s) => s.outcome === k).map((s) => s.server)
  if (has('partial').length) return { label: t('Errors on {servers}', { servers: has('partial').join(', ') }), tone: 'crit' }
  if (has('pending').length) return { label: t('Waits for a restart on {servers}', { servers: has('pending').join(', ') }), tone: 'warn' }
  if (has('sent').length) return { label: t('Being applied'), tone: 'accent' }
  if (has('unknown').length) return { label: t('Not confirmed by {servers}', { servers: has('unknown').join(', ') }), tone: 'warn' }
  return { label: servers.length > 1 ? t('Applied on {n} servers', { n: servers.length }) : t('Applied'), tone: 'good' }
}

// dayLabel is the heading a change is listed under: Today, Yesterday or its date
export function dayLabel(ts: number, now = Date.now()): string {
  const d = new Date(ts * 1000)
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const days = Math.round((start(new Date(now)) - start(d)) / 86400000)
  if (days === 0) return t('Today')
  if (days === 1) return t('Yesterday')
  return d.toLocaleDateString(intlLocale(), { weekday: 'short', month: 'short', day: 'numeric', year: d.getFullYear() === new Date(now).getFullYear() ? undefined : 'numeric' })
}
