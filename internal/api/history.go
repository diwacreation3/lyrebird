// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
)

type playRequest struct {
	TrackID    string `json:"track_id"`
	MsPlayed   int    `json:"ms_played"`
	DurationMs int    `json:"duration_ms"`
}

type playResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

type historyEntry struct {
	ID         int64    `json:"id"`
	PlayedAt   int64    `json:"played_at"`
	MsPlayed   int64    `json:"ms_played"`
	DurationMs int64    `json:"duration_ms"`
	Track      apiTrack `json:"track"`
}

type historyResponse struct {
	Plays      []historyEntry `json:"plays"`
	NextCursor int64          `json:"next_cursor,omitempty"`
}

type artistCount struct {
	Artist        string `json:"artist"`
	PlayCount     int64  `json:"play_count"`
	TotalMsPlayed int64  `json:"total_ms_played"`
}

type topArtistsResponse struct {
	Artists []artistCount `json:"artists"`
}

func (h *Handler) reportPlay(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req playRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.TrackID = strings.TrimSpace(req.TrackID)
	if req.TrackID == "" {
		writeError(w, http.StatusBadRequest, "track_id required")
		return
	}
	if req.MsPlayed < 0 {
		req.MsPlayed = 0
	}
	if req.DurationMs < 0 {
		req.DurationMs = 0
	}

	var live int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM tracks WHERE id = ? AND deleted_at IS NULL`, req.TrackID,
	).Scan(&live); err != nil {
		slog.Error("reportPlay track check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if live == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	res, err := h.DB.ExecContext(r.Context(), `
		INSERT INTO play_history (user_id, track_id, played_at, ms_played, duration_ms)
		VALUES (?, ?, strftime('%s','now'), ?, ?)
	`, sess.UserID, req.TrackID, req.MsPlayed, req.DurationMs)
	if err != nil {
		slog.Error("reportPlay insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}
	id, _ := res.LastInsertId()

	slog.Debug("play reported",
		"user", sess.Username, "track", req.TrackID,
		"ms_played", req.MsPlayed, "duration_ms", req.DurationMs)

	writeJSON(w, http.StatusOK, playResponse{OK: true, ID: id})
}

func (h *Handler) getHistory(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	limit := parseIntDefault(r.URL.Query().Get("limit"), 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	cursor := int64(parseIntDefault(r.URL.Query().Get("cursor"), 0))

	// Each track appears once, at its most recent play (MAX(id) per track).
	q := `SELECT ph.id, ph.played_at, ph.ms_played, ph.duration_ms, ` + trackCols + `
		FROM play_history ph
		JOIN tracks t ON t.id = ph.track_id
		LEFT JOIN track_cover tc ON tc.track_id = t.id
		JOIN (
			SELECT track_id, MAX(id) AS max_id
			FROM play_history
			WHERE user_id = ?
			GROUP BY track_id
		) latest ON latest.max_id = ph.id
		WHERE t.deleted_at IS NULL`
	args := []interface{}{sess.UserID}
	if cursor > 0 {
		q += ` AND ph.id < ?`
		args = append(args, cursor)
	}
	q += ` ORDER BY ph.id DESC LIMIT ?`
	args = append(args, limit+1)

	rows, err := h.DB.QueryContext(r.Context(), q, args...)
	if err != nil {
		slog.Error("getHistory", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var out []historyEntry
	for rows.Next() {
		var e historyEntry
		var t scannedTrack
		if err := rows.Scan(
			&e.ID, &e.PlayedAt, &e.MsPlayed, &e.DurationMs,
			&t.id, &t.path, &t.format,
			&t.title, &t.artist, &t.album, &t.albumArtist,
			&t.trackNo, &t.discNo, &t.year, &t.genre,
			&t.size, &t.mtime, &t.addedAt, &t.updatedAt,
			&t.coverHash, &t.coverSource, &t.hasLyrics, &t.locked, &t.contentHash,
		); err != nil {
			slog.Error("getHistory scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		e.Track = t.toAPI()
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		slog.Error("getHistory rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	var nextCursor int64
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	if out == nil {
		out = []historyEntry{}
	}

	writeJSON(w, http.StatusOK, historyResponse{Plays: out, NextCursor: nextCursor})
}
func (h *Handler) getTopArtists(w http.ResponseWriter, r *http.Request) {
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

	// Threshold: a play counts if ms_played >= min(duration*0.5, 30000).
	// duration defaults to 60s when unknown (0 or NULL) → threshold 30s.
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT t.artist AS artist,
		       COUNT(*) AS play_count,
		       COALESCE(SUM(ph.ms_played), 0) AS total_ms
		FROM play_history ph
		JOIN tracks t ON t.id = ph.track_id
		WHERE ph.user_id = ?
		  AND t.deleted_at IS NULL
		  AND t.artist IS NOT NULL AND t.artist != ''
		  AND ph.ms_played >= MIN(COALESCE(NULLIF(ph.duration_ms, 0), 60000) * 0.5, 30000)
		GROUP BY t.artist
		ORDER BY play_count DESC, t.artist ASC
		LIMIT ?
	`, sess.UserID, limit)
	if err != nil {
		slog.Error("getTopArtists", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	out := []artistCount{}
	for rows.Next() {
		var a artistCount
		if err := rows.Scan(&a.Artist, &a.PlayCount, &a.TotalMsPlayed); err != nil {
			slog.Error("getTopArtists scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		slog.Error("getTopArtists rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	writeJSON(w, http.StatusOK, topArtistsResponse{Artists: out})
}
