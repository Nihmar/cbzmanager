const light = matchMedia('(prefers-color-scheme: light)')

export const theme = () => localStorage.theme ?? 'dark'

export function applyTheme(choice = theme()) {
  localStorage.theme = choice
  const root = document.documentElement
  root.dataset.theme = choice === 'system' ? (light.matches ? 'light' : 'dark') : choice
  document.querySelector('meta[name=theme-color]').content = getComputedStyle(root).getPropertyValue('--bg') // the bar of the browser
}
light.addEventListener('change', () => applyTheme())
