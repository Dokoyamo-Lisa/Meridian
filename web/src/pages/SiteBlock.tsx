import { ServerBrief } from '../api'
import { t, tCount } from '../i18n.ts'
import { AddCategory } from './BlockPage'
import { Check, Field } from '../ui'
import { ServerTree } from './ServerTree'

// One user's blocked sites: the sites, and the protocols they hold on. Xray protocols, mieru and AnyTLS
// can do it for one person; Hysteria2's rules are the same for everyone, and Snell and WireGuard cannot
// tell sites apart.

export interface SiteBlockState {
  text: string
  protocols: number[]
}

export function siteBlockState(b?: { sites: string[]; protocols: number[] }): SiteBlockState {
  return { text: (b?.sites || []).join('\n'), protocols: b?.protocols || [] }
}

const sitesOf = (text: string) => text.split(/[\s,]+/).filter(Boolean)

/** The request field: protocols removed since are left out. */
export function siteBlockBody(v: SiteBlockState, servers: ServerBrief[]): { sites: string[]; protocols: number[] } {
  const ids = new Set(servers.flatMap((s) => s.nodes.map((n) => n.id)))
  return { sites: sitesOf(v.text), protocols: v.protocols.filter((id) => ids.has(id)) }
}

const noBlock = new Set(['hysteria2', 'snell', 'wireguard'])

/** Blocked sites in a few words. */
export function siteBlockText(v: SiteBlockState): string {
  const count = sitesOf(v.text).length
  return count ? t('{count} on {protocols}', { count: tCount(count, '{n} site', '{n} sites'), protocols: tCount(v.protocols.length, '{n} protocol', '{n} protocols') }) : t('None')
}

export function SiteBlockFields(props: { servers: ServerBrief[]; value: SiteBlockState; onChange: (v: SiteBlockState) => void; name: string }) {
  const v = props.value
  const able = (s: ServerBrief) => s.nodes.filter((n) => !n.pass_only && !noBlock.has(n.kind)).map((n) => n.id)
  const usable = props.servers.flatMap(able)
  const set = (id: number, on: boolean) => props.onChange({ ...v, protocols: on ? [...v.protocols, id] : v.protocols.filter((x) => x !== id) })
  return (
    <>
      <Field
        label={t('Sites {name} does not reach', { name: props.name })}
        hint={t(
          'One per line or separated by commas, such as anthropic.com - its subdomains are blocked too. Nobody else is affected. Xray protocols take it at once, for new connections; mieru and AnyTLS when you click Restart now on the server. An app that connects by address, without naming the site, is not stopped.',
        )}
      >
        <textarea
          class="input mono"
          rows={3}
          value={v.text}
          placeholder={'anthropic.com\ngoogle.com'}
          spellcheck={false}
          aria-label={t('Blocked sites')}
          onInput={(e) => props.onChange({ ...v, text: e.currentTarget.value })}
        />
      </Field>
      <AddCategory text={v.text} onChange={(text) => props.onChange({ ...v, text })} />
      <Field label={t('On these protocols')}>
        <ServerTree
          servers={props.servers}
          bar={
            <>
              <button type="button" class="btn sm" onClick={() => props.onChange({ ...v, protocols: usable })}>
                {t('All')}
              </button>
              <button type="button" class="btn sm" onClick={() => props.onChange({ ...v, protocols: [] })}>
                {t('None')}
              </button>
            </>
          }
          said={(s) => t('{n} of {total}', { n: able(s).filter((id) => v.protocols.includes(id)).length, total: able(s).length })}
          server={(s, label) => {
            const ids = able(s)
            return (
              <Check
                checked={ids.length > 0 && ids.every((id) => v.protocols.includes(id))}
                disabled={!ids.length}
                onChange={(on) => props.onChange({ ...v, protocols: on ? [...new Set([...v.protocols, ...ids])] : v.protocols.filter((id) => !ids.includes(id)) })}
                label={label}
              />
            )
          }}
          node={(_, n) => (
            <Check
              key={n.id}
              checked={v.protocols.includes(n.id)}
              disabled={noBlock.has(n.kind)}
              onChange={(on) => set(n.id, on)}
              label={n.name || n.label}
              hint={
                noBlock.has(n.kind)
                  ? n.kind === 'hysteria2'
                    ? t('Only for everyone: Protocols › Edit › Blocked sites')
                    : t('Cannot block sites')
                  : `${n.name ? n.label + ' · ' : ''}${t('port {port}', { port: n.public_port || n.port })}${n.enabled ? '' : ` · ${t('off')}`}`
              }
            />
          )}
        />
      </Field>
    </>
  )
}
