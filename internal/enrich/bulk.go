// SPDX-License-Identifier: AGPL-3.0-or-later

package enrich

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"
)

type BulkStats struct {
	Total    int
	Fetched  int
	NotFound int
	Errors   int
}

// FetchMissing fills track_lyrics for every live track that has no lyrics row.
// Existing lyrics (embedded / sidecar / manual / lrclib) are never overwritten.
func FetchMissing(ctx context.Context, db *sql.DB, c *Client) (*BulkStats, error) {
	stats := &BulkStats{}

	rows, err := db.QueryContext(ctx, `
		SELECT t.id, t.title, t.artist, t.album
		FROM tracks t
		LEFT JOIN track_lyrics l ON l.track_id = t.id
		WHERE t.deleted_at IS NULL AND l.track_id IS NULL
		ORDER BY t.id
	`)
	if err != nil {
		return nil, err
	}
	type item struct {
		id                   string
		title, artist, album sql.NullString
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.title, &it.artist, &it.album); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stats.Total = len(items)
	slog.Info("lyrics fetch: candidates", "count", len(items))

	insert, err := db.PrepareContext(ctx, `
		INSERT INTO track_lyrics (track_id, lrc, source, updated_at)
		VALUES (?, ?, 'lrclib', strftime('%s','now'))
		ON CONFLICT(track_id) DO NOTHING
	`)
	if err != nil {
		return nil, err
	}
	defer insert.Close()

	for i, it := range items {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		title := strings.TrimSpace(it.title.String)
		artist := strings.TrimSpace(it.artist.String)
		album := strings.TrimSpace(it.album.String)
		if title == "" {
			stats.NotFound++
			continue
		}

		lrc, err := c.FetchLyrics(ctx, title, artist, album)
		switch {
		case err == nil:
			if _, ierr := insert.ExecContext(ctx, it.id, lrc); ierr != nil {
				stats.Errors++
				slog.Warn("lyrics insert error", "id", it.id, "err", ierr)
			} else {
				stats.Fetched++
			}
		case errors.Is(err, ErrNotFound):
			stats.NotFound++
		default:
			stats.Errors++
			slog.Warn("lyrics fetch error", "id", it.id, "title", title, "err", err)
		}

		if (i+1)%10 == 0 {
			slog.Info("lyrics fetch progress",
				"done", i+1, "total", len(items),
				"fetched", stats.Fetched, "not_found", stats.NotFound, "errors", stats.Errors)
		}
		time.Sleep(250 * time.Millisecond) // polite rate limit for lrclib
	}
	return stats, nil
}
