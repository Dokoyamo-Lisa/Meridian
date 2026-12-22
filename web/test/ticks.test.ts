import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

// A look that paints every input's background paints the boxes too, over what says they are ticked (app.css
// draws them itself): such a rule leaves checkboxes out.
test('no look paints over the ticks', () => {
  const dir = new URL('../src/', import.meta.url)
  for (const f of readdirSync(dir).filter((x) => x.endsWith('.css') && x !== 'app.css')) {
    const css = readFileSync(new URL(f, dir), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    for (const [, sel, body] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
      if (!/background/.test(body)) continue
      const bare = sel.match(/:is\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\)|[^,]+/g) || []
      for (const part of bare) assert.ok(!/(?:^|[\s,(])input(?=\s*[,)]|\s*$)/.test(part) || /\.(?:field|link|pw-fields)\b/.test(part), `${f}: ${sel.trim()}`)
    }
  }
})
