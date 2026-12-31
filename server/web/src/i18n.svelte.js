// Every visible string: key: [English, Italian].
export const words = {
  library: ['Library', 'Libreria'], folders: ['Folders', 'Cartelle'], settings: ['Settings', 'Impostazioni'],
  password: ['Password', 'Password'], enter: ['Enter', 'Entra'], logout: ['Log out', 'Esci'],
  offline: ['The server does not answer.', 'Il server non risponde.'], loading: ['Loading…', 'Caricamento…'],
  cancel: ['Cancel', 'Annulla'], save: ['Save', 'Salva'], saved: ['Saved', 'Salvato'], close: ['Close', 'Chiudi'], open: ['Open', 'Apri'],
  search: ['Search series', 'Cerca serie'], rescan: ['Rescan', 'Riscansiona'], scanning: ['Scanning…', 'Scansione…'], refresh: ['Refresh', 'Aggiorna'],
  series: ['series', 'serie'], archives: ['archives', 'archivi'], archive: ['archive', 'archivio'],
  all: ['All', 'Tutte'], merge: ['To merge', 'Da unire'], cbr: ['With CBR', 'Con CBR'], bad: ['With problems', 'Con problemi'], volumesOnly: ['Volumes only', 'Solo volumi'], toWebp: ['To convert', 'Da convertire'],
  copies: ['Repeated pages', 'Pagine doppie'], copiesSub: ['The same picture more than once in the series', 'La stessa immagine più volte nella serie'], lookCopies: ['Look for repeated pages', 'Cerca le pagine doppie'], lookingCopies: ['Looking for repeated pages…', 'Cerco le pagine doppie…'],
  copiesHint: ['Pages that are there more than once in a series: notices of the translators, blank pages, chapters downloaded twice. Open a series to choose which to delete. The search only looks at series that changed.', 'Pagine presenti più volte nella stessa serie: avvisi dei traduttori, pagine bianche, capitoli scaricati due volte. Apri una serie per scegliere quali eliminare. La ricerca guarda solo le serie cambiate.'],
  job_copies: ['Search for repeated pages', 'Ricerca pagine doppie'], note_nocopies: ['No repeated pages.', 'Nessuna pagina doppia.'], note_wholefile: ['nothing was left: the whole file went to the trash', 'non restava niente: il file è andato intero nel cestino'], err_lookedcopies: ['No series changed since the last search.', 'Nessuna serie è cambiata dall’ultima ricerca.'],
  originalsToTrash: ['The originals go to the trash.', 'Gli originali vanno nel cestino.'], openPage: ['Open the page', 'Apri la pagina'], inFiles: ['in', 'in'],
  keepAll: ['Keep them all', 'Tieni tutte'], keepFirst: ['Keep only the first', 'Tieni solo la prima'], deleteAll: ['Delete them all', 'Elimina tutte'], allFirst: ['Keep only the first of each', 'Di ognuna tieni solo la prima'], deleteCopies: ['Delete the repeated pages?', 'Eliminare le pagine doppie?'],
  times: ['times', 'volte'], where: ['Where', 'Dove'], from: ['from', 'da'], nothingLeft: ['Archives left without pages, which go to the trash whole:', 'Archivi che restano senza pagine e vanno interi nel cestino:'],
  webpText: ['Names and ComicInfo.xml stay as they are, the originals go to the trash.', 'Nomi e ComicInfo.xml restano come sono, gli originali vanno nel cestino.'],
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
  selectedOne: ['selected', 'selezionato'], selected: ['selected', 'selezionati'], pageOne: ['page selected', 'pagina selezionata'], pageMany: ['pages selected', 'pagine selezionate'], clearSelection: ['Clear selection', 'Deseleziona'], selectAll: ['Select all', 'Seleziona tutto'], select: ['Select', 'Seleziona'],
  wholePage: ['Whole page', 'Pagina intera'], fullScreen: ['Full screen', 'Schermo intero'], openSeries: ['Open the series', 'Apri la serie'],
  tapHint: ['Tap a chapter to start a volume there, tap it again to take the division away. Hold it to look inside.', 'Tocca un capitolo per far iniziare lì un volume, toccalo di nuovo per togliere la divisione. Tienilo premuto per guardarlo.'],
  options: ['Options', 'Opzioni'], showVolumes: ['Show the volumes', 'Mostra i volumi'], byCovers: ['From the covers', 'Dalle copertine'], byCoversHint: ['A volume starts where a cover was found', 'Un volume comincia dove trova una copertina'],
  checkedNow: ['Checked completely', 'Controllati a fondo'], validateNightHint: ['A part every night, during the night hours', 'Un po’ ogni notte, nelle ore notturne'], validateAllHint: ['Takes hours on a large library', 'Su una libreria grande ci mette ore'],
  removeShort: ['Delete', 'Elimina'], back: ['Back to', 'Torna a'], everything: ['All', 'Tutti'], none: ['None', 'Nessuno'], item: ['item', 'elemento'], items: ['items', 'elementi'],
  readOne: ['read', 'letto'], readMany: ['read', 'letti'], readShort: ['Read', 'Letti'], unreadShort: ['Not read', 'Non letti'], mergeShort: ['Merge', 'Unisci'],
  foldersShort: ['Comics outside the library, uploads', 'Fumetti fuori dalla libreria, caricamenti'], settingsShort: ['Library, night, language, password', 'Libreria, notte, lingua, password'], rescanHint: ['Looks for new and changed files', 'Cerca i file nuovi e cambiati'],
  renameHint: ['In a standard way, with a preview', 'In modo standard, con anteprima'], cbrShort: ['CBR files cannot be changed as they are', 'I CBR così come sono non si possono modificare'], deleteHint: ['The same ones in every file, such as the last', 'Le stesse in ogni file, per esempio l’ultima'],
  selectHint: ['Click selects, Shift selects a range, double click opens', 'Clic seleziona, Shift seleziona un intervallo, doppio clic apre'],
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

  // Operations.
  jobs: ['Activity', 'Attività'], health: ['Health', 'Salute'], trash: ['Trash', 'Cestino'],
  validate: ['Validate', 'Valida'], webp: ['Convert to WebP', 'Converti in WebP'], comicinfo: ['Remove ComicInfo.xml', 'Rimuovi ComicInfo.xml'], delete: ['Delete pages', 'Elimina pagine'],
  wholeSeries: ['Whole folder', 'Tutta la cartella'], applyAll: ['Apply to the whole folder', 'Applica a tutta la cartella'], file: ['file', 'file'], files: ['files', 'file'],
  coresLabel: ['Cores to use', 'Core da usare'], automatic: ['Automatic', 'Automatico'], original: ['Original file', 'File originale'],
  toTrash: ['To the trash, can be restored', 'Nel cestino, si può ripristinare'], forGood: ['Delete for good', 'Elimina definitivamente'],
  depth: ['Depth', 'Profondità'], deep: ['Complete', 'Completa'], deepHint: ['Decodes every page: also finds cut or unreadable images.', 'Decodifica ogni pagina: trova anche immagini tagliate o illeggibili.'],
  quick: ['Quick', 'Veloce'], quickHint: ['Checks only the ZIP structure, checksums and image headers.', 'Controlla solo struttura ZIP, checksum e intestazioni delle immagini.'],
  when: ['When', 'Quando'], now: ['Now', 'Subito'], tonight: ['Tonight, at low priority', 'Stanotte, a bassa priorità'],
  skipChecked: ['Skip files already validated and unchanged', 'Salta i file già validati e non modificati'],
  toCheck: ['to check', 'da controllare'], toRead: ['to read', 'da leggere'],
  backgroundHint: ['You can go on working: jobs run in the background.', 'Puoi continuare a lavorare: le attività girano in background.'],
  quality: ['Quality', 'Qualità'], tryPage: ['Try on a page', 'Prova su una pagina'], onlySmaller: ['Replace only when smaller', 'Sostituisci solo se più piccolo'],
  skipWebp: ['Skip pages that are WebP already', 'Salta le pagine già WebP'], dropInfo: ['Remove ComicInfo.xml', 'Rimuovi ComicInfo.xml'], renamePages: ['Rename to page_NNNN.*', 'Rinomina in page_NNNN.*'],
  cbrTitle: ['Convert CBR to CBZ', 'Converti CBR in CBZ'], cbrHint: ['A CBR can be read but not changed: convert it to use every page function.', 'Un CBR si può sfogliare ma non modificare: convertilo per usare tutte le funzioni sulle pagine.'],
  skipExisting: ['Skip when the CBZ exists already', 'Salta se il CBZ esiste già'], trashCbr: ['Move the CBR to the trash afterwards', 'Sposta il CBR nel cestino a fine conversione'],
  trashCbrHint: ['Only after reading back and checking the new CBZ.', 'Solo dopo aver riletto e verificato il CBZ creato.'], alsoWebp: ['Convert the pages to WebP too', 'Converti anche le pagine in WebP'], keepInfo: ['Keep ComicInfo.xml', 'Conserva ComicInfo.xml'],
  containIt: ['contain it', 'lo contengono'], without: ['without', 'senza'], noneHasInfo: ['No file here contains ComicInfo.xml.', 'Nessun file qui contiene ComicInfo.xml.'],
  pagesToDelete: ['Pages to delete', 'Pagine da eliminare'], pagesExample: ['For example: 1, 4, 7-10, last 2', 'Esempi: 1, 4, 7-10, ultima, ultime 2'], whatGoes: ['What goes', 'Cosa sparisce'],
  renumber: ['Renumber the remaining pages', 'Rinumera le pagine rimaste'], start: ['Start', 'Avvia'], convert: ['Convert', 'Converti'], remove: ['Remove', 'Rimuovi'],
  queued: ['Added to the activity list', 'Aggiunto alle attività'], queuedNight: ['Will run tonight', 'Partirà stanotte'],
  delKey: ['Del', 'Canc'], rename: ['Rename', 'Rinomina'], newName: ['New name', 'Nuovo nome'], moveToTrash: ['Move to trash', 'Sposta nel cestino'], moveToTrashAsk: ['Move to the trash?', 'Spostare nel cestino?'],
  recoverable: ['It can be restored from the trash.', 'Si può ripristinare dal cestino.'], moved: ['Moved to the trash', 'Spostato nel cestino'],

  // Activity.
  running: ['Running', 'In corso'], queue: ['Queue', 'In coda'], finished: ['Finished', 'Finite'], noJobs: ['Nothing is running.', 'Nessuna attività in corso.'],
  state_running: ['running', 'in corso'], state_queued: ['queued', 'in coda'], state_paused: ['paused', 'in pausa'], state_done: ['finished', 'finita'], state_cancelled: ['cancelled', 'annullata'],
  waitingNight: ['waits for the night hours', 'aspetta le ore notturne'], job_validate: ['Validation', 'Validazione'], job_webp: ['WebP conversion', 'Conversione WebP'], job_cbr: ['CBR to CBZ', 'Da CBR a CBZ'],
  version: ['Version', 'Versione'], job_rename: ['File renaming', 'Rinomina file'], renameAll: ['Rename files', 'Rinomina file'], seriesName: ['Name of the series', 'Nome della serie'],
  keepTitles: ['Keep the titles', 'Mantieni i titoli'], keepTitlesHint: ['Without them the files can be merged into volumes, but the titles are lost', 'Senza, i file si possono unire in volumi, ma i titoli si perdono'],
  toVolumes: ['Turn into volumes', 'Converti in volumi'], toVolumesHint: ['When every file is a whole volume already', 'Quando ogni file è già un volume intero'],
  toVolumesText: ['For files that are whole volumes but are named as chapters: only the name changes, chapter 0001 becomes volume V001.', 'Per i file che sono già volumi interi ma hanno il nome di un capitolo: cambia solo il nome, il capitolo 0001 diventa il volume V001.'],
  newNames: ['New names', 'Nomi nuovi'], namesSame: ['Named well already', 'Già a posto'], namesUnknown: ['Not understood, left as they are', 'Non riconosciuti, restano così'],
  namesConflict: ['Left as they are: the new name is taken', 'Restano così: il nome nuovo è già usato'], was: ['was', 'era'], undoNames: ['Give the old names back', 'Ripristina i nomi di prima'],
  job_comicinfo: ['ComicInfo removal', 'Rimozione ComicInfo'], job_delete: ['Page deletion', 'Eliminazione pagine'], job_merge: ['Merge into volumes', 'Unione in volumi'],
  folderActions: ['Folder actions', 'Azioni sulla cartella'], renameFolder: ['Rename folder', 'Rinomina cartella'], trashFolder: ['Move folder to trash', 'Sposta la cartella nel cestino'], trashFolderAsk: ['Move the whole folder to the trash?', 'Spostare tutta la cartella nel cestino?'], trashFolderText: ['the folder with everything in it.', 'la cartella con tutto quello che contiene.'], job_folder: ['Folder moved by hand', 'Cartella spostata a mano'],
  job_removed: ['Moved by hand', 'Spostati a mano'], job_restored: ['Replaced by a restore', 'Sostituiti da un ripristino'], job_edit: ['Page editing', 'Modifica pagine'], job_metadata: ['ComicInfo editing', 'Modifica ComicInfo'],
  pauseAll: ['Pause all', 'Metti tutte in pausa'], resumeAll: ['Resume all', 'Riprendi tutte'], pause: ['Pause', 'Pausa'], resume: ['Resume', 'Riprendi'], first: ['Move first', 'Porta in cima'], runNow: ['Run now', 'Esegui adesso'], forget: ['Remove from the list', 'Togli dalla lista'], retry: ['Retry the failed files', 'Riprova i file falliti'],
  cancelJob: ['Stop', 'Interrompi'], cancelAll: ['Stop all', 'Interrompi tutte'], clearFinished: ['Clear finished', 'Svuota le finite'], cancelJobHint: ['Files already finished stay as they are; their originals are in the trash.', 'I file già finiti restano così; gli originali sono nel cestino.'],
  remaining: ['left', 'rimanenti'], errors: ['errors', 'errori'], error: ['error', 'errore'], details: ['Details', 'Dettagli'],
  ok: ['done', 'fatti'], skipped: ['skipped', 'saltati'], savedSpace: ['saved', 'risparmiati'], outcome: ['Outcome', 'Esito'], before: ['Before', 'Prima'], after: ['After', 'Dopo'], saving: ['Saving', 'Risparmio'],
  restoreOriginals: ['Restore originals', 'Ripristina originali'], exportCsv: ['Export CSV', 'Esporta CSV'], openIt: ['Open folder', 'Apri la cartella'], onlyFirst: ['Only the first rows are shown; the CSV has them all.', 'Sono mostrate solo le prime righe; il CSV le contiene tutte.'],
  item_ok: ['done', 'fatto'], item_skipped: ['skipped', 'saltato'], item_error: ['error', 'errore'], 'item_': ['to do', 'da fare'],
  note_checked: ['already validated', 'già validato'], note_already: ['WebP already', 'già WebP'], note_notsmaller: ['would not be smaller', 'non più piccolo'], note_exists: ['the CBZ exists already', 'il CBZ esiste già'],
  note_noinfo: ['no ComicInfo.xml', 'nessun ComicInfo.xml'], note_nopages: ['has no such pages', 'non ha quelle pagine'],
  pagesChanged: ['pages changed', 'pagine cambiate'],

  allRows: ['All', 'Tutti'], fileHead: ['File', 'File'], seriesHead: ['Series', 'Serie'], whenHead: ['When', 'Quando'],

  // Merging.
  mergeTitle: ['Merge into volumes', 'Unisci in volumi'], mergeSub: ['a preview of what will be written', 'anteprima di quello che verrà scritto'],
  howToDivide: ['How to divide', 'Come dividere'], fixed: ['Fixed amount', 'Quantità fissa'], fixedHint: ['The same number of chapters in every volume', 'Lo stesso numero di capitoli per ogni volume'],
  custom: ['Custom sequence', 'Sequenza personalizzata'], customHint: ['You decide where each volume ends', 'Decidi tu dove finisce ogni volume'],
  fromChapter: ['From chapter', 'Dal capitolo'], toChapter: ['To chapter', 'Al capitolo'], forceRest: ['Put leftovers in the last volume', 'Metti gli avanzi nell’ultimo volume'],
  sequenceHint: ['Type the numbers, or click the bar on the left of a chapter to start or join a volume there. Clicking a chapter opens it.', 'Scrivi i numeri, oppure clicca la barra a sinistra di un capitolo per iniziare o unire lì un volume. Clic su un capitolo per leggerlo.'],
  cutHere: ['Start a volume here', 'Inizia qui un volume'], undo: ['Undo', 'Annulla ultima'], clear: ['Clear', 'Azzera'], assigned: ['chapters assigned', 'capitoli assegnati'],
  lookingCovers: ['Looking for volume covers…', 'Cerco le copertine dei volumi…'], coversFound: ['The covers suggest other volumes', 'Le copertine suggeriscono altri volumi'],
  coversAt: ['chapters seem to start with a volume cover:', 'capitoli sembrano iniziare con la copertina di un volume:'], coversMaybe: ['Coloured pages can look like covers: check before using them.', 'Le pagine a colori possono sembrare copertine: controlla prima di usarle.'],
  useSuggestion: ['Use the suggested volumes', 'Usa i confini suggeriti'], cover: ['cover', 'copertina'], leftLoose: ['Left as they are', 'Restano sciolti'],
  result: ['Result', 'Risultato'], makeInfo: ['Write a ComicInfo.xml in each volume', 'Genera ComicInfo.xml per volume'], mergedChapters: ['Merged chapters', 'Capitoli uniti'], keepThem: ['Leave them where they are', 'Lasciali dove sono'],
  afterCheck: ['Only after every volume was written and checked. If one fails, none is kept.', 'Solo dopo aver scritto e verificato tutti i volumi. Se uno fallisce non ne resta nessuno.'],
  damagedInside: ['chapters have damaged pages:', 'capitoli hanno pagine corrotte:'], create: ['Create', 'Crea'], noChapters: ['No chapters to merge here.', 'Qui non ci sono capitoli da unire.'],
  state_finishing: ['finishing', 'ultimi passi'], note_undone: ['not kept', 'non conservato'], job_undone: ['Undone merge', 'Unione annullata'], job_interrupted: ['Interrupted write', 'Scrittura interrotta'],
  err_unsupported: ['A rare kind of JPEG that can be read but not changed here.', 'Un tipo raro di JPEG, che qui si può leggere ma non modificare.'],
  err_nestedlibrary: ['A library cannot contain another one: remove the other first.', 'Una libreria non può contenerne un’altra: togli prima l’altra.'],
  err_volumekept: ['Some chapters are no longer in the trash, so the volumes that contain them stay.', 'Alcuni capitoli non sono più nel cestino, quindi i volumi che li contengono restano.'],
  err_fewchapters: ['Not enough chapters for a full volume.', 'Non ci sono abbastanza capitoli per un volume intero.'], err_undone: ['Nothing was merged: the chapters are where they were.', 'Nessuna unione: i capitoli sono rimasti dov’erano.'], err_badxml: ['ComicInfo.xml cannot be read', 'ComicInfo.xml illeggibile'],

  // Pages.
  space: ['Space', 'Spazio'], edit: ['Edit', 'Modifica'], editMany: ['Edit together', 'Modifica in serie'], noneSelected: ['No page selected', 'Nessuna pagina selezionata'], validated: ['validated', 'validato'],
  removePages: ['Delete', 'Elimina'], addFront: ['Add in front', 'Aggiungi in testa'], fromInternet: ['From the internet', 'Da internet'], renumberAll: ['Renumber', 'Rinumera'], sortByName: ['Sort by name', 'Ordina per nome'], reverse: ['Reverse the order', 'Inverti l’ordine'],
  moveFirst: ['Move to the start', 'Sposta all’inizio'], moveUp: ['Move back', 'Sposta indietro'], moveDown: ['Move forward', 'Sposta avanti'], moveLast: ['Move to the end', 'Sposta alla fine'],
  changed: ['changed', 'cambiata'], movedPage: ['moved', 'spostata'], pendingOne: ['change not saved', 'modifica non salvata'], pendingMany: ['changes not saved', 'modifiche non salvate'],
  staysOnServer: ['They stay on the server even if you close the browser', 'Restano sul server anche se chiudi il browser'], willNumber: ['Pages will be renamed page_0001 and so on, to keep this order', 'Le pagine saranno rinominate page_0001 e così via, per mantenere quest’ordine'],
  keepOriginal: ['Keep the original in the trash', 'Conserva l’originale nel cestino'], revert: ['Revert all', 'Ripristina tutto'], revertAsk: ['Drop every change?', 'Annullare tutte le modifiche?'], revertHint: ['The archive stays as it is on disk.', 'L’archivio resta com’è su disco.'], saveChanges: ['Save changes', 'Salva modifiche'],
  staleEdit: ['Unsaved changes were made on an earlier version of this file and cannot be used any more.', 'C’erano modifiche non salvate su una versione precedente di questo file: non si possono più usare.'],
  editPage: ['Edit', 'Modifica'], editTogether: ['Edit together', 'Modifica insieme'], livePreview: ['live preview on every selected page', 'anteprima dal vivo su tutte le pagine selezionate'],
  dimensions: ['Size', 'Dimensioni'], colours: ['Colours', 'Colori'], cut: ['Cut', 'Taglia'], width: ['Width', 'Larghezza'], height: ['Height', 'Altezza'], keepRatio: ['Keep proportions', 'Mantieni proporzioni'], scale: ['Scale', 'Scala'],
  enlargeHint: ['Enlarging adds pixels, not detail.', 'Ingrandire aumenta la dimensione, non il dettaglio.'],
  c_brightness: ['Brightness', 'Luminosità'], c_contrast: ['Contrast', 'Contrasto'], c_saturation: ['Saturation', 'Saturazione'], c_gamma: ['Gamma', 'Gamma'], c_red: ['Red', 'Rosso'], c_green: ['Green', 'Verde'], c_blue: ['Blue', 'Blu'], c_gray: ['Greyscale', 'Scala di grigi'], c_sepia: ['Sepia', 'Seppia'], c_invert: ['Invert', 'Inverti'],
  presets: ['Presets', 'Preset'], p_yellowed: ['Yellowed paper', 'Carta ingiallita'], p_faded: ['Faded scan', 'Scan sbiadito'], autoLevels: ['Automatic levels', 'Livelli automatici'], holdBefore: ['Hold to see before', 'Tieni premuto per il prima'],
  cutDirection: ['Direction of the cut', 'Direzione del taglio'], cutAcross: ['Horizontal, top and bottom', 'Orizzontale, sopra e sotto'], cutDown: ['Vertical, left and right', 'Verticale, sinistra e destra'], line: ['Line', 'Linea'], fromTop: ['% from the top', '% dall’alto'], fromLeft: ['% from the left', '% da sinistra'],
  addLine: ['Add line', 'Aggiungi linea'], removeLine: ['Remove line', 'Togli linea'], findGutters: ['Find blank bands', 'Trova spazi vuoti'], noGutters: ['No blank band runs across the page.', 'Nessuno spazio vuoto attraversa la pagina.'], dragHint: ['Drag on the page to move a line or draw a new one.', 'Trascina sulla pagina per spostare una linea o crearne una.'],
  rtl: ['Right to left reading', 'Lettura da destra a sinistra'], rtlHint: ['With a vertical cut, the right part becomes the first page.', 'Con il taglio verticale, la parte destra diventa la prima pagina.'], inTotal: ['in the archive', 'nell’archivio'],
  apply: ['Apply', 'Applica'], working: ['Working…', 'Elaboro…'], applyHint: ['Nothing is written until you save the changes to the archive.', 'Niente viene scritto finché non salvi le modifiche all’archivio.'],
  addCover: ['Add a cover', 'Aggiungi una copertina'], becomesFirst: ['It becomes the first page of', 'Diventa la prima pagina di'], searchOrPaste: ['Search, or paste the address of an image', 'Cerca, oppure incolla l’indirizzo di un’immagine'], source: ['Source', 'Fonte'], allSources: ['All sources', 'Tutte le fonti'], searchButton: ['Search', 'Cerca'], searching: ['Searching…', 'Cerco…'], results: ['results', 'risultati'],
  searchPrivacy: ['Only the words above are sent to the source.', 'Alla fonte arrivano solo le parole qui sopra.'], license: ['Licence', 'Licenza'], license_none: ['not stated by the source', 'non dichiarata dalla fonte'], license_publisher: ['rights held by the publisher', 'diritti dell’editore'], license_publicdomain: ['public domain', 'pubblico dominio'], license_copyright: ['in copyright, museum terms apply', 'sotto copyright, valgono le condizioni del museo'],
  openSource: ['Open the page of the source', 'Apri la pagina della fonte'], firstNow: ['First page now', 'Prima pagina attuale'], replaceFirst: ['Replace the current first page', 'Sostituisci la prima pagina attuale'], replaceIt: ['Replace', 'Sostituisci'], replaceHint: ['With a picture from this device', 'Con un’immagine da questo dispositivo'],

  // ComicInfo.xml
  manageInfo: ['Edit ComicInfo.xml', 'Gestisci ComicInfo.xml'], noInfoYet: ['no ComicInfo.xml yet', 'ancora senza ComicInfo.xml'], showXml: ['Show XML', 'Leggi XML'], showFields: ['Show fields', 'Mostra i campi'], badInfoHint: ['Saving writes a new one.', 'Salvando se ne scrive uno nuovo.'],
  g_general: ['General', 'Generale'], g_story: ['Story', 'Storia'], g_authors: ['Authors', 'Autori'], g_publication: ['Publication', 'Pubblicazione'], notStated: ['Not stated', 'Non indicato'], v_Unknown: ['Unknown', 'Sconosciuto'], v_No: ['No', 'No'], v_Yes: ['Yes', 'Sì'], v_YesAndRightToLeft: ['Yes, right to left', 'Sì, da destra a sinistra'],
  applyTo: ['Apply to', 'Applica a'], onlyThis: ['Only this file', 'Solo questo file'], allChapters: ['All the chapters', 'Tutti i capitoli'], allVolumes: ['All the volumes', 'Tutti i volumi'], ownFields: ['Only the changed fields. Number, title, volume and pages stay different.', 'Solo i campi cambiati. Numero, titolo, volume e pagine restano diversi.'],
  fillIn: ['Fill in', 'Compila da solo'], fromFileName: ['From the file name', 'Dal nome del file'], fromPrevious: ['Copy from the file before', 'Copia dal file prima'], note_same: ['nothing to change', 'niente da cambiare'],
  f_Series: ['Series', 'Serie'], f_Number: ['Number', 'Numero'], f_Title: ['Title', 'Titolo'], f_Volume: ['Volume', 'Volume'], f_Count: ['Total issues', 'Totale'], f_PageCount: ['Pages', 'Numero di pagine'], f_AlternateSeries: ['Alternate series', 'Serie alternativa'], f_AlternateNumber: ['Alternate number', 'Numero alternativo'], f_AlternateCount: ['Alternate total', 'Totale alternativo'], f_Format: ['Format', 'Formato'], f_Summary: ['Summary', 'Trama'], f_Notes: ['Notes', 'Note'], f_Genre: ['Genre', 'Genere'], f_Tags: ['Tags', 'Tag'], f_StoryArc: ['Story arc', 'Arco narrativo'], f_StoryArcNumber: ['Number in the arc', 'Numero nell’arco'], f_SeriesGroup: ['Series group', 'Gruppo di serie'], f_Characters: ['Characters', 'Personaggi'], f_Teams: ['Teams', 'Squadre'], f_Locations: ['Locations', 'Luoghi'], f_Writer: ['Writer', 'Testi'], f_Penciller: ['Penciller', 'Matite'], f_Inker: ['Inker', 'Chine'], f_Colorist: ['Colorist', 'Colori'], f_Letterer: ['Letterer', 'Lettering'], f_CoverArtist: ['Cover artist', 'Copertina'], f_Editor: ['Editor', 'Editor'], f_Publisher: ['Publisher', 'Editore'], f_Imprint: ['Imprint', 'Etichetta'], f_Year: ['Year', 'Anno'], f_Month: ['Month', 'Mese'], f_Day: ['Day', 'Giorno'], f_Web: ['Website', 'Sito web'], f_LanguageISO: ['Language (ISO)', 'Lingua (ISO)'], f_Manga: ['Manga', 'Manga'], f_BlackAndWhite: ['Black and white', 'Bianco e nero'], f_AgeRating: ['Age rating', 'Fascia d’età'], f_ScanInformation: ['Scan information', 'Informazioni sullo scan'], f_CommunityRating: ['Community rating', 'Voto della community'],
  err_privateaddress: ['Addresses inside your network are not allowed here.', 'Qui non sono ammessi indirizzi della rete interna.'], err_badaddress: ['This is not the address of an image.', 'Questo non è l’indirizzo di un’immagine.'], err_unreachable: ['The source does not answer.', 'La fonte non risponde.'], err_toomany: ['Too many requests to the source: try again later.', 'Troppe richieste alla fonte: riprova più tardi.'], err_badanswer: ['The source gave an unexpected answer.', 'La fonte ha risposto in modo inatteso.'], err_readonly: ['A CBR cannot be changed: convert it first.', 'Un CBR non si può modificare: prima convertilo.'],

  // Health and trash.
  checkedDeep: ['checked completely', 'controllati a fondo'], checkedQuick: ['checked quickly', 'controllati in fretta'], validateAll: ['Validate everything now', 'Valida tutto adesso'], validateNight: ['Validate at night', 'Valida di notte'],
  issue_damaged: ['Damaged', 'Corrotti'], issue_backup: ['Old backups', 'Vecchi backup'], issue_names: ['Names to fix', 'Nomi da sistemare'], issue_cbr: ['CBR', 'CBR'], issue_wide: ['Double covers', 'Copertine doppie'], issue_merge: ['Chapters to merge', 'Capitoli da unire'],
  continue: ['Continue reading', 'Continua a leggere'], hideThis: ['Take out of this list', 'Togli da questo elenco'], alreadyRead: ['Read', 'Letto'],
  markRead: ['Mark as read', 'Segna come letto'], markUnread: ['Mark as not read', 'Segna come non letto'],
  direction: ['Reading direction', 'Senso di lettura'], dir_rtl: ['right to left', 'da destra a sinistra'], dir_ltr: ['left to right', 'da sinistra a destra'], dir_vertical: ['vertical strip', 'striscia verticale'],
  twoPages: ['Two pages', 'Due pagine'], theEnd: ['There is nothing after this.', 'Non c’è altro dopo questo.'],
  readingApps: ['Reading apps', 'App di lettura'], readingAppsHint: ['An app that knows OPDS catalogues can show the library, search it, and read or download its files. It needs this address:', 'Un’app che conosce i cataloghi OPDS può mostrare la libreria, cercarci dentro, leggere e scaricare i file. Le serve questo indirizzo:'],
  catalogueAddress: ['Catalogue address', 'Indirizzo del catalogo'], catalogueLogin: ['Any user name will do; the password is the one of this server.', 'Il nome utente può essere qualsiasi; la password è quella di questo server.'],
  underway: ['under way', 'in corso'], merging: ['Merging', 'Unione in corso'], merged: ['Merged', 'Unione riuscita'], mergeFailed: ['The merge failed: no volume was kept.', 'L’unione non è riuscita: nessun volume è rimasto.'], mergeStopped: ['The merge was cancelled.', 'L’unione è stata annullata.'],
  err_merging: ['This series is already being merged.', 'Questa serie è già in corso di unione.'],
  mergeAll: ['Merge several series', 'Unisci più serie'], mergeAllSub: ['One proposal for each series: check it, correct it, tick it', 'Una proposta per ogni serie: guardala, correggila, spuntala'],
  covers_found: ['Covers found', 'Copertine trovate'], covers_none: ['No covers', 'Senza copertine'], covers_unknown: ['Not looked at yet', 'Non ancora esaminate'],
  hint_covers_found: ['A volume begins where a cover was found. Now and then the search is wrong: every picture should be a cover.', 'Un volume comincia dove è stata trovata una copertina. Ogni tanto la ricerca sbaglia: ogni immagine dovrebbe essere una copertina.'],
  hint_covers_none: ['No covers were found: the chapters are divided evenly.', 'Non sono state trovate copertine: i capitoli sono divisi in parti uguali.'],
  hint_covers_unknown: ['Nobody looked for covers here yet: it happens at night, or now with the button above. Meanwhile the chapters are divided evenly.', 'Qui le copertine non sono ancora state cercate: succede di notte, o subito con il pulsante in alto. Intanto i capitoli sono divisi in parti uguali.'],
  lookNow: ['Look for covers now', 'Cerca le copertine adesso'], chooseShown: ['Choose all those shown', 'Scegli tutte quelle mostrate'], openMerge: ['Open the merge page of this series', 'Apri la pagina di unione di questa serie'],
  already: ['already there', 'già presenti'], tooManyChapters: ['These volumes need more chapters than there are.', 'Per questi volumi non bastano i capitoli.'], cutEarlier: ['Begin one chapter earlier', 'Comincia un capitolo prima'], cutLater: ['Begin one chapter later', 'Comincia un capitolo dopo'],
  showMore: ['Show more', 'Mostra altre'], nothingHere: ['There is no series here.', 'Qui non c’è nessuna serie.'], keepLast: ['Leave the last group loose (its volume may not be complete)', 'Lascia sciolto l’ultimo gruppo (il volume può essere incompleto)'],
  bulkTrash: ['The chapters move to the trash once every volume was checked; each merge can be undone.', 'I capitoli vanno nel cestino dopo il controllo di ogni volume; ogni unione si può annullare.'], bulkKeep: ['The chapters stay where they are.', 'I capitoli restano dove sono.'],
  nightOff: ['The check at night is switched off:', 'Il controllo notturno è spento:'], nightStarts: ['The rest will be checked at night, from', 'Il resto verrà controllato di notte, dalle'],
  lastNight: ['Last night:', 'La scorsa notte:'], nightsLeft: ['The rest needs about', 'Per il resto servono circa'], night: ['night', 'notte'], nights: ['nights', 'notti'],
  issue_gaps: ['Missing numbers', 'Numeri mancanti'], issue_copies: ['Possible copies', 'Possibili doppioni'],
  hint_gaps: ['Numbers missing between the first and the last file of a series. Ignore the series you keep incomplete on purpose.', 'Numeri che mancano tra il primo e l’ultimo file di una serie. Ignora le serie che tieni incomplete per scelta.'],
  hint_copies: ['The same chapter twice, or files of exactly the same size. Look at them before you remove one.', 'Lo stesso capitolo due volte, o file grandi uguali fino all’ultimo byte. Guardali prima di toglierne uno.'],
  ignore: ['Ignore', 'Ignora'], stopIgnoring: ['No longer ignore', 'Non ignorare più'], showIgnored: ['Show the ignored ones', 'Mostra quelli ignorati'],
  detail_backup: ['Left by the previous program', 'Lasciato dal programma precedente'], detail_names: ['Volume or chapter number not recognised', 'Numero di volume o capitolo non riconosciuto'], detail_cbr: ['Cannot be changed while it is a CBR', 'Non modificabile finché resta CBR'], detail_wide: ['The first page is a jacket scanned flat', 'La prima pagina è una sovraccoperta aperta'],
  seePages: ['See pages', 'Vedi pagine'], healthy: ['Nothing to fix here.', 'Niente da sistemare qui.'], moveAll: ['Move all to the trash', 'Sposta tutti nel cestino'], problem: ['Problem', 'Problema'], remedy: ['Remedy', 'Rimedio'], firstRows: ['The first ones are shown.', 'Sono mostrati i primi.'],
  trashHint: ['The originals of every change', 'Gli originali di ogni modifica'], emptyTrash: ['Empty trash', 'Svuota cestino'], emptyTrashAsk: ['Delete everything in the trash for good?', 'Eliminare per sempre tutto il cestino?'], cannotUndo: ['This cannot be undone.', 'Non si può annullare.'],
  occupied: ['occupied', 'occupati'], content: ['Contents', 'Contenuto'], reason: ['Reason', 'Causa'], weight: ['Size', 'Peso'], left: ['Left', 'Resta'], action: ['Action', 'Azione'], restore: ['Restore', 'Ripristina'], restored: ['Restored', 'Ripristinato'], days: ['days', 'giorni'], day: ['day', 'giorno'], forever: ['no limit', 'senza limite'],
  trashEmpty: ['The trash is empty.', 'Il cestino è vuoto.'], oldBackups: ['old _OLD.cbz files were left by the previous program.', 'vecchi file _OLD.cbz sono rimasti dal programma precedente.'], moveHere: ['Move them here', 'Spostali qui'], deleteForGood: ['Delete for good', 'Elimina per sempre'],
  trashDays: ['Keep originals in the trash for (days, 0 = for ever)', 'Conserva gli originali nel cestino per (giorni, 0 = sempre)'], trashLimit: ['Largest size of the trash (GB, 0 = no limit)', 'Peso massimo del cestino (GB, 0 = nessun limite)'],
  nightCheck: ['Read the files never checked completely', 'Leggi i file mai controllati a fondo'], nightCovers: ['Look for volume covers among the chapters', 'Cerca le copertine dei volumi tra i capitoli'], nightHint: ['Night work only reads and suggests: files are never changed.', 'Il lavoro notturno legge e suggerisce: i file non vengono mai modificati.'],
  coversFound: ['covers recognised', 'copertine riconosciute'], job_covers: ['Search for covers', 'Ricerca copertine'], note_nocovers: ['no covers recognised', 'nessuna copertina riconosciuta'],
  nightHours: ['Hours for unattended work', 'Ore per il lavoro notturno'], fromHour: ['From', 'Dalle'], toHour: ['to', 'alle'],
  err_changed: ['The file changed in the meantime: try again.', 'Il file è cambiato nel frattempo: riprova.'], err_nofiles: ['There is no file this applies to.', 'Non c’è nessun file adatto.'], err_allpages: ['That would delete every page', 'Così si eliminerebbero tutte le pagine'], err_badpages: ['Page list not understood.', 'Elenco di pagine non capito.'], err_internal: ['Unexpected content, see the server log', 'Contenuto inatteso, vedi il log del server'], err_badrequest: ['Request not understood.', 'Richiesta non capita.'],

  // Errors, by the code the server sends.
  err_password: ['Wrong password.', 'Password errata.'], err_shortpassword: ['Use at least 8 characters.', 'Usa almeno 8 caratteri.'],
  err_forbidden: ['Outside the folders allowed on the server.', 'Fuori dalle cartelle autorizzate dal server.'],
  err_notfound: ['Not found: it may have been moved.', 'Non trovato: forse è stato spostato.'],
  table: ['Assembly table', 'Tavolo di montaggio'],
  tableSub: ['Move pages between the archives of the series; nothing changes until you save', 'Sposta le pagine tra gli archivi della serie; niente cambia finché non salvi'],
  tableHint: ['Drag the pages, or choose them and use the bar below. Shift chooses a range.', 'Trascina le pagine, oppure sceglile e usa la barra in basso. Maiusc sceglie un intervallo.'],
  tableEmpty: ['Add the archives to work on.', 'Aggiungi gli archivi su cui lavorare.'],
  addArchive: ['Add an archive of the series', 'Aggiungi un archivio della serie'],
  saveTable: ['Save the table?', 'Salvare il tavolo?'],
  emptiedFiles: ['These files are left without pages and go to the trash:', 'Questi file restano senza pagine e vanno nel cestino:'],
  rewrittenOne: ['written', 'scritto'],
  rewritten: ['written', 'scritti'],
  staleTable: ['The files changed after you began: these changes no longer fit.', 'I file sono cambiati dopo che hai cominciato: queste modifiche non valgono più.'],
  startOver: ['Start over', 'Ricomincia'],
  newArchive: ['new', 'nuovo'],
  goesToTrash: ['empty: goes to the trash', 'vuoto: va nel cestino'],
  were: ['it had', 'ne aveva'],
  changedArchive: ['changed', 'modificato'],
  offTable: ['Take off the table', 'Togli dal tavolo'],
  dropPages: ['Drop pages here', 'Trascina qui le pagine'],
  moveInto: ['Move to', 'Sposta in'],
  atStart: ['At the start', 'All’inizio'],
  atEnd: ['At the end', 'In fondo'],
  splitHere: ['Divide from here', 'Dividi da qui'],
  splitHereHint: ['The pages from the first one chosen to the end of the archive become a new one.', 'Le pagine dalla prima scelta fino alla fine dell’archivio ne formano uno nuovo.'],
  split: ['Divide', 'Dividi'],
  job_table: ['Assembly table', 'Tavolo di montaggio'],
  recipe: ['Recipe', 'Ricetta'],
  recipeSub: ['Set the steps on one page, check them on a few, apply them to all', 'Prepara i passaggi su una pagina, controllali a campione, applicali a tutti'],
  job_recipe: ['Recipe', 'Ricetta'],
  note_norecipe: ['nothing to change', 'niente da cambiare'],
  recipeOld: ['Yellowed scans', 'Scansioni ingiallite'],
  recipePale: ['Pale blacks', 'Neri spenti'],
  recipeDouble: ['Double pages', 'Pagine doppie'],
  recipeHeavy: ['Pages too large', 'Pagine troppo grandi'],
  ownRecipe: ['Your own', 'Personale'],
  saveRecipe: ['Save recipe', 'Salva ricetta'],
  step_first: ['Remove the first pages', 'Togli le prime pagine'],
  step_last: ['Remove the last pages', 'Togli le ultime pagine'],
  step_crop: ['Cut the borders', 'Taglia i bordi'],
  step_black: ['Deeper blacks', 'Neri più profondi'],
  step_yellow: ['Remove the yellowing', 'Togli l’ingiallimento'],
  step_yellow_how: ['automatic', 'automatico'],
  step_split: ['Divide double pages', 'Dividi le pagine doppie'],
  step_split_how: ['in reading order', 'nell’ordine di lettura'],
  step_width: ['Reduce large pages', 'Riduci le pagine grandi'],
  spotCheck: ['Spot check', 'Controllo a campione'],
  spotCheckHint: ['pages from different files', 'pagine prese da file diversi'],
  pageGoes: ['this page goes', 'questa pagina viene tolta'],
  colouredPage: ['in colour: its tones stay', 'a colori: i toni restano'],
  wasCut: ['borders cut', 'bordi tagliati'],
  wasSplit: ['divided in two', 'divisa in due'],
  inOrder: ['changed', 'modificata'],
  staysSame: ['stays as it is', 'resta com’è'],
  recipeHint: ['Pages with nothing to change stay exactly as they are.', 'Le pagine senza niente da cambiare restano identiche.'],
  recipeName: ['Name of the recipe', 'Nome della ricetta'],
  tools: ['Tools', 'Strumenti'],
  err_exists: ['This name is already taken.', 'Questo nome è già in uso.'],
  err_busy: ['An operation on this folder is still going on.', 'C’è un’operazione ancora in corso su questa cartella.'], err_holdstrash: ['This folder holds files that are in the trash: restore or delete them first.', 'Questa cartella contiene file che sono nel cestino: prima ripristinali o eliminali.'],
  err_badname: ['This name cannot be used.', 'Questo nome non si può usare.'],
  err_toolarge: ['Larger than the memory limit in the settings.', 'Più grande del limite di memoria nelle impostazioni.'],
  err_permission: ['The server may not access this file.', 'Il server non ha il permesso su questo file.'],
  err_truncated: ['Not a complete ZIP or RAR file', 'File ZIP o RAR incompleto'], err_checksum: ['Wrong checksum', 'Checksum errato'],
  err_webpage: ['It is a web page, not an image: a failed download', 'È una pagina web, non un’immagine: download fallito'],
  err_cutpage: ['Incomplete image', 'Immagine incompleta'],
  why_webpage: ['The site answered with a web page instead of the picture: often it refuses downloads, or the chapter is gone. Download it again, better from another source.', 'Il sito ha risposto con una pagina web al posto dell’immagine: spesso blocca i download, oppure il capitolo non c’è più. Riscaricalo, meglio da un’altra fonte.'],
  why_truncated: ['The archive ends halfway: a download or a copy was interrupted. Download it again.', 'L’archivio finisce a metà: un download o una copia si è interrotto. Riscaricalo.'],
  why_cutpage: ['The picture is incomplete or damaged, usually because its download was interrupted. What is missing cannot be recovered: download the file again, or replace the page.', 'L’immagine è incompleta o rovinata, di solito perché il download si è interrotto. La parte che manca non si recupera: riscarica il file, oppure sostituisci la pagina.'],
  why_notimage: ['Where the picture should be there is nothing, or unreadable data: the download failed. Download the file again, or replace the page.', 'Al posto dell’immagine non c’è niente, o ci sono dati illeggibili: il download è fallito. Riscarica il file, oppure sostituisci la pagina.'],
  why_checksum: ['The contents are not those the archive was made with: it was damaged later, by a copy or by the disk. Restore a good copy or download it again.', 'Il contenuto non è più quello con cui l’archivio è stato creato: si è rovinato dopo, in una copia o sul disco. Recupera una copia buona o riscaricalo.'],
  why_noimages: ['The archive opens but holds no pages: it was packed badly, or the download failed. Download it again.', 'L’archivio si apre ma non contiene pagine: è stato creato male, o il download è fallito. Riscaricalo.'],
  why_notconverted: ['If the other pages are WebP and this one is not, that is why: a damaged page cannot be converted, so it stays as it was.', 'Se le altre pagine sono in WebP e questa no, il motivo è questo: una pagina rovinata non si può convertire e resta com’era.'],
  err_notimage: ['Not an image', 'Non è un’immagine'], err_noimages: ['No images inside', 'Nessuna immagine dentro'],
}

export const i18n = $state({ lang: localStorage.lang ?? (navigator.language.startsWith('it') ? 'it' : 'en') })

export const t = (key) => words[key]?.[i18n.lang === 'it' ? 1 : 0] ?? key
// Server errors arrive as codes, sometimes after the name of a file; anything
// unexpected is shown as it is.
export const errorText = (code) => code.replace(/(^|: )([a-z]+)$/, (all, name, c) => (words['err_' + c] ? name + t('err_' + c) : all))
export const num = (n, digits = 0) => n.toLocaleString(i18n.lang, { maximumFractionDigits: digits, useGrouping: 'always' })
export const count = (n, one, many) => `${num(n)} ${t(n === 1 ? one : many)}`
export function size(bytes) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (bytes >= 1000 && i < units.length - 1) { bytes /= 1024; i++ }
  return `${num(bytes, bytes < 10 && i > 1 ? 1 : 0)} ${units[i]}`
}

// A page problem in words. For a page "truncated" is about the picture, not the
// archive.
export const problemText = (p) => (p.page ? `${t('page')} ${p.page} (${p.name}): ` : p.name ? p.name + ': ' : '') + errorText(p.page && p.error === 'truncated' ? 'cutpage' : p.error)
// The first problems of a file, and how many more there are.
export const problemsText = (l) => l.slice(0, 3).map(problemText).join('; ') + (l.length > 3 ? ` (+${num(l.length - 3)})` : '')

// problemHelp says what the problems of a file mean and what to do, each thing
// once. The decoders have many messages for a damaged picture: they all begin
// with "invalid" or the name of a format. Of others nothing is said.
export function problemHelp(problems) {
  const keys = new Set()
  for (const { page, name, error } of problems) {
    const cut = page && /^(truncated$|invalid |(png|gif|bmp|webp|avif|flate|zlib|lzw|vp8l?): )/.test(error)
    const key = 'why_' + (cut ? 'cutpage' : error)
    if (!words[key]) continue
    keys.add(key)
    if ((cut || error === 'notimage') && /\.(jpe?g|png)$/i.test(name)) keys.add('why_notconverted')
  }
  return [...keys].sort((a, b) => (a === 'why_notconverted') - (b === 'why_notconverted')).map(t)
}
export const when = (unix) => new Date(unix * 1000).toLocaleString(i18n.lang, { dateStyle: 'medium', timeStyle: 'short' })
export function duration(s) {
  s = Math.max(0, Math.round(s))
  if (s < 60) return `${s} s`
  if (s < 3600) return `${Math.floor(s / 60)} min ${s % 60} s`
  return `${num(Math.floor(s / 3600))} h ${Math.floor((s % 3600) / 60)} min`
}
