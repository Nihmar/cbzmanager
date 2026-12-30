// spreads says which pages are seen together, as in an open book: the first
// page is the cover and stays alone, and so does a page that is itself double.
// sizes are [width, height] of the pages; unknown ones count as single.
export function spreads(sizes) {
  const wide = ([w, h]) => w > h
  const out = []
  for (let i = 0; i < sizes.length; i++) {
    if (i && !wide(sizes[i]) && i + 1 < sizes.length && !wide(sizes[i + 1])) out.push([i, ++i])
    else out.push([i])
  }
  return out
}
