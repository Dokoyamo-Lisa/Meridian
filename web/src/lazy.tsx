// Pages load when they are first opened, not with the panel: the first visit downloads the frame and
// the page it opens on, and each other page is a small download of its own - fetched ahead while the
// browser is idle, or as soon as a link to it is pointed at.

import type { ComponentType } from 'preact'
import { useEffect, useState } from 'preact/hooks'
import { t } from './i18n.ts'
import { ErrorBox, Skeleton } from './ui'

export interface LazyPage<P> {
  (props: P): any
  prefetch: () => Promise<unknown>
}

export function lazyPage<P = {}>(load: () => Promise<Record<string, any>>, name: string): LazyPage<P> {
  let mod: Record<string, any> | null = null
  let pending: Promise<unknown> | null = null
  const fetchIt = () =>
    (pending ||= load().then(
      (m) => (mod = m),
      (e) => {
        pending = null
        throw e
      },
    ))
  const Page = ((props: P) => {
    const [, ready] = useState(0)
    const [err, setErr] = useState('')
    useEffect(() => {
      // the code may have arrived (fetched ahead) between drawing and here: then draw the page now
      if (mod) ready(1)
      else fetchIt().then(() => ready(1), (e) => setErr(String(e?.message || e)))
    }, [])
    if (err)
      return (
        <ErrorBox
          error={t('This page could not be loaded - the panel may have been updated. Reload to get the new version. ({error})', { error: err })}
          retry={() => location.reload()}
        />
      )
    if (!mod) return <PageSkeleton />
    const C = mod[name] as ComponentType<P>
    return <C {...(props as any)} />
  }) as LazyPage<P>
  Page.prefetch = fetchIt
  return Page
}

// PageSkeleton holds a page's place while its code arrives: a title, then a few lines.
export function PageSkeleton() {
  return (
    <div class="page-sk">
      <i class="sk" style="width:200px;height:26px;margin:18px 0 22px" />
      <div class="panel">
        <Skeleton lines={5} />
      </div>
    </div>
  )
}

// whenIdle runs fn once the browser has nothing better to do.
export function whenIdle(fn: () => void, timeout = 2500) {
  const w = window as any
  if (typeof w.requestIdleCallback === 'function') w.requestIdleCallback(fn, { timeout })
  else window.setTimeout(fn, 600)
}
