// The Farewell Letter and Silent Night looks have two faces, day and night. They follow the device unless the person
// picks one with the switch in the top-right corner (the panel, the status page and the users' page);
// the choice is remembered in this browser (meridian.face), and picking the device's own face again
// goes back to following it. boot.js sets the face before the first paint; this keeps it current.
// The styles key on :root[data-face]; the other looks have one face and ignore it.

export type Face = 'day' | 'night'

const KEY = 'meridian.face'
const darkQ = matchMedia('(prefers-color-scheme: dark)')

export const deviceFace = (): Face => (darkQ.matches ? 'night' : 'day')

function chosen(): Face | null {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'day' || v === 'night' ? v : null
  } catch {
    return null
  }
}

export const faceNow = (): Face => chosen() || deviceFace()

// the colour browsers paint around the page
const PAINT: Record<string, Record<Face, string>> = {
  farewell: { day: '#f4f1ea', night: '#060a14' },
  silentnight: { day: '#a9cdf7', night: '#030f3a' }, // their skies
}
export const paintFor = (tone: string, fallback: string) => PAINT[tone]?.[faceNow()] || fallback

function apply() {
  const f = faceNow()
  const root = document.documentElement
  if (root.dataset.face === f) return
  root.dataset.face = f
  const paint = paintFor(root.dataset.theme || '', '')
  if (paint) document.querySelector('meta[name="theme-color"]')?.setAttribute('content', paint)
  window.dispatchEvent(new Event('meridian:face'))
  // what draws with the look's colours draws again
  window.dispatchEvent(new Event('meridian:tone'))
}

// setFace turns the page to a face; from is the switch, where the new face spreads out from
export function setFace(f: Face, from?: Element | null) {
  try {
    if (f === deviceFace()) localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, f)
  } catch {
    /* private mode: the choice lasts for this visit */
  }
  const doc = document as Document & { startViewTransition?: (cb: () => void) => { ready: Promise<void>; finished: Promise<void> } }
  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    apply()
    return
  }
  const r = from?.getBoundingClientRect()
  const x = r ? r.left + r.width / 2 : innerWidth - 40
  const y = r ? r.top + r.height / 2 : 30
  const end = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
  const root = document.documentElement
  root.classList.add('face-turning')
  const vt = doc.startViewTransition(apply)
  const done = () => root.classList.remove('face-turning')
  vt.finished.then(done, done)
  void vt.ready
    .then(() =>
      root.animate(
        { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${end}px at ${x}px ${y}px)`] },
        { duration: 700, easing: 'cubic-bezier(.3, .7, .2, 1)', pseudoElement: '::view-transition-new(root)' },
      ),
    )
    .catch(() => {})
}

export const toggleFace = (from?: Element | null) => setFace(faceNow() === 'night' ? 'day' : 'night', from)

darkQ.addEventListener('change', apply)
window.addEventListener('storage', (e) => {
  if (e.key === KEY) apply()
})
apply()
