// How live figures and lists move: a number runs to its new value, a row glides to its new place, one that
// arrives fades in and one that leaves stays a moment to say so. Nothing moves for people who asked their
// device for less motion.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { intlLocale } from './i18n.ts'
import { follow, hold, settle } from './liveorder.ts'

const calm = typeof matchMedia === 'function' ? matchMedia('(prefers-reduced-motion: reduce)') : null
export const still = () => !!calm?.matches

// ---------------------------------------------------------------- numbers

interface Run {
  el: HTMLElement
  from: number
  to: number
  now: number
  at: number
  say: (v: number) => string
}
const runs = new Set<Run>()
let frame = 0
const RUN = 700

function step(ts: number) {
  for (const r of runs) {
    const k = Math.min(1, Math.max(0, (ts - r.at) / RUN))
    r.now = r.from + (r.to - r.from) * (1 - (1 - k) ** 3)
    const text = r.say(k === 1 ? r.to : r.now)
    if (r.el.textContent !== text) r.el.textContent = text
    if (k === 1) runs.delete(r)
  }
  frame = runs.size ? requestAnimationFrame(step) : 0
}

/** A figure that runs to its new value. */
export function Rolling(props: { value: number; say: (v: number) => string; class?: string; title?: string }) {
  const el = useRef<HTMLSpanElement>(null)
  const run = useRef<Run | null>(null)
  useLayoutEffect(() => {
    if (!el.current) return
    const r = run.current
    if (!r || still() || document.hidden) {
      if (r) runs.delete(r)
      run.current = { el: el.current, from: props.value, to: props.value, now: props.value, at: 0, say: props.say }
      el.current.textContent = props.say(props.value)
      return
    }
    r.say = props.say
    if (r.to === props.value) {
      if (!runs.has(r)) el.current.textContent = props.say(r.to) // another language
      return
    }
    Object.assign(r, { from: r.now, to: props.value, at: performance.now() })
    runs.add(r)
    if (!frame) frame = requestAnimationFrame(step)
  })
  useEffect(() => () => void (run.current && runs.delete(run.current)), [])
  return <span ref={el} class={props.class} title={props.title} />
}

// ---------------------------------------------------------------- lists

export type Stay = 'on' | 'left' | 'fade'
export interface Staying<T> {
  item: T
  state: Stay
}

const LEFT = 1900 // how long one who went offline is still shown
const FADE = 260

/** The list with those who just left it: one who is gone keeps the place for a moment ('left'), then goes;
 *  one that is only no longer shown goes at once ('fade'). */
export function useStay<T extends { id: number }>(list: T[], gone: (id: number) => boolean): Staying<T>[] {
  const was = useRef<Staying<T>[]>([])
  const at = useRef(new Map<number, { at: number; left: boolean }>())
  const [, again] = useState(0)
  const now = performance.now()
  const here = new Set(list.map((x) => x.id))
  const out: Staying<T>[] = list.map((item) => ({ item, state: 'on' }))
  let next = Infinity
  for (const id of here) at.current.delete(id)
  was.current.forEach((r, i) => {
    const id = r.item.id
    if (here.has(id) || still()) return
    let g = at.current.get(id)
    if (!g) at.current.set(id, (g = { at: now, left: gone(id) }))
    const age = now - g.at
    const until = g.left ? LEFT : 0
    if (age >= until + FADE) return void at.current.delete(id)
    out.splice(Math.min(i, out.length), 0, { item: r.item, state: age < until ? 'left' : 'fade' })
    next = Math.min(next, (age < until ? until : until + FADE) - age)
  })
  useLayoutEffect(() => {
    was.current = out
  })
  useEffect(() => {
    if (next === Infinity) return
    const h = window.setTimeout(() => again((n) => n + 1), next + 10)
    return () => window.clearTimeout(h)
  })
  return out
}

/** Rows (data-flip="key") inside box glide to where they are after each render; new ones fade in. */
export function useGlide(box: { current: HTMLElement | null }) {
  const tops = useRef<Map<string, number> | null>(null)
  useLayoutEffect(() => {
    if (!box.current) return
    const next = new Map<string, number>()
    const old = tops.current
    const calmNow = still()
    for (const el of box.current.querySelectorAll<HTMLElement>('[data-flip]')) {
      const key = el.dataset.flip!
      const top = el.offsetTop
      next.set(key, top)
      if (!old || calmNow) continue
      const from = old.get(key)
      if (from == null) {
        el.animate([{ opacity: 0, transform: 'translateX(-10px)' }, { opacity: 1, transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.2,.8,.2,1)' })
      } else if (Math.abs(from - top) > 1) {
        // one still on its way goes on from where it is seen
        const seen = el.getAnimations().length ? new DOMMatrixReadOnly(getComputedStyle(el).transform).m42 : 0
        for (const a of el.getAnimations()) if (!(a instanceof CSSTransition)) a.cancel()
        el.animate([{ transform: `translateY(${from - top + seen}px)` }, { transform: 'none' }], { duration: 520, easing: 'cubic-bezier(.3,.7,.1,1)' })
      }
    }
    tops.current = next
  })
}

const SETTLE = 2500 // rows change places at most this often

/** The order of people by their speed now, the busiest first, that can be read while it changes: it follows
 *  each speed over some seconds and moves only who is clearly ahead, every few seconds, and nobody while
 *  held. reading is what the speeds came with (a new object each time); another key sorts anew. */
export function useBusiest<T extends { id: number; name: string; up: number; down: number }>(all: T[], reading: unknown, key: string, held: boolean): number[] {
  const ref = useRef({ reading: undefined as unknown, at: 0, score: new Map<number, number>(), sorted: 0, key: null as string | null, ids: [] as number[] })
  const c = ref.current
  const now = performance.now()
  if (c.reading !== reading) {
    c.score = new Map(all.map((u) => [u.id, follow(c.score.get(u.id), u.up + u.down, (now - c.at) / 1000)]))
    c.reading = reading
    c.at = now
  }
  const score = new Map(all.map((u) => [u.id, c.score.get(u.id) ?? u.up + u.down]))
  const at = (id: number) => score.get(id) || 0
  const ids = [...all].sort((a, b) => at(b.id) - at(a.id) || a.name.localeCompare(b.name, intlLocale())).map((u) => u.id)
  if (c.key !== key) {
    c.ids = ids
    c.sorted = now
  } else if (held || now - c.sorted < SETTLE) c.ids = hold(c.ids, ids, at)
  else {
    c.ids = settle(c.ids, ids, at)
    c.sorted = now
  }
  c.key = key
  return c.ids
}
