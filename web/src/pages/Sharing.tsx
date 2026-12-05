import { useState } from 'preact/hooks'
import { Server, ago, del, post } from '../api'
import { t } from '../i18n.ts'
import { Icon } from '../icons'
import { Code, ErrorBox, Modal, ask, errText, run, toast } from '../ui'
import { waitAction } from './Protocols'

// Sharing a server between panels: its owner shares it with up to two more panels, each running its
// own protocols and users there - everything but the console; the host stays the owner's.

/** The share code a server shared with this panel gives its owner. */
export function ShareCodeBox(props: { server: Server; code: string }) {
  return (
    <section class="panel share-code">
      <div class="ph">
        <h2 class="h">{t('Waiting for its owner')}</h2>
        <span class="pm">{t('shared with you')}</span>
      </div>
      {(() => {
        const [a, b] = t("Give this share code to the person whose server this is. In their Rosélune panel they open the server's page, choose {action} and paste it. Its agent then reports here too, and you set up your own protocols and users on it. Its console, upgrades and country rule stay theirs.").split('{action}')
        return (
          <p class="muted" style="margin-top:0">
            {a}
            <b>{t('Share with another panel')}</b>
            {b}
          </p>
        )
      })()}
      <Code text={props.code} label={t('Copy share code')} />
      <p class="faint" style="font-size:11.5px;margin-bottom:0">
        {t("The code holds the key this panel's record of the server uses - send it only to that person. A new one (More actions › New share code) makes the old one useless.")}
      </p>
    </section>
  )
}

/** Your own server's sharing: the panels it is shared with, and sharing it with another. */
export function SharingPanel(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  const [adding, setAdding] = useState(false)
  const shares = s.shares || []
  const stop = async (panel: string) => {
    const ok = await ask({
      title: t('Stop sharing {server} with {panel}?', { server: s.name, panel }),
      body: <p style="margin-top:0">{t('Everything that panel runs on {server} - its protocols, users and forwards there - is removed, and its users on {server} are disconnected.', { server: s.name })}</p>,
      confirm: t('Stop sharing'),
      danger: true,
    })
    if (!ok) return
    await run(async () => {
      const r = await del<{ id: number }>(`/api/servers/${s.id}/shares`, { panel })
      const out = await waitAction(r.id, 60000)
      toast(out.status === 'done' ? out.output || t('No longer shared') : out.output || out.status)
      props.onChanged()
    })
  }
  return (
    <section class="panel">
      <div class="ph">
        <h2 class="h">{t('Sharing')}</h2>
        <span class="pm">
          <button class="btn sm" onClick={() => setAdding(true)} disabled={s.status !== 'online' || !s.caps?.share || shares.length >= 2}
            title={!s.caps?.share ? t('Upgrade the agent to 1.0 first') : shares.length >= 2 ? t('Two panels at most') : undefined}>
            <Icon name="plus" size="sm" />
            {t('Share with another panel')}
          </button>
        </span>
      </div>
      {shares.length === 0 ? (
        <p class="muted" style="margin:0">
          {t('Not shared. Another Rosélune panel can run its own protocols and users on {server} too - everything but the console; the server itself stays yours. Two panels at most.', { server: s.name })}
        </p>
      ) : (
        <div class="table-wrap">
          <table class="t">
            <tbody>
              {shares.map((sh) => (
                <tr>
                  <td>
                    <span class={'dot ' + (sh.connected ? 'good' : 'warn')} style="margin-right:8px" />
                    <b>{sh.name || sh.panel}</b>
                    <div class="cell-sub">
                      {sh.name ? sh.panel + ' · ' : ''}
                      {sh.connected ? t('connected') : sh.last_at ? t('last heard {ago}', { ago: ago(sh.last_at) }) : t('not reached yet')}
                      {sh.error ? <span class="warn-ink"> · {sh.error}</span> : null}
                    </div>
                  </td>
                  <td class="actions">
                    <button class="btn sm ghost" onClick={() => void stop(sh.panel)}>
                      {t('Stop sharing')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(s.taken || []).length > 0 && (
        <p class="faint" style="font-size:11.5px;margin:8px 0 0">
          {t('Ports the other panels use here: {ports} - yours cannot take them.', {
            ports: (s.taken || []).map(([a, b]) => (a === b ? a : `${a}-${b}`)).join(', '),
          })}
        </p>
      )}
      {adding && <ShareModal server={s} onClose={() => setAdding(false)} onDone={() => (setAdding(false), props.onChanged())} />}
    </section>
  )
}

function ShareModal(props: { server: Server; onClose: () => void; onDone: () => void }) {
  const s = props.server
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const go = async (e: Event) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const r = await post<{ id: number }>(`/api/servers/${s.id}/shares`, { code: code.trim() })
      const out = await waitAction(r.id, 60000)
      if (out.status !== 'done') throw new Error(out.output || out.status)
      toast(t('{server} is shared - the other panel sees it within a minute', { server: s.name }))
      props.onDone()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={t('Share {server} with another panel', { server: s.name })}
      onClose={props.onClose}
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="share-form" disabled={busy || !code.trim()}>
            {busy ? <span class="spin" /> : t('Share')}
          </button>
        </>
      }
    >
      <form id="share-form" onSubmit={go}>
        {err && <ErrorBox error={err} />}
        {(() => {
          const [a, b] = t("The other panel's owner adds a server there with {action} and sends you its share code. With it, {server}'s agent reports to that panel too, and it can run its own protocols, users, forwards and traffic rules here - on ports and networks yours do not use.", { server: s.name }).split('{action}')
          return (
            <p class="muted" style="margin-top:0">
              {a}
              <b>{t('Shared with me')}</b>
              {b}
            </p>
          )
        })()}
        <p class="muted">
          {t("It never gets the console, and the server stays yours: the agent's and the cores' upgrades, the country rule and relaying are this panel's. You can stop sharing at any time.")}
        </p>
        <textarea class="input mono" rows={3} value={code} placeholder="meridian-share:…" onInput={(e) => setCode(e.currentTarget.value)} spellcheck={false} autoFocus />
      </form>
    </Modal>
  )
}
