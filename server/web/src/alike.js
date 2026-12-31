// The pages like the samples. found is the answer of the server, picked says
// what the user decided about a page; the others go, unless almost empty.
export const keyOf = (found, p) => `${found.files[p.file].etag}/${found.files[p.file].path}/${p.n}`
export const isPicked = (found, p, picked) => picked[keyOf(found, p)] ?? !p.blank

export function toCut(found, pages, picked) {
  const by = new Map()
  for (const p of pages) if (isPicked(found, p, picked)) by.set(p.file, [...(by.get(p.file) ?? []), p.n + 1])
  return {
    files: [...by].map(([f, list]) => ({ path: found.files[f].path, etag: found.files[f].etag, pages: list.sort((a, b) => a - b).join(', ') })),
    pages: [...by.values()].reduce((n, l) => n + l.length, 0),
    whole: [...by].filter(([f, l]) => l.length === found.files[f].pages).length,
  }
}
