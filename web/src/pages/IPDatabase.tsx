import { useState } from 'preact/hooks'
import { IPDatabaseView, get, put } from '../api'
import { t } from '../i18n.ts'
import { ErrorBox, Field, Seg, ask, errText, toast, useAsync, usePoll } from '../ui'

// Settings › Monitoring: where users' places come from - DB-IP, or IP2Location LITE with the token of a
// free account (never shown again).
export function IPDatabase() {
  const v = useAsync(() => get<IPDatabaseView>('/api/settings/ip-database'), [])
  const [pick, setPick] = useState<'dbip' | 'ip2location' | null>(null)
  const [token, setToken] = useState('')
  const [codes, setCodes] = useState<[string, string] | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const d = v.data
  usePoll(() => {
    if (d?.loading) void v.reload()
  }, 3000)
  if (!d) return v.error ? <ErrorBox error={v.error} /> : null
  const source = pick ?? (d.token_set ? 'ip2location' : 'dbip')

  const save = async (value?: string) => {
    setBusy(true)
    setErr('')
    try {
      const next = await put<IPDatabaseView>('/api/settings/ip-database', { ...(value === undefined ? {} : { token: value }), ...(codes ? { city_code: codes[0], asn_code: codes[1] } : {}) })
      v.set(next)
      setToken('')
      setPick(null)
      setCodes(null)
      toast(value === undefined ? t('Saved') : value ? t('Token saved') : t('Token removed'))
      if (value !== '') setTimeout(() => void v.reload(), 1500)
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const choose = async (to: 'dbip' | 'ip2location') => {
    if (to === 'dbip' && d.token_set) {
      if (await ask({ title: t('Use DB-IP again?'), body: t('The IP2Location token and its database are removed from the panel.'), confirm: t('Use DB-IP') })) await save('')
      return
    }
    setPick(to)
  }
  return (
    <div style="margin-top:12px">
      <Field
        label={t('Where users’ IP addresses are')}
        hint={t('For the country, city and network shown beside users’ addresses. Country rules and servers’ places always use DB-IP.')}
      >
        <Seg<'dbip' | 'ip2location'>
          value={source}
          onChange={(x) => void choose(x)}
          options={[
            ['dbip', 'DB-IP'],
            ['ip2location', 'IP2Location LITE'],
          ]}
        />
      </Field>
      {source === 'ip2location' && (
        <>
          <Field
            label={d.token_set ? t('IP2Location download token (saved - type a new one to replace it)') : t('IP2Location download token')}
            hint={t('Free: make an account at ip2location.com and copy the token from its Download page. What it does not know comes from DB-IP.')}
          >
            <span class="row" style="gap:8px">
              <input class="input mono grow" type="password" value={token} onInput={(e) => setToken(e.currentTarget.value)} autoComplete="off" spellcheck={false} placeholder={d.token_set ? '••••••••' : ''} />
              <button type="button" class="btn" disabled={busy || (!token.trim() && !(codes && d.token_set))} onClick={() => void save(token.trim() || undefined)}>
                {t('Save')}
              </button>
            </span>
          </Field>
          <details class="adv" open={!!codes || !!d.error}>
            <summary>{t('Database codes')}</summary>
            <div class="inline-fields">
              <Field label={t('Places (DB11 LITE, MMDB)')} hint={t('As your account’s Download page lists them.')}>
                <input class="input mono" value={codes?.[0] ?? d.city_code} onInput={(e) => setCodes([e.currentTarget.value, codes?.[1] ?? d.asn_code])} autoComplete="off" spellcheck={false} />
              </Field>
              <Field label={t('Networks (ASN LITE, MMDB)')}>
                <input class="input mono" value={codes?.[1] ?? d.asn_code} onInput={(e) => setCodes([codes?.[0] ?? d.city_code, e.currentTarget.value])} autoComplete="off" spellcheck={false} />
              </Field>
            </div>
          </details>
          {d.token_set && (
            <p class={d.error && !d.loading ? '' : 'faint'} style="font-size:12px;margin:0 0 8px">
              {d.loading ? t('Downloading the database…') : d.error || (d.source === 'ip2location' ? t('In use: the release of {date}', { date: d.date || '' }) : t('Waiting for the first download'))}
            </p>
          )}
        </>
      )}
      {err && <ErrorBox error={err} />}
    </div>
  )
}
