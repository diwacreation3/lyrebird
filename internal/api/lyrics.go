// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/diwacreation3/lyrebird/internal/enrich"
)

type fetchLyricsResponse struct {
	Fetched      bool   `json:"fetched"`
	Lyrics       string `json:"lyrics,omitempty"`
	LyricsSource string `json:"lyrics_source,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

func (h *Handler) fetchLyrics(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	var title, artist, album sql.NullString
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT title, artist, album FROM tracks WHERE id = ? AND deleted_at IS NULL`, id,
	).Scan(&title, &artist, &album)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}
	if err != nil {
		slog.Error("fetchLyrics track lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	// Already has lyrics? Never overwrite — return what's there.
	var existingLRC, existingSource string
	err = h.DB.QueryRowContext(r.Context(),
		`SELECT lrc, source FROM track_lyrics WHERE track_id = ?`, id,
	).Scan(&existingLRC, &existingSource)
	if err == nil && existingLRC != "" {
		writeJSON(w, http.StatusOK, fetchLyricsResponse{
			Fetched: false, Lyrics: existingLRC, LyricsSource: existingSource, Reason: "already present",
		})
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("fetchLyrics existing lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	if h.Enrich == nil || !h.Enrich.Enabled() {
		writeError(w, http.StatusBadRequest, "lyrics enrichment disabled: set enrichment.lyrics_provider: lrclib in config")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	lrc, err := h.Enrich.FetchLyrics(ctx, title.String, artist.String, album.String)
	if errors.Is(err, enrich.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no synced lyrics found")
		return
	}
	if errors.Is(err, enrich.ErrDisabled) {
		writeError(w, http.StatusBadRequest, "lyrics enrichment disabled")
		return
	}
	if err != nil {
		slog.Warn("fetchLyrics provider", "id", id, "err", err)
		writeError(w, http.StatusBadGateway, "lyrics provider error")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(), `
		INSERT INTO track_lyrics (track_id, lrc, source, updated_at)
		VALUES (?, ?, 'lrclib', strftime('%s','now'))
		ON CONFLICT(track_id) DO NOTHING
	`, id, lrc); err != nil {
		slog.Error("fetchLyrics store", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "store failed")
		return
	}

	var storedLRC, storedSource string
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT lrc, source FROM track_lyrics WHERE track_id = ?`, id,
	).Scan(&storedLRC, &storedSource); err == nil {
		writeJSON(w, http.StatusOK, fetchLyricsResponse{
			Fetched: true, Lyrics: storedLRC, LyricsSource: storedSource,
		})
		return
	}
	writeJSON(w, http.StatusOK, fetchLyricsResponse{Fetched: true, Lyrics: lrc, LyricsSource: "lrclib"})
}
