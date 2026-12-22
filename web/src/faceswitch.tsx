// The day/night switch of the Farewell Letter and Silent Night looks, for the panel and its sign-in page (face.ts; the
// status page has the same markup in web/status/index.html). The styles show it only in those.

import { useEffect, useState } from 'preact/hooks'
import { faceNow, toggleFace } from './face'
import { t } from './i18n.ts'
import { useLang } from './session'

export const FACE_ICON = (
  <svg viewBox="0 0 24 24" aria-hidden="true">
    <circle class="sun" cx="12" cy="12" r="4.2" />
    <path class="sun" d="M12 2.8v2.4M12 18.8v2.4M2.8 12h2.4M18.8 12h2.4M5.5 5.5l1.7 1.7M16.8 16.8l1.7 1.7M5.5 18.5l1.7-1.7M16.8 7.2l1.7-1.7" />
    <path class="moon" d="M19.5 14.6A7.8 7.8 0 0 1 9.4 4.5a7.8 7.8 0 1 0 10.1 10.1z" />
  </svg>
)

export function FaceSwitch(props: { class?: string }) {
  useLang()
  const [night, setNight] = useState(faceNow() === 'night')
  useEffect(() => {
    const on = () => setNight(faceNow() === 'night')
    window.addEventListener('meridian:face', on)
    return () => window.removeEventListener('meridian:face', on)
  }, [])
  return (
    <button type="button" class={`face-sw ${props.class || ''}`} role="switch" aria-checked={night} aria-label={t('Night mode')} title={t('Night mode')} onClick={(e) => toggleFace(e.currentTarget)}>
      <span class="face-sw-k">{FACE_ICON}</span>
    </button>
  )
}
