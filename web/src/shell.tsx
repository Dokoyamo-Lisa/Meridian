// The panel's frame, as it has always looked: the name, the pages in one line, and the tools (find,
// look, language, account). The pages sit in the order a supervisor works through them - the
// overview; the servers and what runs on them; the people; watching and looking back; keeping it safe
// and the panel itself - with a hairline between those groups.

import type { ComponentChildren } from 'preact'
import { useEffect } from 'preact/hooks'
import { langs, setLang, t } from './i18n.ts'
import { FaceSwitch } from './faceswitch'
import { Icon, Logo } from './icons'
import { PluginMenuItems, usePluginNav } from './plugins'
import { navigate, useLocation } from './router'
import { setTone, signOut, tones, useLang, useSession, useTone } from './session'
import { Menu } from './ui'
import { openQuickSearch } from './pages/QuickSearch'

// prefetchers: the code of the page a link opens, fetched when the link is pointed at (main.tsx)
let prefetchFor: (href: string) => void = () => {}
export function setPrefetch(f: (href: string) => void) {
  prefetchFor = f
}

interface Link {
  href: string
  label: string
  icon?: string // shown by the look whose pages stand in a dock (silent.css)
}

/** The pages, in groups. Plugins' pages join the last group, before Settings. */
function navGroups(plugins: Link[]): Link[][] {
  return [
    [{ href: '/overview', icon: 'overview', label: t('Overview') }],
    [
      { href: '/servers', icon: 'server', label: t('Servers') },
      { href: '/protocols', icon: 'zap', label: t('Protocols') },
    ],
    [{ href: '/users', icon: 'users', label: t('Users') }],
    [
      { href: '/monitor', icon: 'activity', label: t('Monitor') },
      { href: '/audit', icon: 'book', label: t('Audit') },
    ],
    [{ href: '/security', icon: 'shield', label: t('Security') }, ...plugins, { href: '/settings', icon: 'settings', label: t('Settings') }],
  ]
}

// The front page and /status belong to the status page when it is on; signed in, they lead here.
export const isHome = (p: string) => p === '/' || p === '/status'

function ToneMenu() {
  const tone = useTone()
  useLang()
  return (
    <Menu label={t('Look')} icon="palette">
      <div class="who">{t('Look')}</div>
      {tones.map((toneItem) => (
        <button role="menuitemradio" aria-checked={tone === toneItem.id} onClick={() => setTone(toneItem.id)}>
          <span class="sw" style={{ '--sw-a': toneItem.a, '--sw-b': toneItem.b } as any} />
          {t(toneItem.name)}
          {tone === toneItem.id && <Icon name="check" size="sm" class="push" />}
        </button>
      ))}
    </Menu>
  )
}

function LangMenu() {
  const lang = useLang()
  return (
    <Menu label={t('Language')} icon="globe">
      <div class="who">{t('Language')}</div>
      {langs.map((l) => (
        <button role="menuitemradio" aria-checked={lang === l.id} onClick={() => void setLang(l.id)}>
          {l.name}
          {lang === l.id && <Icon name="check" size="sm" class="push" />}
        </button>
      ))}
    </Menu>
  )
}

function AccountMenu() {
  const s = useSession()
  useLang()
  const a = s.account!
  return (
    <Menu label={t('Account')} icon="users">
      <div class="who">
        {t('Signed in as')} <b>{a.display_name || a.username}</b>
        <br />
        {t('Supervisor')}
      </div>
      <div class="sep" />
      <button onClick={() => navigate('/security?tab=signin')}>
        <Icon name="shield" size="sm" />
        {t('Passkeys & password')}
      </button>
      <button onClick={() => navigate('/settings?tab=api')}>
        <Icon name="key" size="sm" />
        {t('API & MCP')}
      </button>
      <PluginMenuItems />
      <div class="sep" />
      <button onClick={() => void signOut()}>
        <Icon name="logout" size="sm" />
        {t('Sign out')}
      </button>
    </Menu>
  )
}

export function Frame(props: { children: ComponentChildren; footer: ComponentChildren }) {
  const s = useSession()
  const lang = useLang()
  const loc = useLocation()
  const plugins = usePluginNav()
  const title = s.meta?.site_title || 'Rosélune'
  const groups = navGroups(plugins)
  const links = groups.flat()
  const current = (href: string) => loc.path === href || loc.path.startsWith(href + '/') || (href === '/overview' && isHome(loc.path))

  useEffect(() => {
    const section = links.find((n) => n.href !== '/overview' && loc.path.startsWith(n.href))
    document.title = (section ? section.label + ' · ' : '') + title
  }, [loc.path, title, links.length, lang])

  return (
    <>
      <header class="top">
        <a class="brand" href="/overview" aria-label={title}>
          <Logo />
          <span>{title}</span>
        </a>
        <nav class="nav" aria-label={t('Main')}>
          {groups.map((g, i) => (
            <>
              {i > 0 && <span class="nav-gap" aria-hidden="true" />}
              {g.map((n) => (
                <a href={n.href} aria-current={current(n.href) ? 'page' : undefined} onMouseEnter={() => prefetchFor(n.href)} onFocus={() => prefetchFor(n.href)}>
                  <Icon name={n.icon || 'external'} />
                  <span>{n.label}</span>
                </a>
              ))}
            </>
          ))}
        </nav>
        <div class="tools">
          <button type="button" class="icon-btn" aria-label={t('Find (Ctrl K)')} title={t('Find a server, user, protocol or page (Ctrl K or ⌘K)')} onClick={openQuickSearch}>
            <Icon name="search" />
          </button>
          <FaceSwitch />
          <ToneMenu />
          <LangMenu />
          <AccountMenu />
        </div>
      </header>
      <main id="main">{props.children}</main>
      {props.footer}
    </>
  )
}
