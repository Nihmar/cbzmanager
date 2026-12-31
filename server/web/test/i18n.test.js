import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import test from 'node:test'

globalThis.$state = (x) => x
globalThis.localStorage = { lang: 'en' }
const { count, duration, errorText, i18n, num, problemHelp, problemsText, problemText, size, t, words } = await import('../src/i18n.svelte.js')

test('every string has both languages', () => {
  for (const [key, w] of Object.entries(words)) assert.ok(w.length === 2 && w[0] && w[1], key)
})
test('every string used exists', () => {
  const src = new URL('../src/', import.meta.url)
  for (const f of readdirSync(src).filter((f) => f.endsWith('.svelte'))) {
    for (const [, key] of readFileSync(new URL(f, src), 'utf8').matchAll(/\bt\('(\w+)'\)/g)) assert.ok(words[key], `${f}: ${key}`)
    for (const [, key] of readFileSync(new URL(f, src), 'utf8').matchAll(/\blabel: '(\w+)'/g)) assert.ok(words[key], `${f}: ${key}`)
  }
})
test('languages', () => {
  assert.equal(t('cancel'), 'Cancel')
  i18n.lang = 'it'
  assert.equal(t('cancel'), 'Annulla')
  assert.equal(num(1234567.8), '1.234.568')
  i18n.lang = 'en'
  assert.equal(t('no such key'), 'no such key')
})
test('errors', () => {
  assert.equal(errorText('noimages'), 'No images inside')
  assert.equal(errorText('S - 0004.cbz: noimages'), 'S - 0004.cbz: No images inside')
  assert.equal(errorText('S - 0004.cbz: disk on fire'), 'S - 0004.cbz: disk on fire')
  assert.equal(errorText('strange'), 'strange')
  assert.equal(problemText({ page: 3, name: 'a.jpg', error: 'notimage' }), 'page 3 (a.jpg): Not an image')
  assert.equal(problemText({ name: 'notes.txt', error: 'checksum' }), 'notes.txt: Wrong checksum')
  assert.equal(problemText({ error: 'truncated' }), 'Not a complete ZIP or RAR file')
})
test('many problems in a few words', () => {
  const list = (n) => Array.from({ length: n }, (_, i) => ({ page: i + 1, name: 'x.jpg', error: 'notimage' }))
  assert.equal(problemsText(list(1)), 'page 1 (x.jpg): Not an image')
  assert.ok(!problemsText(list(3)).includes('(+'))
  assert.ok(problemsText(list(40)).endsWith('page 3 (x.jpg): Not an image (+37)'))
})
test('what a problem means', () => {
  const page = (error, name = '028.jpeg') => ({ page: 28, name, error })
  assert.equal(problemText(page('truncated')), 'page 28 (028.jpeg): Incomplete image')
  const cut = [t('why_cutpage'), t('why_notconverted')]
  for (const e of ['truncated', 'invalid JPEG format: short Huffman data', 'png: invalid format: not enough pixel data', 'flate: corrupt input before offset 49109']) assert.deepEqual(problemHelp([page(e)]), cut, e)
  assert.deepEqual(problemHelp([page('notimage'), page('truncated'), page('notimage')]), [t('why_notimage'), ...cut])
  assert.deepEqual(problemHelp([page('truncated', '028.webp')]), [t('why_cutpage')])
  assert.deepEqual(problemHelp([page('webpage'), page('webpage')]), [t('why_webpage')])
  assert.deepEqual(problemHelp([{ page: 0, name: '', error: 'truncated' }]), [t('why_truncated')])
  assert.deepEqual(problemHelp([page('impossible size: 0x0'), { page: 0, name: '', error: 'disk on fire' }]), [])
})
test('numbers', () => {
  assert.equal(count(1, 'page', 'pages'), '1 page')
  assert.equal(count(1200, 'page', 'pages'), '1,200 pages')
  assert.deepEqual([0, 999, 1000, 1536 * 1024, 20 * 1024 * 1024, 5e15].map(size), ['0 B', '999 B', '1 KB', '1.5 MB', '20 MB', '4,547 TB'])
  assert.deepEqual([-1, 59.4, 60, 3600, 7325].map(duration), ['0 s', '59 s', '1 min 0 s', '1 h 0 min', '2 h 2 min'])
})
