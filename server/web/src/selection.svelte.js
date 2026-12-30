import { onBack } from './back.js'

// Selection over a list of ids.
export class Selection {
  ids = $state.raw(new Set())
  picking = $state(false) // on a phone taps select only after start()
  anchor = null

  has(id) { return this.ids.has(id) }
  get size() { return this.ids.size }
  clear() { this.ids = new Set(); this.anchor = null }
  set(list) { this.ids = new Set(list); this.anchor = list[0] }
  toggle(id) {
    const s = new Set(this.ids)
    if (!s.delete(id)) s.add(id)
    this.ids = s
    this.anchor = id
  }
  start(id) {
    this.picking = true
    if (id !== undefined) this.set([id])
    // The back gesture leaves the selection, not the page.
    this.release ??= onBack(() => this.stop())
  }
  stop() {
    this.picking = false
    this.clear()
    this.release?.()
    this.release = null
  }
  // A click never drops the rest of the selection.
  click(id, order, e) {
    if (!e.shiftKey || !order.includes(this.anchor)) return this.toggle(id)
    const [a, b] = [order.indexOf(this.anchor), order.indexOf(id)].sort((x, y) => x - y)
    this.ids = new Set([...this.ids, ...order.slice(a, b + 1)])
  }
  // Drop what no longer exists.
  keep(order) {
    const s = new Set(order.filter((id) => this.ids.has(id)))
    if (s.size !== this.ids.size) this.ids = s
  }
}
