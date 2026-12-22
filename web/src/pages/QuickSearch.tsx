// Quick search: Ctrl+K or ⌘K (or /) - and the magnifier at the top on a phone - finds a server, a
// user, a protocol or a page of the panel and opens it.
import { useEffect, useMemo, useRef, useState } from 'preact/hooks'
import { SERVERS_BRIEF, ServerBrief, User, flag } from '../api'
import { cachedGet } from '../cache'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { navigate } from '../router'
import { useLang } from '../session'
import { Modal } from '../ui'

interface Hit {
  kind: 'Server' | 'User' | 'Protocol' | 'Page'
  label: string
  sub?: string
  href: string
  words: string // what it is found by, in lower case
}

const page = (label: string, href: string, also = ''): Hit => {
  const localized = t(label)
  const extra = also ? ` ${also} ${t(also)}` : ''
  return { kind: 'Page', label: localized, href, words: (localized + ' ' + label + extra).toLowerCase() }
}

function getPages(): Hit[] {
  return [
    page('Overview', '/overview', 'dashboard home'),
    page('Servers', '/servers'),
    page('Add a server', '/servers?add=1', 'new install'),
    page('Protocols', '/protocols', 'inbounds nodes'),
    page('Add a protocol', '/protocols?add=1', 'new inbound vless reality hysteria'),
    page('Protocols · Server lines', '/protocols?tab=lines', 'drawbridge backup routes chains proxy pass exit'),
    page('Protocols · Routing', '/protocols?tab=routing', 'traffic rules balancers'),
    page('Users', '/users', 'subscriptions'),
    page('Add a user', '/users?add=1', 'new subscription'),
    page('Monitor · Online now', '/monitor', 'connected live speed bandwidth'),
    page('Monitor · Ping', '/monitor?tab=ping', 'latency'),
    page('Monitor · Network', '/monitor?tab=network', 'traffic packets bandwidth sniffer capture'),
    page('Monitor · Connections', '/monitor?tab=network&view=conns', 'flows sockets hosts programs'),
    page('Monitor · Network history', '/monitor?tab=network&view=history', 'domains networks asn countries'),
    page('Monitor · Network alerts', '/monitor?tab=alerts', 'rules blocklists favorites'),
    page('Monitor · Recordings', '/monitor?tab=recordings', 'pcap capture wireshark import'),
    page("Audit · Users' limits", '/audit', 'devices speed quota data expiry blocked sites access bulk several batch'),
    page("Audit · Servers' settings", '/audit?tab=servers', 'traffic allowance renewal price country status page bulk several batch'),
    page('Audit · Blocked addresses', '/audit?tab=blocked', 'ban ip'),
    page('Audit · Visited sites', '/audit?tab=sites', 'often visited websites destinations domains visits top'),
    page('Audit · Addresses', '/audit?tab=addresses', 'ip history'),
    page('Audit · Events', '/audit?tab=events', 'timeline log'),
    page('Audit · Health', '/audit?tab=health', 'risks security miners'),
    page('Audit · Changes', '/audit?tab=changes', 'change log who history'),
    page('Security', '/security', 'protection fail2ban ssh guard miners'),
    page('Security · Your sign-in', '/security?tab=signin', 'passkeys password two-factor sessions turnstile maintenance'),
    page('Security · IP allowlist', '/security?tab=allowlist', 'addresses ssh'),
    page('Security · Countries', '/security?tab=countries', 'access country rules geo block'),
    page('Security · Block page', '/security?tab=blockpage', 'blocked sites'),
    page('Settings', '/settings', 'panel cores versions'),
    page('Settings · Certificates', '/settings?tab=certs', 'tls lets encrypt'),
    page('Settings · Notifications', '/settings?tab=notify', 'telegram email alerts'),
    page('Settings · Dynamic DNS', '/settings?tab=dns', 'cloudflare'),
    page('Settings · Backups', '/settings?tab=backups', 'restore'),
    page('Settings · Updates', '/settings?tab=updates', 'upgrade version'),
    page('Settings · API & MCP', '/settings?tab=api', 'tokens assistant'),
    page('Settings · Plugins', '/settings?tab=plugins'),
  ]
}

// openers are the quick search windows mounted (one: the shell's)
let opener: (() => void) | null = null

// openQuickSearch opens the quick search (the magnifier at the top).
export function openQuickSearch() {
  opener?.()
}

export function QuickSearch() {
  const [open, setOpen] = useState(false)
  useEffect(() => {
    opener = () => setOpen(true)
    const key = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      const typing = !!target && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setOpen((o) => !o)
      } else if (e.key === '/' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('.modal')) {
        e.preventDefault()
        setOpen(true)
      }
    }
    document.addEventListener('keydown', key)
    return () => {
      document.removeEventListener('keydown', key)
      opener = null
    }
  }, [])
  return open ? <SearchWindow onClose={() => setOpen(false)} /> : null
}

function SearchWindow(props: { onClose: () => void }) {
  const lang = useLang()
  const [q, setQ] = useState('')
  const [at, setAt] = useState(0)
  const [servers, setServers] = useState<ServerBrief[]>([])
  const [users, setUsers] = useState<User[]>([])
  const list = useRef<HTMLDivElement>(null)
  useEffect(() => {
    // what the panel's lists fetched lately is good enough to find something by name
    void cachedGet<ServerBrief[]>(SERVERS_BRIEF, 60_000).then(setServers, () => {})
    void cachedGet<User[]>('/api/users', 60_000).then(setUsers, () => {})
  }, [])

  const pages = useMemo(() => getPages(), [lang])

  const all = useMemo<Hit[]>(() => {
    const out: Hit[] = []
    for (const s of servers) {
      out.push({
        kind: 'Server',
        label: s.name,
        sub: [s.country ? flag(s.country) + ' ' + [s.city, s.country].filter(Boolean).join(', ') : '', s.address || s.ipv4 || s.ipv6].filter(Boolean).join(' · '),
        href: `/servers/${s.id}`,
        words: [s.name, s.address, s.ipv4, s.ipv6, s.hostname, s.city, s.country, s.note].join(' ').toLowerCase(),
      })
      for (const n of s.nodes) {
        out.push({
          kind: 'Protocol',
          label: `${s.name} · ${n.name || n.label}`,
          sub: n.enabled ? t('port {port}', { port: n.port }) : t('port {port} · turned off', { port: n.port }),
          href: `/protocols?edit=${n.id}&server=${s.id}`,
          words: [s.name, n.name, n.label, n.kind, String(n.port)].join(' ').toLowerCase(),
        })
      }
    }
    for (const u of users) {
      out.push({
        kind: 'User',
        label: u.name,
        sub: [u.username, u.note].filter(Boolean).join(' · '),
        href: `/users/${u.id}`,
        words: [u.name, u.username, u.note].join(' ').toLowerCase(),
      })
    }
    return out.concat(pages)
  }, [servers, users, pages, lang])

  const hits = useMemo(() => {
    const terms = q.trim().toLowerCase().split(/\s+/).filter(Boolean)
    if (!terms.length) return pages.slice(0, 8)
    const score = (h: Hit) => {
      if (!terms.every((term) => h.words.includes(term))) return -1
      const l = h.label.toLowerCase()
      return (l.startsWith(terms[0]) ? 4 : 0) + (l.includes(terms[0]) ? 2 : 0) + (h.kind === 'Page' ? 0 : 1)
    }
    return all
      .map((h) => ({ h, s: score(h) }))
      .filter((x) => x.s >= 0)
      .sort((a, b) => b.s - a.s)
      .slice(0, 30)
      .map((x) => x.h)
  }, [q, all, pages])

  useEffect(() => setAt(0), [q])
  useEffect(() => {
    list.current?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [at])

  const go = (h?: Hit) => {
    if (!h) return
    props.onClose()
    navigate(h.href)
  }
  const keys = (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setAt((i) => Math.min(hits.length - 1, i + 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setAt((i) => Math.max(0, i - 1))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      go(hits[at])
    }
  }

  return (
    <Modal title={t('Find')} onClose={props.onClose} class="quick-search">
      <div class="search qs-input">
        <Icon name="search" size="sm" />
        <input
          class="input"
          type="search"
          value={q}
          placeholder={t('A server, user, protocol or page')}
          onInput={(e) => setQ(e.currentTarget.value)}
          onKeyDown={keys}
          aria-label={t('Find a server, user, protocol or page')}
          aria-controls="qs-list"
          autoComplete="off"
          spellcheck={false}
        />
      </div>
      <div class="qs-list" id="qs-list" role="listbox" ref={list}>
        {hits.length === 0 && <p class="muted" style="margin:12px 2px">{t('Nothing matches.')}</p>}
        {hits.map((h, i) => (
          <button type="button" role="option" aria-selected={i === at} class="qs-hit" onMouseMove={() => setAt(i)} onClick={() => go(h)}>
            <span class="badge">{t(h.kind)}</span>
            <span class="grow">
              <span class="qs-label">{h.label}</span>
              {h.sub && <span class="qs-sub">{h.sub}</span>}
            </span>
          </button>
        ))}
      </div>
      <p class="faint qs-keys">{t('↑ ↓ to move · Enter to open · Esc to close · Ctrl K or ⌘K anywhere')}</p>
    </Modal>
  )
}
