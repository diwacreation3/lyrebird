// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type duplicateGroup struct {
	ContentHash string     `json:"content_hash"`
	Size        int64      `json:"size"`
	Tracks      []apiTrack `json:"tracks"`
}

type duplicatesResponse struct {
	Groups []duplicateGroup `json:"groups"`
}

type deleteDuplicateResponse struct {
	OK          bool   `json:"ok"`
	TrashedPath string `json:"trashed_path,omitempty"`
}

func (h *Handler) adminListDuplicates(w http.ResponseWriter, r *http.Request) {
	q := `SELECT ` + trackCols + trackFrom + `
		WHERE t.deleted_at IS NULL
		  AND t.content_hash IS NOT NULL AND t.content_hash != ''
		  AND t.content_hash IN (
		      SELECT content_hash FROM tracks
		      WHERE content_hash IS NOT NULL AND content_hash != '' AND deleted_at IS NULL
		      GROUP BY content_hash HAVING COUNT(*) > 1
		  )
		ORDER BY t.content_hash, t.id`

	rows, err := h.DB.QueryContext(r.Context(), q)
	if err != nil {
		slog.Error("adminListDuplicates", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	groups := map[string]*duplicateGroup{}
	var order []string

	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			slog.Error("adminListDuplicates scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		g, ok := groups[t.contentHash]
		if !ok {
			g = &duplicateGroup{
				ContentHash: t.contentHash,
				Size:        t.size,
				Tracks:      []apiTrack{},
			}
			groups[t.contentHash] = g
			order = append(order, t.contentHash)
		}
		g.Tracks = append(g.Tracks, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		slog.Error("adminListDuplicates rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	out := make([]duplicateGroup, 0, len(order))
	for _, hash := range order {
		out = append(out, *groups[hash])
	}
	writeJSON(w, http.StatusOK, duplicatesResponse{Groups: out})
}

// adminDeleteDuplicate — moves the track's file to TrashDir (outside
// music_root so the scanner won't reindex it) and soft-deletes the DB row.
// Trash is admin-recoverable from the filesystem — no restore endpoint yet.
func (h *Handler) adminDeleteDuplicate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("track_id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing track_id")
		return
	}

	if h.TrashDir == "" {
		writeError(w, http.StatusServiceUnavailable, "trash dir not configured")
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
		slog.Error("adminDeleteDuplicate lookup", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	fullPath, err := h.resolveTrackPath(relPath)
	if err != nil {
		slog.Warn("adminDeleteDuplicate path", "err", err, "path", relPath)
		writeError(w, http.StatusBadRequest, "path resolves outside library")
		return
	}

	// Move to trash (best-effort if file is missing).
	trashedPath := ""
	if err := os.MkdirAll(h.TrashDir, 0o755); err != nil {
		slog.Error("adminDeleteDuplicate mkdir trash", "err", err)
		writeError(w, http.StatusInternalServerError, "trash storage failed")
		return
	}
	base := filepath.Base(fullPath)
	trashedName := fmt.Sprintf("%d-%s", time.Now().Unix(), base)
	trashedPath = filepath.Join(h.TrashDir, trashedName)

	if _, statErr := os.Stat(fullPath); statErr == nil {
		if err := moveFile(fullPath, trashedPath); err != nil {
			slog.Error("adminDeleteDuplicate move", "err", err, "from", fullPath, "to", trashedPath)
			writeError(w, http.StatusInternalServerError, "trash move failed")
			return
		}
	} else if os.IsNotExist(statErr) {
		// File already gone — just skip the move.
		trashedPath = ""
	} else {
		slog.Error("adminDeleteDuplicate stat", "err", statErr)
		writeError(w, http.StatusInternalServerError, "stat failed")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(),
		`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, id,
	); err != nil {
		slog.Error("adminDeleteDuplicate soft delete", "err", err, "id", id)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}

	slog.Info("duplicate deleted", "id", id, "path", relPath, "trashed", trashedPath)
	writeJSON(w, http.StatusOK, deleteDuplicateResponse{OK: true, TrashedPath: trashedPath})
}

// moveFile moves src to dst. Tries a single rename first (fast path, same
// volume); if that fails — e.g. cross-drive on Windows where os.Rename
// returns ERROR_NOT_SAME_DEVICE — falls back to copy-then-remove. Safe for
// music_root on one drive and data_dir/trash on another.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Fallback: copy contents, close both, then remove source.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		in.Close()
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		in.Close()
		os.Remove(dst)
		return err
	}
	if err := in.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	if err := os.Remove(src); err != nil {
		return err
	}
	return nil
}
