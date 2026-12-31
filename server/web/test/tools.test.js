import assert from 'node:assert/strict'
import test from 'node:test'
import { isPicked, keyOf, toCut } from '../src/alike.js'
import { colours, drawCover, plain, styles, titleLines } from '../src/cover.js'
import { clean, ready, same, samples, steps } from '../src/recipe.js'
import { better, chosen, outcome } from '../src/versus.js'

test('recipes', () => {
  assert.deepEqual(clean({ name: 'x', first: 0, crop: 8, yellow: false, other: 3 }), { crop: 8 })
  assert.ok(same({ name: 'a', crop: 8 }, { crop: 8, first: 0 }) && !same({ crop: 8 }, { crop: 9 }))
  for (const r of ready) for (const [k, v] of Object.entries(clean(r))) {
    const [, , least, most] = steps.find(([s]) => s === k)
    assert.ok(least === undefined || (v >= least && v <= most), `${r.key} ${k}`)
  }
})
test('sample pages', () => {
  const files = (...pages) => pages.map((n, i) => ({ path: 'f' + i, pages: n }))
  const text = (l) => l.map(([f, p]) => `${f.path}:${p}`)
  assert.equal(new Set(text(samples(files(20, 20, 20, 20, 20, 20, 20)))).size, 6)
  assert.equal(new Set(samples(files(20, 20, 20, 20, 20, 20)).map(([f]) => f.path)).size, 6)
  const one = samples(files(200))
  assert.equal(new Set(text(one)).size, 6)
  assert.ok(one.every(([f, p]) => p > 0 && p < f.pages))
  assert.deepEqual(text(samples(files(2, 20))).filter((x, i, l) => l.indexOf(x) !== i), []) // short files: fewer, never twice
  assert.ok(samples(files(2)).length === 1)
  assert.deepEqual(samples(files(1, 0)), [])
  assert.deepEqual(samples([]), [])
})
test('the better of two', () => {
  const v = (pages, width, size = 1) => ({ pages, width, size, etag: `e${pages}-${width}` })
  assert.equal(better({ a: v(20, 800), b: v(21, 400) }), 'B')
  assert.equal(better({ a: v(20, 800), b: v(20, 1600) }), 'B')
  assert.equal(better({ a: v(20, 800), b: v(20, 800, 9) }), 'A')
  assert.equal(better({ a: v(20, 800), b: v(19, 1600) }), 'A')
  assert.equal(better({ a: v(20, 800) }), 'A')
  assert.equal(better({ b: v(1, 1) }), 'B')
  assert.equal(better({ a: v(0, 0), b: v(0, 0) }), 'A')

  const pairs = [{ key: '1', a: v(20, 800, 10), b: v(18, 900, 20) }, { key: '2', a: v(20, 800, 10), b: v(21, 900, 20) }, { key: '3', b: v(5, 5, 7) }, { key: '4', a: v(3, 3, 3) }]
  assert.deepEqual(outcome(pairs, {}), { a: 3, b: 0, size: 23, lost: 1, picks: {} })
  const all = outcome(pairs, { 1: 'B', 2: 'B', 3: 'B', 4: 'B' })
  assert.deepEqual([all.a, all.b, all.size, all.lost], [1, 3, 50, 2])
  assert.deepEqual(all.picks, { 1: { etag: 'e18-900', old: 'e20-800' }, 2: { etag: 'e21-900', old: 'e20-800' }, 3: { etag: 'e5-5', old: '' } })
  assert.equal(chosen(pairs[3], { 4: 'B' }), 'A') // there is none
})
test('pages like the samples', () => {
  const found = { files: [{ path: 'a', etag: '1', pages: 9 }, { path: 'b', etag: '2', pages: 1 }] }
  const pages = [{ file: 0, n: 8 }, { file: 0, n: 0 }, { file: 0, n: 4, blank: true }, { file: 1, n: 0 }]
  assert.deepEqual(pages.map((p) => isPicked(found, p, {})), [true, true, false, true])
  assert.deepEqual(toCut(found, pages, {}), { files: [{ path: 'a', etag: '1', pages: '1, 9' }, { path: 'b', etag: '2', pages: '1' }], pages: 3, whole: 1 })
  const picked = { [keyOf(found, pages[2])]: true, [keyOf(found, pages[3])]: false }
  assert.deepEqual(toCut(found, pages, picked), { files: [{ path: 'a', etag: '1', pages: '1, 5, 9' }], pages: 3, whole: 0 })
})
test('titles on a cover', () => {
  assert.deepEqual(titleLines('Slam Dunk'), ['SLAM DUNK'])
  assert.deepEqual(titleLines('My Neighbor Seki'), ['MY NEIGHBOR', 'SEKI'])
  assert.deepEqual(titleLines('Bakuman'), ['BAKUMAN'])
  const long = titleLines("I'm Now the Princess of Spring in Another World and So On")
  assert.equal(long.length, 3)
  assert.equal(long.join(' '), "I'M NOW THE PRINCESS OF SPRING IN ANOTHER WORLD AND SO ON")
})
test('covers stay on the page', () => {
  for (const style of styles) for (const number of [1, 107]) {
    let size = 0
    const drawn = []
    const c = {
      set font(f) { size = parseFloat(f) }, measureText: (s) => ({ width: s.length * size * 0.7 }),
      save() {}, restore() {}, fillRect() {}, strokeText() {}, drawImage: (...a) => drawn.push(a),
      textAlign: 'left',
      fillText(s, x, y) {
        const w = s.length * size * 0.7
        const from = this.textAlign === 'right' ? x - w : this.textAlign === 'center' ? x - w / 2 : x
        assert.ok(from >= -0.01 && from + w <= 1000.01 && y > 0 && y <= 1500, `${style} ${number}: ${s} from ${from} to ${from + w}`)
      },
    }
    drawCover(c, 'page', { ...plain, title: 'The Extraordinarily Unpronounceable Adventures', number, style }, 1000, 1500)
    assert.deepEqual(drawn, [['page', 0, 0, 1000, 1500]])
  }
  assert.ok(colours[plain.colour] && styles.includes(plain.style))
})
