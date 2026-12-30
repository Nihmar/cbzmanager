import { errorText, t } from './i18n.svelte.js'

export const app = $state({ login: false, offline: false, toast: null, route: parse() })

function parse() {
  const [name, query] = location.hash.replace(/^#\/?/, '').split('?')
  return { name: name || 'library', ...Object.fromEntries(new URLSearchParams(query)) }
}
addEventListener('hashchange', () => { app.route = parse() })

export const link = (name, params = {}) => {
  const q = new URLSearchParams(params).toString()
  return `#/${name}${q ? '?' + q : ''}`
}
export const go = (name, params) => { location.hash = link(name, params) }
export const url = (what, params) => `/api/${what}?${new URLSearchParams(params)}`
export const base = (path) => path.split(/[\\/]/).filter(Boolean).at(-1) ?? path
export const stem = (name) => name.replace(/\.[^.]*$/, '')

let timer
export function toast(text, error = false) {
  clearTimeout(timer)
  app.toast = { text, error }
  timer = setTimeout(() => (app.toast = null), error ? 8000 : 3500)
}

export async function api(method, what, params = {}, body) {
  let r
  try {
    r = await fetch(url(what, params), {
      method,
      body: body === undefined || body instanceof Blob ? body : JSON.stringify(body),
    })
  } catch {
    app.offline = true
    throw new Error(t('offline'))
  }
  app.offline = false
  if (r.status === 401) app.login = true
  if (!r.ok) throw new Error(errorText((await r.json().catch(() => ({}))).error ?? `HTTP ${r.status}`))
  return r.status === 204 || r.status === 202 ? null : r.json()
}

// attempt runs an action and shows its error instead of throwing it.
export async function attempt(action, done) {
  try {
    const v = await action()
    if (done) toast(done)
    return v ?? true
  } catch (e) {
    toast(e.message, true)
  }
}
