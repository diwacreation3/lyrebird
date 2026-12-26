// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func setupChangeLogDB(t *testing.T) (path string, cleanup func()) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := Migrate(d); err != nil {
		d.Close()
		t.Fatalf("Migrate: %v", err)
	}
	return path, func() { d.Close() }
}

func TestChangeLogTableExists(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()

	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	var name string
	if err := d.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='change_log'`).Scan(&name); err != nil {
		t.Fatalf("change_log table missing: %v", err)
	}
}

func TestChangeLogTracksInsert(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1)`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log WHERE track_id='t1' AND action='upsert'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("upsert rows for new track = %d, want 1", count)
	}
}

func TestChangeLogTracksUpdateSkipsIdle(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, title, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3','Original',1,1)`); err != nil {
		t.Fatal(err)
	}

	// Idle update — only bumps updated_at + size (fields excluded from WHEN).
	if _, err := d.Exec(`UPDATE tracks SET updated_at = 2, size = 100 WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log WHERE track_id='t1'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("idle update logged: total rows = %d, want 1 (only initial insert)", count)
	}
}

func TestChangeLogTracksUpdateMetadata(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, title, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3','Original',1,1)`); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Exec(`UPDATE tracks SET title = 'Renamed' WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log WHERE track_id='t1' AND action='upsert'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("upsert rows after title change = %d, want 2 (insert + update)", count)
	}
}

func TestChangeLogSoftDeleteIsDelete(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1)`); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Exec(`UPDATE tracks SET deleted_at = 1700000000 WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log WHERE track_id='t1' AND action='delete'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("delete rows after soft-delete = %d, want 1", count)
	}
}

func TestChangeLogUndeleteIsUpsert(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at, deleted_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1,1700000000)`); err != nil {
		t.Fatal(err)
	}

	// Rescan finds the file again → undelete
	if _, err := d.Exec(`UPDATE tracks SET deleted_at = NULL WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}

	// Latest row for t1 should be upsert
	var action string
	if err := d.QueryRow(`SELECT action FROM change_log WHERE track_id='t1' ORDER BY seq DESC LIMIT 1`).Scan(&action); err != nil {
		t.Fatal(err)
	}
	if action != "upsert" {
		t.Errorf("last action after undelete = %q, want upsert", action)
	}
}

func TestChangeLogHardDelete(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`DELETE FROM tracks WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log WHERE track_id='t1' AND action='delete'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("delete rows after hard delete = %d, want 1", count)
	}
}

func TestChangeLogCoverChange(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1)`); err != nil {
		t.Fatal(err)
	}
	// Seed two covers.
	if _, err := d.Exec(`INSERT INTO covers (hash, mime, file_path, added_at) VALUES ('h1','image/png','/c/h1',1), ('h2','image/png','/c/h2',1)`); err != nil {
		t.Fatal(err)
	}

	// Insert track_cover → change_log grows
	before := countChanges(t, d)
	if _, err := d.Exec(`INSERT INTO track_cover (track_id, cover_hash, source) VALUES ('t1','h1','embedded')`); err != nil {
		t.Fatal(err)
	}
	if got := countChanges(t, d); got != before+1 {
		t.Errorf("track_cover insert logged %d, want 1", got-before)
	}

	// Update with same hash → no log
	before = countChanges(t, d)
	if _, err := d.Exec(`UPDATE track_cover SET cover_hash = 'h1' WHERE track_id = 't1'`); err != nil {
		t.Fatal(err)
	}
	if got := countChanges(t, d); got != before {
		t.Errorf("no-op cover update logged %d, want 0", got-before)
	}

	// Update to new hash → logs
	before = countChanges(t, d)
	if _, err := d.Exec(`UPDATE track_cover SET cover_hash = 'h2' WHERE track_id = 't1'`); err != nil {
		t.Fatal(err)
	}
	if got := countChanges(t, d); got != before+1 {
		t.Errorf("cover hash change logged %d, want 1", got-before)
	}
}

func TestChangeLogLyricsChange(t *testing.T) {
	path, cleanup := setupChangeLogDB(t)
	defer cleanup()
	d, _ := Open(path)
	defer d.Close()

	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',100,1,'mp3',1,1)`); err != nil {
		t.Fatal(err)
	}

	before := countChanges(t, d)
	if _, err := d.Exec(`INSERT INTO track_lyrics (track_id, lrc, source, updated_at) VALUES ('t1','[00:00.00]hi','manual',1)`); err != nil {
		t.Fatal(err)
	}
	if got := countChanges(t, d); got != before+1 {
		t.Errorf("lyrics insert logged %d, want 1", got-before)
	}

	// Update with different lrc → logs
	before = countChanges(t, d)
	if _, err := d.Exec(`UPDATE track_lyrics SET lrc = '[00:00.00]hello' WHERE track_id = 't1'`); err != nil {
		t.Fatal(err)
	}
	if got := countChanges(t, d); got != before+1 {
		t.Errorf("lyrics content change logged %d, want 1", got-before)
	}
}

func countChanges(t *testing.T, d *sql.DB) int {
	t.Helper()
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM change_log`).Scan(&n); err != nil {
		t.Fatalf("countChanges: %v", err)
	}
	return n
}
