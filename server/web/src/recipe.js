// The steps of a recipe in the order they are done: [field, value when it is
// switched on, least, most]; without bounds there is nothing to set.
export const steps = [
  ['first', 1, 1, 10], ['last', 1, 1, 10], ['crop', 8, 1, 14], ['black', 60, 10, 100], ['yellow', true], ['split', true], ['width', 1600, 800, 3000],
]
export const ready = [
  { key: 'recipeOld', crop: 8, black: 60, yellow: true },
  { key: 'recipePale', black: 85 },
  { key: 'recipeDouble', crop: 8, split: true },
  { key: 'recipeHeavy', width: 1600 },
]
// Only what is switched on is sent.
export const clean = (r) => Object.fromEntries(steps.map(([k]) => [k, r[k]]).filter(([, v]) => v))
export const same = (a, b) => JSON.stringify(clean(a)) === JSON.stringify(clean(b))

// samples picks pages far from each other, in different files where there are
// enough: [file, page] with the page as people count, less one.
export function samples(files, most = 6) {
  const list = files.filter((f) => f.pages > 1)
  const out = new Map()
  for (let i = 0; i < most && list.length; i++) {
    const f = list[Math.floor((i * list.length) / most)]
    // The first page is a cover: it says little of the others.
    const p = 1 + Math.floor(((i + 0.5) / most) * (f.pages - 1))
    out.set(f.path + p, [f, p])
  }
  return [...out.values()]
}

export const picture = (base64) => URL.createObjectURL(new Blob([Uint8Array.from(atob(base64), (c) => c.charCodeAt(0))], { type: 'image/jpeg' }))
