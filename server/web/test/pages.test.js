import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { moved, movedTo, numbered, parsePages, resumeAt } from '../src/pages.js'

// Pages a to e, as they are in the archive, in the order given.
const book = (order) => [...order].map((id) => ({ id, name: id + '.JPG', n: 'abcde'.indexOf(id) }))
const text = (pages) => pages.map((p) => p.id).join('')

test('page lists are read as the server does', () => {
  const table = JSON.parse(readFileSync(new URL('../../testdata/pages.json', import.meta.url), 'utf8'))
  for (const [list, want] of Object.entries(table)) assert.deepEqual(parsePages(list, 10), want, list)
  assert.deepEqual(parsePages('', 10), []) // nothing typed yet is no mistake
})
test('moving pages', () => {
  const to = (ids, at) => text(movedTo(book('abcde'), new Set(ids), at))
  assert.equal(to('c', 0), 'cabde')
  assert.equal(to('a', 5), 'bcdea')
  assert.equal(to('b', 3), 'acbde')
  assert.equal(to('b', 1), 'abcde')
  assert.equal(to('b', 2), 'abcde')
  assert.equal(to('ad', 3), 'bcade') // together, in their order
  assert.equal(to('', 3), 'abcde')
  assert.equal(to('abcde', 2), 'abcde')
})
test('which pages moved', () => {
  const of = (order) => [...moved(book(order))].sort().join('')
  assert.equal(of('abcde'), '')
  assert.equal(of('ace'), '') // removing pages moves none
  assert.equal(of('bacde'), 'ab')
  assert.equal(of('edcba'), 'abcde')
  assert.equal([...moved([{ id: 'new' }, ...book('abc')])].length, 0) // new pages have no old place
})
test('numbering', () => {
  assert.deepEqual(numbered(book('ba')).map((p) => p.name), ['page_0001.jpg', 'page_0002.jpg'])
  assert.equal(numbered(Array.from({ length: 10000 }, (_, id) => ({ id, name: 'x.png' })))[0].name, 'page_00001.png')
})

test('the file to go on with', () => {
  const files = (marks) => [...marks].map((m, i) => ({ i, reading: { d: { done: true }, p: { done: false } }[m] }))
  for (const [marks, want] of [['...', 0], ['dd.', 2], ['dp.', 1], ['p.d.', 3], ['.d.', 2], ['..p', 2]]) assert.equal(resumeAt(files(marks)).i, want, marks)
  assert.equal(resumeAt(files('ddd')), null)
  assert.equal(resumeAt([]), null)
})
