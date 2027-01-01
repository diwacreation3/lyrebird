# Changelog

All notable changes to Lyrebird will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-26

First public release. Lyrebird is a self-hosted music streaming server for
household use — point it at a folder of audio files and get a web player,
admin panel, and sync API.

### Added

**Library & playback**
- Scanner: walks music folder, reads tags (mp3 / opus / m4a / flac), extracts covers, lyrics (embedded USLT/TXXX + LRC sidecar), SHA-256 `content_hash`
- FTS5 full-text search across title / artist / album
- HTTP range-request streaming of original audio — no transcoding
- Resume positions per user per track (continue on another device)

**Web player (SvelteKit SPA, embedded in the binary)**
- Listening Room: large cover, ambient color spill driven by album art, synced lyrics with active-line highlight, next-up card, queue
- 5 themes (Dusk / Nocturne / Velvet / Studio / Daylight) + album-reactive accent color
- Playlists (create, rename, delete, reorder, add-while-listening via ⊕ popover)
- Favorites
- Play history (deduped per track), top artists
- Media Session integration (OS lock-screen / media keys)
- Mobile responsive layout

**Admin panel**
- User management (create / delete / reset password; 15-user cap; single admin, no role changes)
- Track metadata edit — locked against rescan overwrite
- Cover upload + revert-to-disk
- Library upload (audio file → `_uploads/` → auto-scan)
- Scan trigger
- Duplicate detection (exact `content_hash` matches) + move-to-trash (`data_dir/trash`)

**Auth & API**
- Argon2id password hashing
- Session cookies (web) + bearer tokens (mobile)
- `Authorization: Bearer <token>` accepted everywhere; login response returns `session_token` when `X-Client: mobile`
- `GET /api/v1/info` — public discovery (name, version, sync_contract_version, default_port 3699, base_url, capabilities)
- `GET /api/v1/connect/qr.png` — auto-generated QR of server base URL
- QR + URL shown on the login page and settings page for mobile-app connect

**Sync API (for the future Kotlin client — see `docs/SYNC.md`)**
- `change_log` table + triggers on `tracks` / `track_cover` / `track_lyrics` (skip no-op updates)
- `GET /api/v1/sync/head` — current change_log head seq
- `GET /api/v1/sync/manifest` — paginated snapshot of live tracks with `content_hash` + `locked`
- `GET /api/v1/sync/changes` — deduped delta stream (`since` + `limit`), full track payload inline for upserts, tombstones for deletes
- `docs/SYNC.md` — full contract

**Enrichment (opt-in)**
- LRCLIB lyrics fetch (bulk CLI + per-track API + room button)
- Configurable via `enrichment.lyrics_provider`

**Operator**
- Config file (YAML, strict key validation)
- Env var overrides (`LYREBIRD_<SECTION>_<KEY>`)
- Docker image (linux/amd64 + linux/arm64) — published to Docker Hub and ghcr
- Windows portable `.exe` — planned for v0.1.x (Docker Desktop on Windows works today)
- `/healthz` endpoint
- Reverse-proxy support (`X-Forwarded-Proto` / `X-Forwarded-Host` for QR + `base_url`)

**Docs**
- README with quick start
- `docs/DEPLOYMENT.md` — Docker, Windows, reverse proxy, backups, admin recovery
- `docs/DEVELOPMENT.md` — dev setup, testing, releasing
- `docs/SYNC.md` — Kotlin sync contract
- `docs/BRANDING.md` — logo brief for contributors
- `config.example.yml` — every option documented
- `docker-compose.yml.example`

### Known limitations

- No transcoding — original files served as-is. FLAC over slow WAN is heavy.
- Single admin (bootstrap); user accounts are read-only consumers.
- No push notifications for library changes (polling).
- 15-user cap — policy signal for household use, see LICENSE.
- Artist / album browse pages not implemented (flat library view).
- Word-level lyric highlight not rendered (parsed only).
- No gapless playback.

### Security

- AGPL-3.0-or-later license (network-use copyleft — SaaS forks must publish source)
- Argon2id password hashing
- HttpOnly, SameSite=Lax session cookies
- Session tokens hashed in DB (sha256)
- Bearer tokens are the same session tokens (no separate auth path)
- Fail-closed on invalid bearer + valid cookie
- Manual metadata lock protects edited rows from scanner overwrite

[0.1.0]: https://github.com/diwacreation3/lyrebird/releases/tag/v0.1.0