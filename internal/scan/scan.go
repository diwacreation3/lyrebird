// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scan walks a music library directory and synchronises its
// contents into the tracks table.
package scan

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/diwacreation3/lyrebird/internal/metadata"
)

// Stats is what a scan reports back.
type Stats struct {
	FilesSeen     int
	FilesSkipped  int
	FilesIndexed  int
	FilesDeleted  int
	CoversWritten int
	LyricsWritten int
	HashesWritten int
	Errors        []string
	DurationMs    int64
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
	DB        *sql.DB
	Root      string
	CoversDir string // where to write cover files; empty = skip cover handling
	Opts      Options
}

type fileIdentity struct {
	size  int64
	mtime int64
	hash  string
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

	if s.CoversDir != "" {
		if err := os.MkdirAll(s.CoversDir, 0o755); err != nil {
			return stats, fmt.Errorf("create covers dir %s: %w", s.CoversDir, err)
		}
	}

	existing, err := s.loadExistingIdentity(ctx)
	if err != nil {
		return stats, fmt.Errorf("load existing identity: %w", err)
	}

	// 1. Collect candidate files from disk.
	var paths []string
	err = filepath.WalkDir(s.Root, func(path string, d fs.DirEntry, walkErr error) error {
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
		if err := s.indexBatch(ctx, paths[start:end], stats, existing); err != nil {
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
		"covers_written", stats.CoversWritten,
		"lyrics_written", stats.LyricsWritten,
		"hashes_written", stats.HashesWritten,
		"errors", len(stats.Errors),
		"duration_ms", stats.DurationMs,
	)
	return stats, nil
}

func (s *Scanner) loadExistingIdentity(ctx context.Context) (map[string]fileIdentity, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT path, size, mtime, COALESCE(content_hash, '')
		FROM tracks
		WHERE deleted_at IS NULL
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]fileIdentity)
	for rows.Next() {
		var path, hash string
		var size, mtime int64
		if err := rows.Scan(&path, &size, &mtime, &hash); err != nil {
			return nil, err
		}
		m[path] = fileIdentity{size: size, mtime: mtime, hash: hash}
	}
	return m, rows.Err()
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Scanner) indexBatch(ctx context.Context, paths []string, stats *Stats, existing map[string]fileIdentity) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	trackStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO tracks
			(id, path, content_hash, size, mtime, format, title, artist, album, album_artist,
			 track_no, disc_no, year, genre, added_at, updated_at, deleted_at)
		VALUES
			(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, strftime('%s','now'), strftime('%s','now'), NULL)
		ON CONFLICT(path) DO UPDATE SET
			content_hash = excluded.content_hash,
			size = excluded.size,
			mtime = excluded.mtime,
			format = excluded.format,
			title = CASE WHEN tracks.locked = 0 THEN excluded.title ELSE tracks.title END,
			artist = CASE WHEN tracks.locked = 0 THEN excluded.artist ELSE tracks.artist END,
			album = CASE WHEN tracks.locked = 0 THEN excluded.album ELSE tracks.album END,
			album_artist = CASE WHEN tracks.locked = 0 THEN excluded.album_artist ELSE tracks.album_artist END,
			track_no = CASE WHEN tracks.locked = 0 THEN excluded.track_no ELSE tracks.track_no END,
			disc_no = CASE WHEN tracks.locked = 0 THEN excluded.disc_no ELSE tracks.disc_no END,
			year = CASE WHEN tracks.locked = 0 THEN excluded.year ELSE tracks.year END,
			genre = CASE WHEN tracks.locked = 0 THEN excluded.genre ELSE tracks.genre END,
			updated_at = strftime('%s','now'),
			deleted_at = NULL
	`)
	if err != nil {
		return fmt.Errorf("prepare track upsert: %w", err)
	}
	defer trackStmt.Close()

	coverStmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO covers (hash, mime, file_path, added_at)
		VALUES (?, ?, ?, strftime('%s','now'))
	`)
	if err != nil {
		return fmt.Errorf("prepare cover upsert: %w", err)
	}
	defer coverStmt.Close()

	trackCoverStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO track_cover (track_id, cover_hash, source)
		VALUES (?, ?, ?)
		ON CONFLICT(track_id) DO UPDATE SET
			cover_hash = CASE WHEN track_cover.source = 'manual' THEN track_cover.cover_hash ELSE excluded.cover_hash END,
			source = CASE WHEN track_cover.source = 'manual' THEN track_cover.source ELSE excluded.source END
	`)
	if err != nil {
		return fmt.Errorf("prepare track_cover upsert: %w", err)
	}
	defer trackCoverStmt.Close()

	lyricsStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO track_lyrics (track_id, lrc, source, updated_at)
		VALUES (?, ?, ?, strftime('%s','now'))
		ON CONFLICT(track_id) DO UPDATE SET
			lrc = excluded.lrc,
			source = excluded.source,
			updated_at = strftime('%s','now')
	`)
	if err != nil {
		return fmt.Errorf("prepare lyrics upsert: %w", err)
	}
	defer lyricsStmt.Close()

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

		// Reuse hash when the file hasn't changed since last scan.
		var hash string
		if ex, ok := existing[relPath]; ok && ex.size == meta.Size && ex.mtime == meta.Mtime && ex.hash != "" {
			hash = ex.hash
		} else {
			if h, err := hashFile(path); err == nil {
				hash = h
				stats.HashesWritten++
			} else {
				stats.Errors = append(stats.Errors, fmt.Sprintf("hash %s: %v", relPath, err))
			}
		}

		if _, err := trackStmt.ExecContext(ctx,
			id, relPath, nullableString(hash), meta.Size, meta.Mtime, meta.Format,
			nullableString(meta.Title), nullableString(meta.Artist),
			nullableString(meta.Album), nullableString(meta.AlbumArtist),
			nullableInt(meta.TrackNo), nullableInt(meta.DiscNo),
			nullableInt(meta.Year), nullableString(meta.Genre),
		); err != nil {
			stats.FilesSkipped++
			stats.Errors = append(stats.Errors, fmt.Sprintf("upsert %s: %v", relPath, err))
			continue
		}
		stats.FilesIndexed++

		// Cover
		if len(meta.Cover) > 0 && s.CoversDir != "" {
			hash := sha256Hex(meta.Cover)
			coverPath := filepath.Join(s.CoversDir, hash)
			if err := ensureCoverFile(coverPath, meta.Cover); err != nil {
				stats.Errors = append(stats.Errors, fmt.Sprintf("write cover %s: %v", coverPath, err))
			} else {
				if _, err := coverStmt.ExecContext(ctx, hash, meta.CoverMime, coverPath); err != nil {
					stats.Errors = append(stats.Errors, fmt.Sprintf("upsert cover %s: %v", hash, err))
				} else {
					if _, err := trackCoverStmt.ExecContext(ctx, id, hash, meta.CoverSource); err != nil {
						stats.Errors = append(stats.Errors, fmt.Sprintf("link cover %s: %v", id, err))
					} else {
						stats.CoversWritten++
					}
				}
			}
		}

		// Lyrics
		if meta.Lyrics != "" {
			if _, err := lyricsStmt.ExecContext(ctx, id, meta.Lyrics, meta.LyricsSource); err != nil {
				stats.Errors = append(stats.Errors, fmt.Sprintf("upsert lyrics %s: %v", id, err))
			} else {
				stats.LyricsWritten++
			}
		}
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

func normalizePath(root, full string) string {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return full
	}
	return filepath.ToSlash(rel)
}

func trackIDForPath(relPath string) string {
	h := sha256.Sum256([]byte(relPath))
	return fmt.Sprintf("trk_%x", h[:8])
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func ensureCoverFile(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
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
