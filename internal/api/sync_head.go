// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"
)

// syncHead — GET /api/v1/sync/head
//
// Returns the current change_log head seq. Clients call this before walking
// the manifest for their first sync, so they know where incremental sync
// should start (any change_log row with seq > head is delivered by the next
// /sync/changes call).
func (h *Handler) syncHead(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var seq int64
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COALESCE(MAX(seq), 0) FROM change_log`).Scan(&seq); err != nil {
		slog.Error("syncHead", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]int64{"seq": seq})
}
