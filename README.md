# Lyrebird

Self-hosted music streaming server. One binary, one config, no bloat.

- Local-first library: point at a folder, get a music server
- Lyrics with line-by-line highlighting (LRC + embedded USLT)
- Multi-user playlists and personal state (favorites, play history, top artists)
- FLAC, MP3, Opus, M4A served via plain HTTP range requests
- Sync-ready API for a future Kotlin client

**Status:** M0 complete (scaffold, config loader, SQLite, `/healthz`).
Not yet usable for playback — milestones M1–M5 land the scanner, auth,
player, and admin UI.

## Quick start (Docker)

> Published image arrives with the first release (v0.1.0), after the core
> feature set is working — see [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).
> Until then, build from source.
```bash
# 1. grab the example files
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/config.example.yml
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/docker-compose.yml.example
mv config.example.yml config.yml
mv docker-compose.yml.example docker-compose.yml

# 2. edit config.yml and docker-compose.yml
#    - point ./music at your library
#    - point data_dir at ./data (or anywhere writable)

# 3. bootstrap admin (first boot only)
export ADMIN_PASSWORD=$(openssl rand -base64 24)
echo "admin password: $ADMIN_PASSWORD"

# 4. run
mkdir -p data
sudo chown -R 65532:65532 data        # distroless nonroot UID
docker compose up -d