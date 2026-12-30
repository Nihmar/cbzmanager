import assert from 'node:assert/strict'
import test from 'node:test'

globalThis.$state = (x) => x
globalThis.localStorage = { lang: 'en' }
globalThis.location = { hash: '' }
globalThis.addEventListener = () => {}
const { shortName } = await import('../src/app.svelte.js')

test('the name of a series is left out of the names of its files', () => {
  assert.equal(shortName('Akira - 0010_0005.cbz', 'Akira'), '0010_0005')
  assert.equal(shortName('Akira V001.CBR', 'Akira'), 'V001')
  assert.equal(shortName('Akira 2 - 0001.cbz', 'Akira'), 'Akira 2 - 0001')
})
