import assert from 'node:assert/strict'
import test from 'node:test'
import { propose, wordsOf } from '../src/fronts.js'

const of = (...titles) => titles.map((title) => ({ title }))
test('words to search', () => {
  assert.equal(wordsOf('Tex [ITA] (1948)'), 'Tex')
  assert.equal(wordsOf('(Oshi no Ko)'), '(Oshi no Ko)')
})
test('the cover of a series', () => {
  assert.deepEqual(propose(of('Berserk of Gluttony (2017)', 'Berserk (1989)'), 'Berserk'), { at: 1, sure: true })
  assert.deepEqual(propose(of('Re:ZERO (2014)'), 'Re-Zero'), { at: 0, sure: true })
  assert.deepEqual(propose(of('Pokémon Adventures (1997) - Kusaka'), 'Pokemon Adventures'), { at: 0, sure: true })
  assert.deepEqual(propose(of('One Piece Vol. 2 [ja]', 'One Piece Vol. 1 [ja]'), 'One Piece'), { at: 1, sure: true })
  assert.deepEqual(propose(of('One Piece Vol. 12 [pt-br]'), 'One Piece'), { at: 0, sure: true })
  assert.deepEqual(propose(of('Something else'), 'One Piece'), { at: 0, sure: false })
  assert.deepEqual(propose(of('?'), '!!'), { at: 0, sure: false })
  assert.deepEqual(propose([], 'One Piece'), { at: 0, sure: false })
})
