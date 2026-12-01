// Runs before the page is painted, so that a chosen theme never flashes the other. A file of its own, because the
// Content-Security-Policy allows no scripts written into a page. src/lib/theme.ts reads the same choice.
;(function () {
  var choice
  try {
    choice = JSON.parse(localStorage.getItem('dashboard.preferences') || '{}').theme
  } catch (_) {
    // Storage switched off, or holding something else: follow the device.
  }
  var dark = choice === 'dark' || (choice !== 'light' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
})()
