// Shared building blocks: data hooks, dialogs, toasts, form controls, copy, QR codes and charts.

import type { ComponentChildren, RefObject } from 'preact'
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks'
import qrcode from 'qrcode-generator'
import { ago, bytes, dateTime } from './api'
import { cachedGet, onAnswer, peek } from './cache'
import { intlLocale, t } from './i18n.ts'
import { Icon, LogoMark } from './icons'

// ---------------------------------------------------------------- data hooks

export interface Async<T> {
  data: T | undefined
  error: string
  loading: boolean
  reload: () => Promise<void>
  set: (v: T) => void
}

// useAsync loads data and keeps the last good value while reloading.
export function useAsync<T>(fn: () => Promise<T>, deps: unknown[] = []): Async<T> {
  const [data, setData] = useState<T | undefined>(undefined)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const gen = useRef(0) // what deps the data is for: a result for older deps is dropped
  const fnRef = useRef(fn)
  fnRef.current = fn
  const inflight = useRef<Promise<void> | null>(null)
  const again = useRef(false)
  // One request at a time: a reload while one is under way asks for one more after it, and every answer
  // that arrives is shown. (Answering only the newest request, as before, showed nothing at all when
  // polls came faster than answers - the live view with a distant panel.)
  const reload = useCallback((): Promise<void> => {
    if (inflight.current) {
      again.current = true
      return inflight.current
    }
    const p = (async () => {
      try {
        do {
          again.current = false
          const my = gen.current
          setLoading(true)
          try {
            const v = await fnRef.current()
            if (my === gen.current) {
              setData(v)
              setError('')
            }
          } catch (e) {
            if (my === gen.current) setError(errText(e))
          }
        } while (again.current)
      } finally {
        inflight.current = null
        setLoading(false)
      }
    })()
    inflight.current = p
    return p
  }, [])
  useEffect(() => {
    gen.current++
    void reload()
  }, deps)
  return { data, error, loading, reload, set: setData }
}

// useResource is useAsync for one API address, through the shared cache (cache.ts): a page opened
// again draws at once what it showed before and refreshes it behind; every component asking for the
// same address at the same time shares one request, and hears the answers the others get. fresh (ms)
// is how old a cached answer may be before opening asks again (0: always ask). A null path loads nothing.
export function useResource<T>(path: string | null, fresh = 0): Async<T> {
  const [data, setData] = useState<T | undefined>(() => (path ? peek<T>(path) : undefined))
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(!!path)
  const cur = useRef(path)
  cur.current = path
  const load = useCallback(
    async (maxAge: number) => {
      const my = cur.current
      if (!my) return
      setLoading(true)
      try {
        const v = await cachedGet<T>(my, maxAge)
        if (cur.current === my) {
          setData(v)
          setError('')
        }
      } catch (e) {
        if (cur.current === my) setError(errText(e))
      } finally {
        if (cur.current === my) setLoading(false)
      }
    },
    [],
  )
  useEffect(() => {
    if (!path) return
    setData(peek<T>(path))
    void load(fresh)
    return onAnswer(path, (v) => {
      if (cur.current === path) setData(v as T)
    })
  }, [path])
  const reload = useCallback(() => load(0), [load])
  return { data, error, loading, reload, set: setData }
}

// useNear says whether an element is on the screen or close to it (margin), for sections that load
// and refresh only when someone can see them. Once is true when it should stay true after the first time.
export function useNear<T extends Element>(margin = '200px', once = false): [RefObject<T | null>, boolean] {
  const ref = useRef<T>(null)
  const [near, setNear] = useState(typeof IntersectionObserver === 'undefined')
  useEffect(() => {
    const el = ref.current
    if (!el || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver(
      (es) => {
        const on = es.some((e) => e.isIntersecting)
        if (on && once) {
          setNear(true)
          io.disconnect()
        } else setNear(on)
      },
      { rootMargin: margin + ' 0px' },
    )
    io.observe(el)
    return () => io.disconnect()
  }, [margin, once])
  return [ref, near]
}

// Defer draws its children only once they come near the screen: what is further down a page loads
// after what is at the top (and not at all when nobody scrolls there). height keeps the place.
export function Defer(props: { children: () => ComponentChildren; height?: number; class?: string }) {
  const [ref, near] = useNear<HTMLDivElement>('300px', true)
  return (
    <div ref={ref} class={props.class} style={near ? undefined : { minHeight: (props.height ?? 160) + 'px' }}>
      {near ? props.children() : <Skeleton lines={3} />}
    </div>
  )
}

// Skeleton holds the place of what is loading: grey lines in the shape of the content, not a spinner.
export function Skeleton(props: { lines?: number; height?: number; class?: string }) {
  const n = props.lines ?? 3
  return (
    <div class={'sk-wrap ' + (props.class || '')} aria-busy="true" role="status">
      <span class="sr-only">{t('Loading')}</span>
      {props.height ? (
        <i class="sk" style={{ height: props.height + 'px' }} />
      ) : (
        Array.from({ length: n }, (_, i) => <i class="sk" style={{ width: i === n - 1 ? '62%' : i % 2 ? '86%' : '100%' }} />)
      )}
    </div>
  )
}

// PAGE is how many rows a long list loads or draws first, and adds each time it is scrolled to the end.
export const PAGE = 20

export interface Paged<T> {
  rows: T[] | undefined
  error: string
  loading: boolean
  done: boolean
  more: () => void
  reload: () => void
  set: (rows: T[]) => void
}

// usePaged loads a list a page at a time: the first PAGE rows, then the next page each time <More>
// comes into view. load gets the offset, the page's size and the last row loaded (for lists paged by
// id, like events). A page shorter than asked for is the last one.
export function usePaged<T>(load: (offset: number, limit: number, last: T | undefined) => Promise<T[]>, deps: unknown[] = [], size = PAGE): Paged<T> {
  const [rows, setRows] = useState<T[] | undefined>(undefined)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [done, setDone] = useState(false)
  const gen = useRef(0)
  const busy = useRef(false)
  const cur = useRef<T[] | undefined>(undefined)
  const loadRef = useRef(load)
  loadRef.current = load
  const fetchPage = useCallback(async (fresh: boolean) => {
    if (busy.current && !fresh) return
    const my = fresh ? ++gen.current : gen.current
    if (fresh) cur.current = undefined
    const have = cur.current || []
    busy.current = true
    setLoading(true)
    try {
      const page = await loadRef.current(have.length, size, have[have.length - 1])
      if (my !== gen.current) return
      cur.current = [...have, ...page]
      setRows(cur.current)
      setDone(page.length < size)
      setError('')
    } catch (e) {
      if (my === gen.current) setError(errText(e))
    } finally {
      if (my === gen.current) {
        busy.current = false
        setLoading(false)
      }
    }
  }, [size])
  useEffect(() => {
    setRows(undefined)
    setDone(false)
    void fetchPage(true)
  }, deps)
  const more = useCallback(() => {
    if (!done && !error) void fetchPage(false)
  }, [done, error, fetchPage])
  const reload = useCallback(() => void fetchPage(true), [fetchPage])
  const set = useCallback((v: T[]) => {
    cur.current = v
    setRows(v)
  }, [])
  return { rows, error, loading, done, more, reload, set }
}

// useShown draws a long list that is already loaded a page at a time: how many rows to draw, and
// more() to draw the next page (from <More>). It starts over when deps change.
export function useShown(deps: unknown[] = [], size = PAGE): [number, () => void] {
  const [n, setN] = useState(size)
  useEffect(() => setN(size), deps)
  return [n, useCallback(() => setN((v) => v + size), [size])]
}

// More sits under a list that grows as it is scrolled: when it comes near the screen it asks for the
// next page. at (the rows there are now) makes it look again after each page, in case the list is
// still shorter than the screen.
export function More(props: { onMore: () => void; done: boolean; loading?: boolean; at: number }) {
  const ref = useRef<HTMLDivElement>(null)
  const cb = useRef(props.onMore)
  cb.current = props.onMore
  useEffect(() => {
    const el = ref.current
    if (!el || props.done || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver((es) => es.some((e) => e.isIntersecting) && cb.current(), { rootMargin: '400px 0px' })
    io.observe(el)
    return () => io.disconnect()
  }, [props.done, props.at])
  if (props.done) return null
  return (
    <div ref={ref} class="muted" style="text-align:center;padding:12px 0;font-size:12.5px">
      {props.loading ? t('Loading…') : (
        <button class="btn sm ghost" onClick={() => cb.current()}>
          {t('Show more')}
        </button>
      )}
    </div>
  )
}

// How often pages refresh what changes slowly or matters less: SECONDARY (health, protocols, the
// users list, access, plugins, ping, server charts) every 5 minutes, EVENTS (event lists and
// certificates) every half hour. Live data follows the agents' reports (useLivePace); every page
// reloads on opening and after its own actions.
export const SECONDARY = 5 * 60_000
export const EVENTS = 30 * 60_000

// usePoll calls fn every ms while the tab is visible.
export function usePoll(fn: () => void, ms: number, deps: unknown[] = []) {
  const ref = useRef(fn)
  ref.current = fn
  useEffect(() => {
    let t: number | undefined
    const tick = () => {
      if (document.visibilityState === 'visible') ref.current()
    }
    const start = () => {
      stop()
      t = window.setInterval(tick, ms)
    }
    const stop = () => {
      if (t !== undefined) window.clearInterval(t)
      t = undefined
    }
    const vis = () => {
      if (document.visibilityState === 'visible') {
        ref.current()
        start()
      } else stop()
    }
    start()
    document.addEventListener('visibilitychange', vis)
    return () => {
      stop()
      document.removeEventListener('visibilitychange', vis)
    }
  }, [ms, ...deps])
}

export function errText(e: unknown): string {
  const m = e instanceof Error ? e.message : String(e)
  // the API words its errors as sentences without the capital: add it
  return m ? m[0].toUpperCase() + m.slice(1) : m
}

// ---------------------------------------------------------------- toasts

interface ToastItem {
  id: number
  text: string
  err: boolean
}
let toastSeq = 0
let toastList: ToastItem[] = []
const toastSubs = new Set<(l: ToastItem[]) => void>()

function pushToast(text: string, err: boolean) {
  const t = { id: ++toastSeq, text, err }
  toastList = [...toastList.slice(-3), t]
  toastSubs.forEach((f) => f(toastList))
  window.setTimeout(() => {
    toastList = toastList.filter((x) => x.id !== t.id)
    toastSubs.forEach((f) => f(toastList))
  }, err ? 6000 : 2600)
}

export const toast = (text: string) => pushToast(text, false)
export const toastError = (e: unknown) => pushToast(errText(e), true)

export function Toasts() {
  const [list, setList] = useState<ToastItem[]>(toastList)
  useEffect(() => {
    toastSubs.add(setList)
    return () => {
      toastSubs.delete(setList)
    }
  }, [])
  return (
    <div class="toasts" role="status" aria-live="polite">
      {list.map((t) => (
        <div key={t.id} class={'toast' + (t.err ? ' err' : '')}>
          <Icon name={t.err ? 'alert' : 'check'} size="sm" />
          {t.text}
        </div>
      ))}
    </div>
  )
}

// run executes an action, reporting failure as a toast. It returns whether it succeeded.
export async function run(fn: () => Promise<unknown>, ok?: string): Promise<boolean> {
  try {
    await fn()
    if (ok) toast(ok)
    return true
  } catch (e) {
    toastError(e)
    return false
  }
}

// ---------------------------------------------------------------- modal & confirm

// openModals are the dialogs open now, the newest last: only that one handles Escape and Tab.
const openModals: symbol[] = []

export function Modal(props: {
  title: ComponentChildren
  onClose: () => void
  children: ComponentChildren
  footer?: ComponentChildren
  wide?: boolean
  class?: string // extra class on the dialog, e.g. for its width
  // dismissable: false keeps the dialog open on outside clicks (used while showing a secret once)
  dismissable?: boolean
}) {
  const box = useRef<HTMLDivElement>(null)
  const onClose = useRef(props.onClose)
  onClose.current = props.onClose
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null
    const el = box.current
    const me = Symbol()
    openModals.push(me)
    const first = el?.querySelector<HTMLElement>('input:not([type=hidden]):not([disabled]), select, textarea, [data-autofocus]')
    ;(first || el)?.focus()
    const key = (e: KeyboardEvent) => {
      // a confirmation opened from a dialog takes the keys first: Escape closes it alone
      if (openModals[openModals.length - 1] !== me) return
      if (e.key === 'Escape') {
        e.stopPropagation()
        onClose.current()
      }
      if (e.key === 'Tab' && el) {
        const f = Array.from(el.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])'))
        if (f.length === 0) return
        const a = f[0], z = f[f.length - 1]
        if (e.shiftKey && document.activeElement === a) {
          e.preventDefault()
          z.focus()
        } else if (!e.shiftKey && document.activeElement === z) {
          e.preventDefault()
          a.focus()
        }
      }
    }
    document.addEventListener('keydown', key, true)
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', key, true)
      const i = openModals.indexOf(me)
      if (i >= 0) openModals.splice(i, 1)
      if (!openModals.length) document.body.style.overflow = ''
      prev?.focus?.()
    }
  }, [])
  return (
    <div
      class="scrim"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && props.dismissable !== false) props.onClose()
      }}
    >
      <div class={'modal' + (props.wide ? ' wide' : '') + (props.class ? ' ' + props.class : '')} role="dialog" aria-modal="true" ref={box} tabIndex={-1}>
        <div class="modal-head">
          <h3>{props.title}</h3>
          <button type="button" class="icon-btn" aria-label={t('Close')} onClick={props.onClose}>
            <Icon name="close" />
          </button>
        </div>
        <div class="modal-body">{props.children}</div>
        {props.footer && <div class="modal-foot">{props.footer}</div>}
      </div>
    </div>
  )
}

export interface ConfirmOpts {
  title: string
  body: ComponentChildren
  confirm?: string
  danger?: boolean
  // typed: the user must type this word to enable the button (for irreversible actions)
  typed?: string
}

let confirmHost: ((o: ConfirmOpts, done: (ok: boolean) => void) => void) | null = null

// ask shows a confirmation dialog and resolves to the answer.
export function ask(o: ConfirmOpts): Promise<boolean> {
  return new Promise((resolve) => {
    if (!confirmHost) return resolve(window.confirm(o.title))
    confirmHost(o, resolve)
  })
}

export function DialogHost() {
  const [cur, setCur] = useState<{ o: ConfirmOpts; done: (ok: boolean) => void } | null>(null)
  const [typed, setTyped] = useState('')
  useEffect(() => {
    confirmHost = (o, done) => {
      setTyped('')
      setCur({ o, done })
    }
    return () => {
      confirmHost = null
    }
  }, [])
  if (!cur) return null
  const close = (ok: boolean) => {
    cur.done(ok)
    setCur(null)
  }
  const blocked = !!cur.o.typed && typed.trim() !== cur.o.typed
  return (
    <Modal
      title={cur.o.title}
      onClose={() => close(false)}
      footer={
        <>
          <button type="button" class="btn ghost" onClick={() => close(false)}>
            {t('Cancel')}
          </button>
          <button type="button" class={'btn ' + (cur.o.danger ? 'danger' : 'primary')} disabled={blocked} onClick={() => close(true)} data-autofocus>
            {cur.o.confirm || t('Confirm')}
          </button>
        </>
      }
    >
      <div class="confirm-body">{cur.o.body}</div>
      {cur.o.typed && (
        <div class="field" style="margin-top:14px">
          <label>
            {t('Type')} <b class="mono">{cur.o.typed}</b> {t('to confirm')}
          </label>
          <input class="input" value={typed} onInput={(e) => setTyped(e.currentTarget.value)} autoComplete="off" spellcheck={false} />
        </div>
      )}
    </Modal>
  )
}

// ---------------------------------------------------------------- menu

export function Menu(props: { label: string; icon?: string; children: ComponentChildren; button?: ComponentChildren }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const off = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const key = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', off)
    document.addEventListener('keydown', key)
    return () => {
      document.removeEventListener('mousedown', off)
      document.removeEventListener('keydown', key)
    }
  }, [open])
  return (
    <div class="menu-wrap" ref={ref}>
      {props.button ? (
        <button type="button" class="btn" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          {props.button}
        </button>
      ) : (
        <button type="button" class="icon-btn" aria-label={props.label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Icon name={props.icon || 'more'} />
        </button>
      )}
      {open && (
        <div class="menu" role="menu" onClick={() => setOpen(false)}>
          {props.children}
        </div>
      )}
    </div>
  )
}

// ---------------------------------------------------------------- controls

export function Toggle(props: { on: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      class="toggle"
      role="switch"
      aria-checked={props.on}
      aria-label={props.label}
      disabled={props.disabled}
      onClick={() => props.onChange(!props.on)}
    />
  )
}

export function Seg<T extends string | number>(props: { value: T; options: [T, string][]; onChange: (v: T) => void; label?: string }) {
  return (
    <div class="seg" role="group" aria-label={props.label}>
      {props.options.map(([v, l]) => (
        <button type="button" key={String(v)} aria-pressed={props.value === v} onClick={() => props.onChange(v)}>
          {l}
        </button>
      ))}
    </div>
  )
}

/** One part of a long form: a line that says what it holds, opened to change it. */
export function Part(props: { title: string; said: ComponentChildren; open: boolean; onToggle: () => void; children: ComponentChildren }) {
  return (
    <section class="pt">
      <button type="button" aria-expanded={props.open} onClick={props.onToggle}>
        <b>{props.title}</b>
        {!props.open && <span>{props.said}</span>}
        {props.open && <span />}
        <Icon name="chevron" size="sm" />
      </button>
      {props.open && <div class="pt-body">{props.children}</div>}
    </section>
  )
}

export function Tabs<T extends string>(props: { value: T; tabs: [T, string, number?][]; onChange: (v: T) => void }) {
  // on a narrow screen the strip scrolls: the chosen tab is kept in view
  const strip = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = strip.current
    const on = el?.querySelector<HTMLElement>('[aria-selected="true"]')
    if (!el || !on || el.scrollWidth <= el.clientWidth) return
    const left = on.offsetLeft - el.offsetLeft
    if (left < el.scrollLeft || left + on.offsetWidth > el.scrollLeft + el.clientWidth) el.scrollLeft = Math.max(0, left - 24)
  }, [props.value])
  // the line under the chosen tab slides to the next one rather than jumping
  const [ink, setInk] = useState<{ x: number; w: number } | null>(null)
  useLayoutEffect(() => {
    const el = strip.current
    if (!el) return
    const place = () => {
      const on = el.querySelector<HTMLElement>('[aria-selected="true"]')
      setInk(on ? { x: on.offsetLeft + 12, w: Math.max(0, on.offsetWidth - 24) } : null)
    }
    place()
    const ro = new ResizeObserver(place)
    ro.observe(el)
    return () => ro.disconnect()
  }, [props.value, props.tabs.map((x) => x[1]).join('|')])
  return (
    // nav: a page's own sections, which the sidebar lists on wide screens - the strip shows on narrow ones only
    <div class={'tabs' + (ink ? ' inked' : '')} role="tablist" ref={strip}>
      {props.tabs.map(([v, l, n]) => (
        <button type="button" role="tab" key={v} aria-selected={props.value === v} onClick={() => props.onChange(v)}>
          {l}
          {n !== undefined && <span class="count">{n}</span>}
        </button>
      ))}
      {ink && <i class="tabs-ink" aria-hidden="true" style={{ width: ink.w + 'px', transform: `translateX(${ink.x}px)` }} />}
    </div>
  )
}

export function Field(props: { label: ComponentChildren; hint?: ComponentChildren; children: ComponentChildren; class?: string }) {
  // the label names its control (and the hint describes it) for screen readers, and a click on the
  // label goes to the field
  const id = useId()
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const ctl = box.current?.querySelector<HTMLElement>('input, select, textarea, [role=group]')
    const label = box.current?.querySelector<HTMLLabelElement>(':scope > label')
    if (!ctl || !label) return
    if (!ctl.hasAttribute('aria-label')) ctl.setAttribute('aria-labelledby', label.id)
    if (props.hint) ctl.setAttribute('aria-describedby', id + '-h')
    else ctl.removeAttribute('aria-describedby')
    if (ctl.matches('input, select, textarea')) {
      if (!ctl.id) ctl.id = id + '-c'
      label.htmlFor = ctl.id
    }
  })
  return (
    <div class={'field ' + (props.class || '')} ref={box}>
      <label id={id + '-l'}>{props.label}</label>
      {props.children}
      {props.hint && (
        <div class="hint" id={id + '-h'}>
          {props.hint}
        </div>
      )}
    </div>
  )
}

export function Check(props: { checked: boolean; onChange: (v: boolean) => void; label: ComponentChildren; hint?: ComponentChildren; disabled?: boolean }) {
  return (
    <label class="check">
      <input type="checkbox" checked={props.checked} disabled={props.disabled} onChange={(e) => props.onChange(e.currentTarget.checked)} />
      <span>
        <b>{props.label}</b>
        {props.hint && <span class="hint">{props.hint}</span>}
      </span>
    </label>
  )
}

export function Search(props: { value: string; onInput: (v: string) => void; placeholder?: string }) {
  return (
    <div class="search">
      <Icon name="search" size="sm" />
      <input
        class="input"
        type="search"
        value={props.value}
        placeholder={props.placeholder || t('Search')}
        aria-label={props.placeholder || t('Search')}
        onInput={(e) => props.onInput(e.currentTarget.value)}
      />
    </div>
  )
}

// ---------------------------------------------------------------- copy, code, QR

export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    let ok = false
    try {
      ok = document.execCommand('copy')
    } catch {
      ok = false
    }
    ta.remove()
    return ok
  }
}

export function CopyButton(props: { text: string; label?: string; small?: boolean; asButton?: boolean }) {
  const [done, setDone] = useState(false)
  const click = async (e: Event) => {
    e.stopPropagation()
    if (await copyText(props.text)) {
      setDone(true)
      window.setTimeout(() => setDone(false), 1400)
    } else toastError(t('Copy failed - select the text and copy it manually'))
  }
  if (props.asButton)
    return (
      <button type="button" class={'btn' + (props.small ? ' sm' : '')} onClick={click}>
        <Icon name={done ? 'check' : 'copy'} size="sm" />
        {done ? t('Copied') : props.label || t('Copy')}
      </button>
    )
  return (
    <button type="button" class={'icon-btn' + (props.small ? ' sm' : '')} onClick={click} aria-label={props.label || t('Copy')} title={props.label || t('Copy')}>
      <Icon name={done ? 'check' : 'copy'} size="sm" />
    </button>
  )
}

export function Code(props: { text: string; pre?: boolean; label?: string }) {
  const Tag = props.pre ? 'pre' : 'div'
  return (
    <Tag class="code">
      {props.text}
      <CopyButton text={props.text} label={props.label || t('Copy')} small />
    </Tag>
  )
}

// QR draws a QR code as SVG rectangles - no HTML injection, no canvas.
export function QR(props: { text: string; size?: number }) {
  const cells = useMemo(() => {
    try {
      const q = qrcode(0, props.text.length > 600 ? 'L' : 'M')
      q.addData(props.text)
      q.make()
      const n = q.getModuleCount()
      let d = ''
      for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (q.isDark(y, x)) d += `M${x} ${y}h1v1h-1z`
      return { n, d }
    } catch {
      return null
    }
  }, [props.text])
  if (!cells) return <div class="muted">{t('Too long for a QR code - use the link or download instead.')}</div>
  const s = props.size || 168
  return (
    <div class="qr" role="img" aria-label={t('QR code')}>
      <svg viewBox={`-1 -1 ${cells.n + 2} ${cells.n + 2}`} style={{ width: s + 'px', height: s + 'px' }} shape-rendering="crispEdges">
        <rect x="-1" y="-1" width={cells.n + 2} height={cells.n + 2} fill="#fff" />
        <path d={cells.d} fill="#000" />
      </svg>
    </div>
  )
}

// ---------------------------------------------------------------- small displays

export function Empty(props: { title: string; children?: ComponentChildren; action?: ComponentChildren }) {
  return (
    <div class="empty">
      <b>{props.title}</b>
      {props.children}
      {props.action && <div style="margin-top:14px">{props.action}</div>}
    </div>
  )
}

export function Loading(props: { label?: string }) {
  return (
    <div class="umb-loading" aria-busy="true" role="status">
      <LogoMark mode="loop" />
      {props.label ? <span>{props.label}</span> : <span class="sr-only">{t('Loading')}</span>}
    </div>
  )
}

export function ErrorBox(props: { error: string; retry?: () => void }) {
  // a form's error shows at its top: bring it into view when it appears below a long form
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    ref.current?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' })
  }, [props.error])
  return (
    <div class="callout crit" role="alert" ref={ref}>
      <Icon name="alert" size="sm" />
      <div class="grow">{props.error}</div>
      {props.retry && (
        <button type="button" class="btn sm" onClick={props.retry}>
          {t('Retry')}
        </button>
      )}
    </div>
  )
}

export function Meter(props: { pct: number; warnAt?: number; critAt?: number; label?: string }) {
  const p = Math.max(0, Math.min(100, props.pct || 0))
  const cls = p >= (props.critAt ?? 95) ? ' crit' : p >= (props.warnAt ?? 80) ? ' warn' : ''
  return (
    <div class={'meter' + cls} role="meter" aria-valuenow={Math.round(p)} aria-valuemin={0} aria-valuemax={100} aria-label={props.label}>
      <i style={{ width: p + '%' }} />
    </div>
  )
}

export function Ago(props: { ts: number | undefined }) {
  const [, tick] = useState(0)
  useEffect(() => {
    const t = window.setInterval(() => tick((x) => x + 1), 30000)
    return () => window.clearInterval(t)
  }, [])
  return <span title={dateTime(props.ts)}>{ago(props.ts)}</span>
}

// PageHead is a page's title, the line under it and its buttons. kind names a heading some looks set
// apart (the overview's is a picture band in the Farewell Letter look); over is a line above the title
// that only such a look shows.
export function PageHead(props: { title: ComponentChildren; sub?: ComponentChildren; actions?: ComponentChildren; crumb?: ComponentChildren; kind?: string; over?: ComponentChildren }) {
  return (
    <>
      {props.crumb}
      <div class={'page-head' + (props.kind ? ' ' + props.kind : '')}>
        <div class="grow">
          {props.over && <div class="over">{props.over}</div>}
          <h1>{props.title}</h1>
          {props.sub && <div class="sub">{props.sub}</div>}
        </div>
        {props.actions && <div class="actions">{props.actions}</div>}
      </div>
    </>
  )
}

export function Crumb(props: { href: string; label: string }) {
  return (
    <a class="crumb" href={props.href}>
      <Icon name="back" size="sm" />
      {props.label}
    </a>
  )
}

// ---------------------------------------------------------------- charts

function useWidth<T extends HTMLElement>(): [RefObject<T | null>, number] {
  const ref = useRef<T>(null)
  const [w, setW] = useState(600)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(() => setW(el.clientWidth || 600))
    ro.observe(el)
    setW(el.clientWidth || 600)
    return () => ro.disconnect()
  }, [])
  return [ref, w]
}

function niceMax(v: number): number {
  if (v <= 0) return 1
  const p = Math.pow(10, Math.floor(Math.log10(v)))
  const m = v / p
  const n = m <= 1 ? 1 : m <= 2 ? 2 : m <= 5 ? 5 : 10
  return n * p
}

export interface SeriesPoint {
  t: number
  a: number
  b?: number
}

// AreaChart plots one filled series (a) and an optional dashed series (b) over time.
const blocky = () => document.documentElement.dataset.theme === 'minecraft'

const GROUND: Record<string, string> = { grass: '#6fbf45', gold: '#f7cf3d', dirt: '#8a5f3c', stone: '#8a8a8e' }

// BlockColumn is a day's bar in the Minecraft look: blocks stacked as the ground is, grass (gold for today)
// over three of earth, then stone
function BlockColumn(props: { x: number; size: number; base: number; height: number; today: boolean; dim: boolean }) {
  const step = 8 // layers of the same height whatever the column's width
  const n = props.height > 0 ? Math.max(1, Math.round(props.height / step)) : 0
  return (
    <g opacity={props.dim ? 0.5 : 1} shape-rendering="crispEdges">
      {Array.from({ length: n }, (_, k) => {
        const depth = n - 1 - k
        return <rect x={props.x} y={props.base - (k + 1) * step + 1} width={props.size} height={step - 1} fill={GROUND[depth === 0 ? (props.today ? 'gold' : 'grass') : depth < 4 ? 'dirt' : 'stone']} />
      })}
    </g>
  )
}

export function AreaChart(props: {
  points: SeriesPoint[]
  fmt: (v: number) => string
  labels: [string, string?]
  height?: number
  tfmt?: (t: number) => string
}) {
  const [ref, w] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const h = props.height || 130
  const pad = { l: 0, r: 0, t: 8, b: 16 }
  const pts = props.points
  const max = niceMax(Math.max(1, ...pts.map((p) => Math.max(p.a, p.b || 0))))
  const t0 = pts.length ? pts[0].t : 0
  const t1 = pts.length ? pts[pts.length - 1].t : 1
  const x = (t: number) => pad.l + ((t - t0) / Math.max(1, t1 - t0)) * (w - pad.l - pad.r)
  const y = (v: number) => pad.t + (1 - v / max) * (h - pad.t - pad.b)
  // the Minecraft look has no slopes: its lines climb in steps
  const stepped = blocky()
  const line = (k: 'a' | 'b') => pts.map((p, i) => `${i ? (stepped ? `H${x(p.t).toFixed(1)}V` : 'L' + x(p.t).toFixed(1) + ' ') : 'M' + x(p.t).toFixed(1) + ' '}${y(p[k] || 0).toFixed(1)}`).join('')
  const area = pts.length ? line('a') + `L${x(t1).toFixed(1)} ${y(0)}L${x(t0).toFixed(1)} ${y(0)}Z` : ''
  const hp = hover !== null ? pts[hover] : null
  const tf = props.tfmt || ((ts: number) => new Date(ts * 1000).toLocaleTimeString(intlLocale(), { hour: '2-digit', minute: '2-digit' }))
  const move = (e: MouseEvent) => {
    if (!pts.length) return
    const r = (e.currentTarget as SVGElement).getBoundingClientRect()
    const tx = t0 + ((e.clientX - r.left) / Math.max(1, r.width)) * (t1 - t0)
    let best = 0
    for (let i = 1; i < pts.length; i++) if (Math.abs(pts[i].t - tx) < Math.abs(pts[best].t - tx)) best = i
    setHover(best)
  }
  return (
    <div ref={ref} class="chart-wrap">
      <div class="chart-read">
        <span class="legend">
          <span>
            <i style="background:var(--accent)" />
            {props.labels[0]} <b>{props.fmt(hp ? hp.a : pts.length ? pts[pts.length - 1].a : 0)}</b>
          </span>
          {props.labels[1] && (
            <span>
              <i style="background:var(--ink-3)" />
              {props.labels[1]} <b>{props.fmt(hp ? hp.b || 0 : pts.length ? pts[pts.length - 1].b || 0 : 0)}</b>
            </span>
          )}
        </span>
        <span class="faint">{hp ? tf(hp.t) : t('now')}</span>
      </div>
      <svg class="chart" style={{ height: h + 'px' }} viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" onMouseMove={move} onMouseLeave={() => setHover(null)}>
        {[0.5, 1].map((f) => (
          <line class="grid-l" x1="0" x2={w} y1={y(max * f)} y2={y(max * f)} />
        ))}
        <text x="2" y={y(max) + 10}>
          {props.fmt(max)}
        </text>
        {pts.length > 1 && <path class="area" d={area} />}
        {pts.length > 1 && <path class="line" d={line('a')} />}
        {pts.length > 1 && props.labels[1] && <path class="line2" d={line('b')} />}
        {hp && <line class="grid-l" x1={x(hp.t)} x2={x(hp.t)} y1={pad.t} y2={h - pad.b} style="stroke:var(--line-2)" />}
        {pts.length > 1 && (
          <>
            <text x="2" y={h - 3}>
              {tf(t0)}
            </text>
            <text x={w - 2} y={h - 3} text-anchor="end">
              {tf(t1)}
            </text>
          </>
        )}
      </svg>
      {pts.length < 2 && <div class="chart-empty muted">{t('Collecting data…')}</div>}
    </div>
  )
}

// BarChart shows daily totals as stacked bars (a = download, b = upload).
export function BarChart(props: { days: { day: string; a: number; b: number }[]; labels: [string, string]; height?: number }) {
  const [ref, w] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const h = props.height || 130
  const pad = { t: 8, b: 16 }
  const n = Math.max(1, props.days.length)
  const max = niceMax(Math.max(1, ...props.days.map((d) => d.a + d.b)))
  const bw = w / n
  const y = (v: number) => (v / max) * (h - pad.t - pad.b)
  const sel = hover !== null ? props.days[hover] : props.days[props.days.length - 1]
  const short = (d: string) => {
    const p = d.split('-')
    return p.length === 3 ? `${Number(p[1])}/${Number(p[2])}` : d
  }
  return (
    <div ref={ref} class="chart-wrap">
      <div class="chart-read">
        <span class="legend">
          <span>
            <i style="background:var(--accent)" />
            {props.labels[0]} <b>{bytes(sel?.a || 0)}</b>
          </span>
          <span>
            <i style="background:var(--ink-3)" />
            {props.labels[1]} <b>{bytes(sel?.b || 0)}</b>
          </span>
        </span>
        <span class="faint">{sel ? sel.day : ''}</span>
      </div>
      <svg class="chart" style={{ height: h + 'px' }} viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" onMouseLeave={() => setHover(null)}>
        <line class="grid-l" x1="0" x2={w} y1={pad.t} y2={pad.t} />
        <text x="2" y={pad.t + 10}>
          {bytes(max) /* one decimal under 100: the scale is decimal, the units binary */}
        </text>
        {props.days.map((d, i) => {
          const ha = y(d.a)
          const hb = y(d.b)
          const x0 = i * bw + Math.min(3, bw * 0.15)
          const ww = Math.max(1, bw - Math.min(6, bw * 0.3))
          const base = h - pad.b
          return (
            <g key={d.day} onMouseEnter={() => setHover(i)}>
              <rect x={i * bw} y={0} width={bw} height={h} fill="transparent" />
              {blocky() ? (
                <BlockColumn x={x0} size={ww} base={base} height={ha + hb} today={i === props.days.length - 1} dim={hover !== null && hover !== i} />
              ) : (
                <>
                  <rect class="bar" x={x0} y={base - ha} width={ww} height={ha} opacity={hover === null || hover === i ? 1 : 0.5} />
                  <rect class="bar2" x={x0} y={base - ha - hb} width={ww} height={hb} opacity={hover === null || hover === i ? 1 : 0.5} />
                </>
              )}
            </g>
          )
        })}
        {props.days.length > 0 && (
          <>
            <text x="2" y={h - 3}>
              {short(props.days[0].day)}
            </text>
            <text x={w - 2} y={h - 3} text-anchor="end">
              {short(props.days[props.days.length - 1].day)}
            </text>
          </>
        )}
      </svg>
    </div>
  )
}

// ---------------------------------------------------------------- stacked daily chart

/** One coloured layer of a StackChart: a value per day, in the order of the chart's days. */
export interface StackSeries {
  key: string
  label: string
  values: number[]
  color: string
}

/** The chart colours, theme by theme (app.css --c1 ... --c8); more series than that share "other". */
export const chartColors = ['var(--c1)', 'var(--c2)', 'var(--c3)', 'var(--c4)', 'var(--c5)', 'var(--c6)', 'var(--c7)', 'var(--c8)']

/** Keeps the largest `keep` series (by total) and folds the rest into one grey "other" layer. */
export function topSeries(list: { key: string; label: string; values: number[] }[], keep: number, other: string): StackSeries[] {
  const sum = (v: number[]) => v.reduce((a, b) => a + b, 0)
  const sorted = [...list].filter((s) => sum(s.values) > 0).sort((a, b) => sum(b.values) - sum(a.values))
  const top = sorted.slice(0, sorted.length > keep ? keep - 1 : keep)
  const rest = sorted.slice(top.length)
  const out: StackSeries[] = top.map((s, i) => ({ ...s, color: chartColors[i % chartColors.length] }))
  if (rest.length) {
    const n = rest[0].values.length
    const v = Array.from({ length: n }, (_, d) => rest.reduce((a, s) => a + (s.values[d] || 0), 0))
    out.push({ key: '__other', label: `${other} (${rest.length})`, values: v, color: 'var(--ink-4)' })
  }
  return out
}

function shortDay(d: string) {
  const p = d.split('-')
  return p.length === 3 ? new Date(Number(p[0]), Number(p[1]) - 1, Number(p[2])).toLocaleDateString(intlLocale(), { month: 'short', day: 'numeric' }) : d
}

// StackChart shows daily totals as bars made of coloured layers (a protocol, a server, a direction):
// pointing at a day lists its layers; the legend hides or shows each layer.
export function StackChart(props: { days: string[]; series: StackSeries[]; height?: number; label: string; fmt?: (v: number) => string }) {
  const [ref, w] = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const [hidden, setHidden] = useState<string[]>([])
  const fmt = props.fmt || ((v: number) => bytes(v))
  const h = props.height || 180
  const pad = { l: 46, r: 4, t: 10, b: 20 }
  const shown = props.series.filter((s) => !hidden.includes(s.key))
  const n = Math.max(1, props.days.length)
  const totals = props.days.map((_, d) => shown.reduce((a, s) => a + (s.values[d] || 0), 0))
  const max = niceMax(Math.max(1, ...totals))
  const band = (w - pad.l - pad.r) / n
  const bw = Math.max(2, Math.min(22, band * 0.68))
  const y = (v: number) => pad.t + (1 - v / max) * (h - pad.t - pad.b)
  const sel = hover !== null ? hover : props.days.length - 1
  const sum = (v: number[]) => v.reduce((a, b) => a + b, 0)
  const all = props.series.reduce((a, s) => a + sum(s.values), 0)
  const rows = shown
    .map((s) => ({ s, v: s.values[sel] || 0 }))
    .filter((x) => x.v > 0)
    .sort((a, b) => (a.s.key === '__other' ? 1 : b.s.key === '__other' ? -1 : b.v - a.v)) // "other" last
  const toggle = (k: string) => setHidden(hidden.includes(k) ? hidden.filter((x) => x !== k) : [...hidden, k])
  const ticks = [0.25, 0.5, 0.75, 1]
  const labelsAt = n > 1 ? [0, Math.floor((n - 1) / 2), n - 1] : [0]
  return (
    <div ref={ref} class="chart-wrap stack-chart">
      <div class="stack-read" aria-live="polite">
        <div class="stack-day">
          <span class="faint">{props.days[sel] ? shortDay(props.days[sel]) : ''}{hover === null && sel === props.days.length - 1 ? ' · ' + t('today so far') : ''}</span>
          <b>{fmt(totals[sel] || 0)}</b>
        </div>
        <div class="stack-rows">
          {rows.length === 0 && <span class="faint">{t('Nothing that day')}</span>}
          {rows.slice(0, 6).map((x) => (
            <span class="stack-row">
              <i style={{ background: x.s.color }} />
              <span class="ellipsis">{x.s.label}</span>
              <b>{fmt(x.v)}</b>
              <span class="faint">{totals[sel] ? Math.round((x.v * 100) / totals[sel]) : 0}%</span>
            </span>
          ))}
          {rows.length > 6 && <span class="faint">{t('and {n} more', { n: rows.length - 6 })}</span>}
        </div>
      </div>
      <svg class="chart" style={{ height: h + 'px' }} viewBox={`0 0 ${w} ${h}`} role="img" aria-label={props.label} onMouseLeave={() => setHover(null)}>
        {ticks.map((f) => (
          <>
            <line class="grid-l" x1={pad.l} x2={w - pad.r} y1={y(max * f)} y2={y(max * f)} />
            <text x={pad.l - 6} y={y(max * f) + 3.5} text-anchor="end">
              {bytes(max * f)}
            </text>
          </>
        ))}
        <line class="base-l" x1={pad.l} x2={w - pad.r} y1={y(0)} y2={y(0)} />
        {props.days.map((d, i) => {
          const x0 = pad.l + i * band + (band - bw) / 2
          let acc = 0
          const layers = shown.map((s) => {
            const v = s.values[i] || 0
            const top = y(acc + v)
            const bottom = y(acc)
            acc += v
            return { s, v, top, hgt: Math.max(0, bottom - top) }
          })
          const last = [...layers].reverse().find((l) => l.v > 0)
          return (
            <g key={d} class={'stack-col' + (hover !== null && hover !== i ? ' dim' : '')} onMouseEnter={() => setHover(i)} onPointerDown={() => setHover(i)}>
              <rect x={pad.l + i * band} y={pad.t} width={band} height={h - pad.t - pad.b} fill="transparent" />
              {layers.map((l) =>
                l.v > 0 ? (
                  <rect
                    class="stack-seg"
                    x={x0}
                    y={l.top}
                    width={bw}
                    height={Math.max(l === last ? 1.5 : 0.5, l.hgt)}
                    rx={l === last ? Math.min(3, bw / 3) : 0}
                    style={{ fill: l.s.color, animationDelay: `${Math.min(i * 12, 400)}ms` }}
                  />
                ) : null,
              )}
            </g>
          )
        })}
        {props.days.length > 0 &&
          labelsAt.map((i) => (
            <text x={pad.l + i * band + band / 2} y={h - 5} text-anchor={i === 0 && n > 1 ? 'start' : i === n - 1 && n > 1 ? 'end' : 'middle'}>
              {shortDay(props.days[i])}
            </text>
          ))}
      </svg>
      <div class="stack-legend">
        {props.series.map((s) => {
          const off = hidden.includes(s.key)
          const tot = sum(s.values)
          return (
            <button class={'stack-key' + (off ? ' off' : '')} aria-pressed={!off} onClick={() => toggle(s.key)} title={off ? t('Show it') : t('Hide it')}>
              <i style={{ background: s.color }} />
              <span class="ellipsis">{s.label}</span>
              <b>{fmt(tot)}</b>
              <span class="faint">{all ? Math.round((tot * 100) / all) : 0}%</span>
            </button>
          )
        })}
        {hidden.length > 0 && (
          <button class="linkish" onClick={() => setHidden([])}>
            {t('Show all')}
          </button>
        )}
      </div>
    </div>
  )
}
