// A server's security mode: what its agent does by itself to keep the server safe, and what its health
// check tells of (guarding.ts has every item). A new server starts with all of it. Changing it needs this browser and a confirmation; it is never done by a token, an assistant or the bot.
import { useState } from 'preact/hooks'
import { Server, ago, put } from '../api'
import { Choice, Item, choiceBody, choiceOf, doing, lockedOn, standing, watchItems, watching } from '../guarding.ts'
import { t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Ago, Check, ErrorBox, Part, ask, errText, toast } from '../ui'

export function SecurityModePanel(props: { server: Server; onChanged: () => void }) {
  const s = props.server
  const g = s.guard
  const now = s.guard_now
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [draft, setDraft] = useState<Choice | null>(null)
  const [showWatches, setShowWatches] = useState(false)
  const acts = doing()
  const groups = watching()
  const watches = watchItems()
  const kept = choiceOf(g, s.watch_off, watches.map((w) => w.key))
  const v = draft || kept
  const can = !lockedOn(s, 'do:ssh_ban')
  const changed = Object.keys(kept).some((k) => v[k] !== kept[k])
  const tick = (key: string, on: boolean) => setDraft({ ...v, [key]: on })
  const check = (it: Item) => (
    <Check key={it.key} checked={v[it.key]} disabled={!!lockedOn(s, it.key)} onChange={(on) => tick(it.key, on)} label={it.label} hint={it.hint} />
  )

  const save = async () => {
    const parts = acts.filter((a) => v[a.key])
    const off = watches.filter((w) => !v[w.key])
    const on = parts.length > 0
    const ok = await ask({
      title: on ? t('Let {name} guard itself?', { name: s.name }) : t('Turn the security mode off on {name}?', { name: s.name }),
      body: on ? (
        <>
          <p style="margin-top:0">{t('From now on its agent does this by itself, without asking:')}</p>
          <ul style="margin:0 0 10px;padding-left:18px">
            {parts.map((a) => (
              <li>{a.label}</li>
            ))}
          </ul>
          {v['do:keys_only'] && !kept['do:keys_only'] && (
            <p style="margin:0 0 10px">{t('With SSH by keys only, passwords stop signing in on a server once a key has signed in there. Make sure you have your key.')}</p>
          )}
          {off.length > 0 && (
            <p style="margin:0 0 10px">
              {t('The health check no longer tells of')}: {off.map((w) => w.label).join(t(', '))}
            </p>
          )}
          <p class="muted" style="margin-bottom:0">{t('Everything it does is in this server’s timeline. You can turn it off here at any time.')}</p>
        </>
      ) : (
        <p style="margin-top:0">
          {t('Its agent stops guarding {name}: blocked addresses are let go, and SSH takes passwords again where its own settings allow them. What the health check finds waits for your click again.', { name: s.name })}
        </p>
      ),
      confirm: on ? t('Turn it on') : t('Turn it off'),
      danger: !on,
    })
    if (!ok) return
    setBusy(true)
    setErr('')
    try {
      await put(`/api/servers/${s.id}/guard`, choiceBody(v))
      toast(on ? t('The security mode is on') : t('The security mode is off'))
      setDraft(null)
      props.onChanged()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section class="panel">
      <div class="ph">
        <span class="pn">12</span>
        <h2 class="h">{t('Security mode')}</h2>
        <span class="pm">{g ? <span class="badge good">{t('On')}</span> : <span class="badge">{t('Off')}</span>}</span>
      </div>
      <p class="muted" style="margin-top:0">
        {t('What this server’s agent does by itself. Everything else it finds waits for your click.')}
      </p>
      {!can && (
        <div class="callout warn">
          <Icon name="alert" size="sm" />
          <div>{t('The security mode needs agent 1.4 or later on this server - upgrade its agent first (nobody is disconnected by that).')}</div>
        </div>
      )}
      {can && lockedOn(s, 'do:harden') && <p class="faint" style="margin:0 0 8px">{t('Some of these need agent 1.7.5 or later on this server.')}</p>}
      {err && <ErrorBox error={err} />}
      <fieldset class="lockable" disabled={!can || busy}>
        {acts.map(check)}
        <Part
          title={t('What the health check tells you of')}
          said={t('{n} of {all} watches', { n: watches.filter((w) => v[w.key]).length, all: watches.length })}
          open={showWatches}
          onToggle={() => setShowWatches(!showWatches)}
        >
          {groups.map((x) => (
            <div class="gi-group">
              <h3>{x.title}</h3>
              <div class="gi-checks">{x.items.map(check)}</div>
            </div>
          ))}
        </Part>
      </fieldset>
      {g && (
        <p class="faint" style="font-size:11.5px;margin:4px 0 0">
          {g.by ? t('Turned on by {by}', { by: g.by }) : t('On since the server was added:')} <span>{ago(g.at)}</span>
          {g.trusted?.length ? ` · ${t('never blocked: {list}', { list: g.trusted.join(', ') })}` : ''}
        </p>
      )}
      {standing(s).length > 0 && (
        <div class="sg">
          {standing(s).map((x) => (
            <div>
              <span class={'dot ' + { on: 'good', off: 'crit', waiting: '', stale: 'warn', unknown: '' }[x.state]} />
              <span>{x.label}</span>
              <span class={x.state === 'off' ? 'crit-ink' : x.state === 'stale' ? 'warn-ink' : 'muted'}>
                {x.word}
                {x.at > 0 && (
                  <>
                    {' · '}
                    <Ago ts={x.at} />
                  </>
                )}
              </span>
              {x.why && <small>{x.why}</small>}
            </div>
          ))}
        </div>
      )}
      {now && (!!now.stopped || !!now.banned?.length) && (
        <dl class="kv" style="margin-top:12px">
          {!!now.stopped && (
            <>
              <dt>{t('Stopped')}</dt>
              <dd>
                {tCount(now.stopped, '{n} program since the agent started', '{n} programs since the agent started')}
              </dd>
            </>
          )}
          {!!now.banned?.length && (
            <>
              <dt>{t('Blocked now')}</dt>
              <dd>
                <span class="mono">{now.banned.slice(0, 8).map((b) => b.ip).join(', ')}</span>
                {now.banned.length > 8 ? ` ${t('and {n} more', { n: now.banned.length - 8 })}` : ''}
                <div class="cell-sub">{t('out of SSH until their time is up; they reach nothing else of yours either way')}</div>
              </dd>
            </>
          )}
        </dl>
      )}
      {changed && (
        <div class="row" style="gap:8px;margin-top:12px">
          <button class="btn primary" disabled={busy} onClick={() => void save()}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
          <button class="btn ghost" disabled={busy} onClick={() => setDraft(null)}>
            {t('Cancel')}
          </button>
        </div>
      )}
    </section>
  )
}
