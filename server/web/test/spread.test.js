import assert from 'node:assert/strict'
import test from 'node:test'
import { spreads } from '../src/spread.js'

const [one, two] = [[2, 3], [4, 3]]
test('pages seen together', () => {
  assert.deepEqual(spreads([one, one, one, one]), [[0], [1, 2], [3]])
  assert.deepEqual(spreads([one, one, two, one, one]), [[0], [1], [2], [3, 4]])
  assert.deepEqual(spreads([two, one, one]), [[0], [1, 2]])
  assert.deepEqual(spreads([[0, 0], [0, 0], [0, 0]]), [[0], [1, 2]])
  assert.deepEqual(spreads([]), [])
})
