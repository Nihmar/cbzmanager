// Lists of pages, as the page editor and the page removal need them.

export const ext = (name) => name.slice(name.lastIndexOf('.')).toLowerCase()

// numbered gives the pages the names the server would give them.
export const numbered = (list) => list.map((p, i) => ({ ...p, name: `page_${String(i + 1).padStart(Math.max(4, String(list.length).length), '0')}${ext(p.name)}` }))

// moved finds the pages out of their old order (n); the ones that only shifted
// do not count.
export function moved(pages) {
  const out = new Set()
  const old = pages.filter((p) => p.n !== undefined)
  let high = -1, low = Infinity
  for (const p of old) { if (p.n < high) out.add(p.id); high = Math.max(high, p.n) }
  for (const p of old.reverse()) { if (p.n > low) out.add(p.id); low = Math.min(low, p.n) }
  return out
}

// movedTo puts the pages whose id is in ids, together, before the page now at
// position to.
export function movedTo(pages, ids, to) {
  const rest = pages.filter((p) => !ids.has(p.id))
  const at = pages.slice(0, to).filter((p) => !ids.has(p.id)).length
  return [...rest.slice(0, at), ...pages.filter((p) => ids.has(p.id)), ...rest.slice(at)]
}

// parsePages reads "1, 4, 7-10, last 2" for n pages, by the rules of parsePages
// on the server, which has the last word; null when it makes no sense.
export function parsePages(text, n) {
  const out = new Set()
  for (const part of text.toLowerCase().split(/[,;\n]/).map((s) => s.trim()).filter(Boolean)) {
    let m
    if ((m = part.match(/^(?:last|ultim\w*)(?:\s+(\d+))?$/)) && m[1] !== '0') for (let i = Math.max(1, n - (m[1] ?? 1) + 1); i <= n; i++) out.add(i)
    else if ((m = part.match(/^(\d+)(?:\s*-\s*(\d+))?$/)) && +m[1] > 0 && (!m[2] || +m[2] >= +m[1])) for (let i = +m[1]; i <= Math.min(m[2] ?? m[1], n); i++) out.add(i)
    else return null
  }
  return [...out].sort((a, b) => a - b)
}

// resumeAt picks the file to go on with from the files of a series in reading
// order: the last one touched, or the one after it when it was read to the end.
// Nothing left to read gives null.
export function resumeAt(files) {
  const i = files.findLastIndex((f) => f.reading)
  return files[files[i]?.reading.done ? i + 1 : Math.max(i, 0)] ?? null
}
