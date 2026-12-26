// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"path/filepath"
	"testing"
)

func TestMigrateM1Schema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// All expected tables exist
	for _, tbl := range []string{"tracks", "track_lyrics", "covers", "track_cover", "tracks_fts"} {
		var name string
		if err := d.QueryRow(
			`SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name=?`, tbl,
		).Scan(&name); err != nil {
			t.Errorf("table %s missing: %v", tbl, err)
		}
	}

	// Insert a track and confirm FTS5 trigger fires
	_, err = d.Exec(`
		INSERT INTO tracks (id, path, size, mtime, format, title, artist, album, added_at, updated_at)
		VALUES ('t1', '/music/a.mp3', 100, 1700000000, 'mp3', 'Test Song', 'Test Artist', 'Test Album', 1700000000, 1700000000)
	`)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}

	var count int
	if err := d.QueryRow(`SELECT COUNT(*) FROM tracks_fts`).Scan(&count); err != nil {
		t.Fatalf("fts count: %v", err)
	}
	if count != 1 {
		t.Errorf("tracks_fts count = %d, want 1 (trigger did not fire)", count)
	}

	// Search finds it
	var found string
	if err := d.QueryRow(`SELECT title FROM tracks_fts WHERE tracks_fts MATCH 'Test' LIMIT 1`).Scan(&found); err != nil {
		t.Fatalf("fts search: %v", err)
	}
	if found != "Test Song" {
		t.Errorf("fts found title = %q, want Test Song", found)
	}

	// Update propagates
	if _, err := d.Exec(`UPDATE tracks SET title = 'Renamed' WHERE id = 't1'`); err != nil {
		t.Fatalf("update: %v", err)
	}

	var newTitle string
	if err := d.QueryRow(`SELECT title FROM tracks_fts WHERE tracks_fts MATCH 'Renamed' LIMIT 1`).Scan(&newTitle); err != nil {
		t.Fatalf("fts search after update: %v", err)
	}
	if newTitle != "Renamed" {
		t.Errorf("after update, fts title = %q", newTitle)
	}
}
