// EditGrid: a list of things with their settings side by side, each value a button that changes it. Tick
// several rows and a click on a value in any of them changes it for all of them.

import { ComponentChildren } from 'preact'
import { useState } from 'preact/hooks'
import { t, tCount } from '../i18n.ts'
import { Empty, ErrorBox, Menu, Modal, More, errText, useShown } from '../ui'

export interface Column<T, K extends string> {
  key: K
  label: string
  /** The value as it is now; null: nothing is set. */
  value: (row: T) => ComponentChildren | null
  /** A second, quieter line. */
  sub?: (row: T) => ComponentChildren
  warn?: (row: T) => boolean
  /** Changed for one row at a time, also when several are ticked. */
  one?: boolean
}

/** Rows under a heading of their own. */
export interface Group<T> {
  id: number
  head: ComponentChildren
  rows: T[]
  folded?: boolean
}

export function EditGrid<T extends { id: number; name: string }, K extends string>(props: {
  rows: T[]
  groups?: Group<T>[]
  columns: Column<T, K>[]
  head: string
  href: (row: T) => string
  note?: (row: T) => ComponentChildren
  picked: Set<number>
  onPick: (v: Set<number> | ((now: Set<number>) => Set<number>)) => void
  onEdit: (key: K, rows: T[]) => void
  /** What can be done with the ticked rows besides changing a value. */
  actions?: (rows: T[]) => ComponentChildren
  /** What else can be done with one row: the buttons of a menu at its end. */
  menu?: (row: T) => ComponentChildren
  deps?: unknown[]
}) {
  const { rows, picked } = props
  const [n, more] = useShown(props.deps || [], 50)
  const chosen = rows.filter((r) => picked.has(r.id))
  const all = rows.length > 0 && chosen.length === rows.length
  const pick = (id: number, on: boolean) =>
    props.onPick((now) => {
      const next = new Set(now)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })
  if (!rows.length && !props.groups?.length) return <Empty title={t('Nothing matches')} />
  let left = n
  return (
    <div class={'gd lm' + (props.columns.length % 3 ? '' : ' by3') + (props.menu ? ' menus' : '')} style={{ '--lm-n': props.columns.length } as any}>
      <div class={'lm-bar' + (chosen.length ? ' on' : '')} role="region" aria-label={t('Selected')}>
        <label class="lm-all">
          <input
            type="checkbox"
            checked={all}
            ref={(el) => {
              if (el) el.indeterminate = chosen.length > 0 && !all
            }}
            onChange={() => props.onPick(all ? new Set() : new Set(rows.map((r) => r.id)))}
          />
          <b>{chosen.length ? t('{n} ticked', { n: chosen.length }) : t('Select all {n}', { n: rows.length })}</b>
        </label>
        <span class="lm-hint">{chosen.length ? t('Click a value in a ticked row to change it for all of them.') : t('Click a value to change it, or tick several to change them together.')}</span>
        {chosen.length > 0 && props.actions && <span class="lm-acts">{props.actions(chosen)}</span>}
      </div>
      <div class="lm-row lm-head" aria-hidden="true">
        <span />
        <span>{props.head}</span>
        {props.columns.map((c) => (
          <span key={c.key}>{c.label}</span>
        ))}
      </div>
      {props.groups
        ? props.groups.map((g) => {
            if (left <= 0) return null
            const list = g.folded ? [] : g.rows.slice(0, left)
            left -= list.length + 1
            return (
              <section class="lm-group" key={g.id}>
                <header>{g.head}</header>
                {list.map(line)}
              </section>
            )
          })
        : rows.slice(0, n).map(line)}
      <More onMore={more} done={props.groups ? left > 0 : n >= rows.length} at={n} />
    </div>
  )

  function line(r: T) {
        const on = picked.has(r.id)
        const many = on && chosen.length > 1
        return (
          <div class={'lm-row' + (on ? ' on' : '')} key={r.id}>
            <label class="lm-pick">
              <input type="checkbox" checked={on} aria-label={r.name} onChange={(e) => pick(r.id, e.currentTarget.checked)} />
            </label>
            <div class="lm-name">
              <a href={props.href(r)}>{r.name}</a>
              {props.note && <small>{props.note(r)}</small>}
            </div>
            {props.columns.map((c) => {
              const v = c.value(r)
              const sub = c.sub?.(r)
              return (
                <button
                  type="button"
                  key={c.key}
                  class={'lm-cell' + (v === null ? ' none' : '') + (c.warn?.(r) ? ' warn' : '')}
                  title={many && !c.one ? t('Change {what} for {n}', { what: c.label, n: chosen.length }) : t('Change {what}', { what: c.label })}
                  aria-label={`${c.label}, ${r.name}`}
                  onClick={() => props.onEdit(c.key, many && !c.one ? chosen : [r])}
                >
                  <i>{c.label}</i>
                  <span>{v === null ? '—' : v}</span>
                  {sub && <small>{sub}</small>}
                </button>
              )
            })}
            {props.menu && (
              <span class="lm-menu">
                <Menu label={t('More for {name}', { name: r.name })}>{props.menu(r)}</Menu>
              </span>
            )}
          </div>
        )
  }
}

/** The window one value is changed in, for one thing or several. */
export function EditModal(props: {
  what: string
  rows: { name: string }[]
  many: string
  ready: boolean
  save: () => Promise<void>
  onClose: () => void
  wide?: boolean
  danger?: boolean
  children: ComponentChildren
}) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const several = props.rows.length > 1
  const submit = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await props.save()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={`${props.what} · ${several ? props.many : props.rows[0].name}`}
      onClose={props.onClose}
      wide={props.wide}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class={'btn ' + (props.danger ? 'danger' : 'primary')} form="grid-edit" disabled={busy || !props.ready}>
            {busy ? <span class="spin" /> : several ? t('Save for {n}', { n: props.rows.length }) : t('Save')}
          </button>
        </>
      }
    >
      <form id="grid-edit" onSubmit={submit}>
        {err && <ErrorBox error={err} />}
        {several && (
          <p class="lm-who">
            {props.rows.slice(0, 8).map((r) => r.name).join(', ')}
            {props.rows.length > 8 && ' ' + tCount(props.rows.length - 8, 'and {n} more', 'and {n} more')}
          </p>
        )}
        {props.children}
      </form>
    </Modal>
  )
}

/** The value all rows share, or undefined where they differ. */
export function shared<T, V>(rows: T[], of: (row: T) => V): V | undefined {
  const v = of(rows[0])
  return rows.every((r) => of(r) === v) ? v : undefined
}
