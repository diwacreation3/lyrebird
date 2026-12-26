// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateFresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var name string
	if err := d.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='meta'`).Scan(&name); err != nil {
		t.Fatalf("meta table not found: %v", err)
	}

	rows, err := d.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	defer rows.Close()
	applied := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		if !applied[e.Name()] {
			t.Errorf("migration %s not applied", e.Name())
		}
	}
}

func TestMigrateIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate first: %v", err)
	}
	var count1 int
	if err := d.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count1); err != nil {
		t.Fatalf("count1: %v", err)
	}

	if err := Migrate(d); err != nil {
		t.Fatalf("Migrate second: %v", err)
	}
	var count2 int
	if err := d.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count2); err != nil {
		t.Fatalf("count2: %v", err)
	}
	if count1 != count2 {
		t.Errorf("schema_migrations count grew on re-run: %d -> %d", count1, count2)
	}
}

func TestWALEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	var mode string
	if err := d.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
}
