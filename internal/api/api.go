// SPDX-License-Identifier: AGPL-3.0-or-later

// Package api provides HTTP JSON handlers for the Lyrebird API.
package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/diwacreation3/lyrebird/internal/auth"
	"github.com/diwacreation3/lyrebird/internal/enrich"
	"github.com/diwacreation3/lyrebird/internal/scan"
)

// Handler serves the /api/v1/* endpoints.
type Handler struct {
	DB        *sql.DB
	CoversDir string
	TrashDir  string
	MusicRoot string
	PublicURL string
	Sessions  *auth.Manager
	Enrich    *enrich.Client
	Scanner   *scan.Scanner
	Version   string

	scanMu sync.Mutex
}

// Register attaches all API routes to the given mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tracks", h.withAuth(h.listTracks))
	mux.HandleFunc("GET /api/v1/tracks/{id}", h.withAuth(h.getTrack))
	mux.HandleFunc("GET /api/v1/search", h.withAuth(h.search))
	mux.HandleFunc("GET /api/v1/covers/{hash}", h.withAuth(h.getCover))
	mux.HandleFunc("POST /api/v1/tracks/{id}/lyrics/fetch", h.withAuth(h.fetchLyrics))

	mux.HandleFunc("GET /api/v1/playlists", h.withAuth(h.listPlaylists))
	mux.HandleFunc("POST /api/v1/playlists", h.withAuth(h.createPlaylist))
	mux.HandleFunc("GET /api/v1/playlists/{id}", h.withAuth(h.getPlaylist))
	mux.HandleFunc("PATCH /api/v1/playlists/{id}", h.withAuth(h.renamePlaylist))
	mux.HandleFunc("DELETE /api/v1/playlists/{id}", h.withAuth(h.deletePlaylist))
	mux.HandleFunc("POST /api/v1/playlists/{id}/tracks", h.withAuth(h.addPlaylistTrack))
	mux.HandleFunc("DELETE /api/v1/playlists/{id}/tracks/{track_id}", h.withAuth(h.removePlaylistTrack))
	mux.HandleFunc("PUT /api/v1/playlists/{id}/order", h.withAuth(h.reorderPlaylist))

	mux.HandleFunc("GET /api/v1/favorites", h.withAuth(h.listFavorites))
	mux.HandleFunc("POST /api/v1/favorites/{track_id}", h.withAuth(h.addFavorite))
	mux.HandleFunc("DELETE /api/v1/favorites/{track_id}", h.withAuth(h.removeFavorite))

	mux.HandleFunc("POST /api/v1/play", h.withAuth(h.reportPlay))
	mux.HandleFunc("GET /api/v1/history", h.withAuth(h.getHistory))
	mux.HandleFunc("GET /api/v1/artists/top", h.withAuth(h.getTopArtists))

	mux.HandleFunc("PUT /api/v1/progress/{track_id}", h.withAuth(h.putProgress))
	mux.HandleFunc("GET /api/v1/progress/{track_id}", h.withAuth(h.getProgress))
	mux.HandleFunc("DELETE /api/v1/progress/{track_id}", h.withAuth(h.deleteProgress))
	mux.HandleFunc("GET /api/v1/progress", h.withAuth(h.listProgress))

	mux.HandleFunc("GET /api/v1/admin/users", h.requireAdmin(h.adminListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", h.requireAdmin(h.adminCreateUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/password", h.requireAdmin(h.adminResetPassword))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", h.requireAdmin(h.adminDeleteUser))

	mux.HandleFunc("PATCH /api/v1/tracks/{id}", h.requireAdmin(h.patchTrack))
	mux.HandleFunc("POST /api/v1/tracks/{id}/unlock", h.requireAdmin(h.unlockTrack))

	mux.HandleFunc("POST /api/v1/tracks/{id}/cover", h.requireAdmin(h.uploadTrackCover))
	mux.HandleFunc("DELETE /api/v1/tracks/{id}/cover", h.requireAdmin(h.revertTrackCover))

	mux.HandleFunc("POST /api/v1/library/scan", h.requireAdmin(h.triggerScan))
	mux.HandleFunc("POST /api/v1/library/upload", h.requireAdmin(h.uploadLibraryTrack))

	mux.HandleFunc("GET /api/v1/admin/duplicates", h.requireAdmin(h.adminListDuplicates))
	mux.HandleFunc("DELETE /api/v1/admin/duplicates/{track_id}", h.requireAdmin(h.adminDeleteDuplicate))
	mux.HandleFunc("GET /api/v1/sync/changes", h.withAuth(h.syncChanges))
	mux.HandleFunc("GET /api/v1/sync/manifest", h.withAuth(h.syncManifest))
	mux.HandleFunc("GET /api/v1/sync/head", h.withAuth(h.syncHead))

	// Public: QR connect (no auth) — used by login page's "Connect mobile
	// app" card. Encodes the server base URL; no secrets.
	mux.HandleFunc("GET /api/v1/connect/qr.png", h.connectQR)

	// Public: discovery / capability negotiation (no auth). Used by
	// Kotlin client QR-connect preflight.
	mux.HandleFunc("GET /api/v1/info", h.getInfo)

	mux.HandleFunc("GET /stream/{id}", h.withAuth(h.stream))

	// Public: login is the entry point; logout is a no-op without a cookie.
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)
	mux.HandleFunc("GET /api/v1/auth/me", h.withAuth(h.me))
}

type apiTrack struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Format      string `json:"format"`
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	Album       string `json:"album,omitempty"`
	AlbumArtist string `json:"album_artist,omitempty"`
	TrackNo     int    `json:"track_no,omitempty"`
	DiscNo      int    `json:"disc_no,omitempty"`
	Year        int    `json:"year,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Size        int64  `json:"size"`
	Mtime       int64  `json:"mtime"`
	AddedAt     int64  `json:"added_at"`
	UpdatedAt   int64  `json:"updated_at"`
	CoverHash   string `json:"cover_hash,omitempty"`
	CoverSource string `json:"cover_source,omitempty"`
	HasLyrics   bool   `json:"has_lyrics"`
	Locked      bool   `json:"locked,omitempty"`
	ContentHash string `json:"content_hash,omitempty"`
}

type apiTrackDetail struct {
	apiTrack
	Lyrics       string `json:"lyrics,omitempty"`
	LyricsSource string `json:"lyrics_source,omitempty"`
}

type listResponse struct {
	Tracks     []apiTrack `json:"tracks"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

type searchResponse struct {
	Tracks []apiTrack `json:"tracks"`
	Query  string     `json:"query"`
}

type errorResponse struct {
	Error string `json:"error"`
}

const trackCols = `
	t.id, t.path, t.format, t.title, t.artist, t.album, t.album_artist,
	t.track_no, t.disc_no, t.year, t.genre, t.size, t.mtime, t.added_at, t.updated_at,
	tc.cover_hash, tc.source,
	EXISTS(SELECT 1 FROM track_lyrics tl WHERE tl.track_id = t.id),
	t.locked,
	COALESCE(t.content_hash, '')`

const trackFrom = `
	FROM tracks t
	LEFT JOIN track_cover tc ON tc.track_id = t.id`

type scannedTrack struct {
	id, path, format                  string
	title, artist, album, albumArtist sql.NullString
	trackNo, discNo, year             sql.NullInt64
	genre                             sql.NullString
	size, mtime, addedAt, updatedAt   int64
	coverHash, coverSource            sql.NullString
	hasLyrics                         int
	locked                            int
	contentHash                       string
}

func scanTrackRow(s interface{ Scan(...interface{}) error }) (scannedTrack, error) {
	var t scannedTrack
	err := s.Scan(
		&t.id, &t.path, &t.format, &t.title, &t.artist, &t.album, &t.albumArtist,
		&t.trackNo, &t.discNo, &t.year, &t.genre, &t.size, &t.mtime, &t.addedAt, &t.updatedAt,
		&t.coverHash, &t.coverSource, &t.hasLyrics, &t.locked, &t.contentHash,
	)
	return t, err
}

func (t scannedTrack) toAPI() apiTrack {
	return apiTrack{
		ID:          t.id,
		Path:        t.path,
		Format:      t.format,
		Title:       t.title.String,
		Artist:      t.artist.String,
		Album:       t.album.String,
		AlbumArtist: t.albumArtist.String,
		TrackNo:     int(t.trackNo.Int64),
		DiscNo:      int(t.discNo.Int64),
		Year:        int(t.year.Int64),
		Genre:       t.genre.String,
		Size:        t.size,
		Mtime:       t.mtime,
		AddedAt:     t.addedAt,
		UpdatedAt:   t.updatedAt,
		CoverHash:   t.coverHash.String,
		CoverSource: t.coverSource.String,
		HasLyrics:   t.hasLyrics > 0,
		Locked:      t.locked > 0,
		ContentHash: t.contentHash,
	}
}

func (h *Handler) listTracks(w http.ResponseWriter, r *http.Request) {
	limit := parseIntDefault(r.URL.Query().Get("limit"), 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 500 {
		limit = 500
	}
	cursor := r.URL.Query().Get("cursor")

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.deleted_at IS NULL`
	args := []interface{}{}
	if cursor != "" {
		q += ` AND t.id > ?`
		args = append(args, cursor)
	}
	q += ` ORDER BY t.id ASC LIMIT ?`
	args = append(args, limit+1)

	rows, err := h.DB.QueryContext(r.Context(), q, args...)
	if err != nil {
		slog.Error("listTracks query", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var out []apiTrack
	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			slog.Error("listTracks scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		slog.Error("listTracks rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}
	if out == nil {
		out = []apiTrack{}
	}

	writeJSON(w, http.StatusOK, listResponse{Tracks: out, NextCursor: nextCursor})
}

func (h *Handler) getTrack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id = ? AND t.deleted_at IS NULL`
	row := h.DB.QueryRowContext(r.Context(), q, id)
	t, err := scanTrackRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}
	if err != nil {
		slog.Error("getTrack scan", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	detail := apiTrackDetail{apiTrack: t.toAPI()}

	var lrc, src sql.NullString
	err = h.DB.QueryRowContext(r.Context(),
		`SELECT lrc, source FROM track_lyrics WHERE track_id = ?`, id,
	).Scan(&lrc, &src)
	if err == nil {
		detail.Lyrics = lrc.String
		detail.LyricsSource = src.String
	} else if !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("getTrack lyrics", "err", err, "id", id)
	}

	writeJSON(w, http.StatusOK, detail)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("q"))
	if raw == "" {
		writeError(w, http.StatusBadRequest, "missing q")
		return
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), 50)
	if limit < 1 {
		limit = 1
	}
	if limit > 500 {
		limit = 500
	}

	fts := sanitizeFTSQuery(raw)
	if fts == "" {
		writeJSON(w, http.StatusOK, searchResponse{Tracks: []apiTrack{}, Query: raw})
		return
	}

	sqlStr := `SELECT ` + trackCols + trackFrom + `
		JOIN tracks_fts ON tracks_fts.rowid = t.rowid
		WHERE tracks_fts MATCH ? AND t.deleted_at IS NULL
		ORDER BY rank LIMIT ?`

	rows, err := h.DB.QueryContext(r.Context(), sqlStr, fts, limit)
	if err != nil {
		slog.Error("search query", "err", err, "raw", raw, "fts", fts)
		writeError(w, http.StatusInternalServerError, "search failed")
		return
	}
	defer rows.Close()

	var out []apiTrack
	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			slog.Error("search scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		slog.Error("search rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}
	if out == nil {
		out = []apiTrack{}
	}

	writeJSON(w, http.StatusOK, searchResponse{Tracks: out, Query: raw})
}

func (h *Handler) getCover(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if len(hash) != 64 {
		writeError(w, http.StatusBadRequest, "bad hash")
		return
	}
	for _, c := range hash {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			writeError(w, http.StatusBadRequest, "bad hash")
			return
		}
	}

	var mime string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT mime FROM covers WHERE hash = ?`, hash,
	).Scan(&mime)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "cover not found")
		return
	}
	if err != nil {
		slog.Error("getCover lookup", "err", err, "hash", hash)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	path := filepath.Join(h.CoversDir, hash)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "cover file missing")
			return
		}
		slog.Error("getCover open", "err", err, "path", path)
		writeError(w, http.StatusInternalServerError, "open failed")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if _, err := io.Copy(w, f); err != nil {
		slog.Error("getCover copy", "err", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func parseIntDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// sanitizeFTSQuery turns a raw user query into a safe FTS5 MATCH expression.
// Splits on non-alphanumeric characters; each token gets a '*' suffix for
// prefix matching. Unicode letters pass through.
func sanitizeFTSQuery(input string) string {
	var tokens []string
	var cur strings.Builder
	for _, r := range input {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r > 127 {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	if len(tokens) == 0 {
		return ""
	}
	for i := range tokens {
		tokens[i] = tokens[i] + "*"
	}
	return strings.Join(tokens, " ")
}
