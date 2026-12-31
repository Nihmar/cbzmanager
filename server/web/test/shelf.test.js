import assert from 'node:assert/strict'
import test from 'node:test'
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
