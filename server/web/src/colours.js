// The colour pipeline of the desktop app as one matrix: three rows of red,
// green, blue and a constant, on values from 0 to 255. The preview (an SVG
// filter) and the server use the same numbers. Order: levels, invert, grey,
// sepia, channels, saturation, contrast, brightness; gamma comes after.
export const neutral = () => ({ auto: null, invert: false, gray: false, sepia: false, red: 0, green: 0, blue: 0, saturation: 100, contrast: 0, brightness: 0, gamma: 100 })

const luma = [0.299, 0.587, 0.114]

function times(a, b) { // a after b
  const out = []
  for (let r = 0; r < 3; r++) {
    for (let c = 0; c < 4; c++) {
      out.push(a[r * 4] * b[c] + a[r * 4 + 1] * b[4 + c] + a[r * 4 + 2] * b[8 + c] + (c === 3 ? a[r * 4 + 3] : 0))
    }
  }
  return out
}
const scale = (r, g = r, b = r, add = 0) => [r, 0, 0, add, 0, g, 0, add, 0, 0, b, add]
const saturate = (s) => [0, 1, 2].flatMap((r) => [...luma.map((l, c) => l * (1 - s) + (r === c ? s : 0)), 0])

export function matrix(o) {
  let m = scale(1)
  if (o.auto) { const k = 255 / Math.max(1, o.auto.high - o.auto.low); m = times(scale(k, k, k, -o.auto.low * k), m) }
  if (o.invert) m = times(scale(-1, -1, -1, 255), m)
  if (o.gray) m = times(saturate(0), m)
  if (o.sepia) m = times([0.393, 0.769, 0.189, 0, 0.349, 0.686, 0.168, 0, 0.272, 0.534, 0.131, 0], m)
  m = times(scale(1 + o.red / 100, 1 + o.green / 100, 1 + o.blue / 100), m)
  m = times(saturate(o.saturation / 100), m)
  const c = 1 + o.contrast / 100
  return times(scale(c, c, c, 128 - 128 * c + o.brightness), m)
}

export const isNeutral = (o) => JSON.stringify(o) === JSON.stringify(neutral())

// The same matrix for feColorMatrix, which counts from 0 to 1.
export const svgMatrix = (m) => [0, 1, 2].map((r) => `${m[r * 4]} ${m[r * 4 + 1]} ${m[r * 4 + 2]} 0 ${m[r * 4 + 3] / 255}`).join(' ') + ' 0 0 0 1 0'

// lightness of the pixels of an image, scaled down to be quick
function sample(img, width) {
  const w = Math.min(width, img.naturalWidth), h = Math.max(1, Math.round((img.naturalHeight * w) / img.naturalWidth))
  const canvas = Object.assign(document.createElement('canvas'), { width: w, height: h })
  const g = canvas.getContext('2d', { willReadFrequently: true })
  g.fillStyle = '#fff'
  g.fillRect(0, 0, w, h)
  g.drawImage(img, 0, 0, w, h)
  const d = g.getImageData(0, 0, w, h).data
  const out = new Uint8Array(w * h)
  for (let i = 0; i < out.length; i++) out[i] = d[i * 4] * 0.299 + d[i * 4 + 1] * 0.587 + d[i * 4 + 2] * 0.114
  return { w, h, l: out }
}

// levels finds the darkest and lightest tones worth keeping.
export function levels(img) {
  const { l } = sample(img, 400)
  const count = new Array(256).fill(0)
  for (const v of l) count[v]++
  const at = (part) => { let n = 0; return count.findIndex((c) => (n += c) >= l.length * part) }
  const low = at(0.005), high = at(0.995)
  return high - low > 20 ? { low, high } : null
}

// gutters finds the empty bands between panels, as positions from 0 to 1.
export function gutters(img, vertical) {
  const { w, h, l } = sample(img, 600)
  const lines = vertical ? w : h, across = vertical ? h : w
  const empty = Array.from({ length: lines }, (_, i) => {
    let min = 255, max = 0
    for (let k = 0; k < across; k++) {
      const v = l[vertical ? k * w + i : i * w + k]
      if (v < min) min = v
      if (v > max) max = v
    }
    return max - min < 28 && (min > 215 || max < 40)
  })
  const bands = []
  for (let i = 0; i < lines; i++) {
    if (!empty[i]) continue
    const from = i
    while (i < lines && empty[i]) i++
    const at = (from + i) / 2 / lines
    if (at > 0.08 && at < 0.92 && i - from >= Math.max(2, lines * 0.004)) bands.push({ at, size: i - from }) // not the margins nor the page number
  }
  return bands.sort((a, b) => b.size - a.size).slice(0, 6).map((b) => b.at).sort((a, b) => a - b)
}
