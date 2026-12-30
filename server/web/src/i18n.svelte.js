const en = {
  library: 'Library', password: 'Password', enter: 'Enter', logout: 'Log out',
  wrongPassword: 'Wrong password.', offline: 'The server does not answer.',
  search: 'Search series', rescan: 'Rescan', scanning: 'Scanning…',
  series: 'series', archives: 'archives',
  all: 'All', merge: 'To merge', cbr: 'With CBR', volumesOnly: 'Volumes only',
  sort: 'Sort by', byName: 'Name', byDate: 'Most recent', bySize: 'Largest', byChapters: 'Most loose chapters',
  coverSize: 'Cover size', language: 'Language',
  volume: 'volume', volumes: 'volumes', chapter: 'chapter', chapters: 'chapters', other: 'other', others: 'others',
  toMerge: 'to merge', nothing: 'No series match.', empty: 'No series yet.',
  scanFailed: 'Last scan failed', unreadable: 'Could not be read, previous data kept',
}
const it = {
  library: 'Libreria', password: 'Password', enter: 'Entra', logout: 'Esci',
  wrongPassword: 'Password errata.', offline: 'Il server non risponde.',
  search: 'Cerca serie', rescan: 'Riscansiona', scanning: 'Scansione…',
  series: 'serie', archives: 'archivi',
  all: 'Tutte', merge: 'Da unire', cbr: 'Con CBR', volumesOnly: 'Solo volumi',
  sort: 'Ordina per', byName: 'Nome', byDate: 'Più recenti', bySize: 'Più pesanti', byChapters: 'Più capitoli sciolti',
  coverSize: 'Dimensione copertine', language: 'Lingua',
  volume: 'volume', volumes: 'volumi', chapter: 'capitolo', chapters: 'capitoli', other: 'altro', others: 'altri',
  toMerge: 'da unire', nothing: 'Nessuna serie corrisponde.', empty: 'Ancora nessuna serie.',
  scanFailed: 'Ultima scansione non riuscita', unreadable: 'Non leggibili, dati precedenti conservati',
}
const words = { en, it }

export const i18n = $state({
  lang: localStorage.lang ?? (navigator.language.startsWith('it') ? 'it' : 'en'),
})

export const t = (key) => words[i18n.lang][key]
export const num = (n, digits = 0) => n.toLocaleString(i18n.lang, { maximumFractionDigits: digits, useGrouping: 'always' })
export const count = (n, one, many) => `${num(n)} ${t(n === 1 ? one : many)}`
export function size(bytes) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (bytes >= 1000 && i < units.length - 1) { bytes /= 1024; i++ }
  return `${num(bytes, bytes < 10 && i > 2 ? 1 : 0)} ${units[i]}`
}
