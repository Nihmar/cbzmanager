import assert from 'node:assert/strict'
import test from 'node:test'
import { proposal, shift, typedSizes } from '../src/bulk.js'

const row = { chapters: 20, sizes: [7, 8, 5], covers: 'found' }
test('proposals', () => {
  assert.deepEqual(proposal(row, null, true), { sizes: [7, 8], starts: [0, 7], loose: 5, valid: true })
  assert.deepEqual(proposal(row, null, false), { sizes: [7, 8, 5], starts: [0, 7, 15], loose: 0, valid: true })
  assert.equal(proposal({ ...row, covers: 'none' }, null, true).loose, 0)
  assert.equal(proposal(row, [7, 14], true).valid, false)
  assert.equal(proposal(row, [], true).valid, false)
  assert.equal(proposal(row, [20], true).valid, true)
})
test('moving a cut', () => {
  assert.deepEqual(shift([7, 8, 5], 1, 1), [8, 7, 5])
  assert.deepEqual(shift([7, 8, 5], 2, -1), [7, 7, 6])
  assert.deepEqual(shift([1, 8], 1, -1), [1, 8])
  assert.deepEqual(shift([7, 1], 1, 1), [7, 1])
})
test('typed sizes', () => assert.deepEqual(typedSizes(' 5, 6 0;7x'), [5, 6, 7]))
