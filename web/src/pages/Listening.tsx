// Security › Listening: what listens on each server, whose it is, and who can reach it. Three things are
// shown apart, because one says little about the next: the addresses a program listens on, what the host's
// own firewall lets through, and what was seen when the port was tried from outside. What nobody tried says so.
import { useState } from 'preact/hooks'
import { ListenPort, ListeningSummary, ListeningView, Server, get, post } from '../api'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { setQuery, useLocation } from '../router'
import { Ago, Empty, ErrorBox, Loading, Menu, SECONDARY, run, useAsync, usePoll, useResource } from '../ui'

export function Listening() {
  const loc = useLocation()
  const list = useAsync(() => get<ListeningSummary[]>('/api/security/listening'))
  const servers = useResource<Server[]>('/api/servers')
  usePoll(() => void list.reload(), SECONDARY)
  if (!list.data) return list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
  const open = Number(loc.query.get('server') || (list.data.length === 1 ? list.data[0].server_id : 0))
  if (!list.data.length) return <Empty title={t('No servers yet')}>{t('Once a server’s agent connects, what listens on it is listed here.')}</Empty>
  return (
    <section class="panel">
      <p class="muted gi-lead">{t('A port is really open only when it answered from outside. The panel tries once a day and when something changes.')}</p>
      {list.data.map((s) => {
        const on = open === s.server_id
        return (
          <div class={'ls' + (on ? ' open' : '')} key={s.server_id}>
            <button type="button" class="ls-head" aria-expanded={on} onClick={() => setQuery('server', on ? null : String(s.server_id))}>
              <b>{s.server}</b>
              <span class="ls-sum">
                {s.stale ? (
                  <span class="warn-ink">{t('not up to date')}</span>
                ) : (
                  <>
                    {s.manage_open.length > 0 && <span class="warn-ink">{t('management reachable: {ports}', { ports: s.manage_open.join(t(', ')) })}</span>}
                    {s.unknown > 0 && <span class="warn-ink">{t('{n} of unknown programs', { n: s.unknown })}</span>}
                    <span>{t('{n} of {all} reached from outside', { n: s.open, all: s.ports })}</span>
                    {s.unverified > 0 && <span class="faint">{t('{n} not verified', { n: s.unverified })}</span>}
                  </>
                )}
              </span>
              <Icon name="chevron" size="sm" />
            </button>
            {on && <OneServer id={s.server_id} servers={servers.data || []} onChecked={() => void list.reload()} />}
          </div>
        )
      })}
    </section>
  )
}

function OneServer(props: { id: number; servers: Server[]; onChecked: () => void }) {
  const v = useAsync(() => get<ListeningView>(`/api/servers/${props.id}/listening`), [props.id])
  const [local, setLocal] = useState(false)
  const checking = !!v.data?.checking
  usePoll(
    () => {
      void v.reload()
      if (checking) props.onChecked()
    },
    checking ? 3000 : SECONDARY,
    [props.id, checking],
  )
  const d = v.data
  if (!d) return v.error ? <ErrorBox error={v.error} retry={v.reload} /> : <Loading />
  const others = props.servers.filter((s) => s.id !== props.id && !s.guest && s.status === 'online' && s.caps?.guard_more)
  const tryFrom = async (from: number) => {
    if (await run(() => post(`/api/servers/${props.id}/listening/check`, { from }), t('Trying…'))) void v.reload()
  }
  const inside = d.ports.filter((p) => p.outside === 'local')
  const shown = d.ports.filter((p) => p.outside !== 'local')
  return (
    <div class="ls-body">
      <div class="ls-bar">
        <span class={d.stale ? 'warn-ink' : 'faint'}>
          {d.at ? (
            <>
              {t('Looked at')} <Ago ts={d.at} />
            </>
          ) : (
            t('Nothing reported yet')
          )}
          {' · '}
          {d.checked_at ? (
            <>
              {t('tried from outside')} <Ago ts={d.checked_at} />
            </>
          ) : (
            t('never tried from outside')
          )}
        </span>
        {d.checking ? (
          <span class="row" style="gap:8px">
            <span class="spin" /> {t('Trying…')}
          </span>
        ) : (
          <Menu label={t('Try from outside')} button={t('Try from outside')}>
            <button disabled={d.panel_here || d.stale} onClick={() => void tryFrom(0)}>
              {d.panel_here ? t('This panel (runs on this very server)') : t('This panel')}
            </button>
            {others.map((s) => (
              <button disabled={d.stale} onClick={() => void tryFrom(s.id)}>
                {s.name}
              </button>
            ))}
          </Menu>
        )}
      </div>
      {!d.supported && <p class="faint ls-note">{t('With agent 1.7.5 or later this also shows the program’s file, its container and what the host’s firewall lets through.')}</p>}
      {d.partial && <p class="warn-ink ls-note">{t('Not everything could be seen: {why}', { why: d.partial })}</p>}
      {d.nat && <p class="faint ls-note">{t('This server sits behind its provider’s address translation. Write down the ports it forwards in the server’s settings; until then another machine may be the one that answers.')}</p>}
      {shown.length > 0 && (
        <div class="lp lp-top" aria-hidden="true">
          <span>{t('Port')}</span>
          <span>{t('Program')}</span>
          <span>{t('Listens on')}</span>
          <span>{t('Host’s firewall')}</span>
          <span>{t('From outside')}</span>
        </div>
      )}
      {shown.map((p, i) => (
        <PortRow key={`${p.proto}${p.port}${p.to || ''}${i}`} p={p} />
      ))}
      {!shown.length && d.at > 0 && <p class="muted ls-note">{t('Nothing here listens for others.')}</p>}
      {inside.length > 0 && (
        <button type="button" class="btn sm ghost" style="margin-top:8px" aria-expanded={local} onClick={() => setLocal(!local)}>
          {local ? t('Hide those only the server itself can reach') : tCount(inside.length, '{n} port only the server itself can reach', '{n} ports only the server itself can reach')}
        </button>
      )}
      {local && inside.map((p, i) => <PortRow key={`l${p.proto}${p.port}${i}`} p={p} />)}
    </div>
  )
}

function rulesSay(p: ListenPort): string {
  switch (p.rules) {
    case 'open':
      return t('lets anyone in')
    case 'some':
      return t('only {list}', { list: (p.from || []).slice(0, 3).join(t(', ')) + ((p.from || []).length > 3 ? ' …' : '') })
    case 'closed':
      return t('keeps everyone out')
  }
  return t('unknown')
}

function PortRow(props: { p: ListenPort }) {
  const p = props.p
  const unknown = p.program === 'unknown' || !p.program
  const kernel = p.uid === -1 && !p.to && (unknown || p.program === 'kernel')
  const from = (n: string) => n || t('the panel')
  const binds = p.binds?.length ? p.binds : [p.bind]
  const seen = p.reach.filter((r) => r.state !== 'unknown')
  const missed = p.reach.filter((r) => r.state === 'unknown')
  const head = { open: t('reachable'), limited: t('only addresses let in'), closed: t('not reachable'), partly: t('not fully verified'), unverified: t('not verified'), local: t('this server only'), udp: t('UDP: cannot be tried') }[p.outside]
  const tone = p.outside === 'open' ? (p.manage ? 'warn-ink' : '') : p.outside === 'closed' || p.outside === 'limited' ? 'good-ink' : 'faint'
  return (
    <div class="lp">
      <div class="lp-port">
        <b>{p.port}</b>
        <small>
          {p.proto}
          {p.manage ? ` · ${t('management')}` : ''}
        </small>
      </div>
      <div class="lp-who">
        <span class={unknown && !kernel ? 'warn-ink' : ''}>{kernel ? t('the kernel') : unknown ? t('owner unknown') : p.program}</span>
        <small>{[p.container ? t('container {id}', { id: p.container }) : p.unit, p.path].filter(Boolean).join(' · ')}</small>
      </div>
      <div data-l={t('Listens on')}>
        {binds.includes('0.0.0.0') && binds.includes('::')
          ? t('every address')
          : binds.map((b) => (b === '0.0.0.0' ? t('every IPv4 address') : b === '::' ? t('every IPv6 address') : b)).join(t(', '))}
        {p.to && <small>{t('passed on to {to}', { to: p.to })}</small>}
      </div>
      <div data-l={t('Host’s firewall')} class={!p.rules || p.rules === 'unknown' ? 'faint' : ''}>
        {rulesSay(p)}
      </div>
      <div data-l={t('From outside')}>
        <span class={tone}>{head}</span>
        {seen.map((r) => (
          <small>
            {from(r.from_name)} → {r.addr.includes(':') ? 'IPv6' : 'IPv4'}: {r.state === 'open' ? t('answered in {ms} ms', { ms: r.ms }) : r.state === 'refused' ? t('refused') : t('no answer')} · <Ago ts={r.at} />
          </small>
        ))}
        {missed.map((r) => (
          <small>
            {from(r.from_name)} → {r.addr.includes(':') ? 'IPv6' : 'IPv4'}: {t('could not be tried from there')}
          </small>
        ))}
      </div>
    </div>
  )
}
