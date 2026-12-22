// The order of a list whose figures change every second. Sorting it by each new figure would have rows jump
// all the time; settle moves a row past its neighbour only when it is clearly ahead, so what moves means
// something.

/** The order of ids by score, the highest first, starting from prev: neighbours change places only when the
 *  lower one is ahead by margin. New ids take the place their score gives them. */
export function settle(prev: number[], ids: number[], score: (id: number) => number, margin = 1.2): number[] {
  const now = new Set(ids)
  const out = prev.filter((id) => now.has(id))
  const had = new Set(out)
  for (const id of ids) {
    if (had.has(id)) continue
    const at = out.findIndex((x) => score(x) < score(id))
    out.splice(at < 0 ? out.length : at, 0, id)
  }
  for (let moved = true, turns = 0; moved && turns < out.length; turns++) {
    moved = false
    for (let i = out.length - 1; i > 0; i--) {
      if (score(out[i]!) > score(out[i - 1]!) * margin) {
        ;[out[i - 1], out[i]] = [out[i]!, out[i - 1]!]
        moved = true
      }
    }
  }
  return out
}

/** prev without what is gone and with what is new at the place its score gives it; nobody else moves. */
export const hold = (prev: number[], ids: number[], score: (id: number) => number) => settle(prev, ids, score, Infinity)

/** Follows a figure that jumps: most of the way within a few seconds. */
export const follow = (was: number | undefined, now: number, seconds: number) => (was == null ? now : was + (now - was) * (1 - Math.exp(-seconds / 4)))

/** Tops for things of these heights along a column of height h, in order and evenly spread. */
export function spread(heights: number[], h: number, gap: number): number[] {
  const sum = heights.reduce((a, b) => a + b, 0)
  const n = heights.length
  const g = Math.min(54, Math.max(gap, n > 1 ? (h - sum) / (n - 1) : 0))
  let y = Math.max(0, (h - sum - g * (n - 1)) / 2)
  return heights.map((x) => {
    const at = y
    y += x + g
    return at
  })
}
