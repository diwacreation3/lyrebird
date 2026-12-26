// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

type playlistSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	TrackCount    int    `json:"track_count"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
	ContainsTrack *bool  `json:"contains_track,omitempty"`
}

type playlistDetail struct {
	playlistSummary
	Tracks []apiTrack `json:"tracks"`
}

type listPlaylistsResponse struct {
	Playlists []playlistSummary `json:"playlists"`
}

type createPlaylistRequest struct {
	Name string `json:"name"`
}

type renamePlaylistRequest struct {
	Name string `json:"name"`
}

type addTrackRequest struct {
	TrackID string `json:"track_id"`
}

type addTrackResponse struct {
	Added    bool           `json:"added"`
	Playlist playlistDetail `json:"playlist"`
}

type reorderRequest struct {
	TrackIDs []string `json:"track_ids"`
}

func newPlaylistID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	return fmt.Sprintf("pl_%x", b)
}

func (h *Handler) playlistOwnedBy(ctx context.Context, playlistID, userID string) (bool, error) {
	var owner string
	err := h.DB.QueryRowContext(ctx, `SELECT owner_id FROM playlists WHERE id = ?`, playlistID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return owner == userID, nil
}

func (h *Handler) loadPlaylistDetail(ctx context.Context, id string) (*playlistDetail, error) {
	var p playlistSummary
	err := h.DB.QueryRowContext(ctx, `
		SELECT p.id, p.name, p.created_at, p.updated_at,
		       (SELECT COUNT(*) FROM playlist_tracks pt WHERE pt.playlist_id = p.id) AS track_count
		FROM playlists p WHERE p.id = ?
	`, id).Scan(&p.ID, &p.Name, &p.CreatedAt, &p.UpdatedAt, &p.TrackCount)
	if err != nil {
		return nil, err
	}

	q := `SELECT ` + trackCols + trackFrom +
		` JOIN playlist_tracks pt ON pt.track_id = t.id
		  WHERE pt.playlist_id = ? AND t.deleted_at IS NULL
		  ORDER BY pt.position ASC`
	rows, err := h.DB.QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tracks := []apiTrack{}
	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &playlistDetail{playlistSummary: p, Tracks: tracks}, nil
}

func (h *Handler) listPlaylists(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	trackID := strings.TrimSpace(r.URL.Query().Get("track_id"))

	var (
		rows *sql.Rows
		err  error
	)
	if trackID != "" {
		rows, err = h.DB.QueryContext(r.Context(), `
			SELECT p.id, p.name, p.created_at, p.updated_at,
			       (SELECT COUNT(*) FROM playlist_tracks pt WHERE pt.playlist_id = p.id) AS track_count,
			       EXISTS(SELECT 1 FROM playlist_tracks x WHERE x.playlist_id = p.id AND x.track_id = ?) AS contains_track
			FROM playlists p
			WHERE p.owner_id = ?
			ORDER BY p.updated_at DESC, p.rowid DESC
		`, trackID, sess.UserID)
	} else {
		rows, err = h.DB.QueryContext(r.Context(), `
			SELECT p.id, p.name, p.created_at, p.updated_at,
			       (SELECT COUNT(*) FROM playlist_tracks pt WHERE pt.playlist_id = p.id) AS track_count
			FROM playlists p
			WHERE p.owner_id = ?
			ORDER BY p.updated_at DESC, p.rowid DESC
		`, sess.UserID)
	}
	if err != nil {
		slog.Error("listPlaylists", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	out := []playlistSummary{}
	for rows.Next() {
		var p playlistSummary
		if trackID != "" {
			var contains int
			if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt, &p.UpdatedAt, &p.TrackCount, &contains); err != nil {
				slog.Error("listPlaylists scan", "err", err)
				writeError(w, http.StatusInternalServerError, "scan failed")
				return
			}
			b := contains > 0
			p.ContainsTrack = &b
		} else {
			if err := rows.Scan(&p.ID, &p.Name, &p.CreatedAt, &p.UpdatedAt, &p.TrackCount); err != nil {
				slog.Error("listPlaylists scan", "err", err)
				writeError(w, http.StatusInternalServerError, "scan failed")
				return
			}
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		slog.Error("listPlaylists rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	writeJSON(w, http.StatusOK, listPlaylistsResponse{Playlists: out})
}

func (h *Handler) createPlaylist(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req createPlaylistRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	if len(name) > 120 {
		writeError(w, http.StatusBadRequest, "name too long")
		return
	}

	id := newPlaylistID()
	if _, err := h.DB.ExecContext(r.Context(), `
		INSERT INTO playlists (id, owner_id, name, created_at, updated_at)
		VALUES (?, ?, ?, strftime('%s','now'), strftime('%s','now'))
	`, id, sess.UserID, name); err != nil {
		slog.Error("createPlaylist insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}

	var p playlistSummary
	if err := h.DB.QueryRowContext(r.Context(), `
		SELECT id, name, created_at, updated_at FROM playlists WHERE id = ?
	`, id).Scan(&p.ID, &p.Name, &p.CreatedAt, &p.UpdatedAt); err != nil {
		slog.Error("createPlaylist reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}

	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) getPlaylist(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")
	owned, err := h.playlistOwnedBy(r.Context(), id, sess.UserID)
	if err != nil {
		slog.Error("getPlaylist owned check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if !owned {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}

	detail, err := h.loadPlaylistDetail(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}
	if err != nil {
		slog.Error("getPlaylist detail", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) renamePlaylist(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req renamePlaylistRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	if len(name) > 120 {
		writeError(w, http.StatusBadRequest, "name too long")
		return
	}

	res, err := h.DB.ExecContext(r.Context(), `
		UPDATE playlists SET name = ?, updated_at = strftime('%s','now')
		WHERE id = ? AND owner_id = ?
	`, name, id, sess.UserID)
	if err != nil {
		slog.Error("renamePlaylist update", "err", err)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}

	detail, err := h.loadPlaylistDetail(r.Context(), id)
	if err != nil {
		slog.Error("renamePlaylist reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) deletePlaylist(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")

	res, err := h.DB.ExecContext(r.Context(), `
		DELETE FROM playlists WHERE id = ? AND owner_id = ?
	`, id, sess.UserID)
	if err != nil {
		slog.Error("deletePlaylist", "err", err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) addPlaylistTrack(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req addTrackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	trackID := strings.TrimSpace(req.TrackID)
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "track_id required")
		return
	}

	owned, err := h.playlistOwnedBy(r.Context(), id, sess.UserID)
	if err != nil {
		slog.Error("addPlaylistTrack owned", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if !owned {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}

	var live int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM tracks WHERE id = ? AND deleted_at IS NULL`, trackID,
	).Scan(&live); err != nil {
		slog.Error("addPlaylistTrack track check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if live == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("addPlaylistTrack begin", "err", err)
		writeError(w, http.StatusInternalServerError, "transaction failed")
		return
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(r.Context(), `
		INSERT OR IGNORE INTO playlist_tracks (playlist_id, track_id, position, added_at)
		SELECT ?, ?, COALESCE(MAX(position), -1) + 1, strftime('%s','now')
		FROM playlist_tracks WHERE playlist_id = ?
	`, id, trackID, id)
	if err != nil {
		slog.Error("addPlaylistTrack insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}
	n, _ := res.RowsAffected()
	added := n > 0

	if added {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE playlists SET updated_at = strftime('%s','now') WHERE id = ?`, id,
		); err != nil {
			slog.Error("addPlaylistTrack touch", "err", err)
			writeError(w, http.StatusInternalServerError, "update failed")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		slog.Error("addPlaylistTrack commit", "err", err)
		writeError(w, http.StatusInternalServerError, "commit failed")
		return
	}

	detail, err := h.loadPlaylistDetail(r.Context(), id)
	if err != nil {
		slog.Error("addPlaylistTrack reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, addTrackResponse{Added: added, Playlist: *detail})
}

func (h *Handler) removePlaylistTrack(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")
	trackID := r.PathValue("track_id")
	if trackID == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	owned, err := h.playlistOwnedBy(r.Context(), id, sess.UserID)
	if err != nil {
		slog.Error("removePlaylistTrack owned", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if !owned {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("removePlaylistTrack begin", "err", err)
		writeError(w, http.StatusInternalServerError, "transaction failed")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		`DELETE FROM playlist_tracks WHERE playlist_id = ? AND track_id = ?`, id, trackID,
	); err != nil {
		slog.Error("removePlaylistTrack delete", "err", err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE playlists SET updated_at = strftime('%s','now') WHERE id = ?`, id,
	); err != nil {
		slog.Error("removePlaylistTrack touch", "err", err)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("removePlaylistTrack commit", "err", err)
		writeError(w, http.StatusInternalServerError, "commit failed")
		return
	}

	detail, err := h.loadPlaylistDetail(r.Context(), id)
	if err != nil {
		slog.Error("removePlaylistTrack reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) reorderPlaylist(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var req reorderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	owned, err := h.playlistOwnedBy(r.Context(), id, sess.UserID)
	if err != nil {
		slog.Error("reorderPlaylist owned", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if !owned {
		writeError(w, http.StatusNotFound, "playlist not found")
		return
	}

	// Load current track set.
	rows, err := h.DB.QueryContext(r.Context(),
		`SELECT track_id FROM playlist_tracks WHERE playlist_id = ?`, id)
	if err != nil {
		slog.Error("reorderPlaylist current", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	current := map[string]bool{}
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		current[tid] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	// Validate input: same set, no duplicates.
	seen := map[string]bool{}
	for _, tid := range req.TrackIDs {
		if seen[tid] {
			writeError(w, http.StatusBadRequest, "duplicate track_id in reorder")
			return
		}
		if !current[tid] {
			writeError(w, http.StatusBadRequest, "track not in playlist: "+tid)
			return
		}
		seen[tid] = true
	}
	if len(seen) != len(current) {
		writeError(w, http.StatusBadRequest, "reorder must include every track in the playlist")
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("reorderPlaylist begin", "err", err)
		writeError(w, http.StatusInternalServerError, "transaction failed")
		return
	}
	defer tx.Rollback()

	upd, err := tx.PrepareContext(r.Context(),
		`UPDATE playlist_tracks SET position = ? WHERE playlist_id = ? AND track_id = ?`)
	if err != nil {
		slog.Error("reorderPlaylist prepare", "err", err)
		writeError(w, http.StatusInternalServerError, "prepare failed")
		return
	}
	defer upd.Close()

	for pos, tid := range req.TrackIDs {
		if _, err := upd.ExecContext(r.Context(), pos, id, tid); err != nil {
			slog.Error("reorderPlaylist update", "err", err)
			writeError(w, http.StatusInternalServerError, "update failed")
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE playlists SET updated_at = strftime('%s','now') WHERE id = ?`, id,
	); err != nil {
		slog.Error("reorderPlaylist touch", "err", err)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("reorderPlaylist commit", "err", err)
		writeError(w, http.StatusInternalServerError, "commit failed")
		return
	}

	detail, err := h.loadPlaylistDetail(r.Context(), id)
	if err != nil {
		slog.Error("reorderPlaylist reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}
