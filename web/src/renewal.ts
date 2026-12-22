const months: Record<string, number> = { month: 1, quarter: 3, half: 6, year: 12 }

/** The renewal date (yyyy-mm-dd) one billing cycle later; the 31st falls on a shorter month's last day. */
export function nextRenewal(on: string, cycle: string): string {
  const [y, m, d] = on.split('-').map(Number)
  const first = new Date(Date.UTC(y, m - 1 + (months[cycle] || 1), 1))
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate()
  first.setUTCDate(Math.min(d, last))
  return first.toISOString().slice(0, 10)
}
