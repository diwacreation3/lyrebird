// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"
)

type favoritesResponse struct {
	Tracks []apiTrack `json:"tracks"`
}

type favoriteToggleResponse struct {
	Favorited bool `json:"favorited"`
}

func (h *Handler) listFavorites(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + `
		JOIN favorites f ON f.track_id = t.id
		WHERE f.user_id = ? AND t.deleted_at IS NULL
		ORDER BY f.added_at DESC, f.rowid DESC`

	rows, err := h.DB.QueryContext(r.Context(), q, sess.UserID)
	if err != nil {
		slog.Error("listFavorites", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	out := []apiTrack{}
	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			slog.Error("listFavorites scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		slog.Error("listFavorites rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	writeJSON(w, http.StatusOK, favoritesResponse{Tracks: out})
}

func (h *Handler) addFavorite(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	trackID := r.PathValue("track_id")
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	// Track must exist and be live.
	var live int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM tracks WHERE id = ? AND deleted_at IS NULL`, trackID,
	).Scan(&live); err != nil {
		slog.Error("addFavorite track check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if live == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(), `
		INSERT OR IGNORE INTO favorites (user_id, track_id, added_at)
		VALUES (?, ?, strftime('%s','now'))
	`, sess.UserID, trackID); err != nil {
		slog.Error("addFavorite insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}

	writeJSON(w, http.StatusOK, favoriteToggleResponse{Favorited: true})
}

func (h *Handler) removeFavorite(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	trackID := r.PathValue("track_id")
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(),
		`DELETE FROM favorites WHERE user_id = ? AND track_id = ?`, sess.UserID, trackID,
	); err != nil {
		slog.Error("removeFavorite delete", "err", err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}

	writeJSON(w, http.StatusOK, favoriteToggleResponse{Favorited: false})
}
