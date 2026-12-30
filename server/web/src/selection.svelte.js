// Explorer-style selection over a list of ids.
export class Selection {
  ids = $state.raw(new Set())
  anchor = null

  has(id) { return this.ids.has(id) }
  get size() { return this.ids.size }
  clear() { this.ids = new Set(); this.anchor = null }
  set(list) { this.ids = new Set(list) }
  toggle(id) {
    const s = new Set(this.ids)
    if (!s.delete(id)) s.add(id)
    this.ids = s
    this.anchor = id
  }
  click(id, order, e) {
    const ctrl = e.ctrlKey || e.metaKey
    if (e.shiftKey && order.includes(this.anchor)) {
      const [a, b] = [order.indexOf(this.anchor), order.indexOf(id)].sort((x, y) => x - y)
      this.ids = new Set([...(ctrl ? this.ids : []), ...order.slice(a, b + 1)])
    } else if (ctrl) this.toggle(id)
    else { this.ids = new Set([id]); this.anchor = id }
  }
  // Drop what no longer exists.
  keep(order) {
    const s = new Set(order.filter((id) => this.ids.has(id)))
    if (s.size !== this.ids.size) this.ids = s
  }
}
