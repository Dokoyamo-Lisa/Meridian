// Access control: who may reach a server, in one place, in three parts -
//   - Management ports: SSH and the server's other own ports. The port policy (PortPolicy.tsx) where
//     the agent runs it (1.6.0); the older IP allowlist (Allowlist.tsx) on older agents, and on newer
//     ones only until its addresses moved into the policy;
//   - Who can use the proxies: everyone with a link, or only the addresses users registered;
//   - Protection: what the agent does by itself (SecurityMode.tsx).
// The parts are the panels they always were; this only puts them together, under plain names.
import { useState } from 'preact/hooks'
import { Server } from '../api'
import { DO_KEYS, choiceOf } from '../guarding.ts'
import { t } from '../i18n.ts'
import { ServerAllowlistPanel, UsersMustRegister } from './Allowlist'
import { ServerPolicyPanel } from './PortPolicy'
import { SecurityModePanel } from './SecurityMode'
import { ShellRow } from './Shell'

type Part = 'ports' | 'proxies' | 'protect'

/** Who can reach a server's own ports (SSH and the like), in a few words. */
export function portsState(s: Server): string {
  const pol = s.access?.policy || 'off'
  const allow = s.access?.allowlist || (s.allowlist?.on ? 'on' : 'off')
  if (s.access?.shell === 'trial') return t('Turtle shell on trial')
  if (s.access?.shell === 'on') return t('Turtle shell')
  if (pol === 'trial') return t('Port policy on trial')
  if (pol === 'on') return t('Port policy on')
  if (allow === 'trial') return t('IP allowlist on trial')
  return allow === 'on' ? t('IP allowlist on') : t('Open to everyone')
}

export function AccessControl(props: { server: Server; n: string; onChanged: () => void }) {
  const s = props.server
  const [part, setPart] = useState<Part>('ports')
  const policy = !!s.caps?.port_policy
  const g = s.guard
  // one word each for where things stand, so the three parts can be read without opening them
  const portsNow = portsState(s)
  const proxiesNow = s.allowlist?.users ? t('Registered addresses only') : t('Anyone with a link')
  const protectNow = g ? t('{n} of {all} protections', { n: DO_KEYS.filter((k) => choiceOf(g, [], [])[k]).length, all: DO_KEYS.length }) : t('Off')
  return (
    <section class="panel ac">
      <div class="ph">
        <span class="pn">{props.n}</span>
        <h2 class="h">{t('Access control')}</h2>
      </div>
      <div class="ac-parts" role="tablist">
        {(
          [
            ['ports', t('Management ports'), portsNow],
            ['proxies', t('Who can use the proxies'), proxiesNow],
            ['protect', t('Protection'), protectNow],
          ] as [Part, string, string][]
        ).map(([k, label, now]) => (
          <button type="button" role="tab" aria-selected={part === k} class={part === k ? 'on' : ''} onClick={() => setPart(k)}>
            <b>{label}</b>
            <small>{now}</small>
          </button>
        ))}
      </div>
      <div class="ac-body tab-pane" key={part}>
        {part === 'ports' && <ShellRow server={s} onChanged={props.onChanged} />}
        {part === 'ports' &&
          (policy ? (
            <>
              <ServerPolicyPanel server={s} n="" onChanged={props.onChanged} />
              {s.allowlist?.on && (
                <details class="ac-older">
                  <summary>{t('The older IP allowlist, still on here')}</summary>
                  <ServerAllowlistPanel server={s} n="" part="ports" onChanged={props.onChanged} />
                </details>
              )}
            </>
          ) : (
            <>
              <p class="faint" style="margin:0 0 8px">{t('The port policy needs agent 1.6.0 or later on this server. Until it is upgraded, the IP allowlist keeps its own ports.')}</p>
              <ServerAllowlistPanel server={s} n="" part="ports" onChanged={props.onChanged} />
            </>
          ))}
        {part === 'proxies' && <UsersMustRegister server={s} onChanged={props.onChanged} />}
        {part === 'protect' && <SecurityModePanel server={s} onChanged={props.onChanged} />}
      </div>
    </section>
  )
}
