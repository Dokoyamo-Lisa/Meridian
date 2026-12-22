// Security: everything that keeps the panel and its servers safe, in one place -
//   - Listening: what listens on the servers, and who can reach it (Listening.tsx);
//   - Protection: what servers, and each new one, do by themselves and what their health check tells of,
//     item by item (guarding.ts), each ticked for all of them or for some;
//   - Your sign-in (SignIn.tsx), the IP allowlist (Allowlist.tsx), countries (Access.tsx) and the
//     block page (BlockPage.tsx).
import { useState } from 'preact/hooks'
import { NewGuard, Risk, Server, get, put, until } from '../api'
import { checkNow } from '../checknow'
import { Choice, Item, choiceBody, choiceOf, doing, lockedOn, standing, watching } from '../guarding.ts'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { inTurn } from '../many'
import { setQuery, useLocation } from '../router'
import { useLang } from '../session'
import { Ago, Empty, ErrorBox, Loading, PageHead, SECONDARY, Tabs, ask, errText, toast, useAsync, usePoll, useResource } from '../ui'
import { Countries } from './Access'
import { portsState } from './AccessControl'
import { AllowlistSettings } from './Allowlist'
import { BlockPageSettings } from './BlockPage'
import { Listening } from './Listening'
import { ServerPick } from './ServerPick'
import { SignInSecurity } from './SignIn'

type Tab = 'protection' | 'listening' | 'signin' | 'allowlist' | 'countries' | 'blockpage'

export function Security() {
  useLang()
  const loc = useLocation()
  const tab = (loc.query.get('tab') as Tab) || 'protection'
  return (
    <>
      <PageHead
        title={t('Security')}
        actions={
          <a class="btn" href="/audit?tab=health">
            <Icon name="activity" size="sm" />
            {t('Health risks')}
          </a>
        }
      />
      <Tabs<Tab>
        value={tab}
        onChange={(next) => setQuery('tab', next === 'protection' ? null : next)}
        tabs={[
          ['protection', t('Protection')],
          ['listening', t('Listening')],
          ['signin', t('Your sign-in')],
          ['allowlist', t('IP allowlist')],
          ['countries', t('Countries')],
          ['blockpage', t('Block page')],
        ]}
      />
      {tab === 'protection' && <Protection />}
      {tab === 'listening' && <Listening />}
      {tab === 'signin' && <SignInSecurity />}
      {tab === 'allowlist' && <AllowlistSettings n="01" />}
      {tab === 'countries' && <Countries />}
      {tab === 'blockpage' && <BlockPageSettings n="01" />}
    </>
  )
}

// ---------------------------------------------------------------- protection

const NEW = 0 // new servers (no server has the id 0)
const names = (list: string[]) => (list.length > 4 ? t('{list} and {n} more', { list: list.slice(0, 3).join(t(', ')), n: list.length - 3 }) : list.join(t(', ')))

function Protection() {
  const list = useResource<Server[]>('/api/servers')
  const first = useAsync(() => get<NewGuard>('/api/security/new-servers'))
  const risks = useResource<Risk[]>('/api/risks?status=open')
  usePoll(() => void list.reload(), SECONDARY)
  const [draft, setDraft] = useState<Record<number, Choice>>({})
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [unfolded, setUnfolded] = useState('')
  const [asking, setAsking] = useState(false)
  const look = async (id?: number) => {
    setAsking(true)
    await checkNow(id ? [id] : [])
    await list.reload()
    setAsking(false)
  }
  if (!list.data || !first.data) {
    const e = list.error || first.error
    return e ? <ErrorBox error={e} retry={() => (void list.reload(), void first.reload())} /> : <Loading />
  }
  const servers = list.data
  const acts = doing()
  const groups = watching()
  const watches = groups.flatMap((g) => g.items)
  const watchKeys = watches.map((w) => w.key)
  const saved = (id: number) => {
    const s = id === NEW ? first.data : servers.find((x) => x.id === id)
    return choiceOf(id === NEW ? first.data : (s as Server | undefined)?.guard, s?.watch_off, watchKeys)
  }
  const now = (id: number) => draft[id] || saved(id)
  const differs = (id: number) => {
    const a = now(id)
    const b = saved(id)
    return Object.keys(b).filter((k) => a[k] !== b[k])
  }
  const changed = [NEW, ...servers.map((s) => s.id)].filter((id) => draft[id] && differs(id).length)
  const nameOf = (id: number) => (id === NEW ? t('New servers') : servers.find((s) => s.id === id)?.name || '')
  const set = (ids: number[], keys: string[], on: (id: number) => boolean) =>
    setDraft((d) => {
      const next = { ...d }
      for (const id of ids) next[id] = { ...now(id), ...Object.fromEntries(keys.filter((k) => id === NEW || !lockedOn(servers.find((s) => s.id === id)!, k)).map((k) => [k, on(id)])) }
      return next
    })
  const every = [...acts.map((a) => a.key), ...watchKeys]
  const reach = servers.filter((s) => every.some((k) => !lockedOn(s, k)))
  const full = [NEW, ...reach.map((s) => s.id)].every((id) => every.every((k) => now(id)[k] || (id !== NEW && lockedOn(servers.find((s) => s.id === id)!, k))))

  const save = async () => {
    const by = (key: string, on: boolean) => changed.filter((id) => now(id)[key] === on && saved(id)[key] !== on).map(nameOf)
    const lines = acts.flatMap((a) => [true, false].map((on) => ({ a, on, names: by(a.key, on) })).filter((x) => x.names.length))
    const told = [true, false].map((on) => ({ on, items: watches.filter((w) => by(w.key, on).length) })).filter((x) => x.items.length)
    const turnsOn = (key: string) => lines.some((x) => x.a.key === key && x.on)
    const ok = await ask({
      title: t('Change what servers do by themselves?'),
      body: (
        <>
          <ul style="margin:0 0 10px;padding-left:18px">
            {lines.map((x) => (
              <li>
                <b>{x.a.label}</b> · {x.on ? t('On') : t('Off')}: {names(x.names)}
              </li>
            ))}
            {told.map((x) => (
              <li>
                <b>{x.on ? t('The health check tells of') : t('The health check no longer tells of')}</b>: {x.items.map((w) => w.label).join(t(', '))}
              </li>
            ))}
          </ul>
          {turnsOn('do:keys_only') && (
            <p style="margin:0 0 10px">{t('With SSH by keys only, passwords stop signing in on a server once a key has signed in there. Make sure you have your key.')}</p>
          )}
          {turnsOn('do:updates') && <p style="margin:0 0 10px">{t('Where the system’s program for updates is missing, it is installed from the archives the server already uses.')}</p>}
          <p class="muted" style="margin-bottom:0">{t('Connected users are not affected. You can change it back here at any time.')}</p>
        </>
      ),
      confirm: t('Save'),
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    const failed: string[] = []
    const left: Record<number, Choice> = {}
    await inTurn(changed.map((id) => ({ id, name: nameOf(id) })), async ({ id }) => {
      try {
        await put(id === NEW ? '/api/security/new-servers' : `/api/servers/${id}/guard`, choiceBody(now(id)))
      } catch (e) {
        failed.push(`${nameOf(id)}: ${errText(e)}`)
        left[id] = now(id)
      }
    })
    await Promise.all([list.reload(), first.reload()])
    setDraft(left)
    setBusy(false)
    if (failed.length) setErr(failed.join(' · '))
    else toast(t('Saved'))
  }

  const row = (it: Item) => {
    const open = servers.filter((s) => !lockedOn(s, it.key))
    const shut = servers.filter((s) => lockedOn(s, it.key))
    const on = open.filter((s) => now(s.id)[it.key])
    const found = it.key.startsWith('see:') ? (risks.data || []).filter((r) => r.watch === it.key.slice(4)).length : 0
    const isOpen = unfolded === it.key
    return (
      <div class={'gi' + (isOpen ? ' open' : '')} key={it.key}>
        <label class="gi-all">
          <input
            type="checkbox"
            disabled={!open.length || busy}
            checked={open.length > 0 && on.length === open.length}
            ref={(el) => {
              if (el) el.indeterminate = on.length > 0 && on.length < open.length
            }}
            onChange={(e) => set(open.map((s) => s.id), [it.key], ((v) => () => v)(e.currentTarget.checked))}
          />
          <span>
            <b>{it.label}</b>
            <small>{it.hint}</small>
          </span>
        </label>
        {found > 0 && (
          <a class="gi-found" href="/audit?tab=health">
            {tCount(found, '{n} open risk', '{n} open risks')}
          </a>
        )}
        <label class="gi-new">
          <input type="checkbox" disabled={busy} checked={now(NEW)[it.key]} onChange={(e) => set([NEW], [it.key], ((v) => () => v)(e.currentTarget.checked))} />
          <span>{t('New servers')}</span>
        </label>
        <button type="button" class="gi-who" aria-expanded={isOpen} disabled={!servers.length} onClick={() => setUnfolded(isOpen ? '' : it.key)} aria-label={t('{item}: choose servers', { item: it.label })}>
          <span>{t('{on} of {all}', { on: on.length, all: servers.length })}</span>
          <Icon name="chevron" size="sm" />
        </button>
        {isOpen && (
          <div class="gi-servers">
            <ServerPick servers={open} value={new Set(on.map((s) => s.id))} onChange={(v) => set(open.map((s) => s.id), [it.key], (id) => v.has(id))} />
            {shut.map((s) => (
              <p class="faint">
                {s.name}: {lockedOn(s, it.key)}
              </p>
            ))}
          </div>
        )}
      </div>
    )
  }

  return (
    <>
      <section class="panel">
        <div class="ph">
          <span class="pn">01</span>
          <h2 class="h">{t('What servers do by themselves')}</h2>
          <span class="pm">
            <button type="button" class="btn sm" disabled={busy || full} onClick={() => set([NEW, ...reach.map((s) => s.id)], every, () => true)}>
              {t('Turn everything on')}
            </button>
          </span>
        </div>
        <div class="gi-list">{acts.map(row)}</div>
      </section>
      <section class="panel">
        <div class="ph">
          <span class="pn">02</span>
          <h2 class="h">{t('What the health check tells you of')}</h2>
        </div>
        <p class="muted gi-lead">{t('Every 15 minutes. It only tells: nothing is stopped or changed by it. What it found is in Audit.')}</p>
        {groups.map((g) => (
          <div class="gi-group">
            <h3>{g.title}</h3>
            <div class="gi-list">{g.items.map(row)}</div>
          </div>
        ))}
      </section>
      <section class="panel">
        <div class="ph">
          <span class="pn">03</span>
          <h2 class="h">{t('Server by server')}</h2>
          {servers.length > 0 && (
            <span class="pm">
              <button type="button" class="btn sm" disabled={asking || servers.every((s) => s.checking)} onClick={() => void look()}>
                <Icon name="refresh" size="sm" />
                {t('Check now')}
              </button>
            </span>
          )}
        </div>
        <p class="muted gi-lead">{t('What could not be set up is tried again a day later, or when you check now.')}</p>
        {servers.map((s) => {
          const why = lockedOn(s, 'do:ssh_ban')
          const later = why ? '' : lockedOn(s, 'do:harden')
          const all = standing(s)
          const good = all.filter((x) => x.state === 'on')
          const looked = Math.min(...good.map((x) => x.at))
          const banned = s.guard_now?.banned?.length || 0
          const n = (keys: string[]) => keys.filter((k) => now(s.id)[k]).length
          return (
            <div class={'gs' + (changed.includes(s.id) ? ' edited' : '')} key={s.id}>
              <div class="gs-name">
                <a href={`/servers/${s.id}`}>{s.name}</a>
                {s.checking ? (
                  <span class="faint"> · {t('checking…')}</span>
                ) : (
                  all.some((x) => x.state === 'off') && (
                    <button type="button" class="btn sm ghost" disabled={asking} onClick={() => void look(s.id)} aria-label={t('Check {name} now', { name: s.name })}>
                      {t('Check now')}
                    </button>
                  )
                )}
                {(why || later) && <div class="cell-sub">{why || t('{what} for the rest', { what: later })}</div>}
                {!why &&
                  all
                    .filter((x) => x.state !== 'on')
                    .map((x) => (
                      <div class={'cell-sub' + (x.state === 'off' ? ' crit-ink' : x.state === 'stale' ? ' warn-ink' : '')}>
                        {x.label}: {x.word}
                        {x.why && ` - ${x.why}`}
                        {x.at > 0 && (
                          <>
                            {' · '}
                            <Ago ts={x.at} />
                          </>
                        )}
                        {!!x.next && ` · ${t('tried again {when}', { when: x.next * 1000 > Date.now() ? until(x.next) : t('soon') })}`}
                      </div>
                    ))}
                {banned > 0 && <div class="cell-sub">{tCount(banned, '{n} address blocked now', '{n} addresses blocked now')}</div>}
              </div>
              {!s.guest && (
                <>
                  <span>
                    {all.length ? t('{n} of {all} protections in force', { n: good.length, all: all.length }) : t('No protections on')}
                    {good.length > 0 && (
                      <small class="cell-sub">
                        {t('checked')} <Ago ts={looked} />
                      </small>
                    )}
                  </span>
                  <span>{t('{n} of {all} watches', { n: n(watchKeys), all: watchKeys.length })}</span>
                  <a href={`/servers/${s.id}`}>{portsState(s)}</a>
                </>
              )}
            </div>
          )
        })}
        {!servers.length && <Empty title={t('No servers yet')}>{t('What you tick for new servers applies to the first one you add.')}</Empty>}
      </section>
      {err && <ErrorBox error={err} />}
      {changed.length > 0 && (
        <div class="gd-save">
          <span>
            {changed.includes(NEW) && t('New servers')}
            {changed.includes(NEW) && changed.length > 1 && ' · '}
            {changed.length > (changed.includes(NEW) ? 1 : 0) &&
              tCount(changed.length - (changed.includes(NEW) ? 1 : 0), '{n} server changed', '{n} servers changed')}
          </span>
          <button class="btn ghost" disabled={busy} onClick={() => setDraft({})}>
            {t('Discard')}
          </button>
          <button class="btn primary" disabled={busy} onClick={() => void save()}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </div>
      )}
    </>
  )
}
