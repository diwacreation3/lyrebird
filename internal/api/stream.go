// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// stream serves the original audio file for a track. Supports HTTP range
// requests via http.ServeContent (so <audio> seeking works natively).
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	var relPath, format string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT path, format FROM tracks WHERE id = ? AND deleted_at IS NULL`,
		id).Scan(&relPath, &format)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}
	if err != nil {
		slog.Error("stream lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	fullPath, err := h.resolveTrackPath(relPath)
	if err != nil {
		slog.Warn("stream path rejected", "id", id, "path", relPath, "err", err)
		writeError(w, http.StatusNotFound, "track file not accessible")
		return
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			slog.Warn("stream file missing", "id", id, "path", fullPath)
			writeError(w, http.StatusNotFound, "track file missing")
			return
		}
		slog.Error("stream open", "err", err, "path", fullPath)
		writeError(w, http.StatusInternalServerError, "cannot open file")
		return
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		slog.Error("stream stat", "err", err, "path", fullPath)
		writeError(w, http.StatusInternalServerError, "cannot stat file")
		return
	}
	if fi.IsDir() {
		writeError(w, http.StatusNotFound, "not a file")
		return
	}

	if ct := contentTypeFor(format); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, max-age=3600, no-transform")

	// ServeContent handles Range, If-Modified-Since, Accept-Ranges,
	// Content-Length, and HEAD requests correctly.
	http.ServeContent(w, r, filepath.Base(fullPath), fi.ModTime(), f)
}

// resolveTrackPath joins h.MusicRoot with a stored root-relative path and
// verifies the result stays inside MusicRoot (defense against traversal).
func (h *Handler) resolveTrackPath(relPath string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relPath))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes library root")
	}
	full := filepath.Join(h.MusicRoot, clean)
	rootAbs, err := filepath.Abs(h.MusicRoot)
	if err != nil {
		return "", err
	}
	fullAbs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, fullAbs)
	if err != nil || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(rel) {
		return "", errors.New("path escapes library root")
	}
	return full, nil
}

func contentTypeFor(format string) string {
	switch format {
	case "mp3":
		return "audio/mpeg"
	case "opus":
		return "audio/ogg"
	case "m4a":
		return "audio/mp4"
	case "flac":
		return "audio/flac"
	}
	return "application/octet-stream"
}
