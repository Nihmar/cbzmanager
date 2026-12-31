import assert from 'node:assert/strict'
import test from 'node:test'
import { cuts, places } from '../src/copies.js'

const file = (path, pages) => ({ path, etag: 'e' + path, pages })
const found = {
  files: [file('a', 12), file('b', 2), file('c', 0)],
  groups: [{ size: 10, at: [[0, 11], [0, 2], [1, 1]] }, { size: 7, at: [[0, 0], [1, 0]] }],
}
test('nothing chosen', () => assert.deepEqual(cuts(found, {}), { files: [], size: 0, pages: 0, whole: 0 }))
test('the first one stays', () => {
  assert.deepEqual(cuts(found, { 1: 'first' }), { files: [{ path: 'b', etag: 'eb', pages: '1' }], size: 7, pages: 1, whole: 0 })
})
test('all of them, in order, and a file with nothing left', () => {
  assert.deepEqual(cuts(found, { 0: 'all', 1: 'first' }), {
    files: [{ path: 'a', etag: 'ea', pages: '3, 12' }, { path: 'b', etag: 'eb', pages: '1, 2' }], size: 37, pages: 4, whole: 1,
  })
})
test('where they are', () => assert.deepEqual(places(found.groups[0]), [[0, [12, 3]], [1, [2]]]))
