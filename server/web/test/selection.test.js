import assert from 'node:assert/strict'
import test from 'node:test'

globalThis.$state = Object.assign((x) => x, { raw: (x) => x })
const { Selection } = await import('../src/selection.svelte.js')

const order = [...'abcdef']
const ctrl = { ctrlKey: true }, shift = { shiftKey: true }
function after(...clicks) {
  const s = new Selection()
  for (const [id, e] of clicks) s.click(id, order, e ?? {})
  return s
}
const ids = (s) => [...s.ids].sort().join('')

test('clicks', () => {
  assert.equal(ids(after(['b'], ['d'])), 'bd')
  assert.equal(ids(after(['b'], ['d'], ['b'])), 'd')
  assert.equal(ids(after(['b'], ['b'])), '') // a double click leaves it as it was
  assert.equal(ids(after(['b'], ['d', ctrl], ['b', { metaKey: true }])), 'd')
  assert.equal(ids(after(['b'], ['d', shift])), 'bcd')
  assert.equal(ids(after(['d'], ['b', shift])), 'bcd')
  assert.equal(ids(after(['a'], ['c'], ['e', shift])), 'acde')
  assert.equal(ids(after(['c', shift])), 'c') // nothing to start from
})
test('the rest', () => {
  const s = after(['b'], ['d', shift])
  assert.ok(s.has('c') && s.size === 3)
  s.keep(['a', 'c', 'd'])
  assert.equal(ids(s), 'cd')
  s.click('a', ['a', 'c', 'd'], shift) // where it started is gone
  assert.equal(ids(s), 'acd')
  s.set(['b'])
  s.click('d', order, shift)
  assert.equal(ids(s), 'bcd')
  s.set(order)
  assert.equal(s.size, 6)
  s.clear()
  assert.equal(s.size, 0)
  assert.equal(s.anchor, null)
})
test('on a phone the back gesture ends the selection', () => {
  const s = new Selection()
  s.start('b')
  assert.ok(s.picking && s.has('b'))
  s.stop()
  assert.ok(!s.picking && !s.size)
  const made = []
  globalThis.CloseWatcher = class { constructor() { made.push(this) } destroy() { this.gone = true } }
  s.start()
  s.start('c')
  assert.equal(made.length, 1)
  made[0].onclose()
  assert.ok(!s.picking && !s.size && made[0].gone)
  s.start('a')
  assert.equal(made.length, 2)
  delete globalThis.CloseWatcher
})
