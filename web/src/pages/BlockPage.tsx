// The block page (internal/panel/blockpage.go): where a blocked site's web page goes once the
// supervisor turns it on - after the browser's certificate warning, since a server cannot show a
// site's own certificate. Security › Block page has it; the blocked-site lists of protocols and users
// take its kinds of sites (speed tests, torrent sites, gambling, adult sites) in one click.
import { useState } from 'preact/hooks'
import { BlockCategory, BlockKind, BlockPageView, get, put } from '../api'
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
  const [kinds, setKinds] = useState<Edit[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  if (res.error && !v) return <ErrorBox error={res.error} retry={res.reload} />
  if (!v) return <Loading />
  const s = v.settings
  const curURL = url ?? s.url
  const curReasons = reasons ?? s.reasons ?? {}
  const curKinds = kinds ?? v.categories.map(editOf)
  const dirty = url !== null || reasons !== null || kinds !== null
  const setKind = (i: number, k: Partial<Edit>) => setKinds(curKinds.map((x, j) => (j === i ? { ...x, ...k } : x)))

  const save = async (body: Record<string, unknown>, done: string) => {
    setBusy(true)
    setErr('')
    try {
      await put<BlockPageView>('/api/block-page', body)
      setUrl(null)
      setReasons(null)
      setKinds(null)
      cats = null // the blocked-site lists' buttons take the kinds as saved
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
        <h3 class="h" style="margin:22px 0 4px">{t('Kinds of site')}</h3>
        <p class="muted" style="margin-top:0">
          {t('The page tells blocked sites apart by these lists and says each kind’s reason. A protocol’s or user’s blocked sites take a kind in one click.')}
        </p>
        <div class="bk-list">
          {curKinds.map((k, i) => (
            <details class="bk" open={k.fresh}>
              <summary>
                <span class={'dot ' + (k.off ? '' : 'good')} />
                <b>{k.builtin ? categoryName({ id: k.id, name: k.name } as BlockCategory) : k.name || t('New kind')}</b>
                <span class="muted">{k.off ? t('Off') : tCount(lines(k.sites).length, '{n} site', '{n} sites')}</span>
              </summary>
              <div class="bk-body">
                {k.builtin ? (
                  <Check checked={!k.off} disabled={busy} onChange={(on) => setKind(i, { off: !on })} label={t('Tell these sites apart')} hint={t('Off: they count as other blocked sites.')} />
                ) : (
                  <Field label={t('Name')}>
                    <input class="input" value={k.name} maxLength={40} disabled={busy} onInput={(e) => setKind(i, { name: e.currentTarget.value })} />
                  </Field>
                )}
                <Field label={t('Sites, one a line')} hint={t('Each with its subdomains.')}>
                  <textarea class="input mono" rows={4} value={k.sites} disabled={busy || k.off} onInput={(e) => setKind(i, { sites: e.currentTarget.value })} />
                </Field>
                <Field label={t('What the page says')} hint={t('Empty: the built-in words, in the visitor’s language. Up to 300 characters.')}>
                  <textarea
                    class="input"
                    rows={2}
                    maxLength={300}
                    value={curReasons[k.id] || ''}
                    placeholder={k.builtin ? categoryReason({ id: k.id } as BlockCategory) : t('This site is blocked on this service.')}
                    disabled={busy}
                    onInput={(e) => setReasons({ ...curReasons, [k.id]: e.currentTarget.value })}
                  />
                </Field>
                <div class="row" style="gap:8px">
                  {k.builtin && k.defaults && lines(k.sites).join() !== k.defaults.join() && (
                    <button type="button" class="btn ghost sm" disabled={busy} onClick={() => setKind(i, { sites: (k.defaults || []).join('\n') })}>
                      {t('Its own sites again')}
                    </button>
                  )}
                  {!k.builtin && (
                    <button type="button" class="btn ghost sm danger" disabled={busy} onClick={() => setKinds(curKinds.filter((_, j) => j !== i))}>
                      <Icon name="trash" size="sm" />
                      {t('Remove')}
                    </button>
                  )}
                </div>
              </div>
            </details>
          ))}
        </div>
        <button
          type="button"
          class="btn sm"
          style="margin:10px 0 18px"
          disabled={busy || curKinds.filter((k) => !k.builtin).length >= 20}
          onClick={() => setKinds([...curKinds, { id: newID(curKinds), name: '', sites: '', off: false, builtin: false, fresh: true }])}
        >
          <Icon name="plus" size="sm" />
          {t('Add a kind of your own')}
        </button>
        <Field label={t('What the page says for other blocked sites')} hint={t('Empty: the built-in words, in the visitor’s language. Up to 300 characters.')}>
          <textarea
            class="input"
            rows={2}
            maxLength={300}
            value={curReasons[OTHER] || ''}
            placeholder={categoryReason({ id: OTHER } as BlockCategory)}
            disabled={busy}
            onInput={(e) => setReasons({ ...curReasons, [OTHER]: e.currentTarget.value })}
          />
        </Field>
        <div class="row" style="gap:8px;margin-top:4px">
          <button
            class="btn primary"
            disabled={busy || !dirty}
            onClick={() => void save({ url: curURL, reasons: keepReasons(curReasons, curKinds), ...(kinds ? { kinds: curKinds.map(kindOf) } : {}) }, t('Saved'))}
          >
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

// a kind of site as the form edits it: its sites as text, one a line
interface Edit {
  id: string
  name: string
  sites: string
  off: boolean
  builtin: boolean
  defaults?: string[]
  fresh?: boolean // added now: shown open
}

const lines = (text: string) => [...new Set(text.split(/[\s,]+/).map((x) => x.trim().toLowerCase()).filter(Boolean))]

function editOf(c: BlockCategory): Edit {
  return { id: c.id, name: c.builtin ? '' : c.name, sites: c.domains.join('\n'), off: c.off, builtin: c.builtin, defaults: c.defaults }
}

// kindOf is what the panel keeps for a kind: a built-in one's changes, or one of the supervisor's own
function kindOf(e: Edit): BlockKind {
  const sites = lines(e.sites)
  if (!e.builtin) return { id: e.id, name: e.name.trim(), add: sites }
  const own = e.defaults || []
  return { id: e.id, off: e.off, add: sites.filter((d) => !own.includes(d)), drop: own.filter((d) => !sites.includes(d)) }
}

// the words of kinds that are gone are not sent
function keepReasons(r: Record<string, string>, kinds: Edit[]) {
  const ids = new Set([OTHER, ...kinds.map((k) => k.id)])
  return Object.fromEntries(Object.entries(r).filter(([k]) => ids.has(k)))
}

// a new kind's name for the page's address (?c=): short, plain, not taken
function newID(kinds: Edit[]) {
  for (let n = 1; ; n++) if (!kinds.some((k) => k.id === `own-${n}`)) return `own-${n}`
}

// the block page's kinds of sites, asked once per page load
let cats: Promise<BlockCategory[]> | null = null
function categories(): Promise<BlockCategory[]> {
  if (!cats) cats = get<BlockPageView>('/api/block-page').then((v) => v.categories.filter((c) => !c.off && c.domains.length > 0)).catch(() => ((cats = null), []))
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
