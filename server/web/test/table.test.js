import assert from 'node:assert/strict'
import test from 'node:test'
import { freeName, isChanged, pack, parted, placed, rowOf, toSave, unpack, without } from '../src/table.js'

const start = () => ['A', 'B'].map((name) => rowOf({ name, etag: 'e', pages: 3 }))
const text = (rows) => rows.map((r) => `${r.name}:${r.pages.map((p) => p.file + p.n).join(' ')}`).join(' | ')
const ids = (...l) => new Set(l.map((s) => `${s[0]}/${s[1]}`))

test('pages move between archives', () => {
  assert.equal(text(placed(start(), ids('A2'), 'B', 'B/0')), 'A:A0 A1 | B:A2 B0 B1 B2')
  assert.equal(text(placed(start(), ids('B1', 'A0'), 'B')), 'A:A1 A2 | B:B0 B2 A0 B1') // in the order of the table
  assert.equal(text(placed(start(), ids('A0'), 'A', 'A/2')), 'A:A1 A0 A2 | B:B0 B1 B2')
  assert.equal(text(placed(start(), ids('A0', 'A1'), 'A', 'A/1')), 'A:A0 A1 A2 | B:B0 B1 B2') // dropped on themselves
  assert.equal(text(placed(start(), ids('A0', 'A1', 'A2'), 'B')), 'A: | B:B0 B1 B2 A0 A1 A2') // an emptied file still has to go
  assert.equal(text(without(start(), ids('A1', 'B0'))), 'A:A0 A2 | B:B1 B2')
})
test('dividing an archive', () => {
  const rows = parted(start(), 'A/1', 'N')
  assert.equal(text(rows), 'A:A0 | N:A1 A2 | B:B0 B1 B2')
  assert.equal(text(parted(start(), 'A/0', 'N')), text(start())) // nothing would be left of it
  assert.equal(text(placed(rows, ids('A1', 'A2'), 'A')), 'A:A0 A1 A2 | B:B0 B1 B2') // the new one is gone again
})
test('only what changed is saved', () => {
  const rows = start()
  assert.deepEqual(rows.map(isChanged), [false, false])
  assert.deepEqual(toSave(placed(rows, ids('A0'), 'A', 'A/2')), [{ name: 'A', etag: 'e', pages: [{ file: 'A', n: 1 }, { file: 'A', n: 0 }, { file: 'A', n: 2 }] }])
  assert.deepEqual(toSave(without(rows, ids('B0', 'B1', 'B2'))), [{ name: 'B', etag: 'e', pages: [] }])
  assert.deepEqual(toSave(parted(rows, 'A/2', 'N')).map((r) => r.name), ['A', 'N'])
  const back = placed(placed(rows, ids('A2'), 'B', 'B/0'), ids('A2'), 'A')
  assert.deepEqual(toSave(back), [])
})
test('a draft is small and comes back the same', () => {
  const rows = placed(parted(start(), 'A/1', 'N'), ids('B1'), 'A', 'A/0')
  assert.deepEqual(unpack(JSON.parse(JSON.stringify(pack(rows)))), rows)
  assert.deepEqual(pack(rows)[0].pages, [['B', 1, 1], ['A', 0, 0]])
  const many = Array.from({ length: 40 }, (_, i) => rowOf({ name: `A long title of a series V0${i}.cbz`, etag: '18c3f2a1b2c3d4e5-51318004', pages: 250 }))
  assert.ok(JSON.stringify(Array(30).fill(pack(many))).length < 2 ** 20)
})
test('names for a new archive', () => {
  assert.equal(freeName('S - 0005.cbz', ['S - 0005.cbz']), 'S - 0005_2.cbz')
  assert.equal(freeName('S - 0005.cbz', ['s - 0005_2.CBZ']), 'S - 0005_3.cbz')
})
