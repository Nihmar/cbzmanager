import assert from 'node:assert/strict'
import test from 'node:test'
import { kindOf, squarify, weightOf } from '../src/map.js'
import { missing, stand, thick } from '../src/shelf.js'

const books = (...numbers) => stand(numbers.map((number) => ({ number, pages: 200 })))

test('holes on the shelf', () => {
  assert.deepEqual(missing(books(1, 2, 3)), [])
  assert.deepEqual(missing(books(3, 4)), []) // nobody says there is a first one
  assert.deepEqual(missing(books(1, 3, 4, 7)), ['2', '5', '6'])
  assert.deepEqual(missing(books(1, 1, 2)), []) // the same number twice
  assert.deepEqual(missing(books(1, 2022)), ['2-2021'])
  assert.equal(books(1, 2022).length, 3)
  assert.deepEqual(missing(books()), [])
})
test('thickness', () => {
  assert.equal(thick({ pages: 0 }), 20)
  assert.equal(thick({ pages: 472 }), 40)
  assert.equal(thick({ pages: 5000 }), 70)
})
test('the map fills its space', () => {
  const values = [60, 60, 40, 30, 20, 10, 0.01]
  const boxes = squarify(values, 600, 400)
  assert.equal(boxes.length, values.length)
  boxes.forEach((b, i) => {
    assert.ok(Math.abs(b.w * b.h - (values[i] / 220.01) * 240000) < 0.01)
    assert.ok(b.x >= -1e-6 && b.y >= -1e-6 && b.x + b.w <= 600.001 && b.y + b.h <= 400.001)
  })
  for (const [i, a] of boxes.entries()) for (const b of boxes.slice(i + 1)) assert.ok(a.x + a.w <= b.x + 1e-6 || b.x + b.w <= a.x + 1e-6 || a.y + a.h <= b.y + 1e-6 || b.y + b.h <= a.y + 1e-6, 'no two overlap')
  assert.deepEqual(squarify([], 10, 10), [])
  assert.deepEqual(squarify([1], 0, 10), [])
})
test('what the colours say', () => {
  const s = (mb) => ({ perPage: mb * 2 ** 20 })
  assert.deepEqual([0.05, 0.1, 0.25, 0.3, 2].map((x) => weightOf(s(x))), [0, 1, 2, 3, 4])
  assert.equal(weightOf({ size: 5, perPage: 0 }), -1)
  assert.deepEqual([[1, 0], [1, 1], [0, 1]].map(([volumes, chapters]) => kindOf({ volumes, chapters })), [0, 2, 4])
})
