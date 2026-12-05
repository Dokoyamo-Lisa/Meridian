import { render } from 'preact'
import { useEffect } from 'preact/hooks'
import './app.css'
import './themes.css'
import './postmodern.css'
import './time.css'
import './minecraft.css'
import './stranding.css'
import './drawbridge.css'
import './explorer.css'
import './mark.css'
import './cjk.css'
import { setUnauthorizedHandler } from './api'
import { langs, loadLang, setLang, t } from './i18n.ts'
import { startMcWorld } from './mcworld'
import { startStrandingWorld } from './strandingworld'
import { startTimeDial } from './timedial'
import { Icon, Logo } from './icons'
import { PluginEvents, PluginMenuItems, PluginPage, isPluginPath, loadPluginScripts, usePluginNav } from './plugins'
import { match, navigate, onLinkClick, useLocation } from './router'
import { loadSession, setTone, signOut, signedOut, tones, useLang, useSession, useTone } from './session'
import { DialogHost, Empty, Loading, Menu, Toasts } from './ui'
import { Access } from './pages/Access'
import { ConsoleDock } from './pages/Console'
import { Login } from './pages/Login'
import { Monitor } from './pages/Monitor'
import { Audit } from './pages/Audit'
import { Overview } from './pages/Overview'
import { QuickSearch, openQuickSearch } from './pages/QuickSearch'
import { Protocols } from './pages/Protocols'
import { Routing } from './pages/Routing'
import { ServerPage } from './pages/Server'
import { Servers } from './pages/Servers'
import { Settings } from './pages/Settings'
import { UserPage } from './pages/User'
import { Users } from './pages/Users'

setUnauthorizedHandler(() => signedOut())
startTimeDial()
startMcWorld()
startStrandingWorld()

function navItems(): { href: string; label: string }[] {
  return [
    { href: '/overview', label: t('Overview') },
    { href: '/servers', label: t('Servers') },
    { href: '/protocols', label: t('Protocols') },
    { href: '/routing', label: t('Routing') },
    { href: '/users', label: t('Users') },
    { href: '/monitor', label: t('Monitor') },
    { href: '/audit', label: t('Audit') },
    { href: '/access', label: t('Access') },
    { href: '/settings', label: t('Settings') },
  ]
}

// The front page and /status belong to the status page when it is on; signed in, they lead here.
const home = (p: string) => p === '/' || p === '/status'

function Routes() {
  const loc = useLocation()
  const p = loc.path
  let m: Record<string, string> | null
  useEffect(() => {
    if (home(p)) navigate('/overview' + location.search, { replace: true })
  }, [p])
  if (p === '/overview' || home(p)) return <Overview />
  if (p === '/servers') return <Servers />
  if ((m = match('/servers/:id', p))) return <ServerPage key={m.id} id={Number(m.id)} />
  if (p === '/protocols') return <Protocols />
  if (p === '/routing') return <Routing />
  if (p === '/users') return <Users />
  if ((m = match('/users/:id', p))) return <UserPage key={m.id} id={Number(m.id)} />
  if (p === '/monitor') return <Monitor />
  if (p === '/audit') return <Audit />
  if (p === '/access') return <Access />
  if (p === '/settings') return <Settings />
  if (isPluginPath(p)) return <PluginPage path={p} />
  return (
    <Empty title={t('Page not found')} action={<a class="btn" href="/overview">{t('Go to the overview')}</a>}>
      {t('There is nothing at this address.')}
    </Empty>
  )
}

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

function Shell() {
  const s = useSession()
  const lang = useLang()
  const loc = useLocation()
  const a = s.account!
  const title = s.meta?.site_title || 'Rosélune'
  const nav = navItems()
  const links = [...nav.slice(0, -1), ...usePluginNav(), ...nav.slice(-1)] // plugins' pages go before Settings
  useEffect(() => void loadPluginScripts(), [])
  useEffect(() => {
    const section = links.find((n) => n.href !== '/overview' && loc.path.startsWith(n.href))
    document.title = (section ? section.label + ' · ' : '') + title
  }, [loc.path, title, links.length, lang])
  const current = (href: string) => loc.path === href || loc.path.startsWith(href + '/') || (href === '/overview' && home(loc.path))
  return (
    <div onClick={onLinkClick as any}>
      <header class="top">
        <a class="brand" href="/overview" aria-label={title}>
          <Logo />
          <span>{title}</span>
        </a>
        <nav class="nav" aria-label={t('Main')}>
          {links.map((n) => (
            <a href={n.href} aria-current={current(n.href) ? 'page' : undefined}>
              {n.label}
            </a>
          ))}
        </nav>
        <div class="tools">
          <button type="button" class="icon-btn" aria-label={t('Find (Ctrl K)')} title={t('Find a server, user, protocol or page (Ctrl K or ⌘K)')} onClick={openQuickSearch}>
            <Icon name="search" />
          </button>
          <ToneMenu />
          <LangMenu />
          <Menu label={t('Account')} icon="users">
            <div class="who">
              {t('Signed in as')} <b>{a.display_name || a.username}</b>
              <br />
              {t('Supervisor')}
            </div>
            <div class="sep" />
            <button onClick={() => navigate('/settings?tab=security')}>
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
        </div>
      </header>
      <main id="main">
        <Routes />
      </main>
      <PluginEvents />
      <QuickSearch />
      <footer class="app-foot">
        <span>
          <a href="https://github.com/Dokoyamo-Lisa/Meridian" target="_blank" rel="noopener noreferrer">
            Rosélune
          </a>{' '}
          {s.meta?.version || ''} · AGPL-3.0
        </span>
        <span>
          {t('IP locations:')}{' '}
          <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
            {t('IP Geolocation by DB-IP')}
          </a>{' '}
          (CC BY 4.0)
        </span>
      </footer>
    </div>
  )
}

function App() {
  const s = useSession()
  useLang()
  useEffect(() => {
    void loadSession()
  }, [])
  // the first-paint loader in index.html keeps turning until we know who is signed in
  useEffect(() => {
    if (s.ready) document.getElementById('boot')?.remove()
  }, [s.ready])
  if (!s.ready) return document.getElementById('boot') ? null : <Loading />
  return (
    <>
      {s.account ? <Shell /> : <Login />}
      {s.account && <ConsoleDock />}
      <DialogHost />
      <Toasts />
    </>
  )
}

void loadLang().then(() => render(<App />, document.getElementById('app')!))
