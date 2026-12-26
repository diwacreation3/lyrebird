// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

type progressPutRequest struct {
	PositionMs int64 `json:"position_ms"`
}

type progressGetResponse struct {
	TrackID    string `json:"track_id"`
	PositionMs int64  `json:"position_ms"`
	UpdatedAt  int64  `json:"updated_at"`
}

type progressListItem struct {
	TrackID    string   `json:"track_id"`
	PositionMs int64    `json:"position_ms"`
	UpdatedAt  int64    `json:"updated_at"`
	Track      apiTrack `json:"track"`
}

type progressListResponse struct {
	Items []progressListItem `json:"items"`
}

// Sanity ceiling — anything above is a client bug.
const maxProgressMs = 24 * 60 * 60 * 1000

func (h *Handler) putProgress(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	trackID := strings.TrimSpace(r.PathValue("track_id"))
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req progressPutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.PositionMs < 0 || req.PositionMs > maxProgressMs {
		writeError(w, http.StatusBadRequest, "position_ms out of range")
		return
	}

	var live int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM tracks WHERE id = ? AND deleted_at IS NULL`, trackID,
	).Scan(&live); err != nil {
		slog.Error("putProgress track check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if live == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(), `
		INSERT INTO resume_positions (user_id, track_id, position_ms, updated_at)
		VALUES (?, ?, ?, strftime('%s','now'))
		ON CONFLICT(user_id, track_id) DO UPDATE SET
			position_ms = excluded.position_ms,
			updated_at = excluded.updated_at
	`, sess.UserID, trackID, req.PositionMs); err != nil {
		slog.Error("putProgress upsert", "err", err)
		writeError(w, http.StatusInternalServerError, "upsert failed")
		return
	}

	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) getProgress(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	trackID := strings.TrimSpace(r.PathValue("track_id"))
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	var position, updatedAt int64
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT position_ms, updated_at FROM resume_positions
		WHERE user_id = ? AND track_id = ?
	`, sess.UserID, trackID).Scan(&position, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "no progress")
		return
	}
	if err != nil {
		slog.Error("getProgress", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	writeJSON(w, http.StatusOK, progressGetResponse{
		TrackID:    trackID,
		PositionMs: position,
		UpdatedAt:  updatedAt,
	})
}

func (h *Handler) deleteProgress(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	trackID := strings.TrimSpace(r.PathValue("track_id"))
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(),
		`DELETE FROM resume_positions WHERE user_id = ? AND track_id = ?`,
		sess.UserID, trackID,
	); err != nil {
		slog.Error("deleteProgress", "err", err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}

	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) listProgress(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), 20)
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}

	// Only show meaningful positions (>10s in). Filters noise from
	// accidental track clicks.
	const minMs = 10000

	q := `SELECT rp.track_id, rp.position_ms, rp.updated_at, ` + trackCols + `
		FROM resume_positions rp
		JOIN tracks t ON t.id = rp.track_id
		LEFT JOIN track_cover tc ON tc.track_id = t.id
		WHERE rp.user_id = ? AND rp.position_ms >= ? AND t.deleted_at IS NULL
		ORDER BY rp.updated_at DESC
		LIMIT ?`

	rows, err := h.DB.QueryContext(r.Context(), q, sess.UserID, minMs, limit)
	if err != nil {
		slog.Error("listProgress", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	items := []progressListItem{}
	for rows.Next() {
		var it progressListItem
		var t scannedTrack
		if err := rows.Scan(
			&it.TrackID, &it.PositionMs, &it.UpdatedAt,
			&t.id, &t.path, &t.format,
			&t.title, &t.artist, &t.album, &t.albumArtist,
			&t.trackNo, &t.discNo, &t.year, &t.genre,
			&t.size, &t.mtime, &t.addedAt, &t.updatedAt,
			&t.coverHash, &t.coverSource, &t.hasLyrics,
			&t.locked, &t.contentHash,
		); err != nil {
			slog.Error("listProgress scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		it.Track = t.toAPI()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		slog.Error("listProgress rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	writeJSON(w, http.StatusOK, progressListResponse{Items: items})
}
