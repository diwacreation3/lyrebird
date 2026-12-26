-- SPDX-License-Identifier: AGPL-3.0-or-later
-- 0008_change_log: append-only delta log for client sync.
--
-- Every meaningful change to a track (metadata, deletion state, cover,
-- lyrics) appends a row here. A client says "give me everything with
-- seq > N" and gets a replayable stream of upserts + tombstones.
--
-- `seq` is a monotonic cursor: AUTOINCREMENT so numbers never reuse.
-- `action = 'delete'` means the client should drop the track from its
-- local copy; `upsert` means fetch/refresh current state.

CREATE TABLE change_log (
    seq      INTEGER PRIMARY KEY AUTOINCREMENT,
    track_id TEXT NOT NULL,
    action   TEXT NOT NULL CHECK(action IN ('upsert','delete')),
    ts       INTEGER NOT NULL
);

CREATE INDEX idx_change_log_track ON change_log(track_id);

-- ─── tracks: insert always logs ──────────────────────────────────────

CREATE TRIGGER tracks_change_insert AFTER INSERT ON tracks
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (new.id, 'upsert', strftime('%s','now'));
END;

-- ─── tracks: update logs only meaningful changes ─────────────────────
-- The WHEN clause compares NULL-safely (IS NOT) across every field the
-- client cares about. updated_at is excluded so an idle rescan (which
-- bumps updated_at on every row) doesn't spam the log.

CREATE TRIGGER tracks_change_update AFTER UPDATE ON tracks
WHEN
    old.title         IS NOT new.title         OR
    old.artist        IS NOT new.artist        OR
    old.album         IS NOT new.album         OR
    old.album_artist  IS NOT new.album_artist  OR
    old.track_no      IS NOT new.track_no      OR
    old.disc_no       IS NOT new.disc_no       OR
    old.year          IS NOT new.year          OR
    old.genre         IS NOT new.genre         OR
    old.content_hash  IS NOT new.content_hash  OR
    old.deleted_at    IS NOT new.deleted_at    OR
    old.locked        IS NOT new.locked
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (
        new.id,
        CASE WHEN new.deleted_at IS NOT NULL AND old.deleted_at IS NULL
             THEN 'delete'
             ELSE 'upsert'
        END,
        strftime('%s','now')
    );
END;

-- ─── tracks: hard delete (rare, mostly safety) ───────────────────────

CREATE TRIGGER tracks_change_delete AFTER DELETE ON tracks
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (old.id, 'delete', strftime('%s','now'));
END;

-- ─── track_cover: cover/row changes → upsert ─────────────────────────

CREATE TRIGGER track_cover_change_insert AFTER INSERT ON track_cover
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (new.track_id, 'upsert', strftime('%s','now'));
END;

CREATE TRIGGER track_cover_change_update AFTER UPDATE ON track_cover
WHEN old.cover_hash IS NOT new.cover_hash OR old.source IS NOT new.source
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (new.track_id, 'upsert', strftime('%s','now'));
END;

CREATE TRIGGER track_cover_change_delete AFTER DELETE ON track_cover
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (old.track_id, 'upsert', strftime('%s','now'));
END;

-- ─── track_lyrics: lyrics changes → upsert ───────────────────────────

CREATE TRIGGER track_lyrics_change_insert AFTER INSERT ON track_lyrics
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (new.track_id, 'upsert', strftime('%s','now'));
END;

CREATE TRIGGER track_lyrics_change_update AFTER UPDATE ON track_lyrics
WHEN old.lrc IS NOT new.lrc OR old.source IS NOT new.source
BEGIN
    INSERT INTO change_log (track_id, action, ts)
    VALUES (new.track_id, 'upsert', strftime('%s','now'));
END;
