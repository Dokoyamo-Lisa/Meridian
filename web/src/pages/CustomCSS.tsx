import { useEffect, useState } from 'preact/hooks'
import { get, put } from '../api'
import { t } from '../i18n.ts'
import { ErrorBox, Field, Loading, Part, Seg, errText, toast, useAsync } from '../ui'

interface CSSView {
  panel: string
  status: string
}

// Settings › Panel: the operator's own styles, added last to the panel and to the status page and
// users' pages. A style sheet cannot load anything from other sites, so it changes looks only.
export function CustomCSSSettings() {
  const v = useAsync(() => get<CSSView>('/api/settings/css'), [])
  const [which, setWhich] = useState<'panel' | 'status'>('panel')
  const [text, setText] = useState<CSSView>({ panel: '', status: '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [open, setOpen] = useState(false)
  useEffect(() => {
    if (v.data) setText(v.data)
  }, [v.data])

  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      v.set(await put<CSSView>('/api/settings/css', text))
      toast(t('Styles saved - reload a page to see them'))
    } catch (e) {
      setErr(errText(e))
    } finally {
      setBusy(false)
    }
  }

  if (!v.data) return v.error ? <ErrorBox error={v.error} /> : <Loading />
  const changed = text.panel !== v.data.panel || text.status !== v.data.status
  return (
    <section class="panel">
      <Part title={t('Your own styles (CSS)')} said={v.data.panel || v.data.status ? t('Yes') : t('None')} open={open} onToggle={() => setOpen(!open)}>
      <p class="muted" style="margin-top:0">
        {t("Added after Rosélune's own styles, so they win. The colours are variables you can set, e.g.")} <span class="mono">:root {'{'} --accent: #e0673a; {'}'}</span>{t('. Style sheets cannot load images or fonts from other sites; use')} <span class="mono">data:</span> {t('addresses for those. Plugins can bring whole themes.')}
      </p>
      {err && <ErrorBox error={err} />}
      <Seg
        value={which}
        onChange={setWhich}
        options={[
          ['panel', t('The panel')],
          ['status', t('Status page and users’ pages')],
        ]}
      />
      <Field label={which === 'panel' ? t('CSS for the panel') : t('CSS for the status page and users’ pages (everyone who opens them sees it)')}>
        <textarea
          class="input mono"
          style="min-height:220px;font-size:12px"
          spellcheck={false}
          value={text[which]}
          maxLength={64 * 1024}
          onInput={(e) => setText({ ...text, [which]: e.currentTarget.value })}
          placeholder={which === 'panel' ? '.kpi .v { font-weight: 600; }' : '.top { backdrop-filter: blur(8px); }'}
        />
      </Field>
      <button class="btn primary" disabled={busy || !changed} onClick={save}>
        {busy ? <span class="spin" /> : t('Save styles')}
      </button>
      </Part>
    </section>
  )
}
