import { useState } from 'preact/hooks'
import { patch } from '../api'
import { t, tCount } from '../i18n.ts'
import { failedText, inTurn } from '../many.ts'
import { ErrorBox, Field, Modal, Seg, ask, errText, toast } from '../ui'
import { CountryPicker } from './Access'

interface RuleOf {
  id: number
  name: string
  country_mode: '' | 'off' | 'block' | 'allow'
  countries: string[]
}

type Follow = '' | 'off' | 'own'

const followOf = (v: RuleOf): Follow => (v.country_mode === '' || v.country_mode === 'off' ? v.country_mode : 'own')

/** The country rule of one server, or the same one for several. */
export function CountryRuleEdit(props: { servers: RuleOf[]; global?: string; onClose: () => void; onSaved: () => void }) {
  const list = props.servers
  const v = list[0]
  const who = list.length === 1 ? v.name : tCount(list.length, '{n} server', '{n} servers')
  const [follow, setFollow] = useState<Follow>(followOf(v))
  const [mode, setMode] = useState<'block' | 'allow'>(v.country_mode === 'allow' ? 'allow' : 'block')
  const [ccs, setCcs] = useState<string[]>(v.countries || [])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async (e: Event) => {
    e.preventDefault()
    if (follow === 'own' && mode === 'allow' && ccs.length > 0) {
      const ok = await ask({
        title: t('Allow only these countries?'),
        body: <p style="margin-top:0">{t('Everyone connecting from any other country is refused on {name}, and their open connections are cut.', { name: who })}</p>,
        confirm: t('Save rule'),
        danger: true,
      })
      if (!ok) return
    }
    setBusy(true)
    setErr('')
    try {
      const failed = await inTurn(list, (s) => patch(`/api/servers/${s.id}`, { country_mode: follow === 'own' ? mode : follow, countries: follow === 'own' ? ccs : [] }))
      if (failed.length === list.length) throw failed[0].error
      toast(failed.length ? failedText(failed) : t('Saved - the server applies it within seconds'))
      props.onSaved()
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={list.length === 1 ? t('Country rule for {name}', { name: who }) : `${t('Country rule')} · ${who}`}
      onClose={props.onClose}
      wide
      footer={
        <>
          <button class="btn ghost" onClick={props.onClose}>
            {t('Cancel')}
          </button>
          <button class="btn primary" form="cc-edit" disabled={busy || (follow === 'own' && ccs.length === 0)}>
            {busy ? <span class="spin" /> : t('Save')}
          </button>
        </>
      }
    >
      <form id="cc-edit" onSubmit={save}>
        {err && <ErrorBox error={err} />}
        <Seg<Follow>
          value={follow}
          onChange={setFollow}
          options={[
            ['', t('Follow the rule for all servers')],
            ['off', t('No rule on this server')],
            ['own', t('Its own rule')],
          ]}
        />
        <p class="muted">
          {follow === '' && props.global
            ? t('The rule for all servers: {rule}. Change it on the Security page, under Countries.', { rule: props.global })
            : follow === 'off'
              ? t('Every country can connect to this server.')
              : ''}
        </p>
        {follow === 'own' && (
          <>
            <Field label={t('This server')}>
              <Seg<'block' | 'allow'>
                value={mode}
                onChange={setMode}
                options={[
                  ['block', t('Blocks these countries')],
                  ['allow', t('Allows only these countries')],
                ]}
              />
            </Field>
            <CountryPicker value={ccs} onChange={setCcs} />
          </>
        )}
      </form>
    </Modal>
  )
}
