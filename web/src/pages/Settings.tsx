import { useEffect, useState } from 'preact/hooks'
import { Settings as PanelSettings, Place, dateTime, del, flag, get, post, put, until, upload } from '../api'
import { langs, t } from '../i18n.ts'
import { Icon, LogoMark } from '../icons'
import { builtinMark, type LogoInfo } from '../mark'
import { setQuery, useLocation } from '../router'
import { loadSession, setMeta, setTone, tones, useLang, useSession } from '../session'
import { Ago, Check, Code, Empty, ErrorBox, Field, Loading, Modal, PageHead, QR, Seg, Tabs, ask, errText, run, toast, toastError, useAsync } from '../ui'
import { ApiReference } from './ApiDocs'
import { Certificates } from './Certificates'
import { Notifications } from './Notifications'
import { PanelLinkSettings } from './PanelLink'
import { Plugins } from './Plugins'
import { Updates } from './Updates'
import { DynamicDNSSettings } from './DynamicDNS'
import { MaintenanceSettings, TurnstileSettings } from './SignInGuard'
import { AllowlistSettings } from './Allowlist'
import { BlockPageSettings } from './BlockPage'
import { CustomCSSSettings } from './CustomCSS'
import { Backups } from './Backups'
import { restartEverywhere } from './restartAll'
import { addPasskey, passkeyError, passkeysWork } from '../passkeys'

type Tab = 'general' | 'certs' | 'notify' | 'dns' | 'backups' | 'updates' | 'security' | 'api' | 'plugins'

// the charts of a server's details on the status page, in the order they appear there
function statusCharts(): [string, string][] {
  return [
    ['cpu', t('CPU')],
    ['memory', t('Memory')],
    ['disk', t('Disk')],
    ['diskio', t('Disk activity')],
    ['network', t('Network')],
    ['load', t('Load')],
    ['connections', t('Connections')],
    ['temperature', t('Temperature')],
    ['ping', t('Ping')],
  ]
}

export function Settings() {
  useLang()
  const loc = useLocation()
  const tab = (loc.query.get('tab') as Tab) || 'general'
  return (
    <>
      <PageHead title={t('Settings')} />
      <Tabs<Tab>
        value={tab}
        onChange={(nextTab) => setQuery('tab', nextTab === 'general' ? null : nextTab)}
        tabs={[
          // the panel and who reaches it, then the network around the servers, then upkeep
          ['general', t('Panel')],
          ['security', t('Security')],
          ['api', t('API & MCP')],
          ['notify', t('Notifications')],
          ['certs', t('Certificates')],
          ['dns', t('Dynamic DNS')],
          ['backups', t('Backups')],
          ['updates', t('Updates')],
          ['plugins', t('Plugins')],
        ]}
      />
      {tab === 'general' && (
        <>
          <General />
          <CustomCSSSettings />
        </>
      )}
      {tab === 'certs' && <Certificates />}
      {tab === 'notify' && <Notifications />}
      {tab === 'dns' && <DynamicDNSSettings />}
      {tab === 'backups' && <Backups />}
      {tab === 'updates' && <Updates />}
      {tab === 'security' && <Security />}
      {tab === 'api' && <ApiTab />}
      {tab === 'plugins' && <Plugins />}
    </>
  )
}

// ---------------------------------------------------------------- panel settings

function zones(): string[] {
  try {
    return (Intl as any).supportedValuesOf('timeZone') as string[]
  } catch {
    return ['UTC', 'Asia/Shanghai', 'Asia/Hong_Kong', 'Asia/Tokyo', 'Asia/Singapore', 'Europe/London', 'America/Los_Angeles', 'America/New_York']
  }
}

// How often agents report (Settings › Panel). Under 5 seconds is the live view: agents 1.4.9 and later
// only; older ones keep 10 seconds until they upgrade.
const REPORT_CHOICES = [0.5, 1, 2, 3, 5, 10, 30, 60, 120]
function reportLabel(s: number) {
  if (s < 5) return t('Every {s} s - live view', { s })
  if (s === 10) return t('Every 10 s (default)')
  if (s >= 60) return t('Every {m} min', { m: s / 60 })
  return t('Every {s} s', { s })
}

// Brand is what users see of the panel: its name, its logo (a built-in one - the rose, the umbrella, confetti
// - or an upload), how the logo moves and the look pages open with. The logo is stored as soon as it
// is uploaded; the rest is saved with the form. The preview plays the animation as it will look.
function logoMarks(): { id: string; name: string; hint: string }[] {
  return [
    { id: 'rose', name: t('Rose'), hint: t('Rosélune’s own: five petals, a blush bloom, the moon at its heart') },
    { id: 'umbrella', name: t('Umbrella'), hint: t('Eight panels, red and white') },
    { id: 'confetti', name: t('Confetti'), hint: t('A cobalt crescent moon cradling a canary sun, in the colours of the Postmodernism look') },
    { id: 'pixel', name: t('Pixel rose'), hint: t('The rose in square pixels, with the crescent moon at its heart. The Minecraft look shows it in place of the rose') },
    { id: 'bridge', name: t('DrawBridge'), hint: t('An arch over the water, two towers and the leaves lowered on their cables, lit where they meet - in steel and blue') },
    { id: 'letter', name: t('Farewell letter'), hint: t('An envelope in Prussian blue sealed with crimson wax, a heart in the seal. The Farewell Letter look shows it in place of the rose') },
  ]
}

function Brand(props: {
  name: string
  anim: string
  mark: string
  tone: string
  lang: string
  onName: (v: string) => void
  onAnim: (v: string) => void
  onMark: (v: string) => void
  onTone: (v: string) => void
  onLang: (v: string) => void
}) {
  useLang()
  const s = useSession()
  const logo = s.meta?.logo
  const custom = !!logo?.custom
  const markName = builtinMark(props.mark)
  const marks = logoMarks()
  const [replay, setReplay] = useState(0)
  const [busy, setBusy] = useState(false)
  const fresh = (l: LogoInfo) => {
    if (s.meta) setMeta({ ...s.meta, logo: l })
    setReplay((n) => n + 1)
  }
  const pick = async (input: HTMLInputElement) => {
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    if (f.size > 128 * 1024) {
      toastError(t('The logo is {size} KB - it can be at most 128 KB. Export a smaller file (an SVG is usually a few KB).', { size: Math.ceil(f.size / 1024) }))
      return
    }
    setBusy(true)
    try {
      fresh(await upload<LogoInfo>('/api/settings/logo', f))
      toast(t('Logo uploaded - it shows everywhere now'))
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  const reset = async () => {
    const ok = await ask({
      title: t('Use the built-in {name} again?', { name: t(markName) }),
      body: t('Your uploaded logo is removed from every page. You can upload it again at any time.'),
      confirm: t('Use the {name}', { name: t(markName) }),
    })
    if (!ok) return
    try {
      fresh(await del<LogoInfo>('/api/settings/logo'))
      toast(t('The {name} is back', { name: t(markName) }))
    } catch (e) {
      toastError(e)
    }
  }
  const anims: [string, string][] = [
    ['assemble', t('Assemble')],
    ['rise', t('Rise')],
    ['pulse', t('Pulse')],
    ['spin', t('Spin')],
    ['none', t('None')],
  ]
  const hint =
    props.anim === 'assemble'
      ? custom
        ? t('Assemble needs a built-in logo’s pieces - your logo rises instead.')
        : markName === 'rose'
          ? t('The rose’s petals open one by one, then the moon at its heart.')
          : markName === 'confetti'
            ? t('The sun, the zigzag, the triangle and the moon fly in from every side.')
            : markName === 'pixel'
              ? t('The rose’s four sides fly in, then its bloom and the moon.')
              : markName === 'bridge'
                ? t('The arch drops in, the towers slide in, the leaves swing up, then the cables and the water.')
                : markName === 'letter'
                  ? t('The envelope folds, the flap closes, the seal is stamped and its heart beats; then the letter is sent.')
                  : t('The umbrella’s panels slide in one by one.')
      : props.anim === 'none'
        ? t('The logo stays still, and signing in goes straight to the page.')
        : t('While pages load, and when someone signs in.')
  // "auto" previews as what this device would get
  const tryTone = (id: string) => (id === 'auto' ? (matchMedia('(prefers-color-scheme: light)').matches ? 'paper' : 'ice') : id)
  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">01</span>
        <h2 class="h">{t('Name and logo')}</h2>
        <span class="pm">{t('what your users see')}</span>
      </div>
      <div class="brand-edit">
        <div class="brand-preview">
          <LogoMark key={`${replay}-${props.anim}-${logo?.v || props.mark}`} mode="once" anim={props.anim} mark={props.mark} size={72} label={t('Your logo')} />
          <b>{props.name || 'Rosélune'}</b>
          <button type="button" class="btn ghost sm" onClick={() => setReplay((n) => n + 1)} disabled={props.anim === 'none'}>
            {t('Play again')}
          </button>
        </div>
        <div class="brand-fields">
          <Field label={t('Panel name')} hint={t('Shown in the top bar, on sign-in and status pages, on subscription pages and in users’ apps.')}>
            <input class="input" value={props.name} maxLength={64} onInput={(e) => props.onName(e.currentTarget.value)} />
          </Field>
          <Field
            label={t('Logo')}
            hint={
              custom
                ? t('Your uploaded logo shows in the top bar, on sign-in and loading screens, on the status page, on subscription pages and in the browser tab. The built-in one returns when you remove it.')
                : t('A built-in logo, or your own: SVG, PNG, JPEG or WebP, up to 128 KB. It shows in the top bar, on sign-in and loading screens, on the status page, on subscription pages and in the browser tab.')
            }
          >
            <div class="row" style="gap:8px;flex-wrap:wrap">
              <div class={'tone-pick' + (custom ? ' muted-pick' : '')} role="radiogroup" aria-label={t('The built-in logo')}>
                {marks.map((m) => (
                  <button
                    type="button"
                    role="radio"
                    aria-checked={props.mark === m.id}
                    class={'tone-opt mark-opt' + (props.mark === m.id ? ' on' : '')}
                    title={m.hint}
                    onClick={() => {
                      props.onMark(m.id)
                      setReplay((n) => n + 1)
                    }}
                  >
                    <LogoMark mark={m.id} size={20} />
                    {m.name}
                  </button>
                ))}
              </div>
              <label class={'btn' + (busy ? ' disabled' : '')}>
                {busy ? t('Uploading…') : custom ? t('Upload another logo') : t('Upload your logo')}
                <input type="file" accept="image/svg+xml,image/png,image/jpeg,image/webp,.svg" hidden disabled={busy} onChange={(e) => pick(e.currentTarget)} />
              </label>
              {custom && (
                <button type="button" class="btn ghost" onClick={reset}>
                  {t('Use the {name}', { name: t(markName) })}
                </button>
              )}
            </div>
          </Field>
          <Field label={t('Animation')} hint={hint}>
            <Seg value={props.anim} onChange={props.onAnim} options={anims} label={t('Logo animation')} />
          </Field>
          <Field
            label={t('Look')}
            hint={t('How the panel, the status page and users’ pages look to everyone who has not picked a look themselves (the palette button at the top). Click one to try it here.')}
          >
            <div class="tone-pick" role="radiogroup" aria-label={t('The site’s look')}>
              {[...tones.map((item) => ({ ...item, name: t(item.name) })), { id: 'auto', name: t('Follow the device'), a: '#8cc0ff', b: '#f3efe6' }].map((toneItem) => (
                <button
                  type="button"
                  role="radio"
                  aria-checked={props.tone === toneItem.id}
                  class={'tone-opt' + (props.tone === toneItem.id ? ' on' : '')}
                  title={
                    toneItem.id === 'auto'
                      ? t('Ice in the dark, Paper in the light - as each device is set')
                      : toneItem.id === 'romance'
                        ? t('Rosélune’s own look')
                        : undefined
                  }
                  onClick={() => {
                    props.onTone(toneItem.id)
                    setTone(tryTone(toneItem.id))
                  }}
                >
                  <span class="sw" style={{ '--sw-a': toneItem.a, '--sw-b': toneItem.b } as any} />
                  {toneItem.name}
                </button>
              ))}
            </div>
          </Field>
          <Field
            label={t('Default language')}
            hint={t('The language pages open with for everyone who has not picked one themselves (the globe button at the top).')}
          >
            <Seg
              value={props.lang}
              onChange={props.onLang}
              label={t('Default language')}
              options={[...langs.map((l): [string, string] => [l.id, l.name]), ['auto', t('Follow browser')]]}
            />
          </Field>
        </div>
      </div>
    </section>
  )
}

function General() {
  useLang()
  const res = useAsync(() => get<PanelSettings>('/api/settings'))
  const [v, setV] = useState<PanelSettings | null>(null)
  // the status page on its own domain: a choice of its own, with the domain to enter
  const [domainMode, setDomainMode] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  useEffect(() => {
    if (res.data) {
      setV(res.data)
      setDomainMode(!!res.data.status_domain)
    }
  }, [res.data])
  if (!v) return res.error ? <ErrorBox error={res.error} retry={res.reload} /> : <Loading />
  const set = <K extends keyof PanelSettings>(k: K, x: PanelSettings[K]) => setV({ ...v, [k]: x })
  const dirty = JSON.stringify(v) !== JSON.stringify(res.data)
  const insecure = v.public_url.startsWith('http://') || (!v.public_url && location.protocol === 'http:')
  const charts = statusCharts()

  const save = async (e: Event) => {
    e.preventDefault()
    if (domainMode && !v.status_domain.trim()) {
      setErr(t("Enter the status page's domain, or choose where else it is."))
      return
    }
    const versions = res.data && (res.data.xray_version !== v.xray_version || res.data.hysteria_version !== v.hysteria_version || res.data.realm_version !== v.realm_version)
    setBusy(true)
    setErr('')
    try {
      const r = await put<PanelSettings>('/api/settings', v)
      res.set(r)
      setV(r)
      toast(
        versions
          ? r.core_auto_upgrade
            ? t('Saved - servers upgrade to these versions at night, one at a time')
            : t('Saved - servers keep their core versions until you upgrade each one')
          : t('Saved'),
      )
      void loadSession()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={save} class="settings">
      {err && <ErrorBox error={err} />}
      <Brand
        name={v.site_title}
        anim={v.logo_animation}
        mark={v.logo_mark || 'rose'}
        tone={v.default_tone || 'romance'}
        lang={v.default_lang || 'en'}
        onName={(x) => set('site_title', x)}
        onAnim={(x) => set('logo_animation', x)}
        onMark={(x) => set('logo_mark', x)}
        onTone={(x) => set('default_tone', x)}
        onLang={(x) => set('default_lang', x)}
      />
      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('Addresses')}</h2>
        </div>
        <div class="inline-fields">
          <Field label={t('Timezone')} hint={t('Where days start and end for daily traffic.')}>
            <input class="input" list="zones" value={v.timezone} onInput={(e) => set('timezone', e.currentTarget.value)} />
            <datalist id="zones">
              {zones().map((z) => (
                <option value={z} />
              ))}
            </datalist>
          </Field>
        </div>
        <Field label={t('Public URL')} hint={t('How servers and browsers reach this panel, e.g. https://panel.example.com. Install commands and agents use it.')}>
          <input class="input mono" value={v.public_url} placeholder={location.origin} onInput={(e) => set('public_url', e.currentTarget.value)} autoComplete="off" spellcheck={false} />
        </Field>
        {insecure && (
          <div class="callout warn">
            <Icon name="lock" size="sm" />
            <div>
              {t('The panel is reached over plain HTTP. Agent traffic is still encrypted and signed, but install commands and your sign-in are not. Serve the panel over HTTPS - start it with')}{' '}
              <span class="mono">--domain your.domain</span> {t('for an automatic certificate.')}
            </div>
          </div>
        )}
        <Field label={t('Subscription URL')} hint={t('Optional separate address for subscription links (e.g. a CDN domain). Empty = the public URL.')}>
          <input class="input mono" value={v.sub_url} placeholder={t('same as public URL')} onInput={(e) => set('sub_url', e.currentTarget.value)} autoComplete="off" spellcheck={false} />
        </Field>
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">03</span>
          <h2 class="h">{t('Monitoring')}</h2>
        </div>
        <Check checked={v.conn_log} onChange={(x) => set('conn_log', x)} label={t('Record connecting IPs')} hint={t('Which IP connected as which user, through which server. Needed for IP limits and sharing detection.')} />
        <Check checked={v.dest_log} onChange={(x) => set('dest_log', x)} label={t('Record destinations')} hint={t('Which sites and addresses each user reaches.')} />
        <div class="inline-fields" style="margin-top:8px">
          <Field label={t('Keep logs for (days)')} hint={t('IP and destination history older than this is deleted.')}>
            <input class="input" inputMode="numeric" value={String(v.log_retention)} onInput={(e) => set('log_retention', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)} />
          </Field>
          <Field
            label={t('Agent reports')}
            hint={
              v.report_interval < 5
                ? t('A live view: the panel follows every server second by second. Servers report several times a second and the panel works harder - for while you watch, not for always. Traffic is still recorded every few seconds.')
                : t('How often each server reports. Pages showing live data refresh as often. Lower is more live, higher is lighter.')
            }
          >
            <select class="input" value={String(v.report_interval)} onChange={(e) => set('report_interval', Number(e.currentTarget.value))}>
              {(REPORT_CHOICES.includes(v.report_interval) ? REPORT_CHOICES : [...REPORT_CHOICES, v.report_interval].sort((a, b) => a - b)).map((s) => (
                <option value={String(s)}>{reportLabel(s)}</option>
              ))}
            </select>
          </Field>
        </div>
        <PanelLinkSettings v={v} set={set} />
        <Check
          checked={v.net_monitor}
          onChange={(x) => set('net_monitor', x)}
          label={t('Watch the servers’ networks')}
          hint={t('Each server reads the headers of the packets on its network (never their content) for Monitor › Network: connections, hosts, services and programs. Applied live; a server can be left out on its own.')}
        />
        {v.net_monitor && (
          <>
            <Check checked={v.net_names} onChange={(x) => set('net_names', x)} label={t('Look up the names of addresses')} hint={t('Reverse DNS, through each server’s own resolver.')} />
            <Check checked={v.net_programs} onChange={(x) => set('net_programs', x)} label={t('Find the program behind each connection')} />
            <div class="inline-fields" style="margin-top:8px">
              <Field label={t('Keep network history for (days)')} hint="1-400">
                <input class="input" inputMode="numeric" value={String(v.net_retention)} onInput={(e) => set('net_retention', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)} />
              </Field>
              <Field label={t('Connections in each live report')} hint={t('100-5000, the busiest first')}>
                <input class="input" inputMode="numeric" value={String(v.net_flows)} onInput={(e) => set('net_flows', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)} />
              </Field>
            </div>
          </>
        )}
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">04</span>
          <h2 class="h">{t("When a user's data runs out")}</h2>
          <span class="pm">{t('every protocol, every server')}</span>
        </div>
        <p class="muted" style="margin-top:0">
          {t('The servers stop letting them in at once, and they are back by themselves when their data starts over (or when you raise their quota or reset their usage). What they have open right then:')}
        </p>
        <Seg<'strict' | 'loose'>
          value={v.quota_mode}
          onChange={(x) => set('quota_mode', x)}
          label={t('What they have open')}
          options={[
            ['strict', t('Strict: cut at once')],
            ['loose', t('Loose: may finish')],
          ]}
        />
        {v.quota_mode === 'strict' ? (
          <p class="muted" style="margin:8px 0 0;font-size:12px">
            {t('Everything they have open is cut at once, on every protocol - downloads, calls and streams stop on the spot.')}
          </p>
        ) : (
          <>
            <p class="muted" style="margin:8px 0 10px;font-size:12px">
              {t('New connections are refused at once. What they have open may go on until one of these is reached, whichever comes first - then it is cut on every protocol.')}
            </p>
            <div class="inline-fields">
              <Field label={t('At most (minutes)')} hint="1-1440">
                <input class="input" inputMode="numeric" value={String(v.quota_grace_min)} onInput={(e) => set('quota_grace_min', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)} />
              </Field>
              <Field label={t('At most (GB more)')} hint="1-1000">
                <input class="input" inputMode="numeric" value={String(v.quota_grace_gb)} onInput={(e) => set('quota_grace_gb', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)} />
              </Field>
            </div>
          </>
        )}
        <div class="callout" style="margin-top:12px">
          <Icon name="info" size="sm" />
          <div>
            {t('Cutting what is open needs agent 1.3 or later on a server; older agents only refuse new connections (Settings › Updates › Upgrade all agents). WireGuard keeps no separate connections: its devices are cut at once in both modes.')}
          </div>
        </div>
        <div class="row wrap" style="gap:10px;margin-top:12px;align-items:center">
          <button type="button" class="btn" onClick={() => void restartEverywhere()}>
            <Icon name="refresh" size="sm" />
            {t('Restart everything on every server…')}
          </button>
          <span class="muted" style="font-size:12px">
            {t("After upgrading agents: until a server's proxies restart, a long connection's data is counted only when it ends, so strict mode cuts late there.")}
          </span>
        </div>
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">05</span>
          <h2 class="h">{t('Status page')}</h2>
          <span class="pm">{t('every server for everyone, their own page for users')}</span>
        </div>
        <Field label={t('Where it is')}>
          <Seg
            value={domainMode ? 'domain' : v.status_page}
            onChange={(x) => {
              if (x === 'domain') {
                setDomainMode(true)
                setV({ ...v, status_page: 'off' })
              } else {
                setDomainMode(false)
                setV({ ...v, status_page: x as PanelSettings['status_page'], status_domain: '' })
              }
            }}
            options={[
              ['off', t('Only at /me')],
              ['home', t('Front page')],
              ['page', t('At /status')],
              ['domain', t('Its own domain')],
            ]}
          />
        </Field>
        {domainMode && (
          <Field label={t('Domain')} hint={t("Point its DNS at this panel first (behind your own reverse proxy, add the domain there too). That domain shows the status page and the users' own pages - never the panel.")}>
            <input class="input mono" value={v.status_domain} placeholder="status.example.com" onInput={(e) => set('status_domain', e.currentTarget.value.trim().toLowerCase())} autoComplete="off" spellcheck={false} />
          </Field>
        )}
        <p class="muted" style="margin:-2px 0 12px">
          {(() => {
            const ips = v.status_ips ? t(', IP addresses included') : ''
            const seen = v.status_public
              ? t('visitors see every server on a live globe and in detail{ips}, and sign in from the top right; users then see their own usage and link', { ips })
              : t('visitors see only a sign-in; users see their own usage and link, and you every server{ips}', { ips })
            return domainMode
              ? t('The status page is at https://{domain}: {seen}. The panel itself stays at {origin}; users can also sign in at {origin}/me.', {
                  domain: v.status_domain || 'status.example.com',
                  seen,
                  origin: location.origin,
                })
              : v.status_page === 'home'
                ? t('The status page is the front page, {origin}: {seen}. The panel stays at {origin}/overview.', { origin: location.origin, seen })
                : v.status_page === 'page'
                  ? t('The status page is at {origin}/status: {seen}. The panel stays at this address.', { origin: location.origin, seen })
                  : t('Users sign in at {origin}/me to see the data they have left, their devices and their link. The front page is the panel.', { origin: location.origin })
          })()}
        </p>
        {(domainMode || v.status_page !== 'off') && (
          <>
            <Check
              checked={v.status_public}
              onChange={(x) => set('status_public', x)}
              label={t('Show the servers to everyone')}
              hint={t('Where each server is, whether it is up, its load, bandwidth, traffic and the day its paid period ends - like a probe page. Prices are never shown. Off: visitors see only the sign-in.')}
            />
            {v.status_public && (
              <div class="sub-checks">
                <Check
                  checked={v.status_overview}
                  onChange={(x) => set('status_overview', x)}
                  label={t('Show the overview')}
                  hint={t('The globe, the totals, resources, bandwidth, throughput and the latest events. Off: visitors and users start at the list of servers; you still see the overview.')}
                />
                <Check
                  checked={v.status_events}
                  onChange={(x) => set('status_events', x)}
                  label={t('Show the events')}
                  hint={t('When servers went offline and came back, over the last 30 days. Off: only you see them - they are not sent to anyone else.')}
                />
                <Field
                  label={t("Charts in a server's details")}
                  hint={t('What visitors and users see over time when they open a server (from 1 hour to 30 days); each picks which of these to show. Ping shows the ping monitors marked public (Monitor › Ping), never their addresses. You always see all of them.')}
                >
                  <div class="chips-pick">
                    {charts.map(([k, label]) => {
                      const on = (v.status_charts || []).includes(k)
                      return (
                        <button
                          type="button"
                          class={'chip-pick' + (on ? ' on' : '')}
                          aria-pressed={on}
                          onClick={() => set('status_charts', on ? v.status_charts.filter((x) => x !== k) : charts.map((c) => c[0]).filter((x) => x === k || v.status_charts.includes(x)))}
                        >
                          {on && <Icon name="check" size="sm" />}
                          {label}
                        </button>
                      )
                    })}
                  </div>
                </Field>
              </div>
            )}
            <Check
              checked={v.status_ips}
              onChange={(x) => set('status_ips', x)}
              label={t('Show IP addresses')}
              hint={t("Each server's public addresses on the status page, for everyone who opens it - you included. Anyone can then find, test - or block - your servers by address. Off, nobody sees them there; the panel always shows them.")}
            />
            <Check
              checked={v.status_network}
              onChange={(x) => set('status_network', x)}
              label={t("Show each server's network profile")}
              hint={t("In a server's details: its network (ASN), how it is used, an IP score, its /24 and its BGP routes, with the end of the address hidden, for everyone who can open the page. It asks RIPE and PeeringDB about the server's /24 and network - never the address itself - and reads public lists once a day. The network and the first digits of the address become public.")}
            />
          </>
        )}
        <Field label={t('A line on the sign-in page')} hint={t('For example who runs the service, or how to reach support. Visitors see it.')}>
          <input class="input" value={v.status_about} maxLength={200} onInput={(e) => set('status_about', e.currentTarget.value)} />
        </Field>
        <HubPicker value={v.status_hub} onChange={(x) => set('status_hub', x)} />
        <p class="faint" style="font-size:11.5px;margin-bottom:0">
          {t("To leave a server off the status page, give it another name there or correct where it sits, open the server's page (Status page).")}
        </p>
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">06</span>
          <h2 class="h">{t('Cores')}</h2>
        </div>
        <p class="muted" style="margin-top:0">
          {v.core_auto_upgrade
            ? t('Versions new servers install - and running servers upgrade to at night, one at a time.')
            : t('Versions new servers install. Running servers keep their version until you upgrade them from the server page - a version change never restarts anything by itself.')}
        </p>
        <div class="inline-fields">
          <Field label="Xray">
            <input class="input mono" value={v.xray_version} onInput={(e) => set('xray_version', e.currentTarget.value.trim())} />
          </Field>
          <Field label="Hysteria">
            <input class="input mono" value={v.hysteria_version} onInput={(e) => set('hysteria_version', e.currentTarget.value.trim())} />
          </Field>
          <Field label="realm">
            <input class="input mono" value={v.realm_version} onInput={(e) => set('realm_version', e.currentTarget.value.trim())} />
          </Field>
        </div>
        <Check
          checked={!!v.core_auto_upgrade}
          onChange={async (x) => {
            if (
              x &&
              !(await ask({
                title: t('Let servers upgrade their cores by themselves?'),
                body: (
                  <>
                    <p style="margin-top:0">
                      {t('A server whose Xray or Hysteria is older than the versions here upgrades it at night - between 03:00 and 05:00 panel time ({tz}), one server at a time, once a day at most.', {
                        tz: v.timezone || 'UTC',
                      })}
                    </p>
                    <div class="callout warn" style="margin-bottom:0">
                      <Icon name="alert" size="sm" />
                      <div>{t('Each core that upgrades restarts once: the people connected through it drop for a moment and their apps reconnect by themselves.')}</div>
                    </div>
                  </>
                ),
                confirm: t('Turn on'),
              }))
            )
              return
            set('core_auto_upgrade', x)
          }}
          label={t('Upgrade servers’ cores by themselves, at night')}
          hint={t('Off (the default): only you upgrade a server’s cores, from its page. On: Xray and Hysteria follow the versions here, at night, one server at a time - each restarts once.')}
        />
        <Check
          checked={v.mirror}
          onChange={(x) => set('mirror', x)}
          label={t('Download cores through the panel')}
          hint={t('Servers that cannot reach GitHub fetch Xray, Hysteria and realm from the panel instead. Checksums are verified either way.')}
        />
        <Field
          label={t('Agent ports')}
          hint={t("New agents use two local-only ports on their server: {xrayPort} for the Xray API and {hyPort} for Hysteria2 - pick ports nothing else there uses (1024-65534). The installer moves up when they are taken. Agents already installed keep theirs: each server's page shows its own.", {
            xrayPort: v.agent_port || 50000,
            hyPort: (v.agent_port || 50000) + 1,
          })}
        >
          <input
            class="input mono"
            inputMode="numeric"
            style="max-width:140px"
            value={String(v.agent_port || '')}
            onInput={(e) => set('agent_port', Number(e.currentTarget.value.replace(/[^0-9]/g, '')) || 0)}
          />
        </Field>
      </section>

      <div class="savebar">
        <button class="btn ghost" type="button" disabled={!dirty || busy} onClick={() => res.data && setV(res.data)}>
          {t('Discard')}
        </button>
        <button class="btn primary" disabled={!dirty || busy}>
          {busy ? <span class="spin" /> : t('Save changes')}
        </button>
      </div>
    </form>
  )
}

// ---------------------------------------------------------------- security

interface SessionRow {
  id: string
  created_at: number
  last_seen_at: number
  ip: string
  ua: string
  via?: string
  current: boolean
}

function Security() {
  useLang()
  const s = useSession()
  const a = s.account!
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [totp, setTotp] = useState<{ secret: string; url: string } | null>(null)
  const sessions = useAsync(() => get<SessionRow[]>('/api/me/sessions'))

  const changePassword = async (e: Event) => {
    e.preventDefault()
    setErr('')
    if (next !== again) {
      setErr(t('The new passwords do not match.'))
      return
    }
    setBusy(true)
    try {
      await post('/api/me/password', { current: cur, new: next })
      setCur('')
      setNext('')
      setAgain('')
      toast(t('Password changed - other sessions were signed out'))
      void sessions.reload()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const [disabling, setDisabling] = useState(false)

  const revokeOthers = async () => {
    if (await ask({ title: t('Sign out everywhere else?'), body: <p style="margin-top:0">{t('Every other browser signed in to your account is signed out. API tokens keep working.')}</p>, confirm: t('Sign out others') }))
      if (await run(() => post('/api/me/sessions/revoke-others'), t('Other sessions signed out'))) void sessions.reload()
  }

  return (
    <>
      <div class="grid two">
        <section class="panel">
          <div class="ph">
            <span class="pn">01</span>
            <h2 class="h">{t('Password')}</h2>
          </div>
          <form onSubmit={changePassword}>
            {err && <ErrorBox error={err} />}
            <input type="text" autoComplete="username" value={a.username} hidden readOnly />
            <Field label={t('Current password')}>
              <input class="input" type="password" autoComplete="current-password" value={cur} onInput={(e) => setCur(e.currentTarget.value)} required />
            </Field>
            <Field label={t('New password')} hint={t('At least 10 characters. A passphrase of several words works well.')}>
              <input class="input" type="password" autoComplete="new-password" minLength={10} value={next} onInput={(e) => setNext(e.currentTarget.value)} required />
            </Field>
            <Field label={t('New password again')}>
              <input class="input" type="password" autoComplete="new-password" value={again} onInput={(e) => setAgain(e.currentTarget.value)} required />
            </Field>
            <button class="btn primary" disabled={busy || !cur || !next}>
              {busy ? <span class="spin" /> : t('Change password')}
            </button>
          </form>
        </section>
        <section class="panel">
          <div class="ph">
            <span class="pn">02</span>
            <h2 class="h">{t('Two-factor sign-in')}</h2>
            <span class="pm">{a.totp ? <span class="badge good">{t('On')}</span> : <span class="badge">{t('Off')}</span>}</span>
          </div>
          {a.totp ? (
            <>
              <p class="muted" style="margin-top:0">
                {t('Signing in needs your password and a code from your authenticator app.')}
              </p>
              <button class="btn danger" onClick={() => setDisabling(true)}>
                {t('Turn off')}
              </button>
            </>
          ) : (
            <>
              <p class="muted" style="margin-top:0">
                {t('Protect your account with a code from an authenticator app (1Password, Google Authenticator, Authy…). Strongly recommended for the owner.')}
              </p>
              <button class="btn primary" onClick={() => run(async () => setTotp(await post<{ secret: string; url: string }>('/api/me/totp/setup')))}>
                <Icon name="shield" size="sm" />
                {t('Set up')}
              </button>
            </>
          )}
        </section>
      </div>
      <Passkeys />
      <section class="panel">
        <div class="ph">
          <span class="pn">04</span>
          <h2 class="h">{t('Signed-in browsers')}</h2>
          <span class="pm">
            <button class="btn sm" onClick={revokeOthers}>
              {t('Sign out others')}
            </button>
          </span>
        </div>
        {!sessions.data ? (
          sessions.error ? <ErrorBox error={sessions.error} retry={sessions.reload} /> : <Loading />
        ) : (
          <div class="list">
            {sessions.data.map((x) => (
              <div class="li">
                <span class={'dot ' + (x.current ? 'good' : '')} />
                <span class="grow">
                  {browserName(x.ua)} <span class="faint">· {x.ip}</span>
                  {x.via === 'passkey' && (
                    <span class="badge" style="margin-left:8px">
                      {t('passkey')}
                    </span>
                  )}
                  {x.current && (
                    <span class="badge good" style="margin-left:8px">
                      {t('this browser')}
                    </span>
                  )}
                </span>
                <span class="when">
                  {t('active')} <Ago ts={x.last_seen_at} />
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
      <div class="grid two">
        <TurnstileSettings />
        <MaintenanceSettings />
      </div>
      <AllowlistSettings n="05" />
      <BlockPageSettings n="06" />
      {totp && <TotpSetup data={totp} onClose={() => setTotp(null)} />}
      {disabling && <Disable2FA onClose={() => setDisabling(false)} />}
    </>
  )
}

function Disable2FA(props: { onClose: () => void }) {
  useLang()
  const [pw, setPw] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const submit = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await post('/api/me/totp/disable', { password: pw })
      toast(t('Two-factor sign-in turned off'))
      await loadSession()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Turn off two-factor sign-in?')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn danger" form="no2fa" disabled={busy || !pw}>
            {busy ? <span class="spin" /> : t('Turn off')}
          </button>
        </>
      }
    >
      <form id="no2fa" onSubmit={submit}>
        {err && <ErrorBox error={err} />}
        <p class="muted" style="margin-top:0">
          {t('Signing in will only need your password. Confirm with your password.')}
        </p>
        <Field label={t('Password')}>
          <input class="input" type="password" autoComplete="current-password" value={pw} onInput={(e) => setPw(e.currentTarget.value)} required />
        </Field>
      </form>
    </Modal>
  )
}

type PasskeyRow = { id: number; name: string; created_at: number; last_used_at: number; last_used_ip: string; synced: boolean }

/** Passkeys: sign in with the device's own lock instead of the password and the code (passkeys.ts). */
function Passkeys() {
  useLang()
  const s = useSession()
  const list = useAsync(() => get<PasskeyRow[]>('/api/me/passkeys'))
  const [name, setName] = useState(browserName(navigator.userAgent))
  const [busy, setBusy] = useState(false)
  const works = passkeysWork()

  const add = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    try {
      await addPasskey(name.trim())
      toast(t('Passkey added - you can sign in with it now'))
      void list.reload()
    } catch (err) {
      toastError(passkeyError(err))
    } finally {
      setBusy(false)
    }
  }

  const remove = async (p: PasskeyRow) => {
    const left = s.account?.totp ? t('your password and a code') : t('your password')
    if (
      await ask({
        title: t('Remove the passkey “{name}”?', { name: p.name }),
        body: <p style="margin-top:0">{t('It cannot sign in any more. You can still sign in with {left}, and add a passkey again at any time.', { left })}</p>,
        confirm: t('Remove'),
        danger: true,
      })
    )
      if (await run(() => del(`/api/me/passkeys/${p.id}`), t('Passkey removed'))) void list.reload()
  }

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">03</span>
        <h2 class="h">{t('Passkeys')}</h2>
        <span class="pm">{list.data && list.data.length > 0 ? <span class="badge good">{list.data.length}</span> : <span class="badge">{t('None')}</span>}</span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('Sign in with your phone’s or computer’s own lock - Face ID, a fingerprint, Windows Hello or a security key - instead of your password and code. A passkey cannot be guessed, and it works only on this panel, so a fake sign-in page gets nothing.')}
      </p>
      {works ? (
        <form class="row" style="gap:8px;align-items:flex-end;flex-wrap:wrap" onSubmit={add}>
          <Field label={t('Name')} hint={t('Which device or password manager it is on, so you know which one to remove later.')}>
            <input class="input" maxLength={64} value={name} onInput={(e) => setName(e.currentTarget.value)} />
          </Field>
          <button class="btn primary" disabled={busy}>
            {busy ? <span class="spin" /> : <Icon name="key" size="sm" />}
            {t('Add a passkey')}
          </button>
        </form>
      ) : (
        <div class="callout">
          <Icon name="info" size="sm" />
          <div>{t('Passkeys work when the panel is opened at its own name over HTTPS, such as https://panel.example.com - not at an IP address.')}</div>
        </div>
      )}
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : (
        list.data.length > 0 && (
          <div class="list" style="margin-top:12px">
            {list.data.map((p) => (
              <div class="li">
                <Icon name="key" size="sm" />
                <span class="grow">
                  {p.name}
                  {p.synced && (
                    <span class="badge" style="margin-left:8px" title={t('Backed up by its provider: it works on your other devices too')}>
                      {t('synced')}
                    </span>
                  )}
                  <span class="faint" style="margin-left:8px">
                    {t('added')} <Ago ts={p.created_at} />
                    {p.last_used_at ? (
                      <>
                        {' '}
                        · {t('used')} <Ago ts={p.last_used_at} />
                      </>
                    ) : (
                      ` · ${t('not used yet')}`
                    )}
                  </span>
                </span>
                <button class="btn sm ghost" onClick={() => remove(p)}>
                  {t('Remove')}
                </button>
              </div>
            ))}
          </div>
        )
      )}
    </section>
  )
}

function browserName(ua: string): string {
  if (!ua) return t('Unknown browser')
  const os = /iPhone|iPad/.test(ua) ? 'iOS' : /Android/.test(ua) ? 'Android' : /Mac OS X/.test(ua) ? 'macOS' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : ''
  const b = /Edg\//.test(ua) ? 'Edge' : /Chrome\//.test(ua) ? 'Chrome' : /Firefox\//.test(ua) ? 'Firefox' : /Safari\//.test(ua) ? 'Safari' : ua.split(/[\s/]/)[0]
  return os ? t('{browser} on {os}', { browser: b, os }) : b
}

function TotpSetup(props: { data: { secret: string; url: string }; onClose: () => void }) {
  useLang()
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const enable = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await post('/api/me/totp/enable', { secret: props.data.secret, code: code.trim() })
      toast(t('Two-factor sign-in is on'))
      await loadSession()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Set up two-factor sign-in')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="totp-form" disabled={busy || code.trim().length < 6}>
            {busy ? <span class="spin" /> : t('Turn on')}
          </button>
        </>
      }
    >
      <form id="totp-form" onSubmit={enable}>
        {err && <ErrorBox error={err} />}
        <div class="share" style="align-items:center">
          <QR text={props.data.url} size={160} />
          <div class="grow">
            <p class="muted" style="margin-top:0">
              {t('Scan with your authenticator app, or enter this key by hand:')}
            </p>
            <Code text={props.data.secret} label={t('Copy key')} />
          </div>
        </div>
        <Field label={t('Code from the app')}>
          <input class="input mono" inputMode="numeric" autoComplete="one-time-code" maxLength={7} value={code} onInput={(e) => setCode(e.currentTarget.value)} required />
        </Field>
      </form>
    </Modal>
  )
}

// ---------------------------------------------------------------- API tokens & MCP

interface Token {
  id: number
  name: string
  scope: 'read' | 'full'
  prefix: string
  created_at: number
  last_used_at: number
  last_used_ip: string
  expires_at: number
}

function ApiTab() {
  useLang()
  const tokens = useAsync(() => get<Token[]>('/api/tokens'))
  const [creating, setCreating] = useState(false)
  const [made, setMade] = useState<{ token: string; name: string } | null>(null)
  const base = useSession().meta?.public_url || location.origin

  const revoke = async (tok: Token) => {
    if (await ask({ title: t('Revoke {name}?', { name: tok.name }), body: <p style="margin-top:0">{t('Anything using this token stops working immediately.')}</p>, confirm: t('Revoke'), danger: true }))
      if (await run(() => del(`/api/tokens/${tok.id}`), t('Token revoked'))) void tokens.reload()
  }

  return (
    <>
      <section class="panel">
        <div class="ph">
          <span class="pn">01</span>
          <h2 class="h">{t('API tokens')}</h2>
          <span class="pm">
            <button class="btn sm primary" onClick={() => setCreating(true)}>
              <Icon name="plus" size="sm" />
              {t('New token')}
            </button>
          </span>
        </div>
        <p class="muted" style="margin-top:0">
          {t('Tokens let scripts and AI assistants use the panel as you. A read-only token can look but not change anything. Tokens cannot change passwords, two-factor settings or other tokens.')}
        </p>
        {!tokens.data ? (
          tokens.error ? <ErrorBox error={tokens.error} retry={tokens.reload} /> : <Loading />
        ) : tokens.data.length === 0 ? (
          <Empty title={t('No tokens yet')} />
        ) : (
          <div class="table-wrap">
            <table class="t">
              <thead>
                <tr>
                  <th>{t('Name')}</th>
                  <th>{t('Access')}</th>
                  <th class="hide-sm">{t('Last used')}</th>
                  <th class="hide-sm">{t('Expires')}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {tokens.data.map((tok) => (
                  <tr>
                    <td>
                      <span class="cell-main">{tok.name}</span>
                      <div class="cell-sub mono">{tok.prefix}…</div>
                    </td>
                    <td>{tok.scope === 'read' ? <span class="badge">{t('Read only')}</span> : <span class="badge warn">{t('Full access')}</span>}</td>
                    <td class="hide-sm muted nowrap">
                      <Ago ts={tok.last_used_at} />
                      {tok.last_used_ip && <div class="cell-sub mono">{tok.last_used_ip}</div>}
                    </td>
                    <td class="hide-sm nowrap" title={tok.expires_at ? dateTime(tok.expires_at) : ''}>
                      {tok.expires_at ? until(tok.expires_at) : <span class="faint">{t('never')}</span>}
                    </td>
                    <td class="actions">
                      <button class="btn sm ghost" onClick={() => revoke(tok)}>
                        {t('Revoke')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('Use with Claude and other AI assistants (MCP)')}</h2>
        </div>
        <p class="muted" style="margin-top:0">
          {t('The panel is an MCP server at')} <span class="mono">{base}/mcp</span>
          {t('. An assistant connected with a token can answer questions like “who is sharing their link?”, add users or servers, and set up protocols. Anything that disconnects people asks you first.')}
        </p>
        <div class="label" style="margin-bottom:6px">
          Claude Code
        </div>
        <Code text={`claude mcp add --transport http meridian ${base}/mcp --header "Authorization: Bearer YOUR_TOKEN"`} />
        <div class="label" style="margin:14px 0 6px">
          {t('Other MCP clients (JSON config)')}
        </div>
        <Code pre text={JSON.stringify({ mcpServers: { meridian: { type: 'http', url: `${base}/mcp`, headers: { Authorization: 'Bearer YOUR_TOKEN' } } } }, null, 2)} />
        <p class="faint" style="font-size:11.5px">
          {t('Clients that only run local programs (such as Claude Desktop) can use the bridge:')} <span class="mono">meridian mcp --url {base}</span> {t('with the token in the')}{' '}
          <span class="mono">MERIDIAN_TOKEN</span> {t('environment variable.')}
        </p>
      </section>

      <section class="panel">
        <div class="ph">
          <span class="pn">03</span>
          <h2 class="h">REST API</h2>
          <span class="pm">
            <a class="btn sm" href="/api/openapi.json" target="_blank" rel="noopener">
              <Icon name="download" size="sm" />
              OpenAPI
            </a>
          </span>
        </div>
        <p class="muted" style="margin-top:0">
          {t('Send the token as')} <span class="mono">Authorization: Bearer …</span>
          {t('. Every request and response is JSON.')}
        </p>
        <Code text={`curl -H "Authorization: Bearer YOUR_TOKEN" ${base}/api/users`} />
        <ApiReference />
      </section>

      {creating && (
        <NewToken
          onClose={() => setCreating(false)}
          onMade={(token, name) => {
            setCreating(false)
            setMade({ token, name })
            void tokens.reload()
          }}
        />
      )}
      {made && (
        <Modal
          title={t('Token “{name}”', { name: made.name })}
          onClose={() => setMade(null)}
          dismissable={false}
          wide
          footer={
            <button class="btn primary" onClick={() => setMade(null)}>
              {t('I have saved it')}
            </button>
          }
        >
          <p class="muted" style="margin-top:0">
            {t('Shown only this once. Store it like a password.')}
          </p>
          <Code text={made.token} label={t('Copy token')} />
          <div class="label" style="margin:14px 0 6px">
            {t('Add to Claude Code')}
          </div>
          <Code text={`claude mcp add --transport http meridian ${base}/mcp --header "Authorization: Bearer ${made.token}"`} />
          <div style="height:12px" />
        </Modal>
      )}
    </>
  )
}

function NewToken(props: { onClose: () => void; onMade: (token: string, name: string) => void }) {
  useLang()
  const [name, setName] = useState('')
  const [scope, setScope] = useState<'read' | 'full'>('read')
  const [days, setDays] = useState(90)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const r = await post<{ token: string }>('/api/tokens', { name: name.trim(), scope, days })
      props.onMade(r.token, name.trim())
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('New API token')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="token-form" disabled={busy || !name.trim()}>
            {busy ? <span class="spin" /> : t('Create token')}
          </button>
        </>
      }
    >
      <form id="token-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <Field label={t('Name')} hint={t('Where it is used, e.g. “Claude on my laptop”.')}>
          <input class="input" value={name} maxLength={64} onInput={(e) => setName(e.currentTarget.value)} required />
        </Field>
        <Field label={t('Access')}>
          <div class="pick">
            <label class={scope === 'read' ? 'on' : ''}>
              <input type="radio" name="scope" checked={scope === 'read'} onChange={() => setScope('read')} />
              <span>
                <b>{t('Read only')}</b>
                <span class="hint">{t('See servers, users, IPs, destinations and events. Cannot change anything.')}</span>
              </span>
            </label>
            <label class={scope === 'full' ? 'on' : ''}>
              <input type="radio" name="scope" checked={scope === 'full'} onChange={() => setScope('full')} />
              <span>
                <b>{t('Full access')}</b>
                <span class="hint">{t('Everything you can do in the panel, except passwords, two-factor and tokens.')}</span>
              </span>
            </label>
          </div>
        </Field>
        <Field label={t('Expires')}>
          <Seg
            value={days}
            onChange={setDays}
            options={[
              [30, t('30 days')],
              [90, t('90 days')],
              [365, t('1 year')],
              [0, t('Never')],
            ]}
          />
        </Field>
      </form>
    </Modal>
  )
}

// HubPicker sets where the panel is drawn on the status page's globe: each server gets an arc to it.
function HubPicker(props: { value: PanelSettings['status_hub']; onChange: (v: PanelSettings['status_hub']) => void }) {
  useLang()
  const places = useAsync(() => get<Place[]>('/api/places'))
  const v = props.value
  const key = (p: { city?: string; name?: string; cc: string }) => `${p.city ?? p.name}|${p.cc}`
  const list = places.data || []
  const known = !v || list.some((p) => key(p) === key(v))
  return (
    <Field label={t('The panel on the globe')} hint={t('Optional. Where this panel runs: the globe draws an arc from every server to it.')}>
      <select
        class="input"
        value={v ? key(v) : ''}
        onChange={(e) => {
          const k = e.currentTarget.value
          const p = list.find((x) => key(x) === k)
          props.onChange(p ? { city: p.name, cc: p.cc, lat: p.lat, lon: p.lon } : null)
        }}
      >
        <option value="">{t('Not shown')}</option>
        {v && !known && <option value={key(v)}>{`${flag(v.cc)} ${v.city}`}</option>}
        {list
          .slice()
          .sort((a, b) => a.name.localeCompare(b.name))
          .map((p) => (
            <option value={key(p)}>{`${flag(p.cc)} ${p.name}`}</option>
          ))}
      </select>
    </Field>
  )
}
