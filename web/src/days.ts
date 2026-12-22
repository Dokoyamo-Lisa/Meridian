// Dates as date inputs write them (yyyy-mm-dd) and as the panel keeps them (Unix seconds), local time.

// endOfDay turns a yyyy-mm-dd date input into the last second of that day, local time.
export function endOfDay(d: string): number {
  if (!d) return 0
  const [y, m, day] = d.split('-').map(Number)
  return Math.floor(new Date(y, m - 1, day, 23, 59, 59).getTime() / 1000)
}

// startOfDay turns a yyyy-mm-dd date input into the first second of that day, local time.
export function startOfDay(d: string): number {
  if (!d) return 0
  const [y, m, day] = d.split('-').map(Number)
  return Math.floor(new Date(y, m - 1, day, 0, 0, 0).getTime() / 1000)
}

export function toDateInput(ts: number): string {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

export const today = () => toDateInput(Math.floor(Date.now() / 1000))
