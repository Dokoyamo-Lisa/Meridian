// Security › Your sign-in: how the supervisor signs in, where they are signed in, and what guards the
// sign-in pages.
import { useState } from 'preact/hooks'
import { del, get, post } from '../api'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { addPasskey, passkeyError, passkeysWork } from '../passkeys'
import { loadSession, useLang, useSession } from '../session'
import { Ago, Code, ErrorBox, Field, Loading, Modal, QR, ask, errText, run, toast, toastError, useAsync } from '../ui'
import { MaintenanceSettings, TurnstileSettings } from './SignInGuard'

interface SessionRow {
  id: string
  created_at: number
  last_seen_at: number
  ip: string
  ua: string
  via?: string
  current: boolean
}

/** Your sign-in: password, two-factor, passkeys, signed-in browsers, and the sign-in pages' guard. */
export function SignInSecurity() {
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
