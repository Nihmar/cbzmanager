// A cover drawn over a page of the volume. Everything is measured in hundredths
// of the width, so a small preview and the real one are the same.
export const colours = { red: ['#c8102e', '#ffc24a'], blue: ['#0b5cad', '#8fd0ff'], orange: ['#a84300', '#ffd08a'], green: ['#1b6e3c', '#c9e87a'], violet: ['#6b2c91', '#f3b3e6'] }
export const styles = ['big', 'band', 'corner']
export const plain = { style: 'big', colour: 'red', tint: true }

// titleLines divides a title into lines of about the same length.
export function titleLines(title, long = 14, most = 3) {
  const words = title.trim().toUpperCase().split(/\s+/)
  const total = words.join(' ').length
  const want = Math.max(1, Math.min(most, words.length, Math.ceil(total / long)))
  const lines = []
  for (const w of words) {
    const last = lines.at(-1)
    if (last === undefined || (lines.length < want && last.length + w.length / 2 >= total / want)) lines.push(w)
    else lines[lines.length - 1] = `${last} ${w}`
  }
  return lines
}

export function drawCover(c, page, { title, number, style, colour, tint }, w, h) {
  const u = w / 100
  const [ink, paper] = colours[colour] ?? colours.red
  const font = (size) => { c.font = `${size * u}px "Dela Gothic One", sans-serif` }
  // The size at which the longest line is no wider than room.
  const fitted = (lines, size, room) => {
    font(size)
    return Math.min(size, (size * room * u) / Math.max(1, ...lines.map((l) => c.measureText(l).width)))
  }
  c.save()
  c.fillStyle = tint ? paper : '#fff'
  c.fillRect(0, 0, w, h)
  c.globalCompositeOperation = 'multiply'
  c.drawImage(page, 0, 0, w, h)
  c.globalCompositeOperation = 'source-over'
  c.lineJoin = 'round'
  c.textBaseline = 'alphabetic'
  const lines = titleLines(title)
  const n = String(number)
  if (style === 'band') {
    const size = fitted(lines, 9.5, 56)
    const tall = Math.max(28, lines.length * size * 1.1 + 12)
    c.fillStyle = ink
    c.fillRect(0, h - tall * u, w, tall * u)
    c.fillStyle = '#fff'
    font(size)
    lines.forEach((l, i) => c.fillText(l, 6 * u, h - (7 + (lines.length - 1 - i) * size * 1.1) * u))
    font(fitted([n], 21, 28))
    c.textAlign = 'right'
    c.fillText(n, 94 * u, h - 7 * u)
  } else if (style === 'corner') {
    font(17)
    c.fillStyle = ink
    c.fillRect(0, 0, c.measureText(n).width + 12 * u, 25 * u)
    c.fillStyle = '#fff'
    c.fillText(n, 6 * u, 18.5 * u)
    const size = fitted(lines, 13.5, 88)
    font(size)
    c.textAlign = 'center'
    c.strokeStyle = '#fff'
    c.lineWidth = 3 * u
    c.fillStyle = ink
    lines.forEach((l, i) => {
      const y = h - (8 + (lines.length - 1 - i) * size * 1.1) * u
      c.strokeText(l, w / 2, y)
      c.fillText(l, w / 2, y)
    })
  } else {
    const size = fitted(lines, 9, 80)
    font(size)
    c.fillStyle = ink
    const wide = Math.max(...lines.map((l) => c.measureText(l).width))
    c.fillRect(6 * u, 5 * u, wide + 8 * u, (lines.length * size * 1.15 + 6) * u)
    c.fillStyle = '#fff'
    lines.forEach((l, i) => c.fillText(l, 10 * u, (7 + (i + 1) * size * 1.1) * u))
    font(fitted([n], 54, 86))
    c.textAlign = 'right'
    c.strokeStyle = ink
    c.lineWidth = 5 * u
    c.strokeText(n, 94 * u, h - 6 * u)
    c.fillText(n, 94 * u, h - 6 * u)
  }
  c.restore()
}
