// The loading screen both pages open with (#boot in their HTML, between the <!--logo--> markers).
//
// Its mark comes from the panel, drawn before anyone's look is known, so a look that shows another mark
// in place of the rose (Minecraft's pixel rose, the Farewell Letter look's letter, Silent Night's lantern) draws it anew as soon
// as the page's script runs; the look's styles keep the rose hidden until then.
//
// It leaves at once - or, where the look fades it out over its picture (Farewell Letter
// and Silent Night: their styles set --boot-fade), once it has faded.
import { MARKS, markShown } from './mark'

const NS = 'http://www.w3.org/2000/svg'

let drawn = 0 // when the mark was drawn anew

export function bootMark() {
  drawn = performance.now()
  const old = document.querySelector('#boot svg.umb-mark[data-mark="rose"]')
  if (!old) return
  const m = markShown('rose')
  if (m === 'rose') return
  const el = document.createElementNS(NS, 'svg')
  el.setAttribute('class', old.getAttribute('class') || 'umb-mark umb-loop')
  el.setAttribute('data-mark', m)
  el.setAttribute('viewBox', '0 0 24 24')
  el.setAttribute('aria-hidden', 'true')
  el.setAttribute('focusable', 'false')
  for (const w of MARKS[m]) {
    const p = document.createElementNS(NS, 'path')
    p.setAttribute('class', 'w' + (w.white ? ' white' : ''))
    p.setAttribute('d', w.d)
    p.setAttribute('fill', w.fill)
    p.setAttribute('style', `--i:${w.i};--dx:${w.dx};--dy:${w.dy}`)
    el.append(p)
  }
  old.replaceWith(el)
}

const FADE_MS = 1100 // farewell-base.css: the picture fades in .9 s after a short pause

// leaveBoot takes the loading screen away: after fadeMs (a page whose own styles fade it), or once the
// look's own fade is over.
export function leaveBoot(fadeMs = 0) {
  const boot = document.getElementById('boot')
  if (!boot || boot.dataset.leaving) return
  boot.dataset.leaving = '1'
  const fade = getComputedStyle(boot).getPropertyValue('--boot-fade').trim() === '1' && !matchMedia('(prefers-reduced-motion: reduce)').matches
  if (!fade) {
    if (fadeMs) window.setTimeout(() => boot.remove(), fadeMs)
    else boot.remove()
    return
  }
  window.setTimeout(() => {
    boot.classList.add('fading')
    window.setTimeout(() => boot.remove(), FADE_MS)
  }, holdFor(boot))
}

// holdFor is how much longer the loading screen stays, in ms: a look whose mark has something to show
// (--boot-hold, counted from when its mark was drawn) shows it in full the first time in a tab, and never
// makes anyone wait again.
function holdFor(boot: HTMLElement): number {
  const full = Number(getComputedStyle(boot).getPropertyValue('--boot-hold')) || 0
  if (!full) return 0
  try {
    if (sessionStorage.getItem('meridian.opened')) return 0
    sessionStorage.setItem('meridian.opened', '1')
  } catch {
    return 0
  }
  return Math.max(0, full - (performance.now() - drawn))
}
