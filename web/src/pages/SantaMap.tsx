// The Silent Night look's front page has the world on it: the status page's map (status/santamap.ts)
// with the servers as presents, for the supervisor. Its code and pictures come down only in that look.

import { useEffect, useRef } from 'preact/hooks'
import { t } from '../i18n.ts'
import { navigate } from '../router'
import { useLang, useLivePace } from '../session'
import { santaMap } from '../status/santamap'
import type { FwMap, MapKeep } from '../status/fwmap'
import type { StatusPayload } from '../status/types'
import { ErrorBox, usePoll, useResource } from '../ui'

export function SantaMap() {
  const lang = useLang()
  const st = useResource<StatusPayload>('/api/status')
  usePoll(() => void st.reload(), useLivePace(10000))
  const box = useRef<HTMLDivElement>(null)
  const map = useRef<FwMap | null>(null)
  const data = useRef<StatusPayload | null>(null)
  data.current = st.data || null

  useEffect(() => {
    let keep: MapKeep | null = null
    const build = () => {
      if (map.current) {
        keep = map.current.keep()
        map.current.stop()
        map.current.el.remove()
      }
      const m = santaMap({
        number: (sv) => (data.current?.servers.findIndex((x) => x.id === sv.id) ?? 0) + 1,
        keep,
        more: { label: t('Open the server'), go: (id) => navigate(`/servers/${id}`) },
      })
      map.current = m
      box.current?.append(m.el)
      if (data.current) m.update(data.current)
    }
    build()
    window.addEventListener('meridian:face', build) // the map is painted for its face
    return () => {
      window.removeEventListener('meridian:face', build)
      map.current?.stop()
      map.current?.el.remove()
      map.current = null
    }
  }, [lang])
  useEffect(() => {
    if (st.data) map.current?.update(st.data)
  }, [st.data])

  return (
    <>
      {st.error && !st.data && <ErrorBox error={st.error} retry={st.reload} />}
      <div class="ov-map" ref={box} />
    </>
  )
}
