// What the choices come to. found is the answer of the server, choice[i] says
// what to do with its group i: 'first' keeps the first page in reading order,
// 'all' deletes every one, anything else none.
export function cuts(found, choice) {
  const pages = found.files.map(() => [])
  let size = 0
  found.groups.forEach((g, i) => {
    const gone = choice[i] === 'all' ? g.at : choice[i] === 'first' ? g.at.slice(1) : []
    for (const [f, n] of gone) pages[f].push(n + 1)
    size += gone.length * g.size
  })
  const files = found.files.flatMap(({ path, etag }, f) => (pages[f].length ? [{ path, etag, pages: pages[f].sort((a, b) => a - b).join(', ') }] : []))
  return {
    files, size,
    pages: pages.reduce((n, p) => n + p.length, 0),
    whole: found.files.filter((f, i) => f.pages && pages[i].length === f.pages).length, // nothing would be left of these
  }
}

// places gathers the pages of a group by file: [[file, [page, …]], …], from 1.
export function places(group) {
  const out = new Map()
  for (const [f, n] of group.at) out.set(f, [...(out.get(f) ?? []), n + 1])
  return [...out]
}
