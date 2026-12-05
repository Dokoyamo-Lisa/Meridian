import { test } from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { currentLang, normalizeLang, registerDict, setLang, t, tCount } from '../src/i18n.ts'
import zhHans from '../src/locales/zh-Hans.ts'
import zhHant from '../src/locales/zh-Hant.ts'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const WEB = path.resolve(__dirname, '..')

function walkTS(dir: string, out: string[] = []): string[] {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name)
    if (ent.isDirectory()) {
      if (ent.name === 'locales' || ent.name === 'node_modules' || ent.name === 'dist') continue
      walkTS(full, out)
    } else if (ent.name.endsWith('.ts') || ent.name.endsWith('.tsx')) {
      out.push(full)
    }
  }
  return out
}

function unescapeJS(raw: string): string {
  return raw.replace(/\\(u[0-9a-fA-F]{4}|n|r|t|['"\\])/g, (_, seq) => {
    if (seq === 'n') return '\n'
    if (seq === 'r') return '\r'
    if (seq === 't') return '\t'
    if (seq.startsWith('u')) return String.fromCharCode(parseInt(seq.slice(1), 16))
    return seq
  })
}

function decodeHTML(s: string): string {
  return s
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;|&apos;/g, "'")
}

function readStringLiteral(src: string, pos: number): { value: string; end: number } | null {
  while (pos < src.length && /\s/.test(src[pos])) pos++
  const q = src[pos]
  if (q !== "'" && q !== '"') return null
  let i = pos + 1
  while (i < src.length) {
    if (src[i] === '\\') {
      i += 2
      continue
    }
    if (src[i] === q) {
      return { value: unescapeJS(src.slice(pos + 1, i)), end: i + 1 }
    }
    i++
  }
  return null
}

function skipComma(src: string, pos: number): number {
  while (pos < src.length && /\s/.test(src[pos])) pos++
  return src[pos] === ',' ? pos + 1 : -1
}

function readFirstArgExprEnd(src: string, pos: number): number {
  let depth = 0
  let q: string | null = null
  for (let i = pos; i < src.length; i++) {
    const ch = src[i]
    if (q) {
      if (ch === '\\') {
        i++
        continue
      }
      if (ch === q) q = null
      continue
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      q = ch
      continue
    }
    if (ch === '(' || ch === '[' || ch === '{') depth++
    else if (ch === ')' || ch === ']' || ch === '}') {
      if (depth === 0) return -1
      depth--
    } else if (ch === ',' && depth === 0) {
      return i + 1
    }
  }
  return -1
}

test('normalizeLang validates canonical language tags cleanly', () => {
  assert.equal(normalizeLang('en'), 'en')
  assert.equal(normalizeLang('zh-Hans'), 'zh-Hans')
  assert.equal(normalizeLang('zh-Hant'), 'zh-Hant')
  assert.equal(normalizeLang(undefined), null)
  assert.equal(normalizeLang(''), null)
  assert.equal(normalizeLang('fr-FR'), null)
})

test('runtime translation and live language switching preserve English and interpolate vars', async () => {
  registerDict('zh-Hans', zhHans)
  registerDict('zh-Hant', zhHant)

  await setLang('en')
  assert.equal(currentLang(), 'en')
  assert.equal(t('Servers'), 'Servers')
  assert.equal(t('{n} min', { n: 5 }), '5 min')
  assert.equal(tCount(1, '1 server', '{n} servers'), '1 server')
  assert.equal(tCount(3, '1 server', '{n} servers'), '3 servers')

  await setLang('zh-Hans')
  assert.equal(currentLang(), 'zh-Hans')
  assert.equal(t('Servers'), '服务器')
  assert.equal(t('{n} min', { n: 5 }), '5 分钟')
  assert.equal(tCount(1, '1 server', '{n} servers'), '1 台服务器')
  assert.equal(tCount(3, '1 server', '{n} servers'), '3 台服务器')

  await setLang('zh-Hant')
  assert.equal(currentLang(), 'zh-Hant')
  assert.equal(t('Servers'), '伺服器')
  assert.equal(tCount(3, '1 server', '{n} servers'), '3 台伺服器')

  // restore default English for clean test isolation
  await setLang('en')
  assert.equal(t('Servers'), 'Servers')
})

test('zh-Hans and zh-Hant catalogs have 100% key parity and placeholder parity', () => {
  const scKeys = Object.keys(zhHans).sort()
  const tcKeys = Object.keys(zhHant).sort()
  assert.deepEqual(scKeys, tcKeys, 'zh-Hans and zh-Hant must contain identical key sets')

  const badPlaceholders: string[] = []
  for (const key of scKeys) {
    const vars = [...key.matchAll(/\{[a-zA-Z0-9_]+\}/g)].map((m) => m[0]).sort()
    for (const [lang, val] of [
      ['zh-Hans', zhHans[key]],
      ['zh-Hant', zhHant[key]],
    ] as const) {
      assert.ok(val.length > 0, `Empty value in ${lang} for ${JSON.stringify(key)}`)
      const tvars = [...val.matchAll(/\{[a-zA-Z0-9_]+\}/g)].map((m) => m[0]).sort()
      if (JSON.stringify(vars) !== JSON.stringify(tvars)) {
        badPlaceholders.push(`${lang} ${JSON.stringify(key)}: expected ${vars.join(',')} got ${tvars.join(',')}`)
      }
    }
  }
  assert.deepEqual(badPlaceholders, [], `Placeholder mismatches:\n${badPlaceholders.slice(0, 20).join('\n')}`)
})

test('100% of static UI keys across web/src and status/index.html exist in both catalogs', () => {
  const extracted = new Set<string>([
    'Romance', 'Umbrella', 'Ice', 'Celadon', 'Ink', 'Paper', 'Mist',
    'Postmodernism', 'Time', 'Minecraft', 'Stranding',
  ])
  for (const file of walkTS(path.join(WEB, 'src'))) {
    const src = fs.readFileSync(file, 'utf8')
    for (const m of src.matchAll(/(?<![A-Za-z0-9_$.])t\(\s*/g)) {
      const lit = readStringLiteral(src, m.index! + m[0].length)
      if (lit) extracted.add(lit.value)
    }
    for (const m of src.matchAll(/(?<![A-Za-z0-9_$.])tCount\(\s*/g)) {
      const p2 = readFirstArgExprEnd(src, m.index! + m[0].length)
      if (p2 < 0) continue
      const lit1 = readStringLiteral(src, p2)
      if (!lit1) continue
      const p3 = skipComma(src, lit1.end)
      if (p3 < 0) continue
      const lit2 = readStringLiteral(src, p3)
      if (!lit2) continue
      extracted.add(lit1.value)
      extracted.add(lit2.value)
    }
  }
  const html = fs.readFileSync(path.join(WEB, 'status/index.html'), 'utf8')
  for (const m of html.matchAll(/data-i18n(?:-aria|-title)?=(['"])((?:\\.|(?!\1).)*)\1/g)) {
    extracted.add(decodeHTML(m[2]))
  }

  const missingSC = [...extracted].filter((k) => !(k in zhHans)).sort()
  const missingTC = [...extracted].filter((k) => !(k in zhHant)).sort()
  assert.deepEqual(missingSC, [], `Missing in zh-Hans: ${missingSC.slice(0, 20).join(', ')}`)
  assert.deepEqual(missingTC, [], `Missing in zh-Hant: ${missingTC.slice(0, 20).join(', ')}`)
})

test('zh-Hans and zh-Hant obey chinese-copywriting-guidelines and regional terminology', () => {
  const issues: string[] = []
  const cjk = '[\u4e00-\u9fff]'
  const fwPunct = '[，。！？：；（）「」『』、……——]'
  const numericPlaceholder = '\\{(?:n|ms|d|h|m|s|pct|mbps|min|sec|port|ports|day|days|count|total|used|left|limit|max|kb|mb|gb)\\}'

  const tcOnlyInSC = [
    '伺服器', '協定', '設定', '連線', '連結', '記憶體', '硬碟', '複製', '預設', '資料',
    '重新整理', '使用者', '日誌', '網路', '確認', '刪除', '啟用', '儲存', '匯入',
    '匯出', '憑證', '權杖', '延遲', '頻寬', '節點', '訂閱', '總覽', '外掛', '連接埠',
    '自訂', '剪貼簿', '重新命名', '重新啟動', '解除安裝', '線上', '離線', '串流',
  ]
  const scOnlyInTC = [
    '服务器', '协议', '设置', '连接', '链接', '内存', '硬盘', '复制', '默认', '数据',
    '刷新', '用户', '日志', '网络', '确认', '删除', '启用', '保存', '创建', '导入',
    '导出', '证书', '令牌', '延迟', '带宽', '节点', '订阅', '概览', '插件', '端口',
    '自定义', '剪贴板', '重命名', '重启', '卸载', '在线', '离线', '禁用',
  ]

  for (const [k, sc] of Object.entries(zhHans)) {
    const tc = zhHant[k]
    for (const [lang, raw] of [
      ['zh-Hans', sc],
      ['zh-Hant', tc],
    ] as const) {
      // Mask placeholders for literal CJK/ASCII checks; keep numeric placeholders check separate
      const masked = raw.replace(/\{[a-zA-Z0-9_]+\}/g, ' ')
      if (new RegExp(`${cjk}[A-Za-z0-9]`).test(raw.replace(/\{[a-zA-Z0-9_]+\}/g, ' X '))) {
        issues.push(`[CJK-ASCII-SPACE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (new RegExp(`[A-Za-z0-9]${cjk}`).test(raw.replace(/\{[a-zA-Z0-9_]+\}/g, ' X '))) {
        issues.push(`[ASCII-CJK-SPACE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (new RegExp(`${cjk}${numericPlaceholder}`).test(raw) || new RegExp(`${numericPlaceholder}${cjk}`).test(raw)) {
        // Ignore unit attachment right after full-width punctuation if none; require space around numeric placeholders next to CJK
        issues.push(`[VAR-CJK-SPACE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (/\d\s+[%°]|\}\s+[%°]/.test(raw)) {
        issues.push(`[PCT-SPACE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      // Check horizontal spaces adjacent to full-width Chinese punctuation (allow leading space before truncated "…{hint}")
      const fwNoTrunc = raw.replace(/\s…\{hint\}/g, ' X')
      if (new RegExp(`[ \\t]+${fwPunct}|${fwPunct}[ \\t]+`).test(fwNoTrunc)) {
        issues.push(`[FWPUNCT-SPACE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (/[!！]{2,}|[?？]{2,}|[。]{2,}/.test(raw)) {
        issues.push(`[REPEAT-PUNCT] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (/[０-９Ａ-Ｚａ-ｚ]/.test(raw)) {
        issues.push(`[FULLWIDTH-ALNUM] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (/[“”‘’]/.test(masked)) {
        issues.push(`[CURLY-QUOTE] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (/\.\.\./.test(masked) && !/192\.168|10\.0\.|2001:db8|example|\/\* \.\.\. \*\//.test(raw)) {
        issues.push(`[ASCII-ELLIPSIS] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
      if (k !== '? cores' && new RegExp(`${cjk}.*[!?]|[!?].*${cjk}`).test(masked)) {
        issues.push(`[HALFWIDTH-BANG-Q] ${lang} ${JSON.stringify(k)} -> ${JSON.stringify(raw)}`)
      }
    }

    for (const w of tcOnlyInSC) {
      if (sc.includes(w)) issues.push(`[TC-IN-SC:${w}] ${JSON.stringify(k)} -> ${JSON.stringify(sc)}`)
    }
    for (const w of scOnlyInTC) {
      if (tc.includes(w)) issues.push(`[SC-IN-TC:${w}] ${JSON.stringify(k)} -> ${JSON.stringify(tc)}`)
    }
  }

  assert.deepEqual(issues, [], `Found ${issues.length} copywriting/terminology issue(s):\n${issues.slice(0, 60).join('\n')}`)
})
