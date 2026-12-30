import assert from 'node:assert/strict'
import test from 'node:test'

globalThis.$state = Object.assign((x) => x, { raw: (x) => x })
const { Selection } = await import('../src/selection.svelte.js')

const order = [...'abcdef']
const ctrl = { ctrlKey: true }, shift = { shiftKey: true }, both = { ctrlKey: true, shiftKey: true }
function after(...clicks) {
  const s = new Selection()
  for (const [id, e] of clicks) s.click(id, order, e ?? {})
  return s
}
const ids = (s) => [...s.ids].sort().join('')

test('clicks', () => {
  assert.equal(ids(after(['b'], ['d'])), 'd')
  assert.equal(ids(after(['b'], ['d', ctrl], ['b', { metaKey: true }])), 'd')
  assert.equal(ids(after(['b'], ['d', shift])), 'bcd')
  assert.equal(ids(after(['d'], ['b', shift])), 'bcd')
  assert.equal(ids(after(['b'], ['d', shift], ['c', shift])), 'bc') // from the same start
  assert.equal(ids(after(['a'], ['c', ctrl], ['e', both])), 'acde')
  assert.equal(ids(after(['c', shift])), 'c') // nothing to start from
})
test('the rest', () => {
  const s = after(['b'], ['d', shift])
  assert.ok(s.has('c') && s.size === 3)
  s.keep(['a', 'c', 'd'])
  assert.equal(ids(s), 'cd')
  s.click('d', ['a', 'c', 'd'], shift) // where it started is gone
  assert.equal(ids(s), 'd')
  s.set(order)
  assert.equal(s.size, 6)
  s.clear()
  assert.equal(s.size, 0)
  assert.equal(s.anchor, null)
})
