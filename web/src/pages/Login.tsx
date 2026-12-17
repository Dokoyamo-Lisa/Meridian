import { useEffect, useRef, useState } from 'preact/hooks'
import { Account, post } from '../api'
import { langs, normalizeLang, setLang, t } from '../i18n.ts'
import { FaceSwitch } from '../faceswitch'
import { Icon, LogoMark } from '../icons'
import { Check, CheckState, startCheck } from '../turnstile'
import { openInto } from '../mark'
import { passkeyError, passkeySignIn, passkeysWork } from '../passkeys'
import { applySession, fetchSession, loadSession, useLang, useSession } from '../session'
import { ErrorBox, Seg, errText } from '../ui'

export function Login() {
  const s = useSession()
  const lang = useLang()
  const [user, setUser] = useState('')
  const [pass, setPass] = useState('')
  const [code, setCode] = useState('')
  const [needCode, setNeedCode] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const mark = useRef<SVGSVGElement>(null)
  // Cloudflare Turnstile, when the panel has it on (turnstile.ts)
  const box = useRef<HTMLDivElement>(null)
  const check = useRef<Check | null>(null)
  const [human, setHuman] = useState<CheckState | ''>('')
  const sitekey = s.meta?.turnstile
  useEffect(() => {
    if (!sitekey || !box.current) return
    let gone = false
    startCheck(box.current, sitekey, (st, why) => {
      if (gone) return
      setHuman(st)
      if (why) setErr(why)
    })
      .then((c) => {
        if (gone) c.remove()
        else check.current = c
      })
      .catch((e) => setErr(errText(e)))
    return () => {
      gone = true
      check.current?.remove()
      check.current = null
    }
  }, [sitekey])

  // the panel opens out of the umbrella - after a password, or a passkey
  const enter = async () => {
    await openInto(mark.current, fetchSession(), async (x) => {
      applySession(x)
      await new Promise((ok) => setTimeout(ok, 0)) // let the panel render inside the transition
    }).catch(() => loadSession())
  }

  const withPasskey = async () => {
    setBusy(true)
    setErr('')
    try {
      await passkeySignIn()
      await enter()
    } catch (e) {
      setErr(passkeyError(e))
      setBusy(false)
    }
  }

  const submit = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const turnstile = sitekey && check.current ? await check.current.token() : ''
      const r = await post<{ kind?: 'admin' | 'user'; account?: Account; totp_required?: boolean }>('/api/login', {
        username: user.trim(),
        password: pass,
        code: needCode ? code.trim() : '',
        turnstile,
      })
      check.current?.reset() // a token works once
      if (r.totp_required) {
        setNeedCode(true)
        setBusy(false)
        return
      }
      setPass('')
      if (r.kind === 'user') {
        // a user, not the supervisor: their own page
        location.href = '/me'
        return
      }
      await enter()
    } catch (e) {
      check.current?.reset()
      setErr(errText(e))
      setBusy(false)
    }
  }

  return (
    <div class="login">
      <FaceSwitch class="face-corner" />
      {/* the language as a pill at the top, and the hour at the foot - shown by the looks that set the
          page that way (farewell.css); the others keep the language under the form */}
      <label class="login-lang">
        <Icon name="globe" size="sm" />
        <select value={lang} aria-label={t('Language')} onChange={(e) => void setLang(normalizeLang(e.currentTarget.value) || lang)}>
          {langs.map((l) => (
            <option value={l.id}>{l.name}</option>
          ))}
        </select>
      </label>
      <When />
      <div class="petals" aria-hidden="true">
        {Array.from({ length: 9 }, () => (
          <i />
        ))}
      </div>
      <form class="login-box fade-in" onSubmit={submit}>
        <div class="brand">
          <LogoMark mode="once" markRef={mark} />
          <span>{s.meta?.site_title || 'Rosélune'}</span>
        </div>
        <p class="lead">{needCode ? t('Two-factor sign-in') : t('Sign in to the panel')}</p>
        {s.meta?.maintenance && (
          <div class="callout warn" style="text-align:left">
            <Icon name="clock" size="sm" />
            <div>
              {s.meta.maintenance} {t('Only the supervisor can sign in now.')}
            </div>
          </div>
        )}
        {err && <ErrorBox error={err} />}
        {!needCode ? (
          <>
            <div class="field">
              <label for="u">{t('Username')}</label>
              <input id="u" class="input" autoComplete="username" value={user} onInput={(e) => setUser(e.currentTarget.value)} autoFocus required />
            </div>
            <div class="field">
              <label for="p">{t('Password')}</label>
              <input id="p" class="input" type="password" autoComplete="current-password" value={pass} onInput={(e) => setPass(e.currentTarget.value)} required />
            </div>
          </>
        ) : (
          <div class="field">
            <label for="c">{t('Two-factor code')}</label>
            <input
              id="c"
              class="input mono"
              inputMode="numeric"
              autoComplete="one-time-code"
              pattern="[0-9 ]{6,7}"
              maxLength={7}
              value={code}
              onInput={(e) => setCode(e.currentTarget.value)}
              autoFocus
              required
            />
            <div class="hint">{t('The 6-digit code from your authenticator app.')}</div>
          </div>
        )}
        <div ref={box} class="human-check" />
        {sitekey && (human === 'checking' || human === 'needs-you') && (
          <div class="hint" style="text-align:center;margin:2px 0 6px">
            {human === 'checking' ? t('Checking that you are a person…') : t('Please confirm you are a person above.')}
          </div>
        )}
        <button class="btn primary" style="width:100%;height:36px;margin-top:6px" disabled={busy}>
          {busy ? <span class="spin" /> : needCode ? t('Verify') : t('Sign in')}
        </button>
        {!needCode && passkeysWork() && (
          <>
            <div class="login-or">{t('or')}</div>
            <button type="button" class="btn" style="width:100%;height:36px" disabled={busy} onClick={withPasskey}>
              <Icon name="key" size="sm" />
              {t('Sign in with a passkey')}
            </button>
          </>
        )}
        {needCode && (
          <button
            type="button"
            class="btn ghost"
            style="width:100%;margin-top:8px"
            onClick={() => {
              setNeedCode(false)
              setCode('')
              setErr('')
            }}
          >
            {t('Back')}
          </button>
        )}
        <div class="login-seg" style="display:flex;justify-content:center;margin-top:16px">
          <Seg
            value={lang}
            onChange={(nextLang) => void setLang(nextLang)}
            label={t('Language')}
            options={langs.map((l) => [l.id, l.name])}
          />
        </div>
      </form>
    </div>
  )
}

// When is the hour at the sign-in's foot, by night, and the day's date, by day ("17 · xii · 2026"),
// kept to the minute.
const ROMAN = ['i', 'ii', 'iii', 'iv', 'v', 'vi', 'vii', 'viii', 'ix', 'x', 'xi', 'xii']
function When() {
  const [d, setD] = useState(() => new Date())
  useEffect(() => {
    const id = window.setInterval(() => setD(new Date()), 15000)
    return () => window.clearInterval(id)
  }, [])
  const two = (n: number) => String(n).padStart(2, '0')
  return (
    <div class="login-when" aria-hidden="true">
      <span class="login-date">{`${d.getDate()} · ${ROMAN[d.getMonth()]} · ${d.getFullYear()}`}</span>
      <span class="login-time">{`${two(d.getHours())}:${two(d.getMinutes())}`}</span>
    </div>
  )
}
