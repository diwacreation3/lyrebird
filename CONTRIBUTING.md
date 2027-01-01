# Contributing to Lyrebird

Thanks for considering a contribution. This is a small, opinionated project
— please read this page before opening a PR.

## Scope

Lyrebird is a **self-hosted music streaming server for household use**.
That scope shapes what we accept:

**In scope**
- Playback, library, search, playlists, favorites, history, resume positions
- Web player UX and themes
- Admin tools (users, track editing, uploads, scanning, duplicates)
- Sync API for mobile / desktop clients
- Documentation, translations, bug fixes, performance

**Out of scope** (please don't open PRs for these)
- Video, DLNA, plugin systems
- Server-side transcoding (audio is served as-is; range requests only)
- Analytics, telemetry, usage tracking of any kind
- Features that only make sense for a multi-tenant SaaS (billing, org
  accounts, multi-admin role systems, per-tenant branding)
- Public playlist sharing, feeds, recommendations — this is a personal
  library server, not a social platform

If in doubt, [open an issue](../../issues/new) first and ask.

## Before you start

- **Small fixes** (typos, one-line bugs, doc improvements) — just open a PR
- **Anything larger** (new feature, refactor, behavior change) — open an
  issue first so we can agree on the approach before you write code
- **Breaking API changes** — sync contract changes need `docs/SYNC.md`
  updates and a `sync_contract_version` bump. Discuss in an issue first.

## Development setup

See [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — prerequisites, build,
test, milestones, and releasing. TL;DR:

~~~bash
# backend
go test ./... -count=1
go vet ./...

# frontend
cd web
npm ci
npm run check
npm run build
~~~

## Pull request process

1. Fork the repo, create a branch off `main`
2. Make your changes — small, focused commits
3. **Add tests** for anything backend-side. Frontend — visual changes
   should include a screenshot in the PR description
4. Run `go test ./... && go vet ./...` and `cd web && npm run check && npm run build` — must be green
5. Sign off your commits: `git commit -s` (adds `Signed-off-by: Your Name <you@email>` to the message). This is the [Developer Certificate of Origin](https://developercertificate.org/) — you're certifying you wrote the change and can license it under the project's terms.
6. Open the PR with:
   - a short **why** (not just what)
   - if UI changes: before/after screenshots
   - if backend: which tests you added
7. CI must pass — `test` job runs `go vet`, `go test`, `npm run build`, and a `docker build` check

We review PRs as maintainer time allows. If a PR sits for a week,
ping it — no hard feelings.

## Commit style

- Imperative mood: `fix: X` not `fixed X`
- Scope prefix for larger changes: `feat(web):`, `fix(api):`, `chore(db):`, `docs:`
- One concern per commit — small commits are easier to review and revert
- Reference the issue if there is one: `fix: ... (closes #123)`

No strict format enforcement. Just be readable.

## Code style

- **Go** — `gofmt` clean (`go build ./... && go vet ./...` must pass). Handlers
  follow the pattern in `internal/api/*.go` — a `Handler` method, `withAuth`
  or `requireAdmin` middleware as appropriate, explicit `writeError` /
  `writeJSON`.
- **Svelte / TypeScript** — `npm run check` must pass (svelte-check with the
  tsconfig strictness). Use Svelte 5 runes (`$state`, `$derived`, `$effect`,
  `$props`) — the whole app is on Svelte 5, not stores.
- **Tailwind** — design tokens are in `web/src/app.css` (`--color-ink`,
  `--color-accent`, `--color-surface`, etc.). Prefer the tokens over raw
  colors so themes keep working.
- **SQL** — migrations are `internal/db/migrations/NNNN_name.sql` with a
  comment header. Never edit an existing migration once it's on `main` —
  add a new one.

## Sync contract discipline

If your change touches `/api/v1/sync/*`, `change_log`, or adds a field the
Kotlin client will consume:

- Update `docs/SYNC.md`
- If it's a breaking change: bump `sync_contract_version` in
  `internal/api/info.go` (currently `1`)
- Additive changes (new optional fields) do NOT need a version bump — clients
  ignore unknown fields, and that's by design

## Security

- **Never** paste real credentials, tokens, or secrets into an issue, PR
  body, screenshot, or commit. Redact to `xxxxx` or use an example like
  `ADMIN_PASSWORD=testpass123` (which is already our test value).
- Report security vulnerabilities privately — see `SECURITY.md` (create
  it if it doesn't exist yet) or email the maintainer. Do not open public
  issues for exploitable bugs.

## License

Lyrebird is **AGPL-3.0-or-later** — see [`LICENSE`](LICENSE).

By submitting a PR you agree to license your contribution under the same
terms. The DCO sign-off (`git commit -s`) is what formalizes this — no
separate CLA needed.

Why AGPL and not MIT: the network-use copyleft is intentional. Anyone can
fork, modify, self-host — but if you run a modified Lyrebird as a public
service, AGPLv3 §13 requires you to publish your source to your users.
Contributions under the same terms keep that promise.

## Be nice

This project is small. Treat everyone with respect. If a review comment
feels harsh, it wasn't intended — ask for clarification. If a PR is
rejected, it's about the change, not about you.

If you're unsure about anything, open a Discussion or an issue and ask.