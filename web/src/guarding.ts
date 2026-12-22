// What keeps a server safe, item by item, for Security › Protection and the server's page: what the server
// does by itself (the parts of the security mode) and what its health check tells of (the watches). A
// choice holds a yes or no for each, under the key of its item.
import { GuardParts, NewGuard, ProtectionState, Server } from './api'
import { t } from './i18n.ts'

export interface Item {
  key: string
  label: string
  hint: string
}

export type Choice = Record<string, boolean>

type PartKey = keyof GuardParts
const PARTS: PartKey[] = ['ssh_ban', 'keys_only', 'stop_miners', 'harden', 'updates']
/** What agents before 1.7.5 can do; everything else needs a newer one. */
const FIRST = ['do:ssh_ban', 'do:keys_only', 'do:stop_miners']

/** What a server does by itself. */
export function doing(): Item[] {
  const hints: Record<PartKey, [string, string]> = {
    ssh_ban: [
      t('Block addresses that keep guessing SSH passwords'),
      t('Five failed sign-ins within ten minutes shut an address out of SSH for an hour - for a day when it comes back three times. Never a private address, one that signed in lately, this panel’s or the one you are using.'),
    ],
    keys_only: [
      t('SSH by keys only'),
      t('Passwords stop signing in; sessions already open stay. The agent waits until a key has signed in, so that nobody is locked out.'),
    ],
    stop_miners: [
      t('Stop crypto-miners at once'),
      t('A known crypto-miner is stopped once the health check sees it at work - using the processor or connected to a mining pool - and its program moved into quarantine where programs do not belong. Never one you marked as expected.'),
    ],
    harden: [
      t('Keep the kernel’s settings safe'),
      t('Refuses forged routes and keeps the kernel’s inner workings from ordinary accounts. Nothing restarts; turned off, the settings from before come back.'),
    ],
    updates: [
      t('Install security updates every day'),
      t('Debian and Ubuntu do it by themselves. The server is never restarted by it, and Rosélune’s services keep running.'),
    ],
  }
  return PARTS.map((k) => ({ key: 'do:' + k, label: hints[k][0], hint: hints[k][1] }))
}

/** What the health check tells of, in groups. */
export function watching(): { title: string; items: Item[] }[] {
  const w = (key: string, label: string, hint: string): Item => ({ key: 'see:' + key, label, hint })
  return [
    {
      title: t('Who gets in'),
      items: [
        w('ssh_logins', t('SSH sign-ins'), t('Who signed in, from where, with a key or a password.')),
        w('ssh_guessing', t('Password guessing'), t('Many failed SSH sign-ins in a short time.')),
        w('ssh_settings', t('SSH settings'), t('SSH lets passwords in, or its settings changed.')),
        w('ssh_keys', t('SSH keys on servers'), t('A key was added to an account, or removed.')),
        w('accounts', t('Accounts and rights'), t('New accounts, changed passwords, administrator rights and sign-in rules.')),
      ],
    },
    {
      title: t('What runs'),
      items: [
        w('miners', t('Crypto-miners'), t('Known miners, and connections to mining pools.')),
        w('hidden', t('Programs that hide'), t('Run from a temporary folder, with a deleted file, or posing as a part of the system.')),
        w('shells', t('Shells driven from outside'), t('A command line that takes its commands from the internet.')),
        w('cpu', t('Busy programs'), t('Over 30% of a processor core for ten minutes.')),
        w('system_programs', t('Replaced system programs'), t('sshd, sudo, ps and others that differ from what their package installed (Debian and Ubuntu).')),
        w('own_programs', t('Rosélune’s own programs'), t('The agent or a core changed after it was installed.')),
      ],
    },
    {
      title: t('Where intruders stay'),
      items: [
        w('startup', t('Start-up files'), t('What every sign-in runs, and libraries every program loads.')),
        w('cron', t('Scheduled tasks'), t('Added or changed.')),
        w('services', t('System services'), t('Set to start at boot, or what they run changed.')),
        w('modules', t('Kernel modules'), t('Loaded since the last look.')),
        w('logs', t('Cleared logs'), t('A sign-in log was emptied or deleted.')),
      ],
    },
    {
      title: t('Network and upkeep'),
      items: [
        w('ports', t('Open ports'), t('A new one, one another program took, or one more of the world can reach than before.')),
        w('traffic', t('Unexplained traffic'), t('Far more sent than Rosélune carried.')),
        w('load', t('Overload'), t('Busy beyond its processor for 15 minutes.')),
        w('disk', t('Full disk'), t('90% used or more.')),
        w('updates', t('Waiting updates'), t('Security updates that wait for more than a day, or need a restart.')),
        w('guards', t('Protections not in force'), t('One you turned on that the agent finds not working.')),
      ],
    },
  ]
}

export const watchItems = () => watching().flatMap((g) => g.items)
export const DO_KEYS = PARTS.map((k) => 'do:' + k)

export function choiceOf(guard: Partial<GuardParts> | null | undefined, off: string[] | undefined, watchKeys: string[]): Choice {
  const c: Choice = {}
  for (const k of PARTS) c['do:' + k] = !!guard?.[k]
  for (const k of watchKeys) c[k] = !off?.includes(k.slice(4))
  return c
}

/** What the API takes for a choice. */
export function choiceBody(c: Choice): GuardParts & Pick<NewGuard, 'watch_off'> & { confirm: true } {
  const parts = Object.fromEntries(PARTS.map((k) => [k, !!c['do:' + k]])) as unknown as GuardParts
  return { ...parts, watch_off: Object.keys(c).filter((k) => k.startsWith('see:') && !c[k]).map((k) => k.slice(4)), confirm: true }
}

/** Why an item cannot be changed on a server now ('' when it can). */
export function lockedOn(s: Server, key: string): string {
  if (s.guest) return t('shared with you: its owner decides')
  if (s.status === 'pending') return t('not connected yet')
  if (!s.caps?.guard) return t('needs agent 1.4 or later')
  if (!s.caps.guard_more && !FIRST.includes(key)) return t('needs agent 1.7.5 or later')
  return ''
}

export interface Standing {
  label: string
  state: ProtectionState['state']
  /** The state in words. */
  word: string
  why: string
  at: number
  /** When it is tried again (0 or none: it is not waiting for that). */
  next?: number
}

/** Each protection asked for on a server, and whether it was in force when its agent last looked. */
export function standing(s: Server): Standing[] {
  const labels: Record<string, string> = { port_policy: t('Port policy') }
  for (const it of doing()) labels[it.key.slice(3)] = it.label
  const words = { on: t('in force'), off: t('not in force'), waiting: t('waiting'), stale: t('last look too old'), unknown: t('unknown') }
  return (s.protections || []).map((p) => ({ label: labels[p.part] || p.part, state: p.state, word: words[p.state], why: p.why, at: p.at, next: p.next }))
}
