// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/diwacreation3/lyrebird/internal/metadata"
)

const maxCoverBytes = 10 * 1024 * 1024 // 10 MB

// uploadTrackCover — admin. Replaces a track's cover with an uploaded image.
// Sniffs MIME via magic bytes, hashes content, writes to covers_dir if new,
// links with source='manual'. Returns the refreshed apiTrack.
func (h *Handler) uploadTrackCover(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	var live int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM tracks WHERE id = ? AND deleted_at IS NULL`, id,
	).Scan(&live); err != nil {
		slog.Error("uploadTrackCover track check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if live == 0 {
		writeError(w, http.StatusNotFound, "track not found")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCoverBytes+4096)
	if err := r.ParseMultipartForm(maxCoverBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "cover too large (max 10 MB)")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid multipart: "+err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()

	if header.Size > maxCoverBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "cover too large (max 10 MB)")
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, maxCoverBytes+1))
	if err != nil {
		slog.Error("uploadTrackCover read", "err", err)
		writeError(w, http.StatusInternalServerError, "read failed")
		return
	}
	if len(data) > maxCoverBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "cover too large (max 10 MB)")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "empty file")
		return
	}

	ct := http.DetectContentType(data)
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if !strings.HasPrefix(ct, "image/") {
		writeError(w, http.StatusBadRequest, "not an image (detected: "+ct+")")
		return
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	coverPath := filepath.Join(h.CoversDir, hash)

	if _, err := os.Stat(coverPath); os.IsNotExist(err) {
		if err := os.MkdirAll(h.CoversDir, 0o755); err != nil {
			slog.Error("uploadTrackCover mkdir", "err", err)
			writeError(w, http.StatusInternalServerError, "storage failed")
			return
		}
		if err := os.WriteFile(coverPath, data, 0o644); err != nil {
			slog.Error("uploadTrackCover write", "err", err)
			writeError(w, http.StatusInternalServerError, "write failed")
			return
		}
	} else if err != nil {
		slog.Error("uploadTrackCover stat", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("uploadTrackCover begin", "err", err)
		writeError(w, http.StatusInternalServerError, "transaction failed")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(), `
		INSERT OR IGNORE INTO covers (hash, mime, file_path, added_at)
		VALUES (?, ?, ?, strftime('%s','now'))
	`, hash, ct, coverPath); err != nil {
		slog.Error("uploadTrackCover covers insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}

	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO track_cover (track_id, cover_hash, source)
		VALUES (?, ?, 'manual')
		ON CONFLICT(track_id) DO UPDATE SET
			cover_hash = excluded.cover_hash,
			source = 'manual'
	`, id, hash); err != nil {
		slog.Error("uploadTrackCover track_cover upsert", "err", err)
		writeError(w, http.StatusInternalServerError, "upsert failed")
		return
	}

	if err := tx.Commit(); err != nil {
		slog.Error("uploadTrackCover commit", "err", err)
		writeError(w, http.StatusInternalServerError, "commit failed")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id = ?`
	row := h.DB.QueryRowContext(r.Context(), q, id)
	t, err := scanTrackRow(row)
	if err != nil {
		slog.Error("uploadTrackCover reload", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, t.toAPI())
}

// revertTrackCover — admin. Replaces the manual cover with whatever the file
// on disk provides (embedded cover, folder cover) via metadata.Extract. If
// the file has no cover, track_cover is deleted entirely.
func (h *Handler) revertTrackCover(w http.ResponseWriter, r *http.Request) {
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
		slog.Error("revertTrackCover lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	fullPath, err := h.resolveTrackPath(relPath)
	if err != nil {
		slog.Warn("revertTrackCover path", "err", err, "path", relPath)
		writeError(w, http.StatusBadRequest, "path resolves outside library")
		return
	}

	meta, err := metadata.Extract(fullPath)
	if err != nil {
		slog.Warn("revertTrackCover extract", "err", err, "path", fullPath)
		writeError(w, http.StatusUnprocessableEntity, "cannot read file: "+err.Error())
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("revertTrackCover begin", "err", err)
		writeError(w, http.StatusInternalServerError, "transaction failed")
		return
	}
	defer tx.Rollback()

	if len(meta.Cover) > 0 {
		sum := sha256.Sum256(meta.Cover)
		hash := hex.EncodeToString(sum[:])
		coverPath := filepath.Join(h.CoversDir, hash)

		if _, err := os.Stat(coverPath); os.IsNotExist(err) {
			if err := os.MkdirAll(h.CoversDir, 0o755); err != nil {
				slog.Error("revertTrackCover mkdir", "err", err)
				writeError(w, http.StatusInternalServerError, "storage failed")
				return
			}
			if err := os.WriteFile(coverPath, meta.Cover, 0o644); err != nil {
				slog.Error("revertTrackCover write", "err", err)
				writeError(w, http.StatusInternalServerError, "write failed")
				return
			}
		}

		if _, err := tx.ExecContext(r.Context(), `
			INSERT OR IGNORE INTO covers (hash, mime, file_path, added_at)
			VALUES (?, ?, ?, strftime('%s','now'))
		`, hash, meta.CoverMime, coverPath); err != nil {
			slog.Error("revertTrackCover covers insert", "err", err)
			writeError(w, http.StatusInternalServerError, "insert failed")
			return
		}

		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO track_cover (track_id, cover_hash, source)
			VALUES (?, ?, ?)
			ON CONFLICT(track_id) DO UPDATE SET
				cover_hash = excluded.cover_hash,
				source = excluded.source
		`, id, hash, meta.CoverSource); err != nil {
			slog.Error("revertTrackCover track_cover upsert", "err", err)
			writeError(w, http.StatusInternalServerError, "upsert failed")
			return
		}
	} else {
		if _, err := tx.ExecContext(r.Context(),
			`DELETE FROM track_cover WHERE track_id = ?`, id,
		); err != nil {
			slog.Error("revertTrackCover delete", "err", err)
			writeError(w, http.StatusInternalServerError, "delete failed")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		slog.Error("revertTrackCover commit", "err", err)
		writeError(w, http.StatusInternalServerError, "commit failed")
		return
	}

	q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id = ?`
	row := h.DB.QueryRowContext(r.Context(), q, id)
	t, err := scanTrackRow(row)
	if err != nil {
		slog.Error("revertTrackCover reload", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusOK, t.toAPI())
}
