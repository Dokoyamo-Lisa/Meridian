// The one-click setup, step by step: how a server stands on each, for the dialog, the lists and the
// server's page. The panel decides again when it is asked (tune.go); this only says what it will find.
import { Server } from './api'
import { t } from './i18n.ts'

export type StepKey = 'bbr' | 'fail2ban' | 'ssh_port' | 'keys_only'
export const STEPS: StepKey[] = ['bbr', 'fail2ban', 'ssh_port', 'keys_only']

/** What a server needs besides its id for this. */
export type Tunable = Pick<Server, 'guard' | 'guard_now' | 'host_now' | 'ssh_move' | 'caps' | 'status'>

/** so: nothing to do; moving: SSH answers on two ports; old: its agent cannot; todo: it would be done. */
export type Standing = 'so' | 'moving' | 'old' | 'todo'

export const HIGH = 1024

export function standingOf(s: Tunable, k: StepKey): Standing {
  const h = s.host_now
  if (k === 'fail2ban') return s.guard?.ssh_ban || h?.fail2ban ? 'so' : s.status !== 'pending' && !s.caps?.guard ? 'old' : 'todo'
  if (k === 'keys_only') {
    if ((s.guard?.keys_only && s.guard_now?.keys_only === 'on') || (h?.ssh && h.key && !h.passwords)) return 'so'
    return s.status !== 'pending' && !s.caps?.guard ? 'old' : 'todo'
  }
  if (s.status !== 'pending' && !s.caps?.tune) return 'old'
  if (k === 'bbr') return h?.cc?.startsWith('bbr') && h.qdisc === 'fq' ? 'so' : 'todo'
  if (s.ssh_move) return 'moving'
  return h?.ssh_ports?.length && h.ssh_ports.every((p) => p >= HIGH) ? 'so' : 'todo'
}

export const doneCount = (s: Tunable) => STEPS.filter((k) => standingOf(s, k) === 'so').length

/** A port few programs use and the system does not hand out itself (it starts at 32768). */
export const randomPort = (rnd = Math.random) => 10000 + Math.floor(rnd() * 22768)

export const stepLabel = (k: string): string =>
  ({
    bbr: t('BBR + fq'),
    fail2ban: t('fail2ban'),
    ssh_port: t('SSH on a high port'),
    keys_only: t('SSH by keys only'),
    ssh_key: t('Public key for root'),
  })[k] || k

export const stepHint = (k: StepKey): string =>
  ({
    bbr: t('Faster over long distances; stays on after a restart. Nobody is disconnected.'),
    fail2ban: t('Addresses that keep guessing SSH passwords are shut out for a while.'),
    ssh_port: t('The old port closes only once the new one was seen to work from outside.'),
    keys_only: t('Passwords stop working once a key has signed in, so nobody is locked out.'),
  })[k]
