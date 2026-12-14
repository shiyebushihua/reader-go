// Blocking, same-origin bootstrap: resolve the palette before the first paint, even before Vue loads.
;(() => {
  const key = 'reader:appearance'
  const system = matchMedia('(prefers-color-scheme: dark)')
  const root = document.documentElement
  const validTime = value => /^(?:[01]\d|2[0-3]):[0-5]\d$/.test(value)
  function read() {
    let saved
    try { saved = JSON.parse(localStorage.getItem(key)) } catch { /* private browsing */ }
    return {
      mode: ['dark', 'light', 'schedule'].includes(saved?.mode) ? saved.mode : 'system',
      start: validTime(saved?.start) ? saved.start : '21:00',
      end: validTime(saved?.end) ? saved.end : '07:00',
    }
  }
  let settings = read()
  function apply() {
    const { mode, start, end } = settings
    const time = new Date().toTimeString().slice(0, 5)
    const scheduled = start > end ? time >= start || time < end : time >= start && time < end
    const dark = mode === 'system' ? system.matches : mode === 'schedule' ? scheduled : mode === 'dark'
    root.dataset.appearance = dark ? 'dark' : 'light'
    root.style.colorScheme = root.dataset.appearance
    document.querySelector('meta[name="theme-color"]').content = dark ? '#10161c' : '#f5f7f9'
    window.dispatchEvent(new CustomEvent('appearance-change', { detail: { ...settings, dark } }))
  }
  window.addEventListener('appearance-set', ({ detail }) => {
    settings = detail
    try { localStorage.setItem(key, JSON.stringify(settings)) } catch { /* keep the session choice */ }
    apply()
  })
  window.addEventListener('storage', event => {
    if (event.key === key || event.key === null) { settings = read(); apply() }
  })
  system.addEventListener('change', apply)
  document.addEventListener('visibilitychange', apply)
  setInterval(() => { if (settings.mode === 'schedule' && !document.hidden) apply() }, 30000)
  window.addEventListener('appearance-ready', apply)
  apply()
})()
