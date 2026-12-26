// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/db"
)

func fixturesDir(t *testing.T) string {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "fixtures")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("fixtures dir missing: %s (%v)", p, err)
	}
	return p
}

func setupScanner(t *testing.T, root string) (*Scanner, func()) {
	t.Helper()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.Migrate(d); err != nil {
		d.Close()
		t.Fatalf("Migrate: %v", err)
	}
	s := &Scanner{
		DB:        d,
		Root:      root,
		CoversDir: filepath.Join(tmp, "covers"),
	}
	return s, func() { d.Close() }
}

func countLive(t *testing.T, s *Scanner) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM tracks WHERE deleted_at IS NULL`).Scan(&n); err != nil {
		t.Fatalf("count live: %v", err)
	}
	return n
}

func countRows(t *testing.T, s *Scanner, table string) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestScanFixtures(t *testing.T) {
	s, cleanup := setupScanner(t, fixturesDir(t))
	defer cleanup()

	stats, err := s.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if stats.FilesSeen != 7 {
		t.Errorf("FilesSeen = %d, want 7", stats.FilesSeen)
	}
	if stats.FilesIndexed != 7 {
		t.Errorf("FilesIndexed = %d, want 7", stats.FilesIndexed)
	}
	if stats.FilesDeleted != 0 {
		t.Errorf("FilesDeleted = %d, want 0", stats.FilesDeleted)
	}
	if stats.CoversWritten != 2 {
		t.Errorf("CoversWritten = %d, want 2", stats.CoversWritten)
	}
	if stats.LyricsWritten != 2 {
		t.Errorf("LyricsWritten = %d, want 2", stats.LyricsWritten)
	}
	if len(stats.Errors) != 0 {
		t.Errorf("unexpected errors: %v", stats.Errors)
	}

	if n := countLive(t, s); n != 7 {
		t.Errorf("live tracks = %d, want 7", n)
	}
	if n := countRows(t, s, "track_lyrics"); n != 2 {
		t.Errorf("track_lyrics = %d, want 2", n)
	}
	if n := countRows(t, s, "covers"); n != 2 {
		t.Errorf("covers = %d, want 2", n)
	}
	if n := countRows(t, s, "track_cover"); n != 2 {
		t.Errorf("track_cover = %d, want 2", n)
	}

	entries, err := os.ReadDir(s.CoversDir)
	if err != nil {
		t.Fatalf("read covers dir: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("cover files on disk = %d, want 2", len(entries))
	}
}

func TestScanIdempotent(t *testing.T) {
	s, cleanup := setupScanner(t, fixturesDir(t))
	defer cleanup()

	first, err := s.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	second, err := s.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}

	if second.FilesIndexed != first.FilesIndexed {
		t.Errorf("FilesIndexed changed: %d -> %d", first.FilesIndexed, second.FilesIndexed)
	}
	if n := countLive(t, s); n != 7 {
		t.Errorf("after rescan, live tracks = %d, want 7", n)
	}
	if n := countRows(t, s, "track_lyrics"); n != 2 {
		t.Errorf("after rescan, track_lyrics = %d, want 2", n)
	}
	if n := countRows(t, s, "covers"); n != 2 {
		t.Errorf("after rescan, covers = %d, want 2", n)
	}
}

func TestScanSoftDelete(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "music")
	if err := copyDir(fixturesDir(t), work); err != nil {
		t.Fatalf("copyDir: %v", err)
	}

	s, cleanup := setupScanner(t, work)
	defer cleanup()

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if n := countLive(t, s); n != 7 {
		t.Fatalf("after first scan, live = %d, want 7", n)
	}

	if err := os.Remove(filepath.Join(work, "01-mp3.mp3")); err != nil {
		t.Fatalf("remove fixture: %v", err)
	}

	stats, err := s.Run(context.Background())
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if stats.FilesDeleted != 1 {
		t.Errorf("FilesDeleted = %d, want 1", stats.FilesDeleted)
	}
	if n := countLive(t, s); n != 6 {
		t.Errorf("after deletion, live = %d, want 6", n)
	}

	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 7 {
		t.Errorf("total tracks = %d, want 7 (6 live + 1 soft-deleted)", total)
	}
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func TestScanSkipsLockedMetadata(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "music")
	if err := copyDir(fixturesDir(t), work); err != nil {
		t.Fatalf("copyDir: %v", err)
	}

	s, cleanup := setupScanner(t, work)
	defer cleanup()

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 1: %v", err)
	}

	// Admin edit: change title and lock.
	if _, err := s.DB.Exec(
		`UPDATE tracks SET title = 'Manual Edit', locked = 1 WHERE path = '01-mp3.mp3'`,
	); err != nil {
		t.Fatal(err)
	}

	// Rescan — locked metadata must survive.
	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 2: %v", err)
	}

	var title string
	if err := s.DB.QueryRow(
		`SELECT title FROM tracks WHERE path = '01-mp3.mp3'`,
	).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Manual Edit" {
		t.Errorf("locked track title = %q, want 'Manual Edit'", title)
	}

	// Unlock → next scan restores disk tags.
	if _, err := s.DB.Exec(
		`UPDATE tracks SET locked = 0 WHERE path = '01-mp3.mp3'`,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 3: %v", err)
	}
	if err := s.DB.QueryRow(
		`SELECT title FROM tracks WHERE path = '01-mp3.mp3'`,
	).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "MP3 Fixture" {
		t.Errorf("after unlock + rescan title = %q, want 'MP3 Fixture'", title)
	}
}
func TestScanSkipsManualCover(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "music")
	if err := copyDir(fixturesDir(t), work); err != nil {
		t.Fatalf("copyDir: %v", err)
	}

	s, cleanup := setupScanner(t, work)
	defer cleanup()

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 1: %v", err)
	}

	// Find the folder-cover track's id.
	var tid string
	if err := s.DB.QueryRow(
		`SELECT id FROM tracks WHERE path = 'album_with_folder_cover/07-folder-cover.mp3'`,
	).Scan(&tid); err != nil {
		t.Fatalf("find track: %v", err)
	}

	fakeHash := "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := s.DB.Exec(
		`INSERT OR IGNORE INTO covers (hash, mime, file_path, added_at)
		 VALUES (?, 'image/png', ?, strftime('%s','now'))`,
		fakeHash, filepath.Join(s.CoversDir, fakeHash),
	); err != nil {
		t.Fatalf("seed fake cover: %v", err)
	}
	if _, err := s.DB.Exec(
		`UPDATE track_cover SET cover_hash = ?, source = 'manual' WHERE track_id = ?`,
		fakeHash, tid,
	); err != nil {
		t.Fatalf("simulate manual cover: %v", err)
	}

	// Rescan — manual cover must survive.
	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 2: %v", err)
	}

	var afterHash, afterSource string
	if err := s.DB.QueryRow(
		`SELECT cover_hash, source FROM track_cover WHERE track_id = ?`, tid,
	).Scan(&afterHash, &afterSource); err != nil {
		t.Fatalf("read cover: %v", err)
	}
	if afterHash != fakeHash || afterSource != "manual" {
		t.Errorf("manual cover overwritten: hash=%q source=%q", afterHash, afterSource)
	}
}

func TestScanComputesContentHash(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "music")
	if err := copyDir(fixturesDir(t), work); err != nil {
		t.Fatalf("copyDir: %v", err)
	}
	s, cleanup := setupScanner(t, work)
	defer cleanup()

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 1: %v", err)
	}

	var missing int
	if err := s.DB.QueryRow(
		`SELECT COUNT(*) FROM tracks WHERE content_hash IS NULL OR content_hash = ''`,
	).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 0 {
		t.Errorf("%d tracks without hash after scan", missing)
	}

	// Copy a fixture → identical bytes → same hash.
	src := filepath.Join(work, "01-mp3.mp3")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	uploads := filepath.Join(work, "_uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "dup.mp3"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 2: %v", err)
	}

	var h1, h2 string
	if err := s.DB.QueryRow(`SELECT content_hash FROM tracks WHERE path = '01-mp3.mp3'`).Scan(&h1); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`SELECT content_hash FROM tracks WHERE path = '_uploads/dup.mp3'`).Scan(&h2); err != nil {
		t.Fatal(err)
	}
	if h1 == "" || h2 == "" {
		t.Errorf("hashes empty: h1=%q h2=%q", h1, h2)
	}
	if h1 != h2 {
		t.Errorf("identical files got different hashes: %q vs %q", h1, h2)
	}
}

func TestScanRehashesOnChange(t *testing.T) {
	tmp := t.TempDir()
	work := filepath.Join(tmp, "music")
	if err := copyDir(fixturesDir(t), work); err != nil {
		t.Fatalf("copyDir: %v", err)
	}
	s, cleanup := setupScanner(t, work)
	defer cleanup()

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 1: %v", err)
	}
	var h1 string
	if err := s.DB.QueryRow(`SELECT content_hash FROM tracks WHERE path = '01-mp3.mp3'`).Scan(&h1); err != nil {
		t.Fatal(err)
	}
	if h1 == "" {
		t.Fatal("initial hash empty")
	}

	// Append a byte — mtime changes and content changes.
	f, err := os.OpenFile(filepath.Join(work, "01-mp3.mp3"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte{0}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Run(context.Background()); err != nil {
		t.Fatalf("scan 2: %v", err)
	}
	var h2 string
	if err := s.DB.QueryRow(`SELECT content_hash FROM tracks WHERE path = '01-mp3.mp3'`).Scan(&h2); err != nil {
		t.Fatal(err)
	}
	if h2 == "" {
		t.Error("new hash empty")
	}
	if h2 == h1 {
		t.Errorf("hash unchanged after file modification: %q", h2)
	}
}
