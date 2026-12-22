// Servers with their protocols to tick, for lists that may be long: searched, each server folded with
// what is ticked in it, and scrolling by itself so the window's buttons stay in reach.

import { ComponentChildren } from 'preact'
import { useState } from 'preact/hooks'
import { ServerBrief, flag } from '../api'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { Search } from '../ui'
import { MANY, finds } from './ServerPick'

type Node = ServerBrief['nodes'][number]

export function ServerTree(props: {
  servers: ServerBrief[]
  /** What is said of a server besides its name, e.g. how many of its protocols are ticked. */
  said: (s: ServerBrief) => ComponentChildren
  server: (s: ServerBrief, label: string) => ComponentChildren
  node: (s: ServerBrief, n: Node) => ComponentChildren
  bar?: ComponentChildren
}) {
  const [q, setQ] = useState('')
  const [open, setOpen] = useState<Set<number>>(new Set(props.servers.length <= 2 ? props.servers.map((s) => s.id) : []))
  const nodes = (s: ServerBrief) => s.nodes.filter((n) => !n.pass_only)
  const hit = (n: Node) => finds(q, n.name, n.label, String(n.public_port || n.port))
  const list = props.servers.filter((s) => finds(q, s.name, s.country) || nodes(s).some(hit))
  const toggle = (id: number) => {
    const v = new Set(open)
    v.has(id) ? v.delete(id) : v.add(id)
    setOpen(v)
  }
  return (
    <div class="sp">
      {(props.bar || props.servers.length > MANY) && (
        <div class="sp-bar">
          {props.servers.length > MANY && <Search value={q} onInput={setQ} placeholder={t('Find a server or protocol')} />}
          {props.bar}
        </div>
      )}
      <div class="scope-tree">
        {props.servers.length === 0 && <span class="muted">{t('There are no servers yet.')}</span>}
        {props.servers.length > 0 && !list.length && <span class="muted">{t('Nothing matches')}</span>}
        {list.map((s) => {
          const all = nodes(s)
          const named = finds(q, s.name, s.country)
          // found by a protocol's name: that protocol is shown
          const shown = open.has(s.id) ? all : q.trim() && !named ? all.filter(hit) : []
          return (
            <div class="scope-srv" key={s.id}>
              <div class="scope-head">
                {props.server(s, `${flag(s.country || '')} ${s.name}`.trim())}
                <span class="faint">{all.length ? props.said(s) : t('no protocols yet')}</span>
                {all.length > 0 && (
                  <button type="button" class="proto-fold" aria-expanded={shown.length > 0} aria-label={t('Protocols of {name}', { name: s.name })} onClick={() => toggle(s.id)}>
                    <Icon name="chevron" size="sm" />
                  </button>
                )}
              </div>
              {shown.length > 0 && <div class="scope-nodes">{shown.map((n) => props.node(s, n))}</div>}
            </div>
          )
        })}
      </div>
    </div>
  )
}
