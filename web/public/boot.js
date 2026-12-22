// Applies the saved look before the first paint, so pages never flash the wrong colours. Without
// one, the site's own look (data-default-tone, set by the panel): Romance unless another was chosen,
// and "auto" is Ice, or Paper on a device set to light. The colour browsers paint around the page
// (theme-color) follows.
(function () {
  var page = { romance: '#fbf0f2', umbrella: '#0a0a0b', ice: '#07090d', celadon: '#111413', ink: '#13110f', paper: '#f3efe6', mist: '#eef2f1', postmodern: '#f4eee2', time: '#020305', minecraft: '#1d1610', stranding: '#0b0d0e', farewell: '#f4f1ea', silentnight: '#a9cdf7' }
  var root = document.documentElement
  var t = null
  try {
    t = localStorage.getItem('meridian.tone')
  } catch (e) {}
  if (!page.hasOwnProperty(t || '')) t = root.getAttribute('data-default-tone')
  if (t === 'auto') t = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'paper' : 'ice'
  if (!page.hasOwnProperty(t || '')) t = 'romance'
  root.setAttribute('data-theme', t)
  // Farewell Letter's and Silent Night's face: the one picked with its switch (meridian.face), else the device's (face.ts)
  var f = null
  try {
    f = localStorage.getItem('meridian.face')
  } catch (e) {}
  if (f !== 'day' && f !== 'night') f = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'night' : 'day'
  root.setAttribute('data-face', f)
  var m = document.querySelector('meta[name="theme-color"]')
  if (!m && document.head) {
    m = document.createElement('meta')
    m.name = 'theme-color'
    document.head.appendChild(m)
  }
  if (m) m.content = f === 'night' && t === 'farewell' ? '#060a14' : f === 'night' && t === 'silentnight' ? '#030f3a' : page[t]
  // Windows has other fonts (Segoe UI Variable, Bahnschrift, Sitka, Cascadia Mono): the looks pick
  // theirs from it, and set them a little differently (data-os="windows" in the styles)
  var plat = ''
  try {
    plat = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || ''
  } catch (e) {}
  if (/^win/i.test(plat) || /Windows NT/.test(navigator.userAgent)) root.setAttribute('data-os', 'windows')
  // Language: saved choice (meridian.lang), else the site's default (<meta name="meridian-lang">),
  // with "auto" matching the browser's preferred languages. Applied before first paint so CJK fonts
  // and styles take effect immediately without a flash.
  var langs = { en: 1, 'zh-Hans': 1, 'zh-Hant': 1 }
  var l = null
  try {
    l = localStorage.getItem('meridian.lang')
  } catch (e) {}
  if (!langs.hasOwnProperty(l || '')) {
    var lm = document.querySelector('meta[name="meridian-lang"]')
    l = lm ? lm.getAttribute('content') : 'en'
  }
  if (l === 'auto') {
    var pref = navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language || '']
    l = 'en'
    for (var i = 0; i < pref.length; i++) {
      var tag = String(pref[i] || '').toLowerCase()
      if (/^zh/.test(tag)) {
        l = /zh[-_](hant|tw|hk|mo)/.test(tag) ? 'zh-Hant' : 'zh-Hans'
        break
      }
      if (/^en/.test(tag)) {
        l = 'en'
        break
      }
    }
  }
  if (!langs.hasOwnProperty(l || '')) l = 'en'
  root.lang = l
  root.setAttribute('data-lang', l)
})()
