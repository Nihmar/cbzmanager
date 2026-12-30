import { errorText, t } from './i18n.svelte.js'

export const app = $state({ login: false, offline: false, toast: null, question: null, route: parse() })

// What the server is doing, pushed by it: see follow().
export const live = $state({ version: '', changes: 0, scanning: false, bad: 0, active: [], recent: [] })

let events
export function follow() {
  events?.close()
  events = new EventSource('/api/events')
  events.onmessage = (e) => { app.offline = false; Object.assign(live, JSON.parse(e.data)) }
  // The browser reconnects by itself, except after an answer such as 401.
  events.onerror = () => {
    if (events.readyState !== EventSource.CLOSED) return
    api('GET', 'status').catch(() => {})
    setTimeout(() => { if (!app.login) follow() }, 5000)
  }
}

// ask shows a dialog and resolves to true, to the typed text, or to null.
export const ask = (question) => new Promise((resolve) => { app.question = { ...question, resolve } })

export async function startJob(kind, paths, params = {}, lane = 'user') {
  const r = await attempt(() => api('POST', 'jobs', {}, { kind, lane, paths, params }))
  if (r) toast(t(lane === 'night' ? 'queuedNight' : 'queued'))
  return r
}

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
// Inside a series the common "Series - " prefix only gets in the way.
export function shortName(name, series) {
  name = name.replace(/\.cb[zr]$/i, '')
  return name.startsWith(series + ' - ') ? name.slice(series.length + 3) : name.startsWith(series + ' V') ? name.slice(series.length + 1) : name
}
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
