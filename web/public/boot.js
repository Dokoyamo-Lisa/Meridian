// Applies the saved look before the first paint, so pages never flash the wrong colours. Without
// one, the site's own look (data-default-tone, set by the panel): Romance unless another was chosen,
// and "auto" is Ice, or Paper on a device set to light. The colour browsers paint around the page
// (theme-color) follows.
(function () {
  var page = { romance: '#fbf0f2', umbrella: '#0a0a0b', ice: '#07090d', celadon: '#111413', ink: '#13110f', paper: '#f3efe6', mist: '#eef2f1', postmodern: '#f4eee2', time: '#020305', minecraft: '#1d1610', stranding: '#0b0d0e' }
  var root = document.documentElement
  var t = null
  try {
    t = localStorage.getItem('meridian.tone')
  } catch (e) {}
  if (!page.hasOwnProperty(t || '')) t = root.getAttribute('data-default-tone')
  if (t === 'auto') t = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches ? 'paper' : 'ice'
  if (!page.hasOwnProperty(t || '')) t = 'romance'
  root.setAttribute('data-theme', t)
  var m = document.querySelector('meta[name="theme-color"]')
  if (!m && document.head) {
    m = document.createElement('meta')
    m.name = 'theme-color'
    document.head.appendChild(m)
  }
  if (m) m.content = page[t]
  // Windows has other fonts (Segoe UI Variable, Bahnschrift, Sitka, Cascadia Mono): the looks pick
  // theirs from it, and set them a little differently (data-os="windows" in the styles)
  var plat = ''
  try {
    plat = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || ''
  } catch (e) {}
  if (/^win/i.test(plat) || /Windows NT/.test(navigator.userAgent)) root.setAttribute('data-os', 'windows')
})()
