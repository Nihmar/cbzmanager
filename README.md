<p align="center">
  <img src="server/web/public/icon.svg" alt="cbzmanager" width="128">
</p>

# cbzmanager

Manages a library of CBZ and CBR comics from the browser. It is a small server
for your PC or NAS: one executable, or a Docker container, on port 7777.

[Download](https://github.com/Nihmar/cbzmanager/releases) ·
[Guide](server/README.md) ·
[Project site](https://nihmar.github.io/cbzmanager/)

## What it does

- **Library**: one folder with a subfolder per series, with covers, search and a
  reader that remembers where you stopped. It works from a phone or a tablet
  too, and reading apps can use the library through OPDS.
- **Validate**: finds damaged archives and pages, and lists what needs attention.
- **Convert**: pages to WebP when that makes them smaller, and CBR to CBZ.
- **Merge chapters into volumes**: by a fixed number, by your own sequence, or
  where a volume cover is recognised; also for many series from one page.
- **Rename files**: a whole folder to standard names, with a preview and a way
  back.
- **Edit pages**: order, size, colours, cuts, and covers from nine image sources
  on the internet.
- **ComicInfo.xml**: edit it, for one file or many, or remove it.
- **Work in the background**: a queue that survives restarts. At night it only
  reads and suggests; changing a file always takes a click of yours.
- **Go back**: originals move to a trash and can be restored for 30 days.

The interface is in English and Italian.

## Start it

**Executable.** Download the package for your system from the
[releases](https://github.com/Nihmar/cbzmanager/releases) named
"cbzmanager server". On Linux:

```bash
tar xzf cbzmanager-server-*-linux-x86_64.tar.gz
cd cbzmanager-server-*/
./cbzmanager -library ~/Comics
```

**Docker.** Set the comics folder in
[`server/compose.yaml`](server/compose.yaml), then:

```bash
cd server
docker compose up -d --build
docker compose logs   # shows the password
```

Open <http://localhost:7777>. The password is shown once, on the first start.

> The server speaks plain HTTP behind one password. Use it at home or through a
> VPN such as Tailscale, and do not open its port to the internet.

The [guide](server/README.md) covers the options, starting with the computer,
access from other devices, where files go, and the command line.

## Command line

The same executable works without the browser:

```bash
cbzmanager validate DIR
cbzmanager convert-webp DIR [--delete]
cbzmanager merge DIR [--chapters 7,8,6 | --chapters-per-volume N] [--force] [--delete]
cbzmanager cbr-to-cbz DIR [--delete]
```

## In this repository

| Folder | What it is | Status |
|--------|------------|--------|
| [`server/`](server/README.md) | Go server with a Svelte interface | **Current**: new features go here |
| [`src/`](src/README.md) | Lazarus desktop app for Linux and Windows | Earlier version; the reference for how operations behave |
| [`flutter/`](flutter/README.md) | Flutter app for Android, Linux and Windows | Earlier version |

The two earlier apps are still available in
[release 0.1.1](https://github.com/Nihmar/cbzmanager/releases/tag/v0.1.1).

## Development

```bash
cd server/web && npm ci && npm test && npm run build   # the interface, embedded in the server
cd .. && go vet ./... && go test -race ./...
go run . -library ~/Comics
```

It takes Go 1.27 and Node 24. [`AGENTS.md`](AGENTS.md) lists the files, the
decisions behind them and the rules for commits.

## License

MIT — see [LICENSE](LICENSE).
