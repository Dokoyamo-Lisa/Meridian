// The block page (internal/panel/blockpage.go): where a blocked site's web page goes once the
// supervisor turns it on - after the browser's certificate warning, since a server cannot show a
// site's own certificate. Settings › Security has it; the blocked-site lists of protocols and users
// take its kinds of sites (speed tests, torrent sites, gambling, adult sites) in one click.
import { useState } from 'preact/hooks'
import { BlockCategory, BlockPageView, get, put } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Check, ErrorBox, Field, Loading, ask, errText, toast, useAsync } from '../ui'

const OTHER = 'other'

// categoryName is a category's name in the page's language (the panel's own kinds; any other by its name)
function categoryName(c: BlockCategory) {
  switch (c.id) {
    case 'speedtest':
      return t('Speed tests')
    case 'torrent':
      return t('Torrent sites')
    case 'gambling':
      return t('Gambling')
    case 'adult':
      return t('Adult sites')
  }
  return c.name
}

// categoryReason is what the built-in page says for a kind by default, in the page's language
function categoryReason(c: BlockCategory) {
  switch (c.id) {
    case OTHER:
      return t('This site is blocked on this service.')
    case 'speedtest':
      return t('Speed tests are not allowed on this service: a test uses up, in a few seconds, bandwidth everyone shares - which goes against fair use.')
    case 'torrent':
      return t('Torrent sites are blocked on this service: file sharing takes a large share of the bandwidth everyone shares, and copyright complaints can get the server shut down.')
    case 'gambling':
      return t('Gambling sites are not allowed on this service.')
    case 'adult':
      return t('Adult sites are not allowed on this service.')
  }
  return c.reason
}

export function BlockPageSettings(props: { n: string }) {
  const res = useAsync(() => get<BlockPageView>('/api/block-page'), [])
  const v = res.data
  const [url, setUrl] = useState<string | null>(null)
  const [reasons, setReasons] = useState<Record<string, string> | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  if (res.error && !v) return <ErrorBox error={res.error} retry={res.reload} />
  if (!v) return <Loading />
  const s = v.settings
  const curURL = url ?? s.url
  const curReasons = reasons ?? s.reasons ?? {}
  const dirty = url !== null || reasons !== null

  const save = async (body: Record<string, unknown>, done: string) => {
    setBusy(true)
    setErr('')
    try {
      await put<BlockPageView>('/api/block-page', body)
      setUrl(null)
      setReasons(null)
      toast(done)
      await res.reload()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const turn = async (on: boolean) => {
    if (on) {
      const ok = await ask({
        title: t('Send blocked web pages to the block page?'),
        body: (
          <>
            <p style="margin-top:0">
              {t('When a user opens a blocked site in a browser, the server answers instead of the site. A server cannot show a site’s own certificate, so the browser first warns that the connection is not private. Only a user who goes on past the warning sees your page.')}
            </p>
            <p>{t('With the built-in page, a user whose device is the only one online from its address also sees their own usage and end date there - nobody else’s.')}</p>
            <p class="muted" style="margin-bottom:0">
              {t('Users who decline, apps, sites the browser knows must be secure (most large sites) and servers with an older agent stay blocked as before. Nothing is passed on to the blocked sites, and what users asked for is not kept.')}
            </p>
          </>
        ),
        confirm: t('Turn it on'),
      })
      if (!ok) return
    }
    await save({ on, confirm: on }, on ? t('The block page is on') : t('The block page is off: blocked sites are only blocked'))
  }

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{t('Block page')}</h2>
        <span class="pm">{s.on ? <span class="badge good">{t('On')}</span> : <span class="badge">{t('Off')}</span>}</span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('Sites you block on a protocol or for a user are cut off. With the block page, opening one in a browser leads - after the browser’s certificate warning - to a page that says why, such as “speed tests break fair use”.')}
      </p>
      {err && <ErrorBox error={err} />}
      {!v.page_url && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('The panel’s public address is not https, so its built-in page cannot be used. Set an https address in General, or give a page of your own below.')}</div>
        </div>
      )}
      {v.waiting.length > 0 && (
        <div class="callout">
          <Icon name="info" size="sm" />
          <div>{t('Needs agent 1.7.0: on {list} blocked sites are only blocked until their agent is upgraded.', { list: v.waiting.join(', ') })}</div>
        </div>
      )}
      <Check
        checked={s.on}
        disabled={busy || (!s.on && !v.page_url)}
        onChange={(on) => void turn(on)}
        label={t('Send blocked web pages to the block page')}
        hint={v.page_url ? t('They go to {url}', { url: v.page_url }) : t('Needs an https page first')}
      />
      <div style="margin-top:12px">
        <Field label={t('Your own page (optional)')} hint={t('An https address. Empty: the panel’s built-in page, which shows the reasons below in the visitor’s language. Your own page never learns who the visitor is.')}>
          <input class="input mono" value={curURL} placeholder="https://example.com/blocked" disabled={busy} onInput={(e) => setUrl(e.currentTarget.value)} />
        </Field>
        {[...v.categories, { id: OTHER, name: '', domains: [], reason: '' } as BlockCategory].map((c) => (
          <Field
            label={c.id === OTHER ? t('What the page says for other blocked sites') : t('What the page says for {name} ({n} sites)', { name: categoryName(c), n: c.domains.length })}
            hint={t('Empty: the built-in words, in the visitor’s language. Up to 300 characters.')}
          >
            <textarea
              class="input"
              rows={2}
              maxLength={300}
              value={curReasons[c.id] || ''}
              placeholder={categoryReason(c)}
              disabled={busy}
              onInput={(e) => setReasons({ ...curReasons, [c.id]: e.currentTarget.value })}
            />
          </Field>
        ))}
        <div class="row" style="gap:8px;margin-top:4px">
          <button class="btn primary" disabled={busy || !dirty} onClick={() => void save({ url: curURL, reasons: curReasons }, t('Saved'))}>
            {t('Save')}
          </button>
          {v.page_url && (
            <a class="btn ghost" href={`${v.page_url}${v.page_url.includes('?') ? '&' : '?'}c=speedtest`} target="_blank" rel="noopener noreferrer">
              <Icon name="external" size="sm" />
              {t('Preview')}
            </a>
          )}
        </div>
      </div>
    </section>
  )
}

// the block page's kinds of sites, asked once per page load
let cats: Promise<BlockCategory[]> | null = null
function categories(): Promise<BlockCategory[]> {
  if (!cats) cats = get<BlockPageView>('/api/block-page').then((v) => v.categories).catch(() => ((cats = null), []))
  return cats
}

// AddCategory adds a kind of site's domains (speed tests ...) to a blocked-site list written as text.
export function AddCategory(props: { text: string; onChange: (text: string) => void; disabled?: boolean }) {
  const list = useAsync(categories, [])
  const have = new Set(props.text.split(/[\s,]+/).filter(Boolean).map((x) => x.toLowerCase()))
  return (
    <div class="row wrap" style="gap:6px;margin:-4px 0 10px">
      {(list.data || []).map((c) => {
        const missing = c.domains.filter((d) => !have.has(d))
        return (
          <button
            type="button"
            class="btn sm"
            disabled={props.disabled || missing.length === 0}
            title={c.domains.join(', ')}
            onClick={() => {
              const base = props.text.trim()
              props.onChange((base ? base + '\n' : '') + missing.join('\n'))
            }}
          >
            <Icon name="plus" size="sm" />
            {missing.length === 0 ? t('{name}: all added', { name: categoryName(c) }) : tCount(missing.length, 'Add {name} ({n} site)', 'Add {name} ({n} sites)', { name: categoryName(c) })}
          </button>
        )
      })}
    </div>
  )
}
