// Lightweight, zero-dependency i18n engine shared by the panel (Preact), the status page (DOM)
// and Node unit tests. Chinese catalogs are loaded dynamically so English users download nothing extra.

export type Lang = 'en' | 'zh-Hans' | 'zh-Hant'

export const langs: { id: Lang; name: string }[] = [
  { id: 'en', name: 'English' },
  { id: 'zh-Hans', name: '简体中文' },
  { id: 'zh-Hant', name: '繁體中文' },
]

export function normalizeLang(v?: string | null): Lang | null {
  if (v === 'en' || v === 'zh-Hans' || v === 'zh-Hant') return v
  return null
}

export function detectBrowserLang(): Lang {
  if (typeof navigator === 'undefined') return 'en'
  const pref = navigator.languages?.length ? navigator.languages : [navigator.language || '']
  for (const raw of pref) {
    const tag = String(raw || '').toLowerCase()
    if (tag.startsWith('zh')) {
      return /zh[-_](hant|tw|hk|mo)/.test(tag) ? 'zh-Hant' : 'zh-Hans'
    }
    if (tag.startsWith('en')) return 'en'
  }
  return 'en'
}

let activeLang: Lang = 'en'

export function currentLang(): Lang {
  if (typeof document === 'undefined') return activeLang
  return normalizeLang(document.documentElement.lang) || normalizeLang(document.documentElement.dataset.lang) || 'en'
}

export function intlLocale(): string {
  const l = currentLang()
  return l === 'en' ? 'en-US' : l
}

const dicts: Partial<Record<Lang, Record<string, string>>> = {}

export function registerDict(lang: Lang, d: Record<string, string>) {
  dicts[lang] = d
}

export async function loadLang(lang: Lang = currentLang()): Promise<void> {
  if (lang === 'en' || dicts[lang]) return
  if (lang === 'zh-Hans') {
    const mod = await import('./locales/zh-Hans.ts')
    dicts['zh-Hans'] = mod.default
  } else if (lang === 'zh-Hant') {
    const mod = await import('./locales/zh-Hant.ts')
    dicts['zh-Hant'] = mod.default
  }
}

export async function setLang(lang: Lang): Promise<void> {
  activeLang = lang
  await loadLang(lang)
  if (typeof document !== 'undefined') {
    document.documentElement.lang = lang
    document.documentElement.dataset.lang = lang
  }
  try {
    if (typeof localStorage !== 'undefined') localStorage.setItem('meridian.lang', lang)
  } catch {
    /* private mode: keep for this visit */
  }
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new Event('meridian:lang'))
  }
}

export function onLangChange(fn: () => void): () => void {
  if (typeof window === 'undefined') return () => {}
  window.addEventListener('meridian:lang', fn)
  return () => window.removeEventListener('meridian:lang', fn)
}

export function t(key: string, vars?: Record<string, string | number>): string {
  const lang = currentLang()
  let out = (lang !== 'en' ? dicts[lang]?.[key] : undefined) ?? key
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      out = out.replaceAll(`{${k}}`, String(v))
    }
  }
  return out
}

export function tCount(n: number, oneKey: string, manyKey: string, vars?: Record<string, string | number>): string {
  return t(n === 1 ? oneKey : manyKey, { n, ...vars })
}
