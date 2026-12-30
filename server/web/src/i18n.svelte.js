// Every visible string: key: [English, Italian].
const words = {
  library: ['Library', 'Libreria'], folders: ['Folders', 'Cartelle'], settings: ['Settings', 'Impostazioni'],
  password: ['Password', 'Password'], enter: ['Enter', 'Entra'], logout: ['Log out', 'Esci'],
  offline: ['The server does not answer.', 'Il server non risponde.'], loading: ['Loading…', 'Caricamento…'],
  cancel: ['Cancel', 'Annulla'], save: ['Save', 'Salva'], saved: ['Saved', 'Salvato'], close: ['Close', 'Chiudi'], open: ['Open', 'Apri'],
  search: ['Search series', 'Cerca serie'], rescan: ['Rescan', 'Riscansiona'], scanning: ['Scanning…', 'Scansione…'], refresh: ['Refresh', 'Aggiorna'],
  series: ['series', 'serie'], archives: ['archives', 'archivi'], archive: ['archive', 'archivio'],
  all: ['All', 'Tutte'], merge: ['To merge', 'Da unire'], cbr: ['With CBR', 'Con CBR'], bad: ['With problems', 'Con problemi'], volumesOnly: ['Volumes only', 'Solo volumi'],
  sort: ['Sort by', 'Ordina per'], byName: ['Name', 'Nome'], byDate: ['Most recent', 'Più recenti'], bySize: ['Largest', 'Più pesanti'], byChapters: ['Most loose chapters', 'Più capitoli sciolti'],
  coverSize: ['Cover size', 'Dimensione copertine'], language: ['Language', 'Lingua'], theme: ['Appearance', 'Aspetto'],
  dark: ['Dark', 'Scuro'], light: ['Light', 'Chiaro'], system: ['Same as system', 'Come il sistema'],
  volume: ['volume', 'volume'], volumes: ['volumes', 'volumi'], chapter: ['chapter', 'capitolo'], chapters: ['chapters', 'capitoli'], other: ['other', 'altro'], others: ['others', 'altri'],
  page: ['page', 'pagina'], pages: ['pages', 'pagine'], pagesShort: ['pp.', 'pag.'],
  toMerge: ['to merge', 'da unire'], damaged: ['damaged', 'corrotto'], nothing: ['No series match.', 'Nessuna serie corrisponde.'],
  noLibrary: ['No library yet', 'Ancora nessuna libreria'],
  noLibraryHint: ['Choose the folder that holds one subfolder per series.', 'Scegli la cartella che contiene una sottocartella per ogni serie.'],
  scanFailed: ['Last scan failed', 'Ultima scansione non riuscita'], unreadable: ['Could not be read, previous data kept', 'Non leggibili, dati precedenti conservati'],
  volumeGroup: ['Volumes', 'Volumi'], chapterGroup: ['Chapters', 'Capitoli'], otherGroup: ['Other files', 'Altri file'], subfolders: ['Subfolders', 'Sottocartelle'],
  selected: ['selected', 'selezionati'], clearSelection: ['Clear selection', 'Deseleziona'], selectAll: ['Select all', 'Seleziona tutto'], select: ['Select', 'Seleziona'],
  selectHint: ['Double click opens, Shift and Ctrl extend the selection', 'Doppio clic apre, Shift e Ctrl estendono la selezione'],
  emptyFolder: ['No CBZ or CBR files here.', 'Qui non ci sono file CBZ o CBR.'], readonlyCbr: ['read only', 'sola lettura'],
  read: ['Read', 'Leggi'], download: ['Download', 'Scarica'], copyPath: ['Copy path', 'Copia percorso'], copied: ['Path copied', 'Percorso copiato'], more: ['More', 'Altro'],
  recent: ['Opened lately', 'Aperte di recente'], browseServer: ['Browse the server', 'Sfoglia il server'], path: ['Path', 'Percorso'], up: ['Parent folder', 'Livello superiore'],
  openFolder: ['Open folder', 'Apri cartella'], addLibrary: ['Add as library', 'Aggiungi libreria'], libraryTag: ['library', 'libreria'], uploadsTag: ['uploads', 'caricati'],
  foldersHint: ['Open a folder without adding it to the library, or upload files from the browser', 'Apri una cartella senza aggiungerla alla libreria, oppure carica dei file dal browser'],
  onlyAllowed: ['Only inside the folders allowed on the server', 'Solo dentro le cartelle autorizzate dal server'],
  upload: ['Upload files', 'Carica file'], dropHere: ['Drop CBZ or CBR files here', 'Trascina qui CBZ o CBR dal tuo computer'],
  dropHint: ['They go to a work folder; download them when you are done', 'Finiscono in una cartella di lavoro e li riscarichi quando hai finito'],
  uploading: ['Uploading', 'Carico'], workFolder: ['Uploaded files', 'File caricati'],
  fitWidth: ['Width', 'Larghezza'], fitHeight: ['Height', 'Altezza'], zoomIn: ['Zoom in', 'Ingrandisci'], zoomOut: ['Zoom out', 'Riduci'],
  previous: ['Previous', 'Precedente'], next: ['Next', 'Successiva'], nextFile: ['Next file', 'File dopo'], previousFile: ['Previous file', 'File prima'],
  of: ['of', 'di'], pageDamaged: ['This page cannot be shown', 'Questa pagina non si può mostrare'],
  settingsHint: ['Address and port are chosen when the server starts', 'Indirizzo e porta si scelgono all’avvio del server'],
  libraries: ['Libraries', 'Librerie'], removeLibrary: ['Stop showing this library; no file is touched', 'Togli dalla libreria; nessun file viene toccato'],
  rescanEvery: ['Look for new files every', 'Cerca file nuovi ogni'], manual: ['Only by hand', 'Solo a mano'],
  performance: ['Performance', 'Prestazioni'], cores: ['Cores', 'Core'], memory: ['Memory', 'Memoria'],
  memoryHint: ['Archives are built in memory; larger ones wait for their turn.', 'Gli archivi si costruiscono in memoria; quelli grandi aspettano il loro turno.'],
  defaults: ['Defaults', 'Valori predefiniti'], webpQuality: ['WebP quality', 'Qualità WebP'], perVolume: ['Chapters per volume', 'Capitoli per volume'],
  thisBrowser: ['This browser', 'Questo browser'], access: ['Access', 'Accesso'], currentPassword: ['Current password', 'Password attuale'], newPassword: ['New password', 'Nuova password'],
  changePassword: ['Change password', 'Cambia password'], changePasswordHint: ['The other browsers will have to log in again.', 'Gli altri browser dovranno rientrare.'],

  // Errors, by the code the server sends.
  err_password: ['Wrong password.', 'Password errata.'], err_shortpassword: ['Use at least 8 characters.', 'Usa almeno 8 caratteri.'],
  err_forbidden: ['Outside the folders allowed on the server.', 'Fuori dalle cartelle autorizzate dal server.'],
  err_notfound: ['Not found: it may have been moved.', 'Non trovato: forse è stato spostato.'],
  err_exists: ['A file with this name already exists.', 'Esiste già un file con questo nome.'],
  err_badname: ['This file name cannot be used.', 'Questo nome non si può usare.'],
  err_toolarge: ['Larger than the memory limit in the settings.', 'Più grande del limite di memoria nelle impostazioni.'],
  err_permission: ['The server may not access this file.', 'Il server non ha il permesso su questo file.'],
  err_truncated: ['Not a complete ZIP or RAR file', 'File ZIP o RAR incompleto'], err_checksum: ['Wrong checksum', 'Checksum errato'],
  err_webpage: ['It is a web page, not an image: a failed download', 'È una pagina web, non un’immagine: download fallito'],
  err_notimage: ['Not an image', 'Non è un’immagine'], err_noimages: ['No images inside', 'Nessuna immagine dentro'],
}

export const i18n = $state({ lang: localStorage.lang ?? (navigator.language.startsWith('it') ? 'it' : 'en') })

export const t = (key) => words[key]?.[i18n.lang === 'it' ? 1 : 0] ?? key
// Server errors arrive as codes; anything unexpected is shown as it is.
export const errorText = (code) => (words['err_' + code] ? t('err_' + code) : code)
export const num = (n, digits = 0) => n.toLocaleString(i18n.lang, { maximumFractionDigits: digits, useGrouping: 'always' })
export const count = (n, one, many) => `${num(n)} ${t(n === 1 ? one : many)}`
export function size(bytes) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (bytes >= 1000 && i < units.length - 1) { bytes /= 1024; i++ }
  return `${num(bytes, bytes < 10 && i > 1 ? 1 : 0)} ${units[i]}`
}
