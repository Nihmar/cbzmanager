// squarify lays rectangles as large as the values, the largest first, into w by
// h, as close to squares as they come (Bruls, Huizing, van Wijk).
export function squarify(values, w, h) {
  const total = values.reduce((n, v) => n + v, 0)
  if (!(total > 0) || !(w > 0) || !(h > 0)) return []
  const areas = values.map((v) => (v * w * h) / total)
  const out = []
  let x = 0, y = 0, i = 0
  while (i < areas.length) {
    const side = Math.min(w, h)
    let sum = areas[i], n = 1
    const worst = (sum, last) => Math.max((side * side * areas[i]) / (sum * sum), (sum * sum) / (side * side * last))
    while (i + n < areas.length && worst(sum + areas[i + n], areas[i + n]) <= worst(sum, areas[i + n - 1])) sum += areas[i + n++]
    const deep = sum / side
    let at = 0
    for (const a of areas.slice(i, i + n)) {
      const long = a / deep
      out.push(w >= h ? { x, y: y + at, w: deep, h: long } : { x: x + at, y, w: long, h: deep })
      at += long
    }
    if (w >= h) { x += deep; w -= deep } else { y += deep; h -= deep }
    i += n
  }
  return out
}

export const steps = [0.1, 0.2, 0.3, 0.45] // MB for a page
export const perPage = (s) => (s.perPage ? s.perPage / 2 ** 20 : null)
export const weightOf = (s) => (s.perPage ? steps.filter((x) => perPage(s) >= x).length : -1)
// 0 only volumes, 2 both, 4 only chapters: the same colours as above.
export const kindOf = (s) => (!s.chapters ? 0 : !s.volumes ? 4 : 2)
