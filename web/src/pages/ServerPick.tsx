// Choosing servers from a list that may be long: it can be searched, taken whole, and scrolls by itself.

import { ComponentChildren } from 'preact'
import { useState } from 'preact/hooks'
import { flag } from '../api'
import { t } from '../i18n.ts'
import { Check, Search } from '../ui'

/** From this many servers on, a list of them can be searched. */
export const MANY = 8

export const finds = (q: string, ...words: (string | undefined)[]) => {
  const w = q.trim().toLowerCase()
  return !w || words.some((x) => (x || '').toLowerCase().includes(w))
}

export function ServerPick<S extends { id: number; name: string; country?: string }>(props: {
  servers: S[]
  value: Set<number>
  onChange: (v: Set<number>) => void
  hint?: (s: S) => ComponentChildren
}) {
  const [q, setQ] = useState('')
  const list = props.servers.filter((s) => finds(q, s.name, s.country))
  const all = list.length > 0 && list.every((s) => props.value.has(s.id))
  const set = (ids: number[], on: boolean) => {
    const v = new Set(props.value)
    for (const id of ids) on ? v.add(id) : v.delete(id)
    props.onChange(v)
  }
  return (
    <div class="sp">
      {props.servers.length > 1 && (
        <div class="sp-bar">
          {props.servers.length > MANY && <Search value={q} onInput={setQ} placeholder={t('Find a server')} />}
          <button type="button" class="btn sm" disabled={!list.length} onClick={() => set(list.map((s) => s.id), !all)}>
            {all ? t('None') : t('All')}
          </button>
          {props.value.size > 0 && <span class="faint">{t('{n} ticked', { n: props.value.size })}</span>}
        </div>
      )}
      <div class="sp-list">
        {list.map((s) => (
          <Check key={s.id} checked={props.value.has(s.id)} onChange={(on) => set([s.id], on)} label={`${flag(s.country || '')} ${s.name}`.trim()} hint={props.hint?.(s)} />
        ))}
        {!list.length && <p class="muted">{t('Nothing matches')}</p>}
      </div>
    </div>
  )
}
