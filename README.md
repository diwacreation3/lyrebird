# Lyrebird

[![CI](https://github.com/diwacreation3/lyrebird/actions/workflows/ci.yml/badge.svg)](https://github.com/diwacreation3/lyrebird/actions/workflows/ci.yml)
[![License: AGPL v3](https://img.shields.io/badge/License-AGPL_v3-blue.svg)](https://www.gnu.org/licenses/agpl-3.0)

**Self-hosted music streaming — one binary, one config, no bloat.**

A local-first music server that serves your library to any browser or device
on your network. Built for people who want a beautiful, working player, not
a homelab platform with a music feature bolted on.

[Quick start](#quick-start) · [Features](#features) · [Docs](#documentation) · [Sync API](docs/SYNC.md) · [Development](docs/DEVELOPMENT.md) · [Branding](docs/BRANDING.md)

## What it is

Point Lyrebird at a folder of audio files and get:

- **A library** — scanned, indexed, searched (FTS5)
- **A web player** — a listening room, synced lyrics, album-color-reactive UI, 5 themes
- **Personal state** — playlists, favorites, play history, top artists, resume positions
- **An admin panel** — user management, track metadata edit, cover upload, library upload, scan trigger, duplicate detection
- **A sync API** — for a future Android client (see [`docs/SYNC.md`](docs/SYNC.md))

No video, no DLNA, no plugins, no transcoding. FLAC / MP3 / Opus / M4A served
as-is via HTTP range requests.

## Quick start (Docker)

~~~bash
# 1. grab the example files
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/config.example.yml
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/docker-compose.yml.example
mv config.example.yml config.yml
mv docker-compose.yml.example docker-compose.yml

# 2. edit config.yml and docker-compose.yml — point ./music at your library

# 3. bootstrap admin (first boot only)
export ADMIN_PASSWORD=$(openssl rand -base64 24)
echo "admin password: $ADMIN_PASSWORD"

# 4. run
mkdir -p data && sudo chown -R 65532:65532 data
docker compose up -d
~~~

Open <http://localhost:3699>, log in as `admin` with the password from step 3.

Other deployment paths — Windows portable `.exe`, reverse proxy (Caddy / nginx),
backups — see [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md).

## Features

- **Library** — walks your music folder, reads tags, extracts lyrics and covers, FTS5 search
- **Listening Room** — big cover, ambient color spill behind it, synced LRC lyrics, next-up card, queue, transport
- **Themes** — Dusk, Nocturne, Velvet, Studio, Daylight + album-color-reactive accent
- **Playlists & favorites** — create, reorder, add-while-listening (⊕ popover with checkmarks)
- **Play history & top artists** — deduped recent plays, threshold-filtered artist counts
- **Resume positions** — continue where you left off on any device (via the same account)
- **Lyrics** — LRC sidecar + embedded USLT/TXXX + optional LRCLIB enrichment (opt-in)
- **Admin** — user CRUD (15-user cap), track edit (locked against rescans), cover upload, library upload, scan trigger, duplicate detection
- **Sync API** — change_log + manifest + changes + head, bearer auth — ready for mobile clients
- **QR connect** — the login page shows a QR that a mobile client can scan to add the server

## Configuration

All configuration is in `config.yml`. See
[`config.example.yml`](config.example.yml) — every option with its default
and a comment.

Every key can be overridden by env var: `LYREBIRD_<SECTION>_<KEY>` (e.g.
`LYREBIRD_SERVER_LISTEN=127.0.0.1:9999`).

## Documentation

| Doc | What |
|---|---|
| [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) | Docker, Windows, reverse proxy, backups, recovery |
| [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) | Dev setup, building, testing, milestones |
| [`docs/SYNC.md`](docs/SYNC.md) | The Kotlin/desktop sync contract |
| [`docs/BRANDING.md`](docs/BRANDING.md) | Logo brief — reference for a proper mark |
| [`CHANGELOG.md`](CHANGELOG.md) | Release notes |

## Deployment

- **Docker** — `docker compose up -d` — [Quick start](#quick-start)
- **Windows** — download the release zip, edit `config.yml`, run `lyrebird.exe` — [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md#windows-portable-exe)
- **Reverse proxy** — Caddy and nginx examples — [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md#reverse-proxy)
- **Backups & recovery** — [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md#backups)

Container images for linux/amd64 and linux/arm64 are published on every
tagged release to both registries (identical, pick whichever you prefer):

- **Docker Hub** — [`diwacreation3/lyrebird`](https://hub.docker.com/r/diwacreation3/lyrebird)
- **GitHub Container Registry** — [`ghcr.io/diwacreation3/lyrebird`](https://github.com/diwacreation3/lyrebird/pkgs/container/lyrebird)

## Contributing

Issues and pull requests are welcome. For substantive changes, open an issue
first so we can agree on scope. See [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md)
for setup and testing.

## License

**AGPL-3.0-or-later** — see [`LICENSE`](LICENSE).

**Why AGPL?** Lyrebird is meant for personal and household use — not SaaS.
The 15-user cap (admin + 14 others) is a policy signal: this is a tool for
you and your people, not for building a music-streaming business. AGPLv3 §13
closes the SaaS loophole that GPLv2 leaves open — if you fork Lyrebird,
remove the cap, and run it as a public service, you must publish your source
to your users. Fork it, change anything, self-host — but don't turn it into
a business.

## Acknowledgements

- [Navidrome](https://github.com/navidrome/navidrome), [Jellyfin](https://jellyfin.org/) — self-hosted music servers that came before
- [SvelteKit](https://kit.svelte.dev/), [Tailwind CSS](https://tailwindcss.com/), [Fraunces](https://fonts.google.com/specimen/Fraunces)
- [dhowden/tag](https://github.com/dhowden/tag) — audio tag parsing
- [LRCLIB](https://lrclib.net/) — synced lyrics provider
- All [contributors](https://github.com/diwacreation3/lyrebird/graphs/contributors)