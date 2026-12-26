// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/diwacreation3/lyrebird/internal/metadata"
)

type patchTrackRequest struct {
	Title       *string `json:"title,omitempty"`
	Artist      *string `json:"artist,omitempty"`
	Album       *string `json:"album,omitempty"`
	AlbumArtist *string `json:"album_artist,omitempty"`
	TrackNo     *int    `json:"track_no,omitempty"`
	DiscNo      *int    `json:"disc_no,omitempty"`
	Year        *int    `json:"year,omitempty"`
	Genre       *string `json:"genre,omitempty"`
}

func strOrNull(s string) sql.NullString {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func intOrNull(n int) sql.NullInt64 {
	if n == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(n), Valid: true}
}

// patchTrack — admin. Updates any subset of metadata fields, sets locked=1,
// bumps updated_at. Returns the refreshed apiTrack.
func (h *Handler) patchTrack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var req patchTrackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	sets := []string{}
	args := []interface{}{}

	if req.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, strOrNull(*req.Title))
	}
	if req.Artist != nil {
		sets = append(sets, "artist = ?")
		args = append(args, strOrNull(*req.Artist))
	}
	if req.Album != nil {
		sets = append(sets, "album = ?")
		args = append(args, strOrNull(*req.Album))
	}
	if req.AlbumArtist != nil {
		sets = append(sets, "album_artist = ?")
		args = append(args, strOrNull(*req.AlbumArtist))
	}
	if req.TrackNo != nil {
		if *req.TrackNo < 0 {
			writeError(w, http.StatusBadRequest, "track_no must be >= 0")
			return
		}
		sets = append(sets, "track_no = ?")
		args = append(args, intOrNull(*req.TrackNo))
	}
	if req.DiscNo != nil {
		if *req.DiscNo < 0 {
			writeError(w, http.StatusBadRequest, "disc_no must be >= 0")
			return
		}
		sets = append(sets, "disc_no = ?")
		args = append(args, intOrNull(*req.DiscNo))
	}
	if req.Year != nil {
		if *req.Year < 0 || *req.Year > 9999 {
			writeError(w, http.StatusBadRequest, "year out of range")
			return
		}
		sets = append(sets, "year = ?")
		args = append(args, intOrNull(*req.Year))
	}
	if req.Genre != nil {
		sets = append(sets, "genre = ?")
		args = append(args, strOrNull(*req.Genre))
	}

	if len(sets) == 0 {
		writeError(w, http.StatusBadRequest, "no editable fields provided")
		return
	}

	sets = append(sets, "locked = 1", "updated_at = strftime('%s','now')")
	args = append(args, id)

	query := "UPDATE tracks SET " + strings.Join(sets, ", ") + " WHERE id = ? AND deleted_at IS NULL"
	res, err := h.DB.ExecContext(r.Context(), query, args...)
	if err != nil {
		slog.Error("patchTrack update", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id = ?`
	row := h.DB.QueryRowContext(r.Context(), q, id)
	t, err := scanTrackRow(row)
	if err != nil {
		slog.Error("patchTrack reload", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}

	writeJSON(w, http.StatusOK, t.toAPI())
}

// unlockTrack — admin. Clears locked, re-extracts metadata from the file on
// disk, updates the row. Effectively "restore from file".
func (h *Handler) unlockTrack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	var relPath string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT path FROM tracks WHERE id = ? AND deleted_at IS NULL`, id,
	).Scan(&relPath)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}
	if err != nil {
		slog.Error("unlockTrack lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	fullPath, err := h.resolveTrackPath(relPath)
	if err != nil {
		slog.Warn("unlockTrack path", "err", err, "path", relPath)
		writeError(w, http.StatusBadRequest, "path resolves outside library")
		return
	}

	meta, err := metadata.Extract(fullPath)
	if err != nil {
		slog.Warn("unlockTrack extract", "err", err, "path", fullPath)
		writeError(w, http.StatusUnprocessableEntity, "cannot read file: "+err.Error())
		return
	}

	_, err = h.DB.ExecContext(r.Context(), `
		UPDATE tracks SET
			title = ?, artist = ?, album = ?, album_artist = ?,
			track_no = ?, disc_no = ?, year = ?, genre = ?,
			locked = 0,
			updated_at = strftime('%s','now')
		WHERE id = ? AND deleted_at IS NULL
	`,
		strOrNull(meta.Title), strOrNull(meta.Artist),
		strOrNull(meta.Album), strOrNull(meta.AlbumArtist),
		intOrNull(meta.TrackNo), intOrNull(meta.DiscNo),
		intOrNull(meta.Year), strOrNull(meta.Genre),
		id,
	)
	if err != nil {
		slog.Error("unlockTrack update", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id = ?`
	row := h.DB.QueryRowContext(r.Context(), q, id)
	t, err := scanTrackRow(row)
	if err != nil {
		slog.Error("unlockTrack reload", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}

	writeJSON(w, http.StatusOK, t.toAPI())
}
