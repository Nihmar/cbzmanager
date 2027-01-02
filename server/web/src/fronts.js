// Which of the covers a source found is the one of a series.

const plain = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replace(/[^\p{L}\p{N}]/gu, '')

// wordsOf is what to search for the folder of a series: "Tex [ITA] (1948)" is Tex.
export const wordsOf = (name) => name.replace(/\[.*?\]|\(.*?\)/g, ' ').replace(/\s+/g, ' ').trim() || name

// The sources add the year and the author, or the volume and the language.
const titleOf = (title) => title.replace(/ \(\d{4}\)( - .*)?$/, '').replace(/( Vol\. \S+)?( \[[\w-]+\])?$/, '')

// propose picks the place of the best one, and says whether it has the very same
// title. Of many volumes the first is wanted.
export function propose(found, name) {
  const want = plain(wordsOf(name))
  const same = (f) => want !== '' && plain(titleOf(f.title)) === want
  const first = (f) => !/ Vol\. /.test(f.title) || / Vol\. 0*1( |$)/.test(f.title)
  let at = found.findIndex((f) => same(f) && first(f))
  if (at < 0) at = found.findIndex(same)
  return { at: Math.max(at, 0), sure: at >= 0 }
}
