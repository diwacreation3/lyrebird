// SPDX-License-Identifier: GPL-2.0-or-later

// Package scan walks a music library directory and synchronises its
// contents into the tracks table.
package scan

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/diwacreation3/lyrebird/internal/metadata"
)

// Stats is what a scan reports back.
type Stats struct {
	FilesSeen    int
	FilesSkipped int
	FilesIndexed int
	FilesDeleted int
	Errors       []string
	DurationMs   int64
}

// Options controls a scan.
type Options struct {
	Workers   int
	BatchSize int
}

// DefaultOptions are reasonable defaults for a homelab library.
func DefaultOptions() Options {
	return Options{Workers: 4, BatchSize: 200}
}

// Scanner walks a root and updates the DB.
type Scanner struct {
	DB   *sql.DB
	Root string
	Opts Options
}

// Run walks Root and syncs the DB. Blocks until done or ctx is cancelled.
func (s *Scanner) Run(ctx context.Context) (*Stats, error) {
	start := time.Now()
	stats := &Stats{}
	defer func() { stats.DurationMs = time.Since(start).Milliseconds() }()

	if s.Opts.Workers <= 0 {
		s.Opts.Workers = DefaultOptions().Workers
	}
	if s.Opts.BatchSize <= 0 {
		s.Opts.BatchSize = DefaultOptions().BatchSize
	}

	// 1. Collect candidate files from disk.
	var paths []string
	err := filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			stats.Errors = append(stats.Errors, fmt.Sprintf("walk %s: %v", path, walkErr))
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if _, ok := metadata.FormatFromExt(path); !ok {
			return nil
		}
		paths = append(paths, path)
		stats.FilesSeen++
		return nil
	})
	if err != nil {
		return stats, fmt.Errorf("walk %s: %w", s.Root, err)
	}

	slog.Info("scan: files found", "count", len(paths), "root", s.Root)

	// 2. Index in batches, each batch in its own transaction.
	for start := 0; start < len(paths); start += s.Opts.BatchSize {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		end := start + s.Opts.BatchSize
		if end > len(paths) {
			end = len(paths)
		}
		batch := paths[start:end]
		if err := s.indexBatch(ctx, batch, stats); err != nil {
			return stats, err
		}
	}

	// 3. Soft-delete DB rows whose files are gone.
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		seen[normalizePath(s.Root, p)] = true
	}
	if err := s.markDeleted(ctx, seen, stats); err != nil {
		return stats, err
	}

	slog.Info("scan: done",
		"seen", stats.FilesSeen,
		"indexed", stats.FilesIndexed,
		"deleted", stats.FilesDeleted,
		"errors", len(stats.Errors),
		"duration_ms", stats.DurationMs,
	)
	return stats, nil
}

func (s *Scanner) indexBatch(ctx context.Context, paths []string, stats *Stats) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO tracks
			(id, path, size, mtime, format, title, artist, album, album_artist,
			 track_no, disc_no, year, genre, added_at, updated_at, deleted_at)
		VALUES
			(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, strftime('%s','now'), strftime('%s','now'), NULL)
		ON CONFLICT(path) DO UPDATE SET
			size = excluded.size,
			mtime = excluded.mtime,
			format = excluded.format,
			title = excluded.title,
			artist = excluded.artist,
			album = excluded.album,
			album_artist = excluded.album_artist,
			track_no = excluded.track_no,
			disc_no = excluded.disc_no,
			year = excluded.year,
			genre = excluded.genre,
			updated_at = strftime('%s','now'),
			deleted_at = NULL
	`)
	if err != nil {
		return fmt.Errorf("prepare upsert: %w", err)
	}
	defer stmt.Close()

	for _, path := range paths {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta, err := metadata.Extract(path)
		if err != nil {
			stats.FilesSkipped++
			stats.Errors = append(stats.Errors, fmt.Sprintf("extract %s: %v", path, err))
			continue
		}
		relPath := normalizePath(s.Root, path)
		id := trackIDForPath(relPath)

		_, err = stmt.ExecContext(ctx,
			id, relPath, meta.Size, meta.Mtime, meta.Format,
			nullableString(meta.Title), nullableString(meta.Artist),
			nullableString(meta.Album), nullableString(meta.AlbumArtist),
			nullableInt(meta.TrackNo), nullableInt(meta.DiscNo),
			nullableInt(meta.Year), nullableString(meta.Genre),
		)
		if err != nil {
			stats.FilesSkipped++
			stats.Errors = append(stats.Errors, fmt.Sprintf("upsert %s: %v", relPath, err))
			continue
		}
		stats.FilesIndexed++
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *Scanner) markDeleted(ctx context.Context, seen map[string]bool, stats *Stats) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, path FROM tracks WHERE deleted_at IS NULL`)
	if err != nil {
		return fmt.Errorf("query tracks: %w", err)
	}
	defer rows.Close()

	type pair struct{ id, path string }
	var gone []pair
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return err
		}
		if !seen[path] {
			gone = append(gone, pair{id, path})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(gone) == 0 {
		return nil
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, g := range gone {
		if _, err := stmt.ExecContext(ctx, g.id); err != nil {
			return err
		}
		stats.FilesDeleted++
	}
	return tx.Commit()
}

// normalizePath returns root-relative path with forward slashes (portable).
func normalizePath(root, full string) string {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return full
	}
	return filepath.ToSlash(rel)
}

func trackIDForPath(relPath string) string {
	// SHA-256 of the path, first 8 bytes (16 hex chars). Collision-free in practice.
	h := sha256.Sum256([]byte(relPath))
	return fmt.Sprintf("trk_%x", h[:8])
}

func nullableString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullableInt(n int) sql.NullInt64 {
	if n == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(n), Valid: true}
}
