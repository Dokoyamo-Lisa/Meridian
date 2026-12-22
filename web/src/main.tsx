import { render } from 'preact'
import { useEffect, useState } from 'preact/hooks'
import './app.css'
import './themes.css'
import './postmodern.css'
import './time.css'
import './minecraft.css'
import './stranding.css'
import './farewell.css'
import './silent.css'
import './explorer.css'
import './mark.css'
import './cjk.css'
import { setUnauthorizedHandler } from './api'
import { forgetAll } from './cache'
import { loadLang, t } from './i18n.ts'
import { LazyPage, lazyPage, whenIdle } from './lazy'
import { startMcWorld } from './mcworld'
import { startStrandingWorld } from './strandingworld'
import { startTimeDial } from './timedial'
import { bootMark, leaveBoot } from './bootscreen'
import { PluginEvents, PluginPage, isPluginPath, loadPluginScripts } from './plugins'
import { match, navigate, onLinkClick, useLocation } from './router'
import { loadSession, signedOut, useLang, useSession } from './session'
import { Frame, isHome, setPrefetch } from './shell'
import { DialogHost, Empty, Loading, Toasts } from './ui'
import { useConsoles } from './pages/consoleStore'
import { Login } from './pages/Login'
import { QuickSearch } from './pages/QuickSearch'

setUnauthorizedHandler(() => {
  forgetAll()
  signedOut()
})
startTimeDial()
startMcWorld()
startStrandingWorld()
bootMark()

// Every page is its own download (lazy.tsx): the first visit fetches the frame and the page it opens.
const Overview = lazyPage(() => import('./pages/Overview'), 'Overview')
const Servers = lazyPage(() => import('./pages/Servers'), 'Servers')
const ServerPage = lazyPage<{ id: number }>(() => import('./pages/Server'), 'ServerPage')
const Protocols = lazyPage(() => import('./pages/Protocols'), 'Protocols')
const Users = lazyPage(() => import('./pages/Users'), 'Users')
const UserPage = lazyPage<{ id: number }>(() => import('./pages/User'), 'UserPage')
const Monitor = lazyPage(() => import('./pages/Monitor'), 'Monitor')
const Audit = lazyPage(() => import('./pages/Audit'), 'Audit')
const Security = lazyPage(() => import('./pages/Security'), 'Security')
const Settings = lazyPage(() => import('./pages/Settings'), 'Settings')
const ConsoleDock = lazyPage(() => import('./pages/Console'), 'ConsoleDock')

// the code each address needs, to fetch ahead of a click
const byPath: [string, LazyPage<any>][] = [
  ['/overview', Overview],
  ['/servers/', ServerPage],
  ['/servers', Servers],
  ['/protocols', Protocols],
  ['/users/', UserPage],
  ['/users', Users],
  ['/monitor', Monitor],
  ['/audit', Audit],
  ['/security', Security],
  ['/settings', Settings],
]
setPrefetch((href) => {
  const path = href.split('?')[0]
  const hit = byPath.find(([p]) => (p.endsWith('/') ? path.startsWith(p) : path === p))
  void hit?.[1].prefetch().catch(() => {})
})

// Page: the page for the address, eased in when the address changes (not when only its query does,
// as tabs and filters do)
function Page() {
  const loc = useLocation()
  return (
    <div class="page-in" key={loc.path}>
      <Routes />
    </div>
  )
}

function Routes() {
  const loc = useLocation()
  const p = loc.path
  let m: Record<string, string> | null
  useEffect(() => {
    if (isHome(p)) navigate('/overview' + location.search, { replace: true })
    if (p === '/routing') navigate('/protocols?tab=routing', { replace: true })
    if (p === '/access') navigate('/security?tab=countries', { replace: true }) // where it was until 1.7.4
  }, [p])
  if (p === '/overview' || isHome(p)) return <Overview />
  if (p === '/access' || p === '/routing') return null
  if (p === '/servers') return <Servers />
  if ((m = match('/servers/:id', p))) return <ServerPage key={m.id} id={Number(m.id)} />
  if (p === '/protocols') return <Protocols />
  if (p === '/users') return <Users />
  if ((m = match('/users/:id', p))) return <UserPage key={m.id} id={Number(m.id)} />
  if (p === '/monitor') return <Monitor />
  if (p === '/audit') return <Audit />
  if (p === '/security') return <Security />
  if (p === '/settings') return <Settings />
  if (isPluginPath(p)) return <PluginPage path={p} />
  return (
    <Empty title={t('Page not found')} action={<a class="btn" href="/overview">{t('Go to the overview')}</a>}>
      {t('There is nothing at this address.')}
    </Empty>
  )
}

// Consoles: the window (and its terminal, most of the panel's weight) downloads with the first one.
function Consoles() {
  const tabs = useConsoles()
  const [wanted, setWanted] = useState(false)
  useEffect(() => {
    if (tabs.length) setWanted(true)
  }, [tabs.length])
  return wanted ? <ConsoleDock /> : null
}

function Shell() {
  const s = useSession()
  useLang()
  useEffect(() => void loadPluginScripts(), [])
  // once the first page is on the screen, the pages people open most come down while nothing happens
  useEffect(() => {
    whenIdle(() => {
      for (const page of [Servers, Users, ServerPage, UserPage, Protocols, Audit, Monitor, Security]) void page.prefetch().catch(() => {})
    }, 4000)
  }, [])
  return (
    <div onClick={onLinkClick as any}>
      <Frame
        footer={
          <footer class="app-foot">
            <span>
              <a href="https://github.com/Dokoyamo-Lisa/Meridian" target="_blank" rel="noopener noreferrer">
                Rosélune
              </a>{' '}
              {s.meta?.version || ''} ·{' '}
              <a href="https://github.com/Dokoyamo-Lisa/Meridian/blob/main/COMMERCIAL.md" target="_blank" rel="noopener noreferrer">
                {t('Commercial use needs permission')}
              </a>
            </span>
            <span>
              {t('IP locations:')}{' '}
              <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
                {t('IP Geolocation by DB-IP')}
              </a>{' '}
              (CC BY 4.0)
              {s.meta?.ip2location && (
                <>
                  {' · '}
                  <a href="https://www.ip2location.com" target="_blank" rel="noopener noreferrer">
                    {t('Rosélune uses the IP2Location LITE database for IP geolocation')}
                  </a>{' '}
                  (CC BY-SA 4.0)
                </>
              )}
            </span>
          </footer>
        }
      >
        <Page />
      </Frame>
      <PluginEvents />
      <QuickSearch />
    </div>
  )
}

function App() {
  const s = useSession()
  useLang()
  // the first-paint loader in index.html keeps turning until we know who is signed in
  useEffect(() => {
    if (s.ready) leaveBoot(0)
  }, [s.ready])
  if (!s.ready) return document.getElementById('boot') ? null : <Loading />
  return (
    <>
      {s.account ? <Shell /> : <Login />}
      {s.account && <Consoles />}
      <DialogHost />
      <Toasts />
    </>
  )
}

// Start-up runs side by side, not one after another: who is signed in, the language's words and the
// code of the page the address opens are all asked for at once; the panel draws once the words are in
// (the loader in index.html stays until the session is known).
void loadSession()
{
  const path = location.pathname
  const hit = isHome(path) ? Overview : byPath.find(([p]) => (p.endsWith('/') ? path.startsWith(p) : path === p))?.[1]
  void hit?.prefetch().catch(() => {}) // a failure shows on the page itself, with a way to reload
}
void loadLang().then(() => render(<App />, document.getElementById('app')!))
