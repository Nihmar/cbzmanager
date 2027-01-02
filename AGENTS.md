# cbzmanager

## Projects in this repo

| Project | Location | Status |
|---------|----------|--------|
| Web server (successor) | `server/` | Active: Go server + Svelte UI on port 7777, CLI, Docker |
| Android app of the server | `android/` | Active: a WebView around the same UI, Kotlin without libraries |
| Lazarus GUI target (active) | `/` (root) | Ported — GUI + headless CLI |
| Flutter port | `flutter/` | Active port (engine + GUI + headless CLI) |
| Python CLI reference | `porting/cbz_manager/` | **Not tracked** (see below) |

The Lazarus GUI is the reference implementation for behaviour, edge cases and
test scenarios. The original Python CLI (`porting/cbz_manager/`) is *outside*
version control (`.gitignore` excludes `porting/`), so a fresh clone has neither
its code nor its `AGENTS.md`: do not treat paths under `porting/` as available
in CI or on a fresh clone.

> **Scope note:** `find-similar` and `delete-pages-by-id` are **out of scope**
> and will not be ported as commands (the server finds similar pages in its own
> way, from pages chosen as samples: `alike.go`). The batch `delete-pages` operation *is* implemented in
> the Lazarus GUI (`TDeletePagesThread`, `MnuDeletePages`), because it covers
> deleting a page range from several archives at once.

## Web server (`server/`)

The successor of every other implementation: one Go executable with the Svelte
UI embedded, for a PC or a Docker container. The Lazarus app stays the
behavioural reference until the server covers all of its functions.

```bash
cd server/web && npm ci && npm test && npm run build   # UI into web/dist (embedded, not tracked)
cd server && go vet ./... && go test -race ./...
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o cbzmanager .
./cbzmanager [-library DIR] [-allow DIR] [-data DIR] [-listen :7777]
```

`CBZMANAGER_PASSWORD` sets the password; without it one is generated on the
first start and printed once. For UI work run `npm run dev` next to the server.

| File | Role |
|------|------|
| `main.go` | Flags, startup, shutdown |
| `names.go` | Volume/chapter/special/backup by file name (same rules as `uservicemerge.pas`) |
| `store.go` | Database, settings, allowed folders (`resolve`), limits on cores and memory (`gate`) |
| `library.go` | Index of the libraries and the read-only scan |
| `archive.go` | CBZ and CBR reading, ZIP building in memory, what is known about each file (`info`) |
| `images.go` | Decoding, thumbnails, front of a flat jacket, volume-cover heuristic |
| `files.go` | Writing new files and reading them back |
| `trash.go` | Replacing, removing, restoring and renaming archives; recovery after a crash |
| `folders.go` | Renaming a whole folder of a library, or moving it to the trash |
| `jobs.go` | Persistent job queue with two lanes (user, night), live events |
| `merge.go` | Chapters into volumes: planning (rules of `uservicemerge.pas`), writing, undoing, cover suggestions |
| `edit.go` | Page editing: unsaved edits kept in the database, size/colours/cuts of a page, saving |
| `table.go` | Assembly table: pages moved between the archives of a series, all written together |
| `recipe.go` | Recipes: borders, blacks, yellowing, double and large pages; preview, job, saved ones |
| `jackets.go` | Volumes and series that begin without a cover, pages with a drawing fit for one |
| `bulk.go` | Merging many series: proposals from the index, one job for each series |
| `reading.go` | How far every file was read, the order of reading, what to go on with |
| `direction.go` | Reading direction of a series: found by page shape and genre, or chosen |
| `opds.go` | OPDS 1.2 catalogue with page streaming, for reading apps |
| `comicinfo.go` | Reading and writing `ComicInfo.xml`, unknown elements kept; one or many files |
| `imagesearch.go` | Image search on ten sources and downloads from public addresses only |
| `health.go` | What the index says needs attention, missing numbers, possible copies |
| `copies.go` | Pages that are more than once in a series: the search, what to delete from each file |
| `alike.go` | Pages that look like the chosen samples: a small sign of every page, the comparison |
| `versus.go` | Two copies of a series: files paired by number, the better ones taken from the other |
| `rename.go` | Standard names for the files of a folder, chapters named as volumes: preview, job, undo |
| `ops.go` | Validate, WebP, CBR to CBZ, ComicInfo removal, page deletion |
| `night.go` | Unattended analysis: files never checked, covers for merges |
| `cli.go` | The commands of the desktop app, run through the job queue |
| `auth.go` | Password and signed session cookies |
| `web.go` | HTTP API and the embedded UI |
| `web/src/` | Svelte UI; every string goes through `i18n.svelte.js` (English and Italian) |
| `web/src/pages.js`, `metadata.js`, `colours.js`, `spread.js`, `bulk.js`, `copies.js`, `selection.svelte.js` | Logic without a browser, tested by `web/test/` |
| `web/src/table.js`, `recipe.js`, `shelf.js`, `map.js`, `cover.js`, `alike.js`, `versus.js`, `fronts.js` | The same, one for each page of the tools |
| `web/src/Sheet.svelte`, `More.svelte`, `back.js` | Only on a phone: panels from the bottom, what is not in its menu, the back gesture |
| `web/src/near.js`, `Row.svelte` | Rows of a long list, filled when they come near the screen |
| `testdata/pages.json` | Page lists such as "1, 7-10, last 2": one table for the server's and the interface's tests |

Decisions:

- **Archives are built and verified in RAM**, never through temporary files.
  The original then moves to the trash and the new file is written. What was
  written is read back from the disk, not from memory (`uncached`): an SMB share
  would otherwise answer with what the PC just sent.
- **Trash with 30-day restore** replaces the `_OLD.cbz` backups: originals are
  renamed into `.cbzmanager-trash` on the same disk before the new file is
  written, and a row stored beforehand lets the next start undo an interrupted
  write. Every change to an existing file goes through `replace` or `discard`.
- **An answer of the disk is not proof**: a share can report an error after moving
  a file, or a deletion that never happens. Renames go through `move` and
  deletions through `purge`, which look where the file is; when nobody can say,
  the row of the trash stays for `recover`.
- **Job items are independent and stored one by one**, so a job goes on after a
  restart and one bad file never stops the others.
- **Unattended jobs only analyse and suggest**; changing a file always takes a
  user action.
- **One process per data folder** (`claim`, a lock held by SQLite): recovery
  after a crash must never touch what another process is writing. A command run
  beside the server queues its job and waits.
- **The CLI matches the desktop app**: `TestSameAsLazarus` compares files, names
  and exit codes when `CBZMANAGER_LAZARUS` points to a desktop binary.
- **Home network or VPN only**, plain HTTP behind one password.
- **No cgo.** WebP goes through `gen2brain/webp`: the system libwebp when
  present (as fast as cgo), the embedded copy otherwise (3 to 5 times slower).
- **AVIF is read, never written**: an AVIF picture added to an archive becomes
  WebP at once (`storePicture`), because few comic readers know the format. Read
  it only through `decodeAVIF`: the library accepts half files or panics.
- **Every path from the browser passes through `App.resolve`**: libraries, the
  `-allow` folders (default: the home folder) and the upload folder, links
  followed, hidden folders refused.
- **A merge is all or nothing**: the chapters leave only after every volume was
  written and read back; an error or a cancellation removes the new volumes.
  A chapter without images is an error, not an empty part.
- **A merge decodes every page first** (`damagedPages`), unless a deep validation
  already did: pages are copied as they are, checksum included, so one broken
  inside its chapter would pass unseen and the chapter would leave. Damaged pages
  stop the merge, and the chapter shows in Health.
- **CBR volumes count when numbering** (`volumesOf`), unlike in the Lazarus app:
  a merge would otherwise make V001 again beside V001.cbr.
- **WebP colours**: the decoder returns limited-range YUV in Go's full-range
  type, so `decode` converts it (`studioRange`). Never use its output directly.
- **Pages are always taken in name order**, also where the Lazarus app used the
  order inside the archive.
- **Edits live on the server until saved** (`edits`, `pictures`): the browser
  sends the whole list of pages after every change. Saving copies untouched
  pages without recompressing them and renumbers only when the names do not
  follow the order. A file that changed meanwhile refuses the save.
- **Colours are one matrix plus gamma**, computed in `web/src/colours.js` and
  used by both the SVG preview and the server: never add a step that the
  matrix cannot express without changing both.
- **Outgoing requests** carry a generic User-Agent and go only to public
  addresses (`publicOnly`); nothing about the user or the library is sent
  besides the words typed in the search.
- **A change and its job item end in one transaction** (`settle`), so a job that
  goes on after a crash never changes a file twice. Job numbers are never used
  again: they are also the batches of the trash.
- **A merge removed from the list stays in the database** (state `forgotten`)
  while its chapters are in the trash, because undoing it needs the plan. A
  volume leaves only when all its chapters are back.
- **An error of the disk is not a problem of the file** (`diskError`): it is
  never stored, or a share that goes away would mark good archives as damaged.
- **A folder shows before its archives are read** (`readFolder` with `quick`):
  files nobody looked into are `pending`, and whatever depends on their contents
  must wait for the second answer.
- **The names of a renaming are settled when it is queued** (`Params.Names`):
  "Tex 016 - Title" is understood from the files around it (`titledFiles`),
  which change while the job runs. Unclear or taken names are left alone.
- **The direction of a series is found once**, from the first archive opened, and
  kept (`directions`): the choice of the user is stored apart and wins. It also
  tells on which side of a flat jacket the front is, so changing it drops the
  thumbnails of the covers.
- **The place in a file survives the file** (`reading` is not cleaned with the
  index): it may come back from the trash. Renaming moves it.
- **Volume covers are judged within their series** (`covers`): where most
  chapters begin in black and white, any coloured first page is a cover; where
  more than two in five begin in colour, nothing is suggested. A picture that
  opens several chapters is not a cover. Measured on 51 series; the rule keeps
  no marks in the index, so it can change freely.
- **A proposal for many series carries a mark** of its chapters (`markOf`): a
  folder that changed since is refused, the others go on.
- **`/opds` takes the password with every request** (Basic) and hands files and
  pictures to the handlers of `/api`: never add a second way to read a path.
- **A folder goes to the trash as one thing**, with whatever else it holds: one
  row, one rename. Only folders inside a library, never one a job is writing in.
  Renaming one rewrites every stored path (`renameFolder` lists the columns): a
  new column holding a path must be added there.
- **One merge of a series at a time** (`queueMerge`): a second one would number
  its volumes as the first.
- **What is left to convert is not what is not WebP** (`unconverted`): pages that
  would grow stay as they are, so an archive tried once (`info.tried`) or mostly
  WebP is done. What the server writes is looked into at once (`touch`) and
  inherits `tried`, a volume from its chapters. New columns of `info` are added
  in `prepare`: raising `indexVersion` drops the index, and with it days of
  validation.
- **Repeated pages are found by checksum and size** from the directories of the
  archives, never by decoding: only copies that are the same byte for byte. The
  search changes nothing; a deletion carries the etag of every file (`Params.Cuts`),
  since after a change the same numbers are other pages, and a file with nothing
  left goes to the trash whole.
- **Libraries never overlap**: the index has one row per path.
- **The assembly table is all or nothing** (`saveTable`): new files first, then
  the changed ones, then the emptied ones, in one batch of the trash; an error
  puts everything back. Its draft is an edit whose path is the folder.
- **A recipe changes only the pages it has something to do on** (`cook`): the
  others are copied byte for byte. Colour pages keep their tones and the first
  page is never divided.
- **Covers are drawn by the browser** (`cover.js`) and saved as an inserted page
  through the edits: the server only says where one is missing.
- **The covers of the series are looked for by the browser** (`Fronts.svelte`), one
  request after the other: AniList takes 30 a minute. The state is outside of the
  page, so the search goes on while the user looks at something else. Whether a
  series has a cover is judged by colour and shape of its first page (`coverShaped`,
  measured on 1251 series): adverts of translators pass for covers now and then,
  so nothing is hidden, only put in another tab.
- **Similar pages are found from `signs`**, a few bytes for each page computed by
  a job and dropped with the file. They only suggest: the deletion is that of the
  repeated pages, with the etag of every file.
- **Of two versions the library's folder keeps its names** (`pick`): the file
  taken is copied over, the old one goes to the trash, and the other folder is
  touched only when asked.
- **One place decides what a phone is** (`phone` in `app.svelte.js`), and App
  marks the page with the class `phone`: styles say `:global(.phone)`, never a
  media query of their own. The same pages serve both; a phone shows `Menu` as a
  sheet, `compact` instead of the buttons of a header, `.actions` in place of the
  menu at the bottom, tables with the class `cards` as cards.
- **Long lists are built as empty rows** (`near`, used by `Row` and `Tile`): a
  thousand full ones stop a phone for over a second at every visit. A new long
  list of pictures goes through one of the two.
- **The strip never writes its position while it scrolls** (`Strip.svelte`): that
  stops the swipe under way. Only another width does it; the next file is added
  well before the end, and the address changes once the strip rests.
- **JSON and the interface travel compressed** (`compressed`), files, pictures and
  live events never. What is under `/assets/` is kept by the browser for good.
- **Sheets are dialogs** and a selection holds a `CloseWatcher`, so the back
  gesture closes them; both work over plain HTTP.
- **The Android app is only a window on the server** (`android/`): what it shows
  comes from `web/src`. The two meet in `goBack` (`back.js`), which the app asks
  before leaving a page, and in what the page calls: `phoneApp.save`, `colour`,
  `version` and `update` (the last two only from the app 0.3.0 on). Whatever closes with the back gesture must be a dialog or
  go through `onBack`. The app stays at target SDK 36: from 37 on the local
  network takes a permission.
- **The Android app updates itself from the latest release** (`Update.kt`): every
  release of the server must carry `cbzmanager-android-X.Y.Z.apk`, signed with the
  same key, or the app finds nothing. Its version is its own and grows only when
  the app changes.
- **EXIF rotation is applied when decoding** (`upright`), since browsers do it.
- A series that cannot be read, or a library that suddenly looks empty, keeps
  its index: an unmounted share must not look like deleted files.

## Commit hygiene

**Make as many commits as possible: one logical change per commit, committed as
soon as it is complete.** Never batch unrelated work into a single commit.

- One commit per bug fix, feature slice, refactor or documentation/asset change.
- The tests for a change belong in the same commit as the change.
- Generated or binary assets (launcher icons, manifests, bindings) ship with the
  change that needs them, not as a separate "update assets" commit.
- Never mix formatting-only churn or unrelated files into a functional commit.
- Commit messages follow the existing history style: `type(scope): summary`,
  imperative mood (`feat`/`fix`/`docs`/`test`/`refactor`/`chore`; scope e.g.
  `flutter`), with a short bullet body explaining the *why* when it is not
  obvious.
- A green `flutter analyze` + `flutter test` (`make test` on the Lazarus side,
  `go vet` + `go test -race` in `server/`, `npm test` in `server/web/`) is the minimum bar before committing.

## Lazarus GUI (root — target for porting)

Lazarus IDE project (`cbzmanager.lpi`). Entrypoint: `cbzmanager.lpr`.
Sources in `src/`.

| File | Role |
|------|------|
| `cbzmanager.lpr` | Program entrypoint |
| `src/main.pas` + `src/main.lfm` | Main form (`TfrmMain`); delegates the grid selection gestures to `uselectioncontroller` and the thumbnail/zoom rendering to `uthumbview` |
| `src/uzipeditor.pas` | ZIP operations entirely in RAM: listing, image extraction (TUnZipper + FPImage), entry collection (`CollectZipEntries`), ZIP writing (`WriteZipFromEntries`); `ConvertCBZToWebP` parallel decode/encode via a `TWebPConvertWorker` pool (deterministic output regardless of thread count) |
| `src/uzipcore.pas` | Low-level ZIP entry handling: `TZipEntries`, `FormatPageName`, `StripComicInfo`, `FindComicInfoIndex` |
| `src/udynlib.pas` | Lazy, thread-safe dynamic-library loader (`TDynLib`) shared by `uwebp` and `uarchive` |
| `src/uwebp.pas` | WebP decoder via libwebp.so (dynamic loading) |
| `src/uarchive.pas` | CBR (RAR) reader via libarchive (dynamic loading, uwebp pattern): `TCbrReader`, `CbrSupported` |
| `src/uloaderthread.pas` | Background thumbnail loading threads (CBZ and CBR); directory load via `OnlineCpuCount` pool (capped at 4); single-archive preview (`TPagesThread`) decodes+scales pages on a worker pool (`AThreads`, default auto capped at 4) or sequential streaming |
| `src/upreviewloader.pas` | Background loaders for preview panes: `TPreviewLoader` (sequence builder), `TSingleImageLoader` (page-view dialog, single full-res entry) |
| `src/uthumbview.pas` | Thumbnail rendering (`TThumbnailStrip`: rebuild a `TImageList` from a decoded cache or from the page model, skipping Gone pages) and the debounced zoom slider (`TZoomController`) |
| `src/uimgutil.pas` | Image decode/scale/convert utilities; `CenterAnchorScrollPos` (shared zoom-anchor math); `EncodeIntfImage`/`EncodeExtFor` (JPEG q92 / PNG / BMP / WebP writers) |
| `src/uimageedit.pas` | Pure page-editor operations (no GUI): `ResampleIntfImage` (box filter, both directions), `AdjustColors` (invert/grayscale/sepia/RGB gains/saturation/contrast/brightness/gamma pipeline), `SplitIntfImage` (N parallel cut lines → N+1 pieces) |
| `src/uheadlesscmd.pas` | Headless-command detection plus the offscreen Qt platform selection needed to reach it without a display |
| `src/ulog.pas` | Minimal thread-safe logger |
| `src/uzipeditor.pas` | ZIP operations entirely in RAM: listing, image extraction (TUnZipper + FPImage), entry collection (`CollectZipEntries`), ZIP writing (`WriteZipFromEntries`); `ConvertCBZToWebP` parallel decode/encode via a `TWebPConvertWorker` pool (deterministic output regardless of thread count) |
| `src/upageeditmodel.pas` | In-memory page editing model: `TPageState`, `TChange` (`ckDeleted`/`ckMoved`/`ckEdited`), `PageInsertAt`, `TSaveChangesThread` (edited/inserted pages are saved from their `Data` stream, which wins over the archive entry) |
| `src/uselectioncontroller.pas` | Qt6-safe Explorer-style selection gestures for one list view (`TListSelectionController`: authoritative selection, shift/ctrl maths, deferred re-assert) |
| `src/uselection.pas` | Pure selection-set helpers (`RangeSel`/`ToggleSel`/`UnionSel`/`HasSel`/`SelectionMatches`/`ApplySelection`) |
| `src/uservicebase.pas` | Shared service types, progress callbacks (`TLockedProgress`), `OnlineCpuCount` + `MAX_*_THREADS` caps (8 for WebP/validate, 4 for CBR/merge/batch-edit), `BackupFile`, `ReplaceCBZ`, `CollectCBZFiles`/`CollectCBRFiles` |
| `src/uservicepool.pas` | Shared worker-pool base (`TIndexPool`/`TIndexPoolWorker`: claim counter, stop flag, spawn/join with cancellation, worker ownership) used by the validate/convert/cbr/merge/delete-pages pools |
| `src/uthreadservice.pas` | Background thread wrappers for validate/convert/merge/comicinfo/cbr services (merge/delete-pages carry a `Threads` pool size, default auto) |
| `src/uservicevalidate.pas` | `TValidateService` — Validate + ValidateDeep (`AThreads` per-file decode pool) |
| `src/userviceconvert.pas` | `TConvertService` — batch WebP conversion |
| `src/uservicemerge.pas` | `TMergeService` — chapter-to-volume merge (volumes planned sequentially, built on a `TMergeVolumeWorker` pool, `AThreads` default auto capped at 4) |
| `src/uservicecbr.pas` | `TConvertCbrService` — batch CBR→CBZ conversion (skip-existing + delete-source options); parallel per-file worker pool (`TCbrConvertWorker`, auto capped at 4) |
| `src/uservicecomicinfo.pas` | `TComicInfoService` — scan/remove ComicInfo.xml (parallel per-file removal pool) |
| `src/ucomicinfo.pas` | ComicInfo.xml parsing and generation (`TComicInfo`, `ParseComicInfoXML`, `GenerateComicInfoXML`) |
| `src/usettings.pas` | Persistent INI-based settings store |
| `src/udlgbase.pas` + `.lfm` | Shared dialog chrome + `TSettingsDialog` base class |
| `src/udlgrows.pas` + `.lfm` | Delete rows by range dialog |
| `src/udlgvalidate.pas` + `.lfm` | Validate results dialog; `src/udlgvalidateopts.pas` — options dialog (parallel decode threads) |
| `src/udlgcomicinfo.pas` + `.lfm` | Remove ComicInfo.xml dialog |
| `src/udlgcomicinfoeditor.pas` + `.lfm` | View/edit ComicInfo.xml dialog |
| `src/udlgwebp.pas` + `.lfm` | Convert to WebP dialog |
| `src/udlgcbr.pas` + `.lfm` | Convert CBR to CBZ dialog (skip-existing + delete-source) |
| `src/udlgmerge.pas` + `.lfm` | Merge chapters dialog (parallel-threads spin, persisted) |
| `src/udlgseqbuilder.pas` + `.lfm` | Custom volume sequence builder (zoomable thumbnails) |
| `src/udlgpageview.pas` + `.lfm` | Non-modal floating page-view window (Space in the main form): full-res page with center-anchored zoom + wheel pan |
| `src/udlgpageeditor.pas` + `.lfm` | Modal page editor (double-click a preview page, Edit button, or context menu): resize (aspect lock), colour adjustments (sliders + live preview + grayscale/sepia/invert), split (draggable cut lines, N lines → N+1 pieces); encodes in the original page format via `EncodeIntfImage` |
| `src/uimgsrc.pas` | Internet image search + download (no GUI, all in RAM): `SearchImages` over Openverse / Wikimedia Commons / pasted URL, `DownloadImage`, `ParseOpenverseResults` / `ParseWikimediaResults` (offline-testable), `GuessExtFromURL`; HTTPS via `fphttpclient` + `opensslsockets` |
| `src/udlgaddimage.pas` + `.lfm` | Modal "add image from internet" dialog (Pages menu, preview context menu, toolbar "Add net"): provider combo + query, results list, thumbnail preview, license line, and "Add" which transfers the downloaded bytes to `AddFrontFromStream` |
| `src/ubatchedit.pas` | Pure batch page-edit pipeline (no GUI): `TMultiEditParams` (percent resize / colour adjust / normalized split lines), `ApplyMultiEditToImage` (decode current state → resize → colours → split → encode pieces), `TMultiEditWorker` background thread pool (per-page workers, `AThreads` default auto capped at 4, sequential fallback; RAM-only, Queue-based progress) |
| `src/udlgbatchedit.pas` + `.lfm` | Modal batch-edit dialog (Pages menu, preview context menu, '...' More popup): uniform percent resize, colour sliders with live preview of the first selected page, and split lines (list + spin, N lines → N+1 pieces per page); header shows "N pages → M pieces"; main.pas stages results into the page model on a background thread |
| `src/udlgconvertresults.pas` + `.lfm` | Conversion results summary dialog |
| `src/ufrmjobmonitor.pas` + `.lfm` | Non-modal job progress monitor window |

### Build (Qt6 widget set)

```bash
fpc -MObjFPC -Scghi -O1 -gw3 -gl -l \
  -Fu/usr/lib/fpc/3.2.2/units/x86_64-linux/rtl \
  -Fu/usr/lib/lazarus/lcl/units/x86_64-linux \
  -Fu/usr/lib/lazarus/lcl/units/x86_64-linux/qt6 \
  -Fu/usr/lib/lazarus/components/lazutils/lib/x86_64-linux \
  -Fu/usr/lib/lazarus/packager/units/x86_64-linux \
  -Fu/usr/lib/lazarus/components/freetype/lib/x86_64-linux \
  -Fu$HOME/.lazarus/lib/units/x86_64-linux/qt6 \
  -Fusrc -Fulib \
  -FEbin/debug/x86_64-linux -FUobj/debug/x86_64-linux \
  -dLCL -dLCLqt6 \
  cbzmanager.lpr
```

### Make targets

```bash
make build          # debug build with fpc (Qt6 widget set)
make release        # release build (O3, smart link, strip)
make test           # compile and run FPCUnit test suite (QT_QPA_PLATFORM=offscreen)
make test-compile   # compile test runner only
make test-checks    # compile test runner with -Cr -Co -Ci -Ct -gh (heaptrc) and run offscreen
make man            # lint man page (requires groff)
make install        # install binary, man page, icon, and .desktop entry to /usr
make install-man    # install man page only to $(DESTDIR)$(PREFIX)/share/man/man1
make pkg            # build and install an Arch Linux package
make clean          # remove test build artifacts
```

### Operations to port (from Python reference)

| Operation | Python module | Behaviour | Status |
|-----------|---------------|-----------|--------|
| **validate** | `validate.py` | Check CBZ is a valid ZIP and all images (incl. `.webp`) are readable; per-file decode pool (`--threads N`, GUI options dialog, default one worker per CPU core capped at 8) | ✅ Ported |
| **convert-webp** | `convert.py` | Convert images to WebP (quality 75%) only if smaller, skipping existing `.webp` pages; filter `ComicInfo.xml`; drop non-image entries; rename pages to `page_NNNN.*`; backup originals as `_OLD.cbz` or `--delete`; parallel decode+encode via a worker pool (`--threads N`, GUI spin-edit, default one worker per CPU core capped at 8) | ✅ Ported |
| **merge** | `merge.py` | Merge chapter CBZ (`Title - NNNN.cbz`) into volumes (`Title VNNN.cbz`); auto-calculate CPV `(lowest_chapter-1)/num_volumes` (float, Python-exact) or default **7**; supports `--force`, `--chapters`, `--chapters-per-volume`; volumes built in parallel via a worker pool (`--threads N`, GUI spin-edit, default one worker per CPU core capped at 4) | ✅ Ported |
| **remove-comicinfo** | — | Scan or strip `ComicInfo.xml` from CBZ archives; optional backup | ✅ Ported (GUI) |
| **cbr-to-cbz** | — | Convert CBR (RAR) archives to CBZ entirely in RAM via libarchive (dynamic loading, uwebp pattern); read-only .cbr previews; skip existing targets, optional delete source; files converted in parallel via a worker pool (`--threads N`, GUI spin-edit, default one worker per CPU core capped at 4) | ✅ GUI + CLI (no Python counterpart) |
| **delete-pages** | `delete_pages.py` | Delete pages by 1-indexed position (entries sorted alphabetically); renumber survivors as `page_NNNN.*` | ✅ Ported (GUI, parallel per file) |
| **find-similar** | `find_similar.py` | 64-bit difference hash via PIL; group by Hamming distance (threshold default 10); extract groups | ❌ Out of scope |
| **delete-pages-by-id** | `delete_by_id.py` | Delete entries by `filename.cbz:entry_name.ext` ID (CSV or file); renumber survivors | ❌ Out of scope |

### Common behaviours (all operations)

- **All ZIP operations happen entirely in RAM.** Use `TUnZipper` with `OnCreateStream`/`OnDoneStream` to capture entries into `TMemoryStream`. Use `CollectZipEntries` to read a CBZ into memory and `WriteZipFromEntries` to write a new CBZ. The only disk writes are the final output file and the optional `_OLD.cbz` backup. Never write temp files or extract to disk. **CBR operations obey the same rule** via libarchive (uarchive.pas): the .cbr source is opened read-only, entries decompress into `TMemoryStream` (`CollectCbrEntries`/`ForEachCbrImage`).
- Filter out `ComicInfo.xml` zip entries
- Drop non-image entries (never renumber them as `page_NNNN.ext`); rename the remaining images sequentially as `page_NNNN.*`
- Keep existing `.webp` pages byte-identical during convert unless the caller explicitly re-encodes them; a kept `ComicInfo.xml` does not consume a page number
- Backup originals as `_OLD.cbz` unless `--delete` (or equivalent GUI option) — for CBR the source is kept unless the explicit delete-source option is set
- RAR archives have no central directory: the CBR walkers scan the archive twice (names first for alphabetical ranks, then data)
- **Convert-webp decodes/encodes pages in parallel** (`ConvertCBZToWebP`): a pool of `TWebPConvertWorker` threads claims convertible entries under a lock and writes each result into a per-entry slot, then a sequential pass compacts and renumbers in archive order — so the output is byte-identical for any thread count (0 = CPU cores, capped at 8; each worker holds one full-resolution image in RAM). `DecodeImage`/`IntfImageToWebP` are stateless per call, so workers share nothing but the pool state.
- **Cbr-to-cbz converts files in parallel** (`TConvertCbrService.Convert`): RAR decompression inside libarchive is single-threaded, so the parallel unit is the whole file (read → filter → write → optional source delete). A pool of `TCbrConvertWorker` threads claims file indices under a lock and writes per-file results into their own slots (deterministic order); within-file progress is serialized through `TLockedProgress`. 0 = CPU cores, capped at 4 (every worker holds a whole decompressed archive in RAM). Errors are per-file, never fatal to the batch.
- **Validate decodes pages in parallel** (`ValidateCBZImages`): the per-image checks land in per-source-index slots and are assembled in archive order after the join, so results are identical for any thread count. 0 = CPU cores, capped at 8 (same `TValidateWorker` pool shape as the WebP conversion). File-level errors (unreadable archive, empty ZIP) still surface as a single invalid pseudo-entry.
- **ComicInfo removal runs per file in parallel** (`TComicInfoService.Remove`): `TCbrConvertWorker`-style pool (claim index → `RemoveOne` → own result slot, cap 4); `TLockedProgress` (now in uservicebase) serializes within-file progress for both pools.
- **Merge builds volumes in parallel** (`TMergeService.Merge`): batches are planned sequentially (Python-exact CPV/force/custom-seq logic, preassigned `VNNN` names), then a pool of `TMergeVolumeWorker` threads claims batch indices and writes each volume file (own `TUnZipper`/`TZipper` instances per call); per-batch Wrote flags drive rollback (partial writes included) and source cleanup after the join — byte-identical per volume for any thread count. 0 = CPU cores, capped at 4 (each worker holds a whole volume in RAM).
- **Batch page-edit runs per page in parallel** (`TMultiEditWorker`): workers claim input indices and run the decode → resize → colours → split → encode pipeline into per-index slots; failures abort the batch like the sequential path. 0 = CPU cores, capped at 4, sequential fallback.
- **Single-archive previews decode pages in parallel** (`TPagesThread`, `TPreviewLoader`): the archive is collected once, then workers decode + scale pages (JPEG DCT fast path preserved) into rank slots; the main-thread batch publication is unchanged. Sequential streaming remains for `Threads=1`.
- **Batch delete-pages runs per file in parallel** (`TDeletePagesThread`): pool with per-file result slots aggregated in order after the join; per-file failures never abort the batch. 0 = CPU cores, capped at 4, sequential fallback.

### Merge — documented divergences from the Python reference

The merge port is Python-exact for classification, CPV arithmetic (real
division), volume numbering, batching, page ordering (`sorted(namelist())`),
and rollback. The following divergences are **intentional**:

- **Non-image entries are dropped**, not renumbered as pages (a `credits.txt`
  in a chapter never becomes `page_001.txt`). Same house policy as
  convert/filter. Consequence: padding is computed from the image count.
- **Force below CPV creates a single volume** (e.g. 5 chapters, CPV 7, force →
  1 volume of 5). Python skips entirely even with `--force`.
- **CPV < 1 with volumes present falls back to 7** (e.g. volumes exist and
  the lowest remaining chapter is 1). Python crashes (`ZeroDivisionError`)
  or writes empty volumes.
- **Chapter range** (`ChapterStart`/`ChapterEnd`): a GUI feature; the default
  covers every chapter (start 0), so chapter `0` files (`Series - 0000.cbz`)
  merge like the Python reference does.
- **`.CBZ` glob is case-insensitive** (Python's `*.cbz` glob is case-sensitive).
- **Empty batches produce no volume file** (Python writes an empty CBZ).
- **`GenerateComicInfo.xml` per volume** is a GUI-only option (Python has none).
- Multi-series folders are merged per series (one dialog run per series).

### CBR — divergences and notes

- **CBR support has no Python counterpart.** RAR archives are read via
  libarchive (loaded dynamically like libwebp); when libarchive is missing
  the GUI degrades (no .cbr thumbnails; opening one reports the missing
  dependency) and `cbr-to-cbz` exits 1.
- **CBR previews are read-only** in the main window (RAR cannot be rewritten
  in place): page operations and the stage bar are disabled; the CBR→CBZ
  conversion is the path to editing. `GetFileList` filters by extension, so
  batch operations (validate/convert/merge/comicinfo) never receive `.cbr`.
- **Windows**: the library search tries `archive.dll` (vcpkg) then
  `libarchive.dll`; paths are opened with the wide-character
  `archive_read_open_filename_w` and entry names via
  `archive_entry_pathname_utf8` (LCL strings are UTF-8 on both platforms).

### Page editor — notes

The modal page editor (`udlgpageeditor`) is opened from the preview pane
(double-click a page, the Edit button, or the context menu) and stages its
result into the in-memory model — nothing is written until "Save changes".

- **Replace mode (resize / colour adjust)** keeps the page's slot, `OrigName`
  and name (extension updated when the encoded format changes, e.g.
  GIF/TIFF → PNG).  The encoded bytes go into `TPageState.Data`, which the
  save thread now prefers over the archive entry.
- **Split mode** replaces the page with the first piece and inserts the
  remaining pieces after it (`PageInsertAt`); `FRenumber` + `PageRenumber`
  then rename every visible page `page_NNNN.*`, so all following pages get
  the next sequential names.  Cut lines are added with the "Add line" button
  or by dragging on the preview (a drag with no line nearby creates one);
  OK derives the result from state — any cut line means split, so a skipped
  or failed "Apply split" can never silently fall back to replace mode, and
  OK refuses to close when nothing was changed.
- **Output format** is the page's original (JPEG re-encoded at q92, WebP at
  q75, PNG/BMP lossless); GIF/TIFF have no FPC writer and map to PNG
  (`uimgutil.EncodeExtFor`).  Decoding is magic-byte based app-wide, so the
  renamed extension is purely cosmetic.
- **CBR previews are read-only**: the editor entry points are gated by
  `IsReadOnlyPreview`, like every other page operation.
- **Add image from internet** (`udlgaddimage` + `uimgsrc`): inserts a
  web-sourced image as the new first page. The dialog searches Openverse or
  Wikimedia Commons (free, key-less search APIs) or accepts a pasted image
  URL, downloads the chosen bytes, and stages them via the shared
  `AddFrontFromStream` helper (same path as the local "Add front" file
  action) — `IsReadOnlyPreview`-gated and committed only through the stage
  bar.  Network is `fphttpclient` + `opensslsockets`; Openverse is
  rate-limited for anonymous use (surfaced as a clear error).
- The zoom debounce timer rebuilds the page thumbnails from `FPages`
  (visible pages) instead of the `FPagePreviews` cache, which is no longer
  index-aligned with the page list after edits/splits (also fixes the
  pre-existing insert-front misalignment).
- Edited/split thumbnails are appended to `FPagePreviews` (the cache owns
  them); Revert/Close simply drop them, so no ownership surgery is needed.

### Headless (CLI) mode

The same binary acts as a CLI when the first argument is a known command
(`validate`, `convert-webp`, `merge`, `cbr-to-cbz`, `--help`, `--version`).
The headless branch in `cbzmanager.lpr` runs before any *explicit* widgetset
initialization, but the LCL widgetset is set up by the `Interfaces` unit
while the program loads; on a machine with no X/Wayland session Qt aborts
there (exit 134), so `src/uheadlesscmd.pas` — listed before `Interfaces` in
the uses clause — selects the offscreen Qt platform for CLI runs during unit
initialization.  The Lazarus CI smoke test runs the release binary with no
`DISPLAY`/`QT_QPA_PLATFORM` to catch a regression.  Implementation:
`src/uclimode.pas` (`RunHeadless`) and `src/uheadlesscmd.pas`
(`IsHeadlessCommand` + the platform setup); tests:
`tests/test_uclimode.pas`.

```bash
cbzmanager validate <dir> [--threads N]   # ValidateDeep over *.cbz
cbzmanager convert-webp <dir> [--delete] [--threads N]  # Python defaults: q75, only-if-smaller, strip ComicInfo, renumber
cbzmanager merge <dir> [--delete] [--force] [--chapters N1,N2] [--chapters-per-volume N] [--threads N]
cbzmanager cbr-to-cbz <dir> [--delete] [--threads N]  # convert CBR archives; skip existing targets, keep source by default
```

- Flags may precede or follow the directory (argparse tolerance).
- Exit codes: 0 success/benign no-op, 1 runtime error, 2 usage error
  (mirrors the Python CLI; mutual exclusion of `--chapters` and
  `--chapters-per-volume` returns 1 like the reference).
- `merge` runs one `TMergeService.Merge` per series found (sorted, like
  the Python `all_series` loop) with `ChapterStart=0`, `ChapterEnd=MaxInt`,
  no ComicInfo generation, `AThreads` from `--threads` (0 = auto, cap 4).
- `cbr-to-cbz` exits 1 with an explanatory message when libarchive is
  unavailable at runtime.
- Differential verification against the CLI: regenerate the fixture
  script (see git history for `diffcli.py`) or re-run the FPCUnit suite.

## Tests

29 `test_*.pas` files in `tests/` (28 test units + the shared `test_helpers.pas`) plus `testrunner.pp`. Run with `make test`.
| Test file | Coverage |
|-----------|----------|
| `tests/testrunner.pp` | Test runner |
| `tests/test_helpers.pas` | Shared test utilities (`CreateMinimalPNGStream`, `CreateNoisePNGStream`, `ZipFilesEqual` — archive comparison by entry content, immune to ZIP write timestamps) |
| `tests/test_uzipeditor.pas` | ZIP read/write, image counting, entry filtering, CBR walking/decoding/conversion (zip-format `.cbr` fixtures; real-RAR test guarded on `rar` availability), parallel-WebP determinism (threads 1 vs 4 → byte-identical) |
| `tests/test_uservicevalidate.pas` | Validate + ValidateDeep services (threads=1 vs 4 → identical per-image checks) |
| `tests/test_uclimode.pas` | Headless CLI argument parsing and dispatch (incl. `--threads`) |
| `tests/test_uservicemerge.pas` | Merge service classification, CPV calc, batching, force mode, parallel-volume determinism (threads 1 vs 4 → byte-identical) |
| `tests/test_uservicecomicinfo.pas` | ComicInfo scan/remove service (threads=1 vs 4 → identical archives, backup under pool) |
| `tests/test_ucomicinfo.pas` | ComicInfo XML parse/generate round-trip |
| `tests/test_udlgseqbuilder.pas` | Sequence builder preview and sequence logic |
| `tests/test_udlgpageview.pas` | Floating page-view dialog page loading |
| `tests/test_upageeditmodel.pas` | Page edit model (delete, reorder, renumber, insert-at, save Data precedence) |
| `tests/test_uimageedit.pas` | Page-editor ops: colour pipeline, resample, split, encode round-trips |
| `tests/test_ubatchedit.pas` | Batch page-edit pipeline: param neutrality, percent resize, colours, split pieces, ext mapping, worker decode + Data-precedence, pool progress monotonicity (explicit Threads=4) |
| `tests/test_uselection.pas` | Selection-set helpers: RangeSel/ToggleSel/UnionSel/HasSel (order, dedupe, reversal) |
| `tests/test_udlgbatchedit.pas` | Batch-edit dialog .lfm streaming + ExtractParams round-trip |
| `tests/test_uimgsrc.pas` | Offline tests for `uimgsrc`: Openverse/Wikimedia JSON parsing, URL provider, ext guessing |
| `tests/test_uthreadservice.pas` | Service-thread progress plumbing (Synchronize-based dispatch; regression for the WebP-conversion crash) + delete-pages pool determinism (threads 1 vs 4 → identical archives) |
| `tests/test_mainform.pas` | Main-form streaming smoke test: every handler named in `main.lfm` exists after `TfrmMain.Create` (regression for the `OnSelectItem` crash) |
| `tests/test_uloaderthread.pas` | Thumbnail loader/coordinator behaviour (cancellation, batch ownership, an end-to-end `TPagesThread` run asserting every page is published before the coordinator is Finished, and that a terminating worker leaves `Flush` promptly) |
| `tests/test_uselectioncontroller.pas` | Selection gestures: plain/Ctrl/Shift/Ctrl+Shift/empty clicks, native-focus sync, `SelectOnly`, `ResetAll` |
| `tests/test_uthumbview.pas` | Thumbnail strips (clamp, prepare, cache/model loads, Gone skipping) and the zoom controller (range order, clamped steps, debounce + render floor, wheel) |
| `tests/test_udlgcbr.pas`, `tests/test_udlgvalidate.pas`, `tests/test_udlgvalidateopts.pas`, `tests/test_udlgcomicinfoeditor.pas`, `tests/test_udlgmerge.pas`, `tests/test_udlgpageeditor.pas`, `tests/test_udlgwebp.pas` | Dialog `.lfm` streaming / options round-trips |
| `tests/test_userviceconvert.pas` | Batch WebP conversion service (threads=1 vs 4 → identical archives by content) |
| `tests/test_uservicecbr.pas` | Batch CBR→CBZ service (threads=1 vs 4 → identical archives by content, skip-existing, delete-source) |

Test data is generated dynamically in `test_helpers.pas`. No fixtures in the
repository.

## Architecture highlights (main.pas)

- **Two-pane UI**: left `LVFiles` (file browser with first-page thumbnails), right `LVPages` (page preview/editor).
- **Threading**: all heavy I/O on background threads (`TLoadThread`, `TPagesThread`, `TSaveChangesThread`, service threads). Progress reported via `TThread.Queue`.
- **Page editing model** (`upageeditmodel.pas`): `FPages` (working state), `FBaseline` (open-time snapshot for revert), `FChanges` (linear log for undo). Stage bar appears when changes are pending.
- **Thumbnail cache**: `TLazIntfImageList` instances at 320×400 resolution. Zoom slider rebuilds icons on-the-fly via `RebuildThumbs` with debounce.
- **Job Monitor** (`ufrmjobmonitor.pas`): non-modal floating window with progress bar, task label, elapsed time, and scrolling log.
- **Page View** (`udlgpageview.pas`): non-modal floating window opened with Space in the main form; shows the selected page extracted full-res from disk via `GetImageAsIntfImage`, with the same wheel zoom/pan as the sequence builder preview (center-anchored Ctrl+wheel zoom, wheel pan top-to-bottom, shift+wheel pan left/right).
- **Settings persistence** (`usettings.pas`): INI file in `GetAppConfigDir`, survives between dialog runs.

## Python CLI reference (`porting/cbz_manager/` — not tracked)

The reference implementation is excluded from version control; the paths below
only exist in a working copy that still has it. The quick-start commands are
kept for that case.

Use the Python project to verify behaviour when porting.

### Quick start

```bash
cd porting/cbz_manager
uv sync
uv run cbz-manager validate <dir>
uv run cbz-manager convert-webp <dir> [--delete]
uv run cbz-manager merge <dir> [--delete] [--force] [--chapters N,N] [--chapters-per-volume N]
uv run cbz-manager <dir> delete-pages --pages "3,5-20"
uv run cbz-manager <dir> find-similar --output ./out [--threshold 10]
uv run cbz-manager <dir> delete-pages-by-id --ids "f.cbz:p.png" [--delete]
```

### Development (Python)

```bash
uv run pytest                  # all tests
uv run pytest tests/test_X.py  # single test file
uv run ruff check src tests    # lint (line-length 100, target py310)
```

Full detail in `porting/cbz_manager/AGENTS.md`.

