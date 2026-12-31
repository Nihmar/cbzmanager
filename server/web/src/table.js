// The assembly table: rows are archives { name, etag, count, pages }, a page is
// { id, file, n }: where it is on the disk. A new archive has no etag.

export const rowOf = (f) => ({ name: f.name, etag: f.etag, count: f.pages, pages: Array.from({ length: f.pages }, (_, n) => ({ id: `${f.name}/${n}`, file: f.name, n })) })

// A draft holds many tables: runs [file, from, to] keep it small.
export const pack = (rows) => rows.map((r) => {
  const runs = []
  for (const { file, n } of r.pages) {
    const last = runs.at(-1)
    if (last?.[0] === file && last[2] === n - 1) last[2] = n
    else runs.push([file, n, n])
  }
  return { ...r, pages: runs }
})
export const unpack = (rows) => rows.map((r) => ({ ...r, pages: r.pages.flatMap(([file, from, to]) => Array.from({ length: to - from + 1 }, (_, i) => ({ id: `${file}/${from + i}`, file, n: from + i }))) }))

export const isChanged = (r) => !r.etag || r.pages.length !== r.count || r.pages.some((p, i) => p.file !== r.name || p.n !== i)

// placed puts the pages in ids, in the order they are on the table, into the row
// called name, before the page with the id before, or at the end.
export function placed(rows, ids, name, before) {
  const moving = rows.flatMap((r) => r.pages.filter((p) => ids.has(p.id)))
  return tidy(rows.map((r) => {
    const rest = r.pages.filter((p) => !ids.has(p.id))
    if (r.name !== name) return rest.length === r.pages.length ? r : { ...r, pages: rest }
    const from = r.pages.findIndex((p) => p.id === before)
    const at = from < 0 ? rest.length : r.pages.slice(0, from).filter((p) => !ids.has(p.id)).length
    return { ...r, pages: [...rest.slice(0, at), ...moving, ...rest.slice(at)] }
  }))
}

export const without = (rows, ids) => tidy(rows.map((r) => ({ ...r, pages: r.pages.filter((p) => !ids.has(p.id)) })))

// parted begins a new archive at the page id.
export function parted(rows, id, name) {
  return rows.flatMap((r) => {
    const at = r.pages.findIndex((p) => p.id === id)
    return at < 1 ? [r] : [{ ...r, pages: r.pages.slice(0, at) }, { name, etag: '', count: 0, pages: r.pages.slice(at) }]
  })
}

// A new archive nothing is left of never was.
const tidy = (rows) => rows.filter((r) => r.etag || r.pages.length)

export const toSave = (rows) => rows.filter(isChanged).map((r) => ({ name: r.name, etag: r.etag, pages: r.pages.map(({ file, n }) => ({ file, n })) }))

// freeName proposes "S - 0005_2.cbz" for the second part of "S - 0005.cbz".
export function freeName(name, taken) {
  const used = new Set(taken.map((n) => n.toLowerCase()))
  const base = name.replace(/\.cbz$/i, '')
  let i = 2
  while (used.has(`${base}_${i}.cbz`.toLowerCase())) i++
  return `${base}_${i}.cbz`
}
