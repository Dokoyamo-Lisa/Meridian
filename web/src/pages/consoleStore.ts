// Which consoles are open, kept apart from the console window itself (Console.tsx and its terminal):
// pages open a console through this light module, and the window's code - the terminal is most of the
// panel's weight - downloads only when the first console opens.

import { useEffect, useState } from 'preact/hooks'

export interface Tab {
  key: number
  server: number
  name: string
}

let tabs: Tab[] = []
let active = 0
let shown = true
let nextKey = 1
const listeners = new Set<() => void>()
const changed = () => listeners.forEach((f) => f())

/** Opens (or brings forward) the console of a server. */
export function openConsole(server: { id: number; name: string }) {
  const have = tabs.find((tab) => tab.server === server.id)
  if (have) active = have.key
  else {
    const tab = { key: nextKey++, server: server.id, name: server.name }
    tabs = [...tabs, tab]
    active = tab.key
  }
  shown = true
  changed()
}

export function closeTab(key: number) {
  tabs = tabs.filter((tab) => tab.key !== key)
  if (active === key) active = tabs[tabs.length - 1]?.key || 0
  changed()
}

export const consoleTabs = () => tabs
export const activeKey = () => active
export const isShown = () => shown

export function setActive(key: number) {
  active = key
  changed()
}

export function setShown(on: boolean) {
  shown = on
  changed()
}

/** Redraws the caller whenever a console opens, closes, or is shown or hidden. */
export function useConsoles(): Tab[] {
  const [, force] = useState(0)
  useEffect(() => {
    const f = () => force((x) => x + 1)
    listeners.add(f)
    return () => {
      listeners.delete(f)
    }
  }, [])
  return tabs
}
