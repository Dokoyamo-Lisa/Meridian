// What the looks that lay the whole status page out as one share (farewell.ts, silent.ts): the panel's
// mark and name in the header, the header's links going to the page's parts and marking the one in
// view, and an opening played once as the loading screen leaves.
import { brand, logoSrc, markPieces, markShown } from '../mark'
import { h, s, setText } from './dom'

const still = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

// the overview, the servers and the events are one page here
const PARTS = ['overview', 'servers', 'events'] as const
export type Part = (typeof PARTS)[number]
const isPart = (v: string | undefined): v is Part => (PARTS as readonly string[]).includes(v || '')
const sameView = () => isPart(document.body.dataset.view)
const LINKS = '.nav a[data-view], .mnav a[data-view]'

interface Head {
  on: () => boolean
  part: (v: Part) => HTMLElement | null
  name: () => string
}

export function headerParts(o: Head) {
  const seen = (v: Part) => {
    const el = o.part(v)
    return el && !el.hidden && el.offsetParent ? el : null
  }
  function headerH() {
    const top = document.querySelector('header.top') as HTMLElement | null
    const mnav = document.querySelector('nav.mnav') as HTMLElement | null
    return (top?.offsetHeight || 0) + (mnav && getComputedStyle(mnav).display !== 'none' && getComputedStyle(mnav).position !== 'fixed' ? mnav.offsetHeight : 0)
  }
  function mark(v: Part) {
    document.querySelectorAll<HTMLAnchorElement>(LINKS).forEach((a) => {
      if (!isPart(a.dataset.view)) return
      if (a.dataset.view === v) a.setAttribute('aria-current', 'page')
      else a.removeAttribute('aria-current')
    })
  }
  function goTo(v: Part) {
    const el = seen(v)
    const y = el ? el.getBoundingClientRect().top + window.scrollY - headerH() - 8 : 0
    window.scrollTo({ top: Math.max(0, y), behavior: still() ? 'auto' : 'smooth' })
    // the address follows without the panel's router laying the page out again
    history.replaceState(history.state, '', v === 'overview' ? '#/' : `#/${v}`)
    mark(v)
  }
  let raf = 0
  function spy() {
    raf = 0
    if (!o.on() || !sameView()) return
    const line = headerH() + window.innerHeight * 0.3
    let v: Part = 'overview'
    for (const p of ['servers', 'events'] as const) {
      const el = seen(p)
      if (el && el.getBoundingClientRect().top < line) v = p
    }
    // the page's foot reached: the last part is the one in view
    if (window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4 && seen('events')) v = 'events'
    mark(v)
  }
  const spySoon = () => {
    raf ||= requestAnimationFrame(spy)
  }
  document.addEventListener('click', (e) => {
    if (!o.on() || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
    const a = (e.target as Element | null)?.closest<HTMLAnchorElement>(LINKS)
    const v = a?.dataset.view
    if (!a || !isPart(v) || !sameView()) return
    e.preventDefault()
    goTo(v)
  })

  let link: HTMLElement | null = null
  function name() {
    if (!link) return
    const text = o.name() || document.title.split('·')[0].trim() || 'Rosélune'
    setText(link.querySelector('.fw-brand-t'), text)
    link.setAttribute('aria-label', text)
  }
  return {
    goTo,
    spy,
    name,
    mount() {
      const left = document.querySelector('header.top .top-l')
      if (left && !link) {
        let mark: Element
        if (brand.custom) mark = h('img.fw-brand-m', { src: logoSrc(), alt: '', 'aria-hidden': 'true', draggable: 'false' })
        else {
          mark = s('svg', { class: 'fw-brand-m umb-mark', 'data-mark': markShown(), viewBox: '0 0 24 24', 'aria-hidden': 'true', focusable: 'false' })
          markPieces().forEach((w) => mark.append(s('path', { d: w.d, fill: w.fill })))
        }
        link = h('a.fw-brand', { href: '#/' }, mark, h('span.fw-brand-t'))
        link.addEventListener('click', (e) => {
          if (!sameView()) return
          e.preventDefault()
          goTo('overview')
        })
        left.prepend(link)
        name()
      }
      window.addEventListener('scroll', spySoon, { passive: true })
      spy()
    },
    unmount() {
      link?.remove()
      link = null
      window.removeEventListener('scroll', spySoon)
    },
  }
}

// playOpening plays a page's opening as the loading screen leaves: the page has the class <pre>-wait
// under it, then <pre>-open for ms.
export function playOpening(page: () => HTMLElement | null, pre: string, ms: number) {
  if (still() || !page()) return
  const play = () => {
    const el = page()
    if (!el) return
    el.classList.remove(`${pre}-wait`)
    el.classList.add(`${pre}-open`)
    window.setTimeout(() => page()?.classList.remove(`${pre}-open`), ms)
  }
  const boot = document.getElementById('boot')
  if (!boot) return play()
  page()?.classList.add(`${pre}-wait`)
  const gone = () => !boot.isConnected || boot.classList.contains('fading')
  const mo = new MutationObserver(() => {
    if (!gone()) return
    mo.disconnect()
    play()
  })
  mo.observe(boot, { attributes: true, attributeFilter: ['class'] })
  mo.observe(document.body, { childList: true })
  window.setTimeout(() => {
    mo.disconnect()
    if (page()?.classList.contains(`${pre}-wait`)) play()
  }, 15000)
}
