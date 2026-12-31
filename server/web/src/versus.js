// Two copies of a series. A pair is { key, a, b }, either may be missing; keep
// says for each key whose file stays, 'A' when it says nothing.

// better: more pages first, then larger ones; when equal nothing has to change.
export function better({ a, b }) {
  if (!a) return 'B'
  if (!b || !b.pages) return 'A'
  if (a.pages !== b.pages) return b.pages > a.pages ? 'B' : 'A'
  return b.width > a.width ? 'B' : 'A'
}
export const chosen = (p, keep) => (keep[p.key] === 'B' && p.b ? 'B' : 'A')

export function outcome(pairs, keep) {
  const out = { a: 0, b: 0, size: 0, lost: 0, picks: {} }
  for (const p of pairs) {
    const side = chosen(p, keep)
    const file = side === 'B' ? p.b : p.a
    if (!file) continue // only in B, and not wanted
    out[side === 'B' ? 'b' : 'a']++
    out.size += file.size
    out.lost += Math.max(0, ((side === 'B' ? p.a : p.b)?.pages ?? 0) - file.pages)
    if (side === 'B') out.picks[p.key] = { etag: p.b.etag, old: p.a?.etag ?? '' }
  }
  return out
}
