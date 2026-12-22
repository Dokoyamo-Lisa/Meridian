import { ServerBrief } from '../api'
import { t, tCount } from '../i18n.ts'
import { Check, Field, Seg } from '../ui'
import { ServerTree } from './ServerTree'

// What a user (or a plan) gives access to: everything, or whole servers and single protocols.

export interface ScopeState {
  all: boolean
  servers: number[]
  protocols: number[]
}

export function scopeState(scope?: { servers?: number[]; protocols?: number[]; none?: boolean }): ScopeState {
  return { all: !scope?.none && !scope?.servers?.length && !scope?.protocols?.length, servers: scope?.servers || [], protocols: scope?.protocols || [] }
}

/** The request fields for a scope: a protocol of a whole server is covered already. */
export function scopeBody(v: ScopeState, servers: ServerBrief[]): { servers: number[]; protocols: number[] } {
  if (v.all) return { servers: [], protocols: [] }
  return { servers: v.servers, protocols: v.protocols.filter((nid) => !servers.some((x) => v.servers.includes(x.id) && x.nodes.some((n) => n.id === nid))) }
}

/** A scope in a few words. */
export function scopeText(v: ScopeState): string {
  if (v.all) return t('Every server')
  const parts = [v.servers.length && tCount(v.servers.length, '{n} server', '{n} servers'), v.protocols.length && tCount(v.protocols.length, '{n} protocol', '{n} protocols')]
  return parts.filter(Boolean).join(' · ') || t('Nothing')
}

export function ScopePicker(props: { servers: ServerBrief[]; value: ScopeState; onChange: (v: ScopeState) => void; label?: string }) {
  const v = props.value
  return (
    <>
      <Field label={props.label || t('Access')} hint={v.all ? undefined : t('A whole server includes the protocols added to it later. Or pick single protocols.')}>
        <Seg
          value={v.all ? 'all' : 'some'}
          onChange={(x) => props.onChange({ ...v, all: x === 'all' })}
          options={[
            ['all', t('Everything, including new servers')],
            ['some', t('Only these')],
          ]}
        />
      </Field>
      {!v.all && (
        <ServerTree
          servers={props.servers}
          said={(x) => {
            const nodes = x.nodes.filter((n) => !n.pass_only)
            return v.servers.includes(x.id) ? t('all, later ones too') : t('{n} of {total}', { n: nodes.filter((n) => v.protocols.includes(n.id)).length, total: nodes.length })
          }}
          server={(x, label) => (
            <Check checked={v.servers.includes(x.id)} onChange={(on) => props.onChange({ ...v, servers: on ? [...v.servers, x.id] : v.servers.filter((id) => id !== x.id) })} label={label} />
          )}
          node={(x, n) => {
            const whole = v.servers.includes(x.id)
            return (
              <Check
                key={n.id}
                checked={whole || v.protocols.includes(n.id)}
                disabled={whole}
                onChange={(on) => props.onChange({ ...v, protocols: on ? [...v.protocols, n.id] : v.protocols.filter((id) => id !== n.id) })}
                label={n.name || n.label}
                hint={`${n.name ? n.label + ' · ' : ''}${t('port {port}', { port: n.public_port || n.port })}${n.enabled ? '' : ' · ' + t('off')}`}
              />
            )
          }}
        />
      )}
    </>
  )
}
