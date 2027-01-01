const light = matchMedia('(prefers-color-scheme: light)')

export const theme = () => localStorage.theme ?? 'dark'

export function applyTheme(choice = theme()) {
  localStorage.theme = choice
  const root = document.documentElement
  root.dataset.theme = choice === 'system' ? (light.matches ? 'light' : 'dark') : choice
  const colour = getComputedStyle(root).getPropertyValue('--bg').trim()
  document.querySelector('meta[name=theme-color]').content = colour // the bar of the browser
  globalThis.phoneApp?.colour(colour) // and those of the Android app
}
light.addEventListener('change', () => applyTheme())
