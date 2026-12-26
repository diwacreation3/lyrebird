-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0002_scanner: tracks, lyrics, covers, FTS5 search.

CREATE TABLE tracks (
    id           TEXT PRIMARY KEY,
    path         TEXT NOT NULL UNIQUE,
    content_hash TEXT,
    size         INTEGER NOT NULL,
    mtime        INTEGER NOT NULL,
    format       TEXT NOT NULL,
    duration_ms  INTEGER,
    bitrate      INTEGER,
    sample_rate  INTEGER,
    channels     INTEGER,
    title        TEXT,
    artist       TEXT,
    album        TEXT,
    album_artist TEXT,
    track_no     INTEGER,
    disc_no      INTEGER,
    year         INTEGER,
    genre        TEXT,
    isrc         TEXT,
    musicbrainz_track_id TEXT,
    added_at     INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    deleted_at   INTEGER
);

CREATE INDEX idx_tracks_artist  ON tracks(artist);
CREATE INDEX idx_tracks_album   ON tracks(album);
CREATE INDEX idx_tracks_deleted ON tracks(deleted_at);

CREATE TABLE track_lyrics (
    track_id   TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
    lrc        TEXT NOT NULL,
    source     TEXT NOT NULL,     -- embedded|sidecar|manual|lrclib
    updated_at INTEGER NOT NULL
);

CREATE TABLE covers (
    hash      TEXT PRIMARY KEY,   -- sha256 of image bytes
    mime      TEXT NOT NULL,
    file_path TEXT NOT NULL,      -- <data_dir>/covers/<hash>
    added_at  INTEGER NOT NULL
);

CREATE TABLE track_cover (
    track_id   TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
    cover_hash TEXT NOT NULL REFERENCES covers(hash),
    source     TEXT NOT NULL      -- embedded|folder|manual|musicbrainz
);

-- FTS5 over the live tracks table (external content pattern).
CREATE VIRTUAL TABLE tracks_fts USING fts5(
    title, artist, album, album_artist,
    content='tracks', content_rowid='rowid'
);

CREATE TRIGGER tracks_ai AFTER INSERT ON tracks BEGIN
    INSERT INTO tracks_fts(rowid, title, artist, album, album_artist)
    VALUES (new.rowid, new.title, new.artist, new.album, new.album_artist);
END;

CREATE TRIGGER tracks_ad AFTER DELETE ON tracks BEGIN
    INSERT INTO tracks_fts(tracks_fts, rowid, title, artist, album, album_artist)
    VALUES ('delete', old.rowid, old.title, old.artist, old.album, old.album_artist);
END;

CREATE TRIGGER tracks_au AFTER UPDATE ON tracks BEGIN
    INSERT INTO tracks_fts(tracks_fts, rowid, title, artist, album, album_artist)
    VALUES ('delete', old.rowid, old.title, old.artist, old.album, old.album_artist);
    INSERT INTO tracks_fts(rowid, title, artist, album, album_artist)
    VALUES (new.rowid, new.title, new.artist, new.album, new.album_artist);
END;
