// What a proposal of the server comes to: sizes are the chapters of every new
// volume. The last covers found may begin a volume that is not complete yet,
// so its chapters can stay loose.
export function proposal(row, sizes, keepLast) {
  const own = sizes ?? (keepLast && row.covers === 'found' ? row.sizes.slice(0, -1) : row.sizes)
  const used = own.reduce((a, b) => a + b, 0)
  let at = 0
  const starts = own.map((n) => (at += n) - n)
  return { sizes: own, starts, loose: row.chapters - used, valid: own.length > 0 && used <= row.chapters && own.every((n) => n > 0) }
}

// shift moves the first chapter of volume i by d, taking from the one before.
export function shift(sizes, i, d) {
  const out = [...sizes]
  out[i - 1] += d
  out[i] -= d
  return out[i - 1] > 0 && out[i] > 0 ? out : sizes
}

export const typedSizes = (text) => text.split(/[^\d]+/).map(Number).filter((n) => n > 0)
