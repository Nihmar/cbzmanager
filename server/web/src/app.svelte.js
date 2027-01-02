import { MediaQuery } from 'svelte/reactivity'
import { errorText, t } from './i18n.svelte.js'
import { numbered } from './pages.js'

// A phone, upright or on its side: App marks the page with a class, so that
// styles and markup always agree.
export const phone = new MediaQuery('(max-width: 720px), ((max-height: 500px) and (pointer: coarse))')

export const app = $state({ login: false, offline: false, toast: null, question: null, route: parse() })

// What the server is doing, pushed by it: see follow().
export const live = $state({ version: '', changes: 0, scanning: false, bad: 0, trash: 0, active: [], recent: [] })

// Only the tab being looked at listens: a browser opens six connections to a
// server, and six tabs would leave none for pages and saves.
let events, again
export function follow() {
  clearTimeout(again)
  events?.close()
  if (app.login || document.hidden) return
  events = new EventSource('/api/events')
  events.onmessage = (e) => { app.offline = false; Object.assign(live, JSON.parse(e.data)) }
  // The browser reconnects by itself, except after an answer such as 401.
  events.onerror = () => {
    if (events.readyState !== EventSource.CLOSED) return
    api('GET', 'status').catch(() => {})
    again = setTimeout(follow, 5000)
  }
}

// ask shows a dialog and resolves to true, to the typed text, or to null.
export const ask = (question) => new Promise((resolve) => { app.question = { ...question, resolve } })

export async function startJob(kind, paths, params = {}, lane = 'user') {
  const r = await attempt(() => api('POST', 'jobs', {}, { kind, lane, paths, params }))
  if (r) toast(t(lane === 'night' ? 'queuedNight' : 'queued'))
  return r
}

// What can be done to a whole folder of the library. after gets the new path,
// or nothing when the folder is gone.
export const folderActions = (path, after) => [
  {
    label: 'renameFolder', icon: 'edit', line: true,
    run: async () => {
      const name = (await ask({ title: 'renameFolder', input: base(path), label: 'newName', ok: 'rename' }))?.trim()
      const r = name && name !== base(path) && (await attempt(() => api('POST', 'rename', {}, { path, name })))
      if (r) after(r.path)
    },
  },
  {
    label: 'trashFolder', icon: 'trash', danger: true,
    run: async () => {
      if (!(await ask({ title: 'trashFolderAsk', text: `“${base(path)}”: ${t('trashFolderText')} ${t('recoverable')}`, ok: 'moveToTrash' }))) return
      if (await attempt(() => api('DELETE', 'folder', { path }), t('moved'))) after()
    },
  },
]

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
export const parent = (path) => path.slice(0, Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')))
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

// Saving over changes still waiting in the page editor would lose them.
export async function noDraft(path) {
  if ((await api('GET', 'edit', { path })).state) throw new Error(`${base(path)}: ${t('hasDraft')}`)
}

// saveFirst writes an archive again with the picture of make in front, or in the
// place of its first page. etag is the file the user was looking at.
export async function saveFirst(path, etag, make, replace = false) {
  await noDraft(path)
  const d = await api('GET', 'archive', { path })
  if (d.file.etag !== etag) throw new Error(t('err_changed'))
  const pic = await make()
  const old = d.pages.map((p, n) => ({ n, name: p.name })).slice(replace ? 1 : 0)
  await api('POST', 'edit/save', { path }, { etag, pages: numbered([{ picture: pic.picture, name: pic.ext }, ...old]) })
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
