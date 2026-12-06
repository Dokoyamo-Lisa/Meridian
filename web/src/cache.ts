// A shared cache for what pages ask the API for again and again: one request at a time per address
// (every component asking at once shares it), and the last answer kept for a while, so going back to
// a page draws it at once from what it showed before, and lists of names used by several filters on
// one page are fetched once. Pages still refresh what they show in the background.

import { get } from './api'

interface Entry {
  at: number // when the value arrived (ms)
  value?: unknown
  inflight?: Promise<unknown>
}

const entries = new Map<string, Entry>()
const listeners = new Map<string, Set<(v: unknown) => void>>()

// at most this many addresses are kept: the oldest go first
const KEEP = 60

function remember(path: string, e: Entry) {
  entries.delete(path)
  entries.set(path, e)
  while (entries.size > KEEP) {
    const first = entries.keys().next().value
    if (first === undefined) break
    entries.delete(first)
  }
}

/** The last answer for path, if any (however old). */
export function peek<T>(path: string): T | undefined {
  return entries.get(path)?.value as T | undefined
}

/** How old the last answer for path is, in ms (Infinity without one). */
export function age(path: string): number {
  const e = entries.get(path)
  return e && e.value !== undefined ? Date.now() - e.at : Infinity
}

/**
 * cachedGet answers from the cache while the answer is younger than maxAge (ms), and otherwise asks
 * the API - once, however many ask at the same time.
 */
export function cachedGet<T>(path: string, maxAge = 0): Promise<T> {
  const e = entries.get(path)
  if (e?.inflight) return e.inflight as Promise<T>
  if (e && e.value !== undefined && Date.now() - e.at < maxAge) return Promise.resolve(e.value as T)
  const p = get<T>(path).then(
    (v) => {
      remember(path, { at: Date.now(), value: v })
      listeners.get(path)?.forEach((f) => f(v))
      return v
    },
    (err) => {
      const cur = entries.get(path)
      if (cur) cur.inflight = undefined
      throw err
    },
  )
  remember(path, { at: e?.at || 0, value: e?.value, inflight: p })
  return p
}

/** Hears every new answer for path, whoever asked for it. */
export function onAnswer(path: string, f: (v: unknown) => void): () => void {
  let set = listeners.get(path)
  if (!set) listeners.set(path, (set = new Set()))
  set.add(f)
  return () => {
    set!.delete(f)
  }
}

/** Forgets answers whose address starts with prefix (after a change they no longer show). */
export function forget(prefix: string) {
  for (const k of [...entries.keys()]) if (k.startsWith(prefix)) entries.delete(k)
}

/** Forgets everything (signing out). */
export function forgetAll() {
  entries.clear()
}
