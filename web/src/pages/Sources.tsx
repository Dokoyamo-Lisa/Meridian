import { useState } from 'preact/hooks'
import { ComponentChildren } from 'preact'
import { ExtSource, Plan, SourceSaved, User, ago, bytes, date, del, get, patch, post, until } from '../api'
import { currentLang, t, tCount } from '../i18n.ts'
import { Icon } from '../icons'
import { Check, ErrorBox, Field, Menu, Meter, Modal, Search, Seg, Toggle, ask, errText, run, toast, useAsync } from '../ui'

// Subscription links: a provider's subscription the panel reads again on a schedule. Its nodes are
// external nodes that follow the provider; they can be exits, load balancer members (all of them as
// one member), and - when the operator says so - part of users' own subscriptions.

const clientNames: Record<ExtSource['client'], string> = { '': 'Rosélune', clash: 'Clash (mihomo)', singbox: 'sing-box', v2rayn: 'v2rayN' }

function getEveryOptions(): [number, string][] {
  return [
    [0, t('Only when I ask')],
    [1, t('Every hour')],
    [3, t('Every 3 hours')],
    [6, t('Every 6 hours')],
    [12, t('Every 12 hours')],
    [24, t('Every day')],
    [48, t('Every 2 days')],
    [168, t('Every week')],
  ]
}

/** Says what a refresh did, as a toast. */
function said(r: SourceSaved, name: string) {
  if (r.error) return toast(t('{name} could not be read: {error}', { name, error: r.error }))
  const x = r.result
  const parts = [
    x.added && tCount(x.added, '{n} new node', '{n} new nodes'),
    x.changed && t('{n} changed', { n: x.changed }),
    x.removed && t('{n} gone', { n: x.removed }),
  ].filter(Boolean)
  const sep = currentLang() === 'en' ? ', ' : '、'
  const summary =
    (parts.length ? parts.join(sep) : t('no changes')) +
    (x.kept.length ? ` - ${tCount(x.kept.length, '{n} node kept, still used', '{n} nodes kept, still used')}` : '')
  toast(t('{name}: {summary}', { name, summary }))
}

function offerText(s: ExtSource): string {
  if (!s.offer) return t('users do not get its nodes')
  const u = s.offer_to.users?.length || 0
  const p = s.offer_to.plans?.length || 0
  if (!u && !p) return t('every user gets its nodes')
  const uPart = u ? tCount(u, '{n} user', '{n} users') : ''
  const pPart = p ? t('the users of {plans}', { plans: tCount(p, '{n} plan', '{n} plans') }) : ''
  const who = uPart && pPart ? t('{users} and {plans}', { users: uPart, plans: pPart }) : uPart || pPart
  return u === 1 && !p ? t('{who} gets its nodes', { who }) : t('{who} get its nodes', { who })
}

export function SourceCard(props: { source: ExtSource; onChanged: () => void; onEdit: () => void; children?: ComponentChildren; open: boolean; onOpen: (v: boolean) => void }) {
  const s = props.source
  const [busy, setBusy] = useState(false)
  const refresh = async () => {
    setBusy(true)
    try {
      said(await post<SourceSaved>(`/api/external-sources/${s.id}/refresh`), s.name)
      props.onChanged()
    } catch (e) {
      toast(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const toggle = async (on: boolean) => {
    if (!on && s.used_by.length + s.nodes > 0) {
      const ok = await ask({
        title: t('Turn {name} off?', { name: s.name }),
        body: (
          <p style="margin-top:0">
            {s.offer
              ? t('It is not read again, and its nodes cannot be used while it is off: protocols and rules that send traffic to them block it - it never leaves from their own server instead -, load balancers leave them out, and users no longer get them in their subscriptions.')
              : t('It is not read again, and its nodes cannot be used while it is off: protocols and rules that send traffic to them block it - it never leaves from their own server instead -, load balancers leave them out.')}
          </p>
        ),
        confirm: t('Turn off'),
        danger: true,
      })
      if (!ok) return
    }
    if (await run(() => patch(`/api/external-sources/${s.id}`, { enabled: on }), on ? t('{name} on', { name: s.name }) : t('{name} off', { name: s.name }))) props.onChanged()
  }
  const remove = async (keep: boolean) => {
    const nodesText = tCount(s.nodes, '{n} node', '{n} nodes')
    const ok = await ask({
      title: t('Remove {name}?', { name: s.name }),
      body: keep ? (
        <p style="margin-top:0">
          {t('The link goes; its {nodes} stay as nodes imported once - they no longer follow the provider. Load balancers that had the whole link as a member lose it.', { nodes: nodesText })}
        </p>
      ) : (
        <p style="margin-top:0">
          {s.offer
            ? t('The link and its {nodes} go. Protocols and rules that send traffic to one of them block it until they get another exit; load balancers lose them; users no longer get them.', { nodes: nodesText })
            : t('The link and its {nodes} go. Protocols and rules that send traffic to one of them block it until they get another exit; load balancers lose them.', { nodes: nodesText })}
        </p>
      ),
      confirm: keep ? t('Remove the link') : t('Remove with its nodes'),
      danger: true,
    })
    if (ok && (await run(() => del(`/api/external-sources/${s.id}${keep ? '?keep_nodes=1' : ''}`), t('{name} removed', { name: s.name })))) props.onChanged()
  }
  const u = s.usage
  const used = u ? u.upload + u.download : 0
  return (
    <div class={'src-card' + (s.enabled ? '' : ' off')}>
      <div class="src-head">
        <span class={'dot ' + (!s.enabled ? '' : s.error ? 'warn' : 'good')} />
        <b class="ellipsis">{s.name}</b>
        <span class="badge">{tCount(s.nodes, '{n} node', '{n} nodes')}</span>
        {s.offer && <span class="badge accent">{t('Given to users')}</span>}
        <span class="grow" />
        <Toggle on={s.enabled} onChange={toggle} label={t('{name} on', { name: s.name })} />
        <button class="btn sm" onClick={refresh} disabled={busy || !s.enabled} title={t('Read it again now')}>
          {busy ? <span class="spin" /> : <Icon name="refresh" size="sm" />}
          {t('Refresh')}
        </button>
        <button class="btn sm" onClick={props.onEdit}>
          {t('Edit')}
        </button>
        <Menu label={t('Subscription link actions')}>
          <button onClick={() => remove(true)}>
            <Icon name="trash" size="sm" />
            {t('Remove the link, keep its nodes…')}
          </button>
          <button onClick={() => remove(false)}>
            <Icon name="trash" size="sm" />
            {t('Remove with its nodes…')}
          </button>
        </Menu>
      </div>
      <div class="src-sub">
        {s.ok_at ? t('Read {ago}', { ago: ago(s.ok_at) }) : t('Not read yet')}
        {s.enabled && s.next_at
          ? ` · ${t('next {when}', { when: Math.floor(s.next_at - Date.now() / 1000) <= 0 ? t('in a few minutes') : until(s.next_at) })}`
          : s.every_hours === 0
            ? ` · ${t('read only when you ask')}`
            : ''}
        {' · '}
        {t('asks as {client}', { client: clientNames[s.client] })}
        {s.prefix ? ` · ${t('names start with “{prefix}”', { prefix: s.prefix })}` : ''}
        {s.include || s.exclude ? ` · ${t('filtered')}` : ''}
        {' · '}
        {offerText(s)}
      </div>
      {s.error && (
        <p class="src-note warn-ink">
          {s.every_hours
            ? t('Could not be read {ago}: {error}. Its nodes stay as they were; it is tried again within the hour.', { ago: ago(s.fetched_at), error: s.error })
            : t('Could not be read {ago}: {error}. Its nodes stay as they were; it is tried again when you refresh it.', { ago: ago(s.fetched_at), error: s.error })}
        </p>
      )}
      {u && (u.total > 0 || u.expire > 0) && (
        <div class="src-usage">
          {u.total > 0 && <Meter pct={(used / u.total) * 100} label={t('Used at the provider')} />}
          <span class="faint">
            {u.total > 0 ? t('{used} of {total} used at the provider', { used: bytes(used), total: bytes(u.total) }) : t('{used} used at the provider', { used: bytes(used) })}
            {u.expire > 0 ? ` · ${u.expire * 1000 < Date.now() ? t('ended {date}', { date: date(u.expire) }) : t('ends {date}', { date: date(u.expire) })}` : ''}
          </span>
        </div>
      )}
      {s.missing > 0 && (
        <p class="src-note warn-ink">
          {tCount(
            s.missing,
            'A node has left the subscription but is kept: something still sends traffic there. Point that traffic elsewhere and it goes at the next refresh.',
            '{n} nodes have left the subscription but are kept: something still sends traffic there. Point that traffic elsewhere and they go at the next refresh.',
          )}
        </p>
      )}
      {s.skipped.length > 0 && (
        <details class="src-skipped">
          <summary class="faint">{tCount(s.skipped.length, '{n} entry could not be used', '{n} entries could not be used')}</summary>
          <table class="t">
            <tbody>
              {s.skipped.map((x) => (
                <tr>
                  <td class="nowrap">{x.name || (x.line ? t('entry {line}', { line: x.line }) : '')}</td>
                  <td class="faint">{x.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
      {s.nodes > 0 && (
        <button class="linkish src-toggle" onClick={() => props.onOpen(!props.open)}>
          {props.open ? t('Hide its nodes') : t('Show its {nodes}', { nodes: tCount(s.nodes, '{n} node', '{n} nodes') })}
        </button>
      )}
      {props.open && props.children}
    </div>
  )
}

export function SourceEditor(props: { source?: ExtSource; onClose: () => void; onSaved: () => void }) {
  const s = props.source
  const [name, setName] = useState(s?.name || '')
  const [url, setURL] = useState(s?.url || '')
  const [client, setClient] = useState<ExtSource['client']>(s?.client || '')
  const [every, setEvery] = useState(s ? s.every_hours : 12)
  const [prefix, setPrefix] = useState(s?.prefix || '')
  const [include, setInclude] = useState(s?.include || '')
  const [exclude, setExclude] = useState(s?.exclude || '')
  const [offer, setOffer] = useState(s?.offer || false)
  const [everyone, setEveryone] = useState(!s?.offer_to.users?.length && !s?.offer_to.plans?.length)
  const [users, setUsers] = useState<number[]>(s?.offer_to.users || [])
  const [plans, setPlans] = useState<number[]>(s?.offer_to.plans || [])
  const [note, setNote] = useState(s?.note || '')
  const [q, setQ] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [done, setDone] = useState<SourceSaved | null>(null)
  const people = useAsync(() => (offer ? Promise.all([get<User[]>('/api/users'), get<Plan[]>('/api/plans')]) : Promise.resolve(null)), [offer])

  const save = async (e: Event) => {
    e.preventDefault()
    if (offer && !everyone && !users.length && !plans.length) return setErr(t('Tick the users or plans that get its nodes - or choose every user.'))
    setBusy(true)
    setErr('')
    try {
      const body = {
        name: name.trim(),
        url: url.trim(),
        client,
        every_hours: every,
        prefix: prefix.trim(),
        include,
        exclude,
        offer,
        offer_to: everyone ? {} : { users, plans },
        note,
      }
      const r = s ? await patch<SourceSaved>(`/api/external-sources/${s.id}`, body) : await post<SourceSaved>('/api/external-sources', body)
      if (s && !r.error && !r.result.added && !r.result.changed && !r.result.removed && !r.result.skipped.length) {
        toast(t('Saved'))
        return props.onSaved()
      }
      setDone(r)
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  if (done) {
    const r = done.result
    const diff = [
      r.added && t('{n} new', { n: r.added }),
      r.changed && t('{n} changed', { n: r.changed }),
      r.removed && t('{n} gone', { n: r.removed }),
    ]
      .filter(Boolean)
      .join(currentLang() === 'en' ? ', ' : '、')
    return (
      <Modal
        title={done.source.name}
        onClose={props.onSaved}
        wide
        footer={
          <button class="btn primary" onClick={props.onSaved}>
            {t('Done')}
          </button>
        }
      >
        {done.error ? (
          <ErrorBox
            error={
              done.source.every_hours
                ? t('Saved, but it could not be read: {error}. It is tried again within the hour - nothing else changes meanwhile.', { error: done.error })
                : t('Saved, but it could not be read: {error}. It is tried again when you refresh it - nothing else changes meanwhile.', { error: done.error })
            }
          />
        ) : (
          <p style="margin-top:0">
            <b>{tCount(done.source.nodes, '{n} node', '{n} nodes')}</b> {t('from the provider')}
            {diff ? (currentLang() === 'en' ? ` (${diff})` : `（${diff}）`) : ''}
            {currentLang() === 'en' ? '. ' : '。'}
            {t('They follow the provider from now on. Use them as exits: a protocol can pass through one, a rule can send traffic there, and a load balancer can take all of them as one member.')}
          </p>
        )}
        {r.kept.length > 0 && (
          <p class="warn-ink">
            {tCount(
              r.kept.length,
              '{names} left the subscription but is kept: something still sends traffic there.',
              '{names} left the subscription but are kept: something still sends traffic there.',
              { names: r.kept.join(', ') },
            )}
          </p>
        )}
        {r.skipped.length > 0 && (
          <>
            <div class="label">{t('Left out')}</div>
            <table class="t">
              <tbody>
                {r.skipped.map((x) => (
                  <tr>
                    <td class="nowrap">{x.name || (x.line ? t('entry {line}', { line: x.line }) : '')}</td>
                    <td class="faint">{x.reason}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </Modal>
    )
  }

  const [ulist, plist] = people.data || [[], []]
  const shownUsers = (ulist || []).filter((u) => !q || u.name.toLowerCase().includes(q.toLowerCase()))
  return (
    <Modal
      title={s ? t('Edit {name}', { name: s.name }) : t('Add a subscription link')}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="src-form" disabled={busy || !name.trim() || !url.trim()}>
            {busy ? <span class="spin" /> : s ? t('Save') : t('Add and read it')}
          </button>
        </>
      }
    >
      <form id="src-form" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <div class="fields2">
          <Field label={t('Name')}>
            <input class="input" value={name} maxLength={60} placeholder={t('My provider')} onInput={(e) => setName(e.currentTarget.value)} />
          </Field>
          <Field label={t('Read it again')}>
            <select class="input" value={every} onChange={(e) => setEvery(Number(e.currentTarget.value))}>
              {getEveryOptions().map(([v, label]) => (
                <option value={v}>{label}</option>
              ))}
            </select>
          </Field>
        </div>
        <Field label={t('Subscription address')} hint={t('The address the provider gave you for your apps. HTTPS only, and only a public address. It is kept on the panel and only shown here.')}>
          <input class="input mono" value={url} placeholder="https://" onInput={(e) => setURL(e.currentTarget.value)} spellcheck={false} />
        </Field>
        <Field
          label={t('Ask as')}
          hint={t('Many providers answer each app in its own form. Every form is read - links, base64, Clash and sing-box - and each node is written out again by Rosélune, so every app gets it in a form it understands. Pick another app if the provider refuses Rosélune.')}
        >
          <Seg
            value={client}
            onChange={setClient}
            options={[
              ['', 'Rosélune'],
              ['clash', 'Clash'],
              ['singbox', 'sing-box'],
              ['v2rayn', 'v2rayN'],
            ]}
          />
        </Field>
        <div class="fields2">
          <Field label={t('Only names with')} hint={t('Words separated by commas - e.g. HK, JP. Empty: every node.')}>
            <input class="input" value={include} maxLength={500} onInput={(e) => setInclude(e.currentTarget.value)} />
          </Field>
          <Field label={t('Leave out names with')} hint={t('e.g. expire, remaining, traffic - the notes some providers list as nodes.')}>
            <input class="input" value={exclude} maxLength={500} onInput={(e) => setExclude(e.currentTarget.value)} />
          </Field>
        </div>
        <Field label={t('Put in front of each name')} hint={t("Tells its nodes apart from others in lists and in users' apps.")}>
          <input class="input" value={prefix} maxLength={24} placeholder={t('e.g. Provider ·')} onInput={(e) => setPrefix(e.currentTarget.value)} />
        </Field>
        <Check
          checked={offer}
          onChange={setOffer}
          label={t('Give its nodes to users too')}
          hint={t("They appear in users' subscriptions next to your own protocols. Rosélune cannot count or limit what users send through them - the provider does. WireGuard nodes are never given out: one key cannot serve many devices.")}
        />
        {offer && (
          <div class="src-offer">
            <Seg
              value={everyone ? 'all' : 'some'}
              onChange={(v) => setEveryone(v === 'all')}
              options={[
                ['all', t('Every user')],
                ['some', t('Chosen users and plans')],
              ]}
            />
            {!everyone && (
              <>
                {people.error && <ErrorBox error={people.error} retry={people.reload} />}
                {(plist || []).length > 0 && (
                  <>
                    <div class="label">{t('Users on these plans')}</div>
                    <div class="checks">
                      {(plist || []).map((p) => (
                        <Check checked={plans.includes(p.id)} onChange={(on) => setPlans(on ? [...plans, p.id] : plans.filter((x) => x !== p.id))} label={p.name} />
                      ))}
                    </div>
                  </>
                )}
                <div class="label row" style="gap:10px">
                  <span class="grow">{t('These users')}</span>
                  {(ulist || []).length > 8 && <Search value={q} onInput={setQ} placeholder={t('Find a user')} />}
                </div>
                <div class="checks">
                  {shownUsers.map((u) => (
                    <Check checked={users.includes(u.id)} onChange={(on) => setUsers(on ? [...users, u.id] : users.filter((x) => x !== u.id))} label={u.name} />
                  ))}
                  {people.data && shownUsers.length === 0 && <span class="muted">{q ? t('No user matches.') : t('There are no users yet.')}</span>}
                </div>
              </>
            )}
          </div>
        )}
        <Field label={t('Note')}>
          <input class="input" value={note} maxLength={500} onInput={(e) => setNote(e.currentTarget.value)} />
        </Field>
      </form>
    </Modal>
  )
}
