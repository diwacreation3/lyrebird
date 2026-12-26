// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"
)

type manifestResponse struct {
	Tracks     []apiTrack `json:"tracks"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

const (
	manifestLimitDefault = 200
	manifestLimitMax     = 1000
)

// syncManifest — GET /api/v1/sync/manifest?cursor=<id>&limit=<n>
//
// Snapshot of every live track, ordered by id, cursor-paginated. Includes
// content_hash and locked so a fresh client can build its local library
// without replaying the full change_log.
//
// First sync flow (recommended for a client with no local state):
//   1. Walk manifest to get every live track + content_hash
//   2. Save each track locally
//   3. Note the change_log max seq: GET /sync/changes?since=0&limit=1 (or a
//      dedicated endpoint in a future version)
//   4. From then on, use /sync/changes?since=<seq> for deltas
//
// A client that already has a seq should skip manifest entirely and use
// /sync/changes.
func (h *Handler) syncManifest(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	limit := parseIntDefault(r.URL.Query().Get("limit"), manifestLimitDefault)
	if limit < 1 {
		limit = 1
	}
	if limit > manifestLimitMax {
		limit = manifestLimitMax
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
		slog.Error("syncManifest", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	out := []apiTrack{}
	for rows.Next() {
		t, err := scanTrackRow(rows)
		if err != nil {
			slog.Error("syncManifest scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, t.toAPI())
	}
	if err := rows.Err(); err != nil {
		slog.Error("syncManifest rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	var nextCursor string
	if len(out) > limit {
		nextCursor = out[limit-1].ID
		out = out[:limit]
	}

	writeJSON(w, http.StatusOK, manifestResponse{
		Tracks:     out,
		NextCursor: nextCursor,
	})
}
