import assert from 'node:assert/strict'
import test from 'node:test'
import { infoJobs, shared } from '../src/metadata.js'

const all = ['a', 'b', 'c']

test('only this file', () => {
  assert.deepEqual(infoJobs('b', { Number: '2', Series: 'S' }, [], true), [{ paths: ['b'], fields: { Number: '2', Series: 'S' }, force: true }])
})
test('fields of one file leave the group alone', () => {
  assert.deepEqual(infoJobs('b', { Number: '2', Title: 'T' }, all, false), [{ paths: ['b'], fields: { Number: '2', Title: 'T' }, force: false }])
})
test('the group gets what is shared, and never replaces what cannot be read', () => {
  assert.deepEqual(infoJobs('b', { Number: '2', Series: 'S' }, all, true), [
    { paths: ['a', 'c'], fields: { Series: 'S' }, force: false },
    { paths: ['b'], fields: { Number: '2', Series: 'S' }, force: true },
  ])
})
test('a group of one', () => {
  assert.equal(infoJobs('a', { Series: 'S' }, ['a'], false).length, 1)
})
test('shared drops the fields of one file', () => {
  assert.deepEqual(shared({ Number: '1', Title: 't', PageCount: '3', Volume: '1', Writer: 'w' }), { Writer: 'w' })
})
