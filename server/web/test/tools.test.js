import assert from 'node:assert/strict'
import test from 'node:test'
import { clean, ready, same, samples, steps } from '../src/recipe.js'

test('recipes', () => {
  assert.deepEqual(clean({ name: 'x', first: 0, crop: 8, yellow: false, other: 3 }), { crop: 8 })
  assert.ok(same({ name: 'a', crop: 8 }, { crop: 8, first: 0 }) && !same({ crop: 8 }, { crop: 9 }))
  for (const r of ready) for (const [k, v] of Object.entries(clean(r))) {
    const [, , least, most] = steps.find(([s]) => s === k)
    assert.ok(least === undefined || (v >= least && v <= most), `${r.key} ${k}`)
  }
})
test('sample pages', () => {
  const files = (...pages) => pages.map((n, i) => ({ path: 'f' + i, pages: n }))
  const text = (l) => l.map(([f, p]) => `${f.path}:${p}`)
  assert.equal(new Set(text(samples(files(20, 20, 20, 20, 20, 20, 20)))).size, 6)
  assert.equal(new Set(samples(files(20, 20, 20, 20, 20, 20)).map(([f]) => f.path)).size, 6)
  const one = samples(files(200))
  assert.equal(new Set(text(one)).size, 6)
  assert.ok(one.every(([f, p]) => p > 0 && p < f.pages))
  assert.deepEqual(text(samples(files(2, 20))).filter((x, i, l) => l.indexOf(x) !== i), []) // short files: fewer, never twice
  assert.ok(samples(files(2)).length === 1)
  assert.deepEqual(samples(files(1, 0)), [])
  assert.deepEqual(samples([]), [])
})
