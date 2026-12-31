// The volumes of a series as they stand on a shelf, with a hole for each one
// that is missing between the first and the last.
export function stand(volumes) {
  const out = []
  let before = null
  for (const v of volumes) {
    const missing = before === null ? 0 : v.number - before - 1
    if (missing > 5) out.push({ from: before + 1, to: v.number - 1 }) // one hole for many
    else for (let n = before + 1; n < v.number && missing > 0; n++) out.push({ from: n, to: n })
    out.push(v)
    before = v.number
  }
  return out
}
export const missing = (books) => books.filter((b) => b.from !== undefined).map((b) => (b.from === b.to ? `${b.from}` : `${b.from}-${b.to}`))

// As thick as its pages, but wide enough for a finger and its number.
export const thick = (b) => (b.from !== undefined ? (b.from === b.to ? 28 : 54) : Math.max(20, Math.min(70, Math.round(b.pages / 11.8))))
