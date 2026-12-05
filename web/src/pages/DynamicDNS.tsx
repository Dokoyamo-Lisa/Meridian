import { useState } from 'preact/hooks'
import { CloudflareTest, CloudflareView, DynamicDNS, PanelAddress, Server, ago, get, post, put } from '../api'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { Check, ErrorBox, Field, Loading, ask, errText, toast, useAsync } from '../ui'

// Servers whose IP address changes (dynamic DNS) and servers with IPv6 only: the fields on the
// server forms, what the panel found about a name, the panel's own IPv6 address, and the Cloudflare
// token in Settings.

/** isName: the address is a domain name (not an IP address, not empty). */
export const isName = (a: string) => /[a-z]/i.test(a) && !a.includes(':') && a.includes('.')

/**
 * The address fields' note on the add and edit server forms: every server's address follows what its
 * agent reports - nothing to turn on - and a name of its own can be kept in Cloudflare by the panel.
 */
export function DynamicDNSFields(props: { address: string; cloudflare: boolean; setCloudflare: (v: boolean) => void }) {
  const cf = useAsync(() => get<CloudflareView>('/api/settings/cloudflare'), [])
  const tokenSet = !!cf.data?.token_set
  const name = isName(props.address.trim())
  return (
    <>
      <p class="faint" style="font-size:12px;margin:-4px 0 8px">
        {name
          ? t('A new IP address is followed by itself: when the agent reports one, users’ links, other servers’ proxy passes and traffic rules and forwards to it use it at once - and the panel checks that the name points at it.')
          : t('A new IP address is followed by itself: when the agent reports one, users’ links, other servers’ proxy passes and traffic rules and forwards to it use it at once.')}
      </p>
      {name && (
        <Check
          checked={props.cloudflare}
          onChange={props.setCloudflare}
          disabled={!tokenSet && !props.cloudflare}
          label={t('Keep the name pointing at this server with Cloudflare')}
          hint={
            tokenSet
              ? t("The panel sets the name's A and AAAA records whenever the server's addresses change (DNS only, never proxied). Leave it off if your router or another updater already does this.")
              : t('Needs a Cloudflare API token first: Settings › Dynamic DNS. Leave it off if your router or another updater keeps the name up to date.')
          }
        />
      )}
    </>
  )
}

/** Asks before the panel takes over a name's A and AAAA records in Cloudflare. */
export function confirmCloudflare(name: string): Promise<boolean> {
  return ask({
    title: t('Let the panel keep this name in Cloudflare?'),
    body: (
      <>
        <p style="margin-top:0">
          {t('The panel sets the A and AAAA records of')} <b class="mono">{name || t('the address')}</b> {t("to this server's addresses - replacing what they point at now - and removes its A or AAAA record whenever the server has no address of that kind.")}
        </p>
        <p style="margin-bottom:0">{t('Records are DNS only (not proxied, which would break the protocols). No other name in the zone is touched.')}</p>
      </>
    ),
    confirm: t('Keep it up to date'),
  })
}

/** What the panel found about a dynamic DNS name, on the server page. */
export function DynamicDNSCard(props: { server: Server }) {
  const d: DynamicDNS | undefined = props.server.dns
  if (!d) return null
  const problems = d.problems || []
  const cf = d.cloudflare
  return (
    <div class={`callout ${problems.length || cf?.state === 'failed' ? 'warn' : ''}`}>
      <Icon name="globe" size="sm" />
      <div class="grow">
        <b>{t('Dynamic DNS')} · </b>
        <span class="mono">{d.name}</span>
        {d.checked_at ? (
          <span class="faint">
            {' '}
            → {d.addrs.length ? d.addrs.join(', ') : t('no address')} · {t('checked {ago}', { ago: ago(d.checked_at) })}
          </span>
        ) : (
          <span class="faint"> · {t('not checked yet')}</span>
        )}
        {problems.length > 0 && (
          <ul style="margin:4px 0 0;padding-left:18px">
            {problems.map((p) => (
              <li>{p}</li>
            ))}
          </ul>
        )}
        {cf && (
          <div style="margin-top:4px">
            Cloudflare: {cf.state === 'ok' ? t('kept up to date') : cf.state === 'failed' ? <b>{t('the last update failed')}</b> : t('not updated yet')}
            {cf.message && <span class="faint"> · {cf.message}</span>}
            {cf.at ? <span class="faint"> · {ago(cf.at)}</span> : null}
          </div>
        )}
      </div>
    </div>
  )
}

/** The panel's own address has no IPv6: a server with IPv6 only cannot install its agent or report. */
export function PanelIPv6Note() {
  const a = useAsync(() => get<PanelAddress>('/api/panel-address'), [])
  if (!a.data?.note) return null
  return (
    <div class="callout warn">
      <Icon name="alert" size="sm" />
      <div class="grow">
        <b>{t('For servers with IPv6 only')}</b>
        <div>{a.data.note}</div>
      </div>
    </div>
  )
}

/** Settings › Dynamic DNS: the Cloudflare token (never shown again), and a test. */
export function DynamicDNSSettings() {
  const v = useAsync(() => get<CloudflareView>('/api/settings/cloudflare'), [])
  const [token, setToken] = useState('')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [test, setTest] = useState<CloudflareTest | null>(null)

  const save = async (value: string) => {
    if (!value) {
      const using = v.data?.servers || []
      const ok = await ask({
        title: t('Remove the Cloudflare token?'),
        body: (
          <p style="margin-top:0">
            {using.length
              ? t("The panel stops updating {names}: their records stay as they are now, and their links break when the server's address changes until you update the names yourself.", { names: using.join(', ') })
              : t('Nothing uses it now.')}
          </p>
        ),
        confirm: t('Remove'),
        danger: true,
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      v.set(await put<CloudflareView>('/api/settings/cloudflare', { token: value }))
      setToken('')
      setTest(null)
      toast(value ? t('Token saved') : t('Token removed'))
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const tryIt = async () => {
    setBusy(true)
    setErr('')
    try {
      setTest(await post<CloudflareTest>('/api/settings/cloudflare/test', { token: token.trim(), name: name.trim() }))
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  if (!v.data) return v.error ? <ErrorBox error={v.error} /> : <Loading />
  return (
    <div class="card pad" style="max-width:760px">
      <h3 style="margin-top:0">{t('Dynamic DNS')}</h3>
      <p class="muted" style="margin-top:0">
        {t("A server whose IP address changes is reached by its dynamic DNS name. If your router or another updater keeps that name up to date, nothing is needed here. Otherwise the panel can do it with Cloudflare: it sets the name's A and AAAA records whenever the server reports new addresses.")}
      </p>
      {err && <ErrorBox error={err} />}
      <Field
        label={v.data.token_set ? t('Cloudflare API token (saved - type a new one to replace it)') : t('Cloudflare API token')}
        hint={t("Cloudflare › My Profile › API Tokens › Create Token › the template “Edit zone DNS”, for the zones of your servers' names. The panel never shows it again.")}
      >
        <input class="input mono" type="password" value={token} onInput={(e) => setToken(e.currentTarget.value)} autoComplete="off" spellcheck={false} placeholder={v.data.token_set ? '••••••••' : ''} />
      </Field>
      <Field label={t('Name to check (optional)')} hint={t('Test asks Cloudflare whether the token can change this name, or the names of the servers that use it. Nothing is changed by a test.')}>
        <input class="input mono" value={name} onInput={(e) => setName(e.currentTarget.value)} placeholder="home.example.com" autoComplete="off" spellcheck={false} />
      </Field>
      <div class="row" style="gap:8px;flex-wrap:wrap">
        <button class="btn primary" disabled={busy || !token.trim()} onClick={() => save(token.trim())}>
          {t('Save token')}
        </button>
        <button class="btn" disabled={busy || (!token.trim() && !v.data.token_set)} onClick={tryIt}>
          {t('Test')}
        </button>
        {v.data.token_set && (
          <button class="btn ghost danger" disabled={busy} onClick={() => save('')}>
            {t('Remove token')}
          </button>
        )}
        {busy && <span class="spin" />}
      </div>
      {test && (
        <div class={`callout ${test.ok ? 'good' : 'warn'}`} style="margin-top:14px">
          <Icon name={test.ok ? 'check' : 'alert'} size="sm" />
          <div class="grow">
            <b>{test.message}</b>
            {test.names.length > 0 && (
              <ul style="margin:4px 0 0;padding-left:18px">
                {test.names.map((n) => (
                  <li>
                    <span class="mono">{n.name}</span>
                    {n.zone && <span class="faint"> · {t('zone {zone}', { zone: n.zone })}</span>}
                    {n.records.length > 0 && <span class="faint"> · {n.records.join(', ')}</span>}
                    {n.error && <div>{n.error}</div>}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}
      {v.data.servers.length > 0 && (
        <p class="faint" style="margin-bottom:0">
          {t('Kept up to date now: {servers}', { servers: v.data.servers.join(', ') })}
        </p>
      )}
    </div>
  )
}
