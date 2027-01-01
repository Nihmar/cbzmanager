import assert from 'node:assert/strict'
import test from 'node:test'
import { onBack } from '../src/back.js'

test('the back gesture of the app', () => {
  const done = []
  let dialogs = []
  globalThis.document = { querySelectorAll: () => dialogs }
  assert.equal(goBack(), false) // nothing open: the app leaves the page
  const ends = [onBack(() => { done.push('editor'); ends[0]() }), onBack(() => { done.push('picture'); ends[1]() })]
  dialogs = [{ close: () => { done.push('dialog'); dialogs = [] } }]
  assert.deepEqual([goBack(), goBack(), goBack(), goBack()], [true, true, true, false])
  assert.deepEqual(done, ['dialog', 'picture', 'editor']) // from the top down
  ends[0]() // ending it twice is harmless
  delete globalThis.document
})
