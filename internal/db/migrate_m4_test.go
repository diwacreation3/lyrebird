// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigratePersonalSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for _, tbl := range []string{"playlists", "playlist_tracks", "favorites", "play_history"} {
		var name string
		if err := d.QueryRow(
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl,
		).Scan(&name); err != nil {
			t.Errorf("table %s missing: %v", tbl, err)
		}
	}

	// Seed a user and a track so FKs are satisfied.
	if _, err := d.Exec(`INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES ('u1','alice','h','user',1)`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',1,1,'mp3',1,1)`); err != nil {
		t.Fatalf("seed track: %v", err)
	}

	// Delete user → playlist cascades.
	if _, err := d.Exec(`INSERT INTO playlists (id, owner_id, name, created_at, updated_at)
		VALUES ('p1','u1','Mix',1,1)`); err != nil {
		t.Fatalf("seed playlist: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO playlist_tracks (playlist_id, track_id, position, added_at)
		VALUES ('p1','t1',0,1)`); err != nil {
		t.Fatalf("seed playlist_tracks: %v", err)
	}
	if _, err := d.Exec(`DELETE FROM users WHERE id='u1'`); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM playlists`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("playlists not cascaded: %d remain", n)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM playlist_tracks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("playlist_tracks not cascaded: %d remain", n)
	}
}

func TestMigratePlayDurationColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	rows, err := d.Query(`PRAGMA table_info(play_history)`)
	if err != nil {
		t.Fatalf("pragma: %v", err)
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == "duration_ms" {
			found = true
		}
	}
	if !found {
		t.Error("duration_ms column not found in play_history")
	}
}

func TestMigrateResumePositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if _, err := d.Exec(`INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES ('u1','alice','h','user',1)`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO tracks (id, path, size, mtime, format, added_at, updated_at)
		VALUES ('t1','/m/a.mp3',1,1,'mp3',1,1)`); err != nil {
		t.Fatalf("seed track: %v", err)
	}

	// Insert + upsert
	if _, err := d.Exec(`INSERT INTO resume_positions (user_id, track_id, position_ms, updated_at)
		VALUES ('u1','t1',42000,1)`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO resume_positions (user_id, track_id, position_ms, updated_at)
		VALUES ('u1','t1',90000,2)
		ON CONFLICT(user_id, track_id) DO UPDATE SET
		position_ms = excluded.position_ms, updated_at = excluded.updated_at`); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	var pos int64
	if err := d.QueryRow(`SELECT position_ms FROM resume_positions WHERE user_id='u1' AND track_id='t1'`).Scan(&pos); err != nil {
		t.Fatal(err)
	}
	if pos != 90000 {
		t.Errorf("position = %d, want 90000", pos)
	}

	// Cascade on track delete
	if _, err := d.Exec(`DELETE FROM tracks WHERE id='t1'`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM resume_positions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("resume_positions not cascaded: %d remain", n)
	}
}
