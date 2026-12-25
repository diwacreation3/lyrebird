# Lyrebird Sync Contract — v1

The contract a mobile or desktop client implements to stay in sync with a
Lyrebird server. This is the reference for the Kotlin (Android) client and
any future non-web client.

**Web clients (SvelteKit SPA)** use session cookies and don't need to
implement this contract — but they hit the same endpoints and consume the
same JSON.

---

## 0. Contents

1. Discovery (via QR or URL)
2. Authentication (bearer tokens)
3. Sync flow (cursor model + manifest/changes/head)
4. Audio streaming (range requests)
5. Resume positions
6. Play reporting
7. Lyrics
8. Preferences (out of sync scope)
9. Error handling
10. Versioning
11. Client implementation checklist

---

## 1. Discovery

### 1.1 Server URL — three paths

The client needs the server's **base URL** (e.g. `http://192.168.1.50:3699`)
before anything else.

**Path A — scan the QR from the login page (recommended)**

The Lyrebird web UI's login page has a **"Connect a device"** card showing a
QR code and the server URL. The QR is generated server-side per request
(`GET /api/v1/connect/qr.png`), encoding the base URL as **plain text** — the
exact string the client should use:

~~~text
http://192.168.1.50:3699
~~~

Steps:

1. Server admin (or anyone) opens the Lyrebird web UI at, say,
   `http://192.168.1.50:3699/` → lands on the login page.
2. Sees the **"Connect a device"** card with the QR + URL text + guide.
3. Phone: opens Lyrebird app → **Add server** → scans the QR.
4. App reads the QR text → **treats it as base_url** → hits `GET /api/v1/info`
   to confirm it's a Lyrebird server (see §1.2).

The QR encodes **only the base URL** — no secrets, no auth. It's the same URL
that's already in the browser's address bar, so it's safe to share.

**Path B — user types the URL**

1. User types `http://192.168.1.50:3699` (or `https://music.example.com`).
2. Client normalizes (strip trailing `/`, ensure scheme).
3. Hits `GET /api/v1/info` to verify (§1.2).

**Path C — camera app (fallback)**

If a user scans the QR with the phone's camera app, it'll open the URL in the
mobile browser → lands on Lyrebird's login page in the browser. That's a
valid fallback (web app on phone), not what the Kotlin app should do.

### 1.2 GET /api/v1/info — public, no auth

Static descriptor for capability negotiation. **Always hit this after learning
a base URL** — before login, before sync.

~~~text
GET <base_url>/api/v1/info
~~~

**Response** `200 OK`

~~~json
{
  "name": "Lyrebird",
  "version": "0.1.0",
  "sync_contract_version": 1,
  "default_port": 3699,
  "base_url": "http://192.168.1.50:3699",
  "capabilities": [
    "sync/v1",
    "range-requests",
    "lyrics/lrc",
    "resume-positions",
    "bearer-auth",
    "qr-connect"
  ]
}
~~~

**Client behavior:**

- `name == "Lyrebird"` — verify before proceeding. Refuse on anything else.
- `sync_contract_version` must equal `1`. Refuse to sync on any other value.
- `capabilities` — check `"sync/v1"` before sync; `"bearer-auth"` before
  relying on token auth.
- `base_url` echoes the canonical base URL the server will advertise — matches
  the QR content.
- `default_port` is 3699; use as a hint if the user typed a URL without a port.

### 1.3 Server-side QR endpoint

The web UI's "Connect a device" card pulls the QR from:

~~~text
GET /api/v1/connect/qr.png
~~~

Public, no auth. Returns `image/png` — 512×512 QR whose content is the base
URL as plain text (same as `base_url` in `/api/v1/info`).

Base URL derivation on the server, in priority order:

1. `config.server.public_url` (canonical URL, e.g. `https://music.example.com`)
2. `X-Forwarded-Proto` / `X-Forwarded-Host` headers (reverse-proxy setups)
3. Request `Host` header + scheme (TLS → https, else http)

The Kotlin app does **not** call this endpoint — it just scans the resulting
QR image displayed in the web UI.

---

## 2. Authentication

### 2.1 Login (get a bearer token)

~~~text
POST <base_url>/api/v1/auth/login
Content-Type: application/json
X-Client: mobile

{"username": "alice", "password": "hunter2"}
~~~

**`X-Client: mobile` is required** to receive a token in the response body.
Without it, the server sets only `Set-Cookie` (browser flow) and omits
`session_token` from the JSON.

**Response** `200 OK`

~~~json
{
  "user": {
    "id": "usr_7de957a93ec45648",
    "username": "alice",
    "role": "user"
  },
  "session_token": "b7Xk... 44-char opaque string"
}
~~~

- `session_token` — store in platform secure storage
  (`EncryptedSharedPreferences` on Android, Keychain on iOS).
- Server also sets `Set-Cookie: lyrebird_session=<same token>; HttpOnly; SameSite=Lax`
  — Kotlin app ignores the cookie and uses the token.

### 2.2 Use the token

Every authenticated request:

~~~text
GET <base_url>/api/v1/...
Authorization: Bearer <session_token>
~~~

- The token **is** the session — same session a browser holds in its cookie.
- **Precedence**: if both `Authorization: Bearer` and a session cookie are
  present, bearer wins. Invalid bearer → 401 even if the cookie was valid.
- **Malformed header** (`Authorization: foo`, no `Bearer ` prefix) is ignored —
  falls back to cookie. Always include the `Bearer ` prefix.

### 2.3 Logout

~~~text
POST <base_url>/api/v1/auth/logout
Authorization: Bearer <session_token>
~~~

Response `200 OK` `{"ok": true}`. Deletes the session server-side. Client
should clear its stored token.

### 2.4 Token lifecycle

- Sessions expire after `auth.session_ttl` (default 30 days).
- Expired/invalid tokens → `401 Unauthorized`.
- On 401: clear token, show login screen.
- No refresh tokens in v1 — re-login is a fresh `POST /auth/login`.

---

## 3. Sync flow

### 3.1 Cursor model

Every meaningful change to the library appends a `change_log` row:

| `action` | meaning |
|---|---|
| `upsert` | Track exists (insert or update). Replace/insert locally. |
| `delete` | Track was removed. Drop the local copy. |

Each row has a monotonic `seq` (never reused). Client stores
`since_seq = <last processed seq>`.

**What counts as a change** — title, artist, album, album_artist, track_no,
disc_no, year, genre, content_hash, deleted_at, locked (on `tracks`); cover
changes (`track_cover`); lyrics changes (`track_lyrics`). **Idle rescans do
not append rows.**

### 3.2 First sync (client has no local state)

Capture head seq **first**, then walk manifest, then start incremental from
that head seq.

~~~text
1. GET /api/v1/sync/head
   → {"seq": 1234}
   Save head_seq = 1234.

2. Walk manifest:
   cursor = ""
   loop:
     GET /api/v1/sync/manifest?limit=200[&cursor=<cursor>]
     → {"tracks": [...], "next_cursor": "trk_..."}
     Save every track to local DB (by id).
     cursor = next_cursor
     if cursor == "": break

3. Save since_seq = head_seq (1234).

4. From now on: incremental sync starting at since_seq.
~~~

**Why race-free**: any change during step 2 has `seq > 1234` and will be
delivered by the next incremental sync from `since=1234`.

**Why manifest instead of "replay changes from 0"**: manifest gives a clean
snapshot of what's live *now*. `change_log` may hold tombstones for tracks
deleted months ago. Manifest is also faster.

### 3.3 Incremental sync

~~~text
loop:
  GET /api/v1/sync/changes?since=<since_seq>&limit=500
  → {
      "changes": [
        {"seq": 5678, "track_id": "trk_abc", "action": "upsert", "track": {...}},
        {"seq": 5679, "track_id": "trk_def", "action": "delete"}
      ],
      "next_seq": 5679,
      "has_more": false
    }

  Apply each change in order:
    - "upsert": replace/insert local track by track.id
    - "delete": remove local track by track.id

  Save since_seq = next_seq.
  if has_more: continue with new since_seq
  else: break
~~~

### 3.4 Edge cases

- **Dedupe**: within a batch, `changes` has at most one entry per `track_id`
  (latest seq wins — intermediate states skipped).
- **Tombstone**: `delete` rows have no `track` payload.
- **Idempotent**: safe to re-apply a batch (e.g. client crashes before
  persisting `since_seq`).
- **Idle**: if nothing changed, `changes: []`, `next_seq == since_seq`,
  `has_more: false`.
- **Server reset** (fresh DB): head seq restarts at 0. On each incremental,
  first check `/sync/head`; if `head < since_seq` → redo first sync.
- **Pagination**: `limit` max 2000 (server clamps). Changes ordered by `seq`
  ascending.

### 3.5 Cadence

- On app resume / foreground → sync immediately.
- While foreground → poll every 30–60 s.
- Background → WorkManager (Android) scheduling, app's choice.

Push notifications for library changes are not in v1.

---

## 4. Audio streaming

~~~text
GET <base_url>/stream/{track_id}
Authorization: Bearer <session_token>
~~~

Standard HTTP range semantics:

- `Content-Type`: `audio/mpeg` | `audio/ogg` | `audio/mp4` | `audio/flac`
- `Accept-Ranges: bytes`
- `Range: bytes=X-Y` → `206 Partial Content`
- `Content-Length` always set

### 4.1 Client-side caching

- **Streaming with local cache**: stream via Range on first play; optionally
  cache bytes locally.
- **Full offline download**: `Range: bytes=0-` → full file, cache locally.
- **Cache key**: `content_hash` from the `ServerTrack` payload. Store mapping
  `track_id → content_hash → local file path`.
- **Eviction**: app's choice (LRU, size, age).

### 4.2 Resuming playback

Byte offset ≠ time offset (bitrate varies). Seek based on `position_ms` (from
`/api/v1/progress/{id}`), not on a guessed byte range.

---

## 5. Resume positions

Per-user, per-track "where I left off". Powers continue-on-another-device.

### Get

~~~text
GET <base_url>/api/v1/progress/{track_id}
Authorization: Bearer <session_token>
~~~

Response `200 OK`:

~~~json
{"track_id": "trk_abc", "position_ms": 42000, "updated_at": 1798180000}
~~~

`404` if no saved position.

### Save

~~~text
PUT <base_url>/api/v1/progress/{track_id}
Content-Type: application/json

{"position_ms": 42000}
~~~

Idempotent upsert. Call throttled (every 10 s while playing), on pause, on
track change, on app backgrounding.

### Clear

~~~text
DELETE <base_url>/api/v1/progress/{track_id}
~~~

Call when the track ends naturally — user finished it, no resume needed.

### Client logic

- On play: `GET /progress/{id}` — if `position_ms > 15000` and
  `position_ms < duration_ms - 30000`, seek there; else start from 0.
- While playing: PUT every 10 s + on pause + on track change.
- On track end: DELETE.

---

## 6. Play reporting

~~~text
POST <base_url>/api/v1/play
Content-Type: application/json
Authorization: Bearer <session_token>

{"track_id": "trk_abc", "ms_played": 60000, "duration_ms": 180000}
~~~

- Report on: track ends naturally, track changes (skip), app unloads, explicit
  stop.
- `ms_played` — actual playing time this session (pauses not counted).
- `duration_ms` — full track duration (from local metadata).
- History (`GET /api/v1/history`) deduplicates per track — latest play per track.

---

## 7. Lyrics

Included in `GET /api/v1/tracks/{id}`:

~~~json
{
  "lyrics": "[00:15.20]First line\n[00:18.50]Second line",
  "lyrics_source": "lrclib"
}
~~~

- Format: LRC (synced). Enhanced word-level tags `<mm:ss.xx>word` may appear —
  strip or render.
- Source values: `embedded` | `sidecar` | `manual` | `lrclib`.
- Client: parse into `[{time, text}]`, highlight by `position_ms`, seek on tap.
- `POST /api/v1/tracks/{id}/lyrics/fetch` is admin-only; clients don't call it.

---

## 8. Preferences (out of sync scope)

Per-user server-side state exposed via their own endpoints, **not** part of
`change_log` / `manifest` / `changes`:

- **Playlists** — `/api/v1/playlists*`
- **Favorites** — `/api/v1/favorites*`
- **History** — `/api/v1/history`
- **Top artists** — `/api/v1/artists/top`

A future contract version may sync these per-user.

---

## 9. Error handling

| Status | Meaning | Client action |
|---|---|---|
| `401 Unauthorized` | Token invalid / expired | Clear token, re-login |
| `403 Forbidden` | Admin-only endpoint | App bug — show error |
| `404 Not Found` | Track/playlist/progress missing | Handle gracefully |
| `409 Conflict` | State conflict | Show error |
| `413` / `415` / `422` | Upload issues | Show error |
| `500` / `502` / `503` | Server error | Retry with backoff |

**Retry**: exponential backoff with jitter for 5xx (1s, 2s, 4s, 8s, cap 30s,
3–5 attempts). Same for network timeouts.

---

## 10. Versioning

- `sync_contract_version` from `/api/v1/info` — must equal `1`. Client refuses
  to sync on any other value.
- **Additive changes** (new optional fields) do NOT bump the version. Clients
  ignore unknown fields.
- **Breaking changes** bump the version; migration notes ship with the release.

---

## 11. Client implementation checklist

Minimum viable sync client:

- [ ] Get base URL (scan QR from login page OR user types URL)
- [ ] `GET /api/v1/info` → verify `name == "Lyrebird"`, `sync_contract_version == 1`
- [ ] `POST /api/v1/auth/login` with `X-Client: mobile` → store `session_token`
- [ ] Store `base_url` persistently
- [ ] Store `since_seq` persistently
- [ ] Store session token in platform secure storage
- [ ] First sync: `/sync/head` → walk `/sync/manifest` → save `since_seq = head`
- [ ] Incremental sync: loop `/sync/changes?since=<since_seq>` until `has_more: false`
- [ ] Apply `upsert` (replace local) and `delete` (drop local)
- [ ] Handle `401` → re-login
- [ ] Stream audio via `/stream/{id}` with Range support
- [ ] Save/load resume positions via `/api/v1/progress/{id}`
- [ ] Report plays via `POST /api/v1/play`
- [ ] Handle network errors with backoff
- [ ] Detect server reset (head < since_seq) → redo first sync

Optional (nice-to-have):

- [ ] Local audio cache by `content_hash`
- [ ] Lyrics rendering (LRC parse, active-line highlight)
- [ ] Offline playback of cached tracks
- [ ] In-app playlist editing (`/api/v1/playlists`)
- [ ] Favorites toggle (`/api/v1/favorites`)
- [ ] "Recently played" view (`/api/v1/history`)

---

*End of contract. See `docs/DEVELOPMENT.md` for the server-side dev setup.*
