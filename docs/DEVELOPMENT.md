# Development

## Prerequisites

Install on the **Windows host** (not inside WSL — we use Git Bash):

- **Go 1.26.4+** — must be on Windows PATH (`go version` should work in Git Bash)
- **Git for Windows** (provides Git Bash)
- **Node 22+** — needed for the Svelte frontend build (matches CI's Node version)
- **Docker Desktop** — optional; needed only to build the image locally.
  Published images go to Docker Hub and ghcr on every tagged release
  (see [Releasing](#releasing)).

## Clone and run

~~~bash
git clone https://github.com/diwacreation3/lyrebird.git
cd lyrebird

cp config.example.yml config.yml
# edit config.yml — set library.music_root and data_dir

go run ./cmd/server --config config.yml
~~~

In another terminal:

~~~bash
curl http://localhost:3699/healthz
# {"ok":true,"version":"0.1.0"}
~~~

## Building the web UI

The Go server embeds the SvelteKit build into the binary. You must build
the web app once (and again after any `web/` change) before `go build`:

~~~bash
cd web
npm ci        # first time only
npm run build
cd ..
~~~

Without `web/build/`, `go build ./cmd/server` fails with
`pattern all:build: no matching files found`. Run the web build first.

## Build the binary

~~~bash
go build -o bin/lyrebird.exe ./cmd/server
./bin/lyrebird.exe --config config.yml
~~~

## Test

~~~bash
go test ./... -count=1
go vet ./...

# frontend
cd web
npm run check
npm run build
cd ..
~~~

## Env overrides

Any config key can be overridden with `LYREBIRD_<SECTION>_<KEY>`:

~~~bash
LYREBIRD_SERVER_LISTEN=127.0.0.1:9999 \
LYREBIRD_LOGGING_LEVEL=debug \
  ./bin/lyrebird.exe --config config.yml
~~~

Special bootstrap secret (first boot only):
- `ADMIN_PASSWORD` — creates the admin account; ignored on subsequent boots
- `ADMIN_PASSWORD_FILE` — path to a file containing the password

## Container build (optional, local)

If you have Docker Desktop, verify the image locally:

~~~bash
docker build -t lyrebird:dev .
docker run --rm -p 3699:3699 \
  -e ADMIN_PASSWORD=dev \
  -v $(pwd)/config.yml:/etc/lyrebird/config.yml:ro \
  -v $(pwd)/music:/music:ro \
  -v $(pwd)/data:/data \
  lyrebird:dev
~~~

Note: the distroless image runs as UID 65532. On Docker Desktop for Windows,
volume permissions are generally lenient; on a Linux host you may need
`sudo chown -R 65532:65532 data`.

## Milestones

Development is milestone-based: one branch per milestone, `--no-ff` merge
to `main`, one annotated tag on the merge.

- **M0** — scaffold, config loader, SQLite, `/healthz`
- **M1** — scanner, tags, FTS5, lyrics extraction
- **M2** — admin auth, sessions, streaming, covers
- **M3** — SvelteKit web player, lyric highlight
- **M4** — playlists, favorites, play history, top artists, play reporting, resume positions, mobile responsive
- **M5** — admin panel (users, track edit, cover upload, library upload, scan trigger, duplicates)
- **M6** — sync API (`change_log`, `changes`, `manifest`, `head`) + bearer auth + QR connect + SYNC.md

Released as **v0.1.0** after M6.

## Releasing

Releases are driven by git tags. CI publishes container images on tag push;
nothing is published from `main` pushes directly.

### One-time setup (maintainer)

Create two GitHub repository secrets at
**Settings → Secrets and variables → Actions → New repository secret**:

- `DOCKERHUB_USERNAME` — your Docker Hub username
- `DOCKERHUB_TOKEN` — a Docker Hub [access token](https://hub.docker.com/settings/security)
  with Read & Write permission

The ghcr side uses the automatic `GITHUB_TOKEN` — nothing to set up there.

If the Docker Hub secrets are missing, the `image` job fails on tag push
(the `test` job still runs — you'll see the failure clearly on the Actions
tab; fix secrets and re-push the tag).

### Release flow

1. Make sure `main` is green and contains the release.
2. Update `CHANGELOG.md` — add a new section at the top for the version
   being released, with the date.
3. Commit the changelog entry on `main`.
4. Tag on `main`:
   ~~~bash
   git checkout main && git pull
   git tag -a v0.1.0 -m "v0.1.0 — first public release"
   git push origin v0.1.0
   ~~~
5. Watch the Actions tab — the `image` job builds and pushes to **both**
   registries simultaneously:
   - Docker Hub: `diwacreation3/lyrebird:{latest,v0.1.0,0.1}`
   - ghcr: `ghcr.io/diwacreation3/lyrebird:{latest,v0.1.0,0.1}`
6. Verify both pull unauthenticated:
   ~~~bash
   docker pull diwacreation3/lyrebird:v0.1.0
   docker pull ghcr.io/diwacreation3/lyrebird:v0.1.0
   ~~~
7. Create a GitHub Release at the tag — paste the CHANGELOG section as the
   release notes.

### The `release` branch (optional)

The `release` branch publishes `:edge` builds (pre-tag snapshots from
`main`):

~~~bash
git branch release main
git push -u origin release
~~~

Every push to `release` publishes `:edge` (both registries) — but not
`:latest` or version tags. Merge `main` → `release` when you want to
advance edge.

### Version conventions

- `v0.1.0`, `v0.2.0`, `v1.0.0` — annotated tags on `main`
- Breaking changes bump minor for `0.x` (semver convention), major after `1.0`
- No `-rc` / `-beta` suffixes for v0.1.0 — ship and iterate via patch releases