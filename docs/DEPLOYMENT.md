# Deployment

Ways to run Lyrebird, plus TLS, reverse proxy, and backup notes.

## Docker (recommended)

Published images (identical, pick whichever registry you prefer):

- **Docker Hub** — `diwacreation3/lyrebird:latest` (easier pull limits for anonymous users)
- **GitHub Container Registry** — `ghcr.io/diwacreation3/lyrebird:latest`

Multi-arch: linux/amd64 + linux/arm64 (works on a Raspberry Pi as-is).

Tags: `latest` = newest tagged release; `X.Y.Z` = specific version (no `v` —
Docker convention, so git tag `v0.1.0` publishes as image tag `0.1.0`);
`edge` = newest build from the `release` branch (may be ahead of `latest`).

~~~bash
docker pull diwacreation3/lyrebird:latest
# or
docker pull ghcr.io/diwacreation3/lyrebird:latest
~~~

~~~bash
# 1. config
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/config.example.yml
cp config.example.yml config.yml
# edit config.yml — set library.music_root and data_dir

# 2. compose
curl -O https://raw.githubusercontent.com/diwacreation3/lyrebird/main/docker-compose.yml.example
cp docker-compose.yml.example docker-compose.yml
# edit docker-compose.yml — point ./music at your library

# 3. admin bootstrap secret — first boot only
export ADMIN_PASSWORD=$(openssl rand -base64 24)
echo "admin password: $ADMIN_PASSWORD"
# save it somewhere safe — this is the ONLY time it's shown

# 4. run
mkdir -p data
sudo chown -R 65532:65532 data      # distroless nonroot UID
docker compose up -d
~~~

Open <http://localhost:3699>, log in as `admin` with the password from step 3.

Notes:

- `./music` is mounted read-only — the server never writes to the library.
- `./data` is where the SQLite database, covers cache, and trash live.
- `ADMIN_PASSWORD` is used **once** — to create the admin account on first
  boot. Subsequent boots ignore it. If you forget the password, see
  [Recovery](#admin-password-recovery).
- To update: `docker pull ghcr.io/diwacreation3/lyrebird:latest && docker compose up -d`

## Windows (portable .exe)

Download `lyrebird-<version>-windows-amd64.zip` from the
[Releases page](https://github.com/diwacreation3/lyrebird/releases),
extract, edit `config.yml`, double-click `lyrebird.exe`.

~~~text
lyrebird-0.1.0-windows-amd64\
  ├── lyrebird.exe
  ├── config.example.yml
  └── README.txt
~~~

- No installer — portable zip. Run from the folder.
- Open <http://localhost:3699> in a browser once started.
- Data lives next to the executable by default (`data_dir: ./data`).
- Set `server.listen: 0.0.0.0:3699` in `config.yml` to make it reachable
  from other devices on your LAN.

A tray-app version (`lyrebird-tray.exe`) is planned for v0.2 — one tray icon
with start/stop and Open UI, no installer.

## Reverse proxy

Lyrebird serves plain HTTP. For HTTPS, put it behind a reverse proxy.

### Caddy (recommended — automatic TLS)

~~~caddyfile
music.example.com {
    reverse_proxy 127.0.0.1:3699
}
~~~

Caddy handles Let's Encrypt automatically. Set
`server.public_url: "https://music.example.com"` in `config.yml` so QR
codes and `/api/v1/info` advertise the right URL.

### nginx

~~~nginx
server {
    listen 443 ssl http2;
    server_name music.example.com;

    ssl_certificate     /etc/letsencrypt/live/music.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/music.example.com/privkey.pem;

    client_max_body_size 300m;   # for uploads

    location / {
        proxy_pass http://127.0.0.1:3699;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;      # streaming — don't buffer
    }
}
~~~

Set `server.public_url: "https://music.example.com"` in `config.yml`. The
`X-Forwarded-Proto` / `X-Forwarded-Host` headers are honoured automatically
(used for `/api/v1/info` base_url and the QR endpoint).

## Backups

State lives in three places:

1. **`data_dir`** — the SQLite DB (library index, playlists, favorites,
   play history, resume positions), covers cache, trash. **Back this up.**
   - `sqlite3 data/server.db ".backup /path/to/backup.db"` — safe live backup
   - Covers are content-hashed — safe to include in any normal file backup
2. **`music_root`** — your audio files. Not Lyrebird's data — back it up
   however you already do.
3. **`config.yml`** — plain text.

The `ADMIN_PASSWORD` secret is **only read on first boot** — it isn't in
`config.yml` and isn't recoverable from `data_dir`. Store it in a password
manager.

## Admin password recovery

If you lose the admin password:

- **Wipe the admin account, re-bootstrap** — this is the cleanest path:
  ~~~bash
  # stop the server, then:
  sqlite3 data/server.db "DELETE FROM users WHERE username = 'admin';"
  # restart with ADMIN_PASSWORD set:
  ADMIN_PASSWORD=newpass docker compose up -d
  ~~~
  Note: deleting the admin cascades `playlists`, `favorites`, `history`,
  `resume_positions` owned by that user. If admin is your only user, that's
  all of them. Library files are untouched; the scan re-indexes them on
  next start.
- **Wipe `data/server.db` entirely, re-bootstrap** — loses all personal
  state but library is rescanned cleanly from disk.

## Health check

~~~bash
curl http://localhost:3699/healthz
# {"ok":true,"version":"0.1.0"}
~~~

Suitable for Docker `HEALTHCHECK`, monitoring probes, etc. Public, no auth.