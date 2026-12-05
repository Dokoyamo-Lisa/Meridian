import type { AgentsUpgraded } from '../api'
import { t, tCount } from '../i18n.ts'

// upgradedText says what upgrading every older agent did - and which servers were left out, and why.
export function upgradedText(r: AgentsUpgraded): string {
  const n = r.servers.length
  const left = (r.skipped || []).map((s) => `${s.name} (${s.why})`).join(', ')
  if (!left) return n ? tCount(n, 'Upgrading {n} agent', 'Upgrading {n} agents') : t('Every agent runs the panel’s version')
  return n
    ? tCount(n, 'Upgrading {n} agent; not again: {left}', 'Upgrading {n} agents; not again: {left}', { left })
    : t('Not again: {left}', { left })
}
