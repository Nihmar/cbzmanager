import assert from 'node:assert/strict'
import test from 'node:test'
import { gutters, isNeutral, levels, matrix, neutral, svgMatrix } from '../src/colours.js'

const apply = (options, rgb) => {
  const m = matrix({ ...neutral(), ...options })
  return [0, 1, 2].map((r) => Math.round(m[r * 4] * rgb[0] + m[r * 4 + 1] * rgb[1] + m[r * 4 + 2] * rgb[2] + m[r * 4 + 3]))
}

test('nothing chosen changes nothing', () => {
  assert.deepEqual(apply({}, [10, 120, 250]), [10, 120, 250])
  assert.ok(isNeutral(neutral()))
  assert.ok(!isNeutral({ ...neutral(), gamma: 110 }))
})
test('each adjustment', () => {
  assert.deepEqual(apply({ invert: true }, [0, 100, 255]), [255, 155, 0])
  assert.deepEqual(apply({ gray: true }, [255, 0, 0]), [76, 76, 76])
  assert.deepEqual(apply({ saturation: 0 }, [255, 0, 0]), [76, 76, 76])
  assert.deepEqual(apply({ sepia: true }, [100, 100, 100]), [135, 120, 94])
  assert.deepEqual(apply({ red: 50, blue: -50 }, [100, 100, 100]), [150, 100, 50])
  assert.deepEqual(apply({ contrast: 100 }, [128, 100, 200]), [128, 72, 272])
  assert.deepEqual(apply({ brightness: -20 }, [128, 100, 200]), [108, 80, 180])
  assert.deepEqual(apply({ auto: { low: 50, high: 200 } }, [50, 125, 200]), [0, 128, 255])
})
test('the order: levels, invert, grey', () => {
  assert.deepEqual(apply({ auto: { low: 55, high: 255 }, invert: true }, [55, 255, 155]), [255, 0, 128])
  assert.deepEqual(apply({ invert: true, brightness: 10 }, [0, 0, 0]), [265, 265, 265]) // cut to 255 at the end
})
test('the SVG filter counts from 0 to 1', () => {
  assert.equal(svgMatrix(matrix(neutral())), '1 0 0 0 0 0 1 0 0 0 0 0 1 0 0 0 0 0 1 0')
  assert.match(svgMatrix(matrix({ ...neutral(), brightness: 51 })), /^1 0 0 0 0\.2 /)
})

// A canvas that shows what light(x, y) says, without a browser.
function picture(w, h, light) {
  globalThis.document = { createElement: () => ({ getContext: () => ({
    fillRect() {}, drawImage() {},
    getImageData: (_x, _y, cw, ch) => ({ data: Uint8Array.from({ length: cw * ch * 4 }, (_, i) => light((i >> 2) % cw, Math.floor((i >> 2) / cw))) }),
  }) }) }
  return { naturalWidth: w, naturalHeight: h }
}
test('levels', () => {
  assert.deepEqual(levels(picture(200, 200, (x) => (x < 100 ? 40 : 220))), { low: 40, high: 220 })
  assert.equal(levels(picture(200, 200, () => 128)), null) // an even page has nothing to stretch
})
test('gutters', () => {
  // Panels are noisy, the space between them is white; so are the margins.
  const page = (x, y) => (y < 10 || y > 290 || (y >= 140 && y < 160) ? 255 : ((x * 7 + y * 13) % 200) + 20)
  assert.deepEqual(gutters(picture(200, 300, page), false), [0.5])
  assert.deepEqual(gutters(picture(200, 300, page), true), [])
  assert.deepEqual(gutters(picture(300, 200, (x, y) => page(y, x)), true), [0.5])
  assert.deepEqual(gutters(picture(200, 300, (x, y) => 255 - page(x, y)), false), [0.5]) // black borders too
})
