<p align="center">
  <img src="web/public/icon.svg" alt="cbzmanager" width="128">
</p>

# cbzmanager server

Manages a library of CBZ and CBR comics from the browser, on port 7777: one
executable, or a container. It replaces the [desktop app](../src/README.md) in
this repository.

- **Library**: one folder with a subfolder per series; single folders can be
  opened too. Thumbnails, search.
- **Reader**: goes on where you stopped, on any device. Every series has its own
  direction: right to left, left to right, or one endless strip, which webtoons
  get by themselves. Two pages side by side if you like.
- **Reading apps**: the library as an OPDS catalogue, to read page by page or
  download.
- **Operations**: validate, WebP, CBR to CBZ, `ComicInfo.xml`, page deletion,
  chapters into volumes (fixed number, own sequence, or covers recognised),
  also for many series from one page; WebP also for the whole library, at once or
  at night, only where it is still to do.
- **Repeated pages**: notices of the translators, blank pages and chapters
  downloaded twice, found in every series and deleted from all its files at once.
- **Health**: damaged files with what happened and what to do, missing numbers, possible copies, old backups.
- **File names**: a whole folder renamed to `Series V001`, `Series - 0001` or
  `Series - 0001 - Title`, after a preview; the old names can be given back.
  Whole volumes named as chapters become `Series V001`, all or only the chosen ones.
- **Page editor**: order, size, colours, cuts, pages replaced or added from the
  computer, covers from the internet (AVIF becomes WebP).
- **Assembly table**: several archives of a series side by side; drag pages from
  one to another, divide one in two, and save everything together.
- **Recipes**: borders cut, deeper blacks, yellowing removed, double pages
  divided, large pages reduced; set on one page, checked on a few, applied to all.
- **Shelf**: the volumes as spines, as thick as their pages, with the gaps to fill.
- **Map of the space**: which series take the most, and which have heavy pages.
- **Series covers**: the series that begin without a cover, with one proposed for each from AniList,
  MangaDex or Open Library; you tick the good ones and save them together.
- **Matching covers**: covers in one style for the volumes that begin without one.
- **Similar pages**: from one page of credits or advertisements to all those like
  it in the series, also when they are not the same file.
- **Two versions compared**: page over page, then the better file of each number.
- **Background work**: a queue that survives restarts, and night analysis that
  only reads and suggests.
- **Folders**: rename a whole series or move it to the trash, from the library or
  from its page; progress, direction and what can be undone go along.
- **On a phone**: a menu at the bottom, actions in panels that rise from it, a
  reader that fills the screen (tap the sides or swipe to turn, tap the middle
  for the controls). Hold a cover or a page to select.
- **Trash**: originals can be restored for 30 days.

## Install

### Executable

Download the package for your system from the
[releases](https://github.com/Nihmar/cbzmanager/releases) named "cbzmanager
server". It needs nothing else to run; with libwebp installed WebP conversion is
3 to 5 times faster.

```bash
tar xzf cbzmanager-server-*-linux-x86_64.tar.gz
cd cbzmanager-server-*/
./cbzmanager -library ~/Comics
```

To build it instead, with Go 1.27 and Node 24:

```bash
cd server/web && npm ci && npm run build
cd .. && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o cbzmanager .
```

Open <http://localhost:7777>. The password is printed once, on the first start;
`CBZMANAGER_PASSWORD` sets another at any start.

| Option | Meaning |
|--------|---------|
| `-library DIR` | folder with one subfolder per series; repeatable, remembered |
| `-allow DIR` | other folder that may be opened from the browser (default: your home) |
| `-data DIR` | index, settings and queue (default `~/.config/cbzmanager/server`, or `CBZMANAGER_DATA`) |
| `-listen ADDR` | default `:7777`, on every interface |

To start it with the computer, on Linux:

```bash
install -D cbzmanager ~/.local/bin/cbzmanager
install -D -m 644 cbzmanager.service ~/.config/systemd/user/cbzmanager.service  # then set the library in it
systemctl --user enable --now cbzmanager
loginctl enable-linger            # also when nobody is logged in
journalctl --user -u cbzmanager   # shows the password of the first start
```

### Docker

Set the comics folder and the user in [`compose.yaml`](compose.yaml), then:

```bash
docker compose up -d --build
docker compose logs   # shows the password of the first start
```

## Access from other devices

The server speaks plain HTTP behind one password. Use it at home or through a
VPN such as Tailscale, where it answers on `http://<name-of-the-computer>:7777`.
**Do not open the port to the internet.** To answer only on Tailscale, listen
on its address: `-listen 100.x.y.z:7777`.

### Android app

[`android/`](../android/) is a small app that opens this interface on the whole
screen, without the bars of the browser. It works over plain HTTP too.

### Reading apps

Any app that knows OPDS catalogues can use `http://<name-of-the-computer>:7777/opds`
(the address is in Settings too), with any user name and the password of the
server. What is read in an app is not reported back to the server.

## Where files go

- Archives are built and checked in memory; the original then moves to
  `.cbzmanager-trash`, on the same disk, before the new file is written. After a
  crash the next start puts back whatever was interrupted.
- The trash is emptied after 30 days, or beyond a size you choose, in Settings.
- The data folder can be deleted: the library is indexed again, but settings,
  password, queue, unsaved edits, the places reached in reading and the list of
  what is in the trash are lost.
- Memory: the limit in Settings (2 GB) must leave room for the largest archive
  twice.

## Command line

```bash
cbzmanager validate DIR
cbzmanager convert-webp DIR [--delete]
cbzmanager merge DIR [--chapters 7,8,6 | --chapters-per-volume N] [--force] [--delete]
cbzmanager cbr-to-cbz DIR [--delete]
```

Same commands, output and exit codes as the desktop app (0 done, 1 something
failed, 2 wrong usage). Differences: originals go to the trash instead of
`_OLD.cbz`, `--delete` removes them for good, and `validate` fails a file with
any damaged page. In a container: `docker compose exec cbzmanager cbzmanager
validate /library/Series`.

## Development

```bash
cd server/web && npm run dev      # UI, next to a running server
cd server && go vet ./... && go test -race ./...
CBZMANAGER_LAZARUS=/path/to/desktop/cbzmanager go test -run Lazarus ./...
```
