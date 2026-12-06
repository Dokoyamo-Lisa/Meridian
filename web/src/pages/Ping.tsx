import { useMemo, useState } from 'preact/hooks'
import { PingMonitor, del, get, patch, post, ServerBrief } from '../api'
import { intlLocale, t } from '../i18n.ts'
import { Icon } from '../icons'
import { everyOptions, everyText, latestText } from '../pingfmt'
import { Check, Empty, ErrorBox, Field, Loading, Modal, Seg, ask, errText, run, toast, useAsync, usePoll, SECONDARY } from '../ui'

// Ping monitors: addresses the servers measure the way to at fixed intervals - three ICMP echoes or
// three TCP connections a round. The status page charts them in a server's details (those marked
// public, without their addresses); rounds measured while a server cannot reach the panel arrive later.

export function PingTab(props: { servers: ServerBrief[] }) {
  const list = useAsync(() => get<PingMonitor[]>('/api/ping-monitors'))
  usePoll(() => list.reload(), SECONDARY)
  const [edit, setEdit] = useState<PingMonitor | 'new' | null>(null)
  const names = useMemo(() => new Map(props.servers.map((s) => [s.id, s.name])), [props.servers])
  const toggle = (m: PingMonitor) =>
    run(() => patch(`/api/ping-monitors/${m.id}`, { enabled: !m.enabled }), m.enabled ? t('{name} paused', { name: m.name }) : t('{name} measuring again', { name: m.name })).then(list.reload)
  const remove = async (m: PingMonitor) => {
    if (
      await ask({
        title: t('Remove {name}?', { name: m.name }),
        body: <p style="margin-top:0">{t('The servers stop measuring it and what it measured so far is deleted - its charts go too.')}</p>,
        confirm: t('Remove'),
        danger: true,
      })
    )
      await run(() => del(`/api/ping-monitors/${m.id}`), t('{name} removed', { name: m.name })).then(list.reload)
  }
  return (
    <>
      <div class="row" style="margin-bottom:12px">
        <span class="muted grow">
          {t(
            "Each server measures the way to these addresses on a schedule - three ICMP echoes, or three TCP connections, a round. A server's details on the status page chart the round trips and the rounds lost; rounds measured while a server cannot reach the panel arrive later, so no gap is left that the server itself did not have.",
          )}
        </span>
        <button class="btn" onClick={() => setEdit('new')} disabled={(list.data?.length || 0) >= 20}>
          <Icon name="plus" size="sm" />
          {t('Add a monitor')}
        </button>
      </div>
      {!list.data ? (
        list.error ? <ErrorBox error={list.error} retry={list.reload} /> : <Loading />
      ) : list.data.length === 0 ? (
        <Empty title={t('No ping monitors')} action={<button class="btn" onClick={() => setEdit('new')}>{t('Add a monitor')}</button>}>
          {t("Measure the way from your servers to a site, a DNS resolver or another server - for example 1.1.1.1, or your users' favourite sites over TCP port 443.")}
        </Empty>
      ) : (
        <div class="table-wrap">
          <table class="t ping-t">
            <thead>
              <tr>
                <th>{t('Monitor')}</th>
                <th>{t('Every')}</th>
                <th>{t('Measured from')}</th>
                <th>{t('Last hour')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {list.data.map((m) => (
                <tr class={m.enabled ? '' : 'dim'}>
                  <td>
                    <div class="nowrap">
                      <b>{m.name}</b> {!m.public && <span class="badge">{t('Not on the status page')}</span>} {!m.enabled && <span class="badge warn">{t('Paused')}</span>}
                    </div>
                    <div class="cell-sub mono">
                      {m.kind === 'tcp' ? `TCP ${m.target}:${m.port}` : `ICMP ${m.target}`}
                    </div>
                  </td>
                  <td class="nowrap muted">{everyText(m.every_secs)}</td>
                  <td class="muted">{m.servers.length ? m.servers.map((id) => names.get(id) || t('removed server #{id}', { id })).join(', ') : t('All servers')}</td>
                  <td>
                    {m.latest.length === 0 ? (
                      <span class="faint">{m.enabled ? t('waiting for the first rounds') : '—'}</span>
                    ) : (
                      <div class="ping-latest">
                        {m.latest.map((l) => (
                          <span class={'badge ' + latestText(l).cls} title={t('Last round {time}', { time: new Date(l.ts * 1000).toLocaleTimeString(intlLocale()) })}>
                            {names.get(l.server_id) || `#${l.server_id}`} · {latestText(l).text}
                          </span>
                        ))}
                      </div>
                    )}
                  </td>
                  <td class="actions nowrap">
                    <button class="btn sm ghost" onClick={() => setEdit(m)}>
                      {t('Edit')}
                    </button>
                    <button class="btn sm ghost" onClick={() => toggle(m)}>
                      {m.enabled ? t('Pause') : t('Resume')}
                    </button>
                    <button class="btn sm ghost" onClick={() => remove(m)} aria-label={t('Remove {name}', { name: m.name })}>
                      <Icon name="trash" size="sm" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {edit && <PingModal monitor={edit === 'new' ? null : edit} servers={props.servers} onClose={() => setEdit(null)} onSaved={list.reload} />}
    </>
  )
}

function PingModal(props: { monitor: PingMonitor | null; servers: ServerBrief[]; onClose: () => void; onSaved: () => void }) {
  const m = props.monitor
  const [name, setName] = useState(m?.name || '')
  const [target, setTarget] = useState(m?.target || '')
  const [kind, setKind] = useState<'icmp' | 'tcp'>(m?.kind || 'icmp')
  const [port, setPort] = useState(m?.port || 443)
  const [every, setEvery] = useState(m?.every_secs || 60)
  const [all, setAll] = useState(!m || m.servers.length === 0)
  const [picked, setPicked] = useState<number[]>(m?.servers || [])
  const [pub, setPub] = useState(m ? m.public : true)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const body = { name: name.trim(), target: target.trim(), kind, port: kind === 'tcp' ? port : 0, every_secs: every, servers: all ? [] : picked, public: pub }
      if (m) await patch(`/api/ping-monitors/${m.id}`, body)
      else await post('/api/ping-monitors', body)
      toast(m ? t('Monitor saved') : t('The servers start measuring within seconds'))
      props.onSaved()
      props.onClose()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={m ? t('Edit {name}', { name: m.name }) : t('Add a ping monitor')}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="ping-form" disabled={busy || !target.trim() || (!all && !picked.length)}>
            {busy ? <span class="spin" /> : m ? t('Save') : t('Add')}
          </button>
        </>
      }
    >
      <form id="ping-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <Field label={t('Address')} hint={t('A host name or an IP address on the internet, e.g. 1.1.1.1 or www.example.com.')}>
          <input class="input mono" value={target} placeholder="1.1.1.1" onInput={(e) => setTarget(e.currentTarget.value)} autoComplete="off" spellcheck={false} required />
        </Field>
        <Field label={t('Name')} hint={t("What the charts call it. Empty: the address - which the status page never shows: visitors read 'Probe 1', 'Probe 2' instead.")}>
          <input class="input" value={name} maxLength={48} placeholder={target.trim() || 'Cloudflare DNS'} onInput={(e) => setName(e.currentTarget.value)} />
        </Field>
        <div class="inline-fields">
          <Field label={t('How')} hint={kind === 'icmp' ? t('An echo request, like ping. Some hosts do not answer it.') : t('The time a TCP connection takes - works where ICMP is filtered.')}>
            <Seg<'icmp' | 'tcp'>
              value={kind}
              onChange={setKind}
              options={[
                ['icmp', 'ICMP'],
                ['tcp', 'TCP'],
              ]}
            />
          </Field>
          {kind === 'tcp' && (
            <Field label={t('Port')}>
              <input class="input" type="number" min={1} max={65535} value={port} onInput={(e) => setPort(Number(e.currentTarget.value))} style="width:110px" />
            </Field>
          )}
        </div>
        <Field label={t('Every')} hint={t('How often each server measures it. A round is three probes.')}>
          <Seg<number> value={every} onChange={setEvery} options={everyOptions(m?.every_secs)} />
        </Field>
        <Field label={t('Measured from')}>
          <Check checked={all} onChange={setAll} label={t('All servers')} hint={t('New servers too.')} />
          {!all && (
            <div class="ping-servers">
              {props.servers.map((s) => (
                <Check
                  checked={picked.includes(s.id)}
                  onChange={(v) => setPicked(v ? [...picked, s.id] : picked.filter((x) => x !== s.id))}
                  label={s.name}
                  hint={s.guest ? t('Shared with you: it measures public addresses only') : undefined}
                />
              ))}
              {(m?.servers || [])
                .filter((id) => !props.servers.some((s) => s.id === id))
                .map((id) => (
                  <Check
                    checked={picked.includes(id)}
                    onChange={(v) => setPicked(v ? [...picked, id] : picked.filter((x) => x !== id))}
                    label={t('Removed server #{id}', { id })}
                    hint={t('Deleted since: it measures nothing. Untick it to drop it from the list.')}
                  />
                ))}
            </div>
          )}
        </Field>
        <Check
          checked={pub}
          onChange={setPub}
          label={t('Show on the status page')}
          hint={t("In a server's details, when the status page shows ping charts (Settings › Status page). Visitors see its name and the round trips - never the address.")}
        />
      </form>
    </Modal>
  )
}
