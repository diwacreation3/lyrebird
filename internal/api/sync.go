// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"
	"strings"
)

type syncChange struct {
	Seq     int64     `json:"seq"`
	TrackID string    `json:"track_id"`
	Action  string    `json:"action"`
	Track   *apiTrack `json:"track,omitempty"`
}

type syncChangesResponse struct {
	Changes []syncChange `json:"changes"`
	NextSeq int64        `json:"next_seq"`
	HasMore bool         `json:"has_more"`
}

const (
	syncLimitDefault = 500
	syncLimitMax     = 2000
)

// syncChanges — GET /api/v1/sync/changes?since=<seq>&limit=<n>
//
// Returns up to `limit` unique-track changes whose latest change_log row
// has seq > since, ordered by that latest seq ascending.
//
// - `upsert` rows carry the full current track payload inline.
// - `delete` rows carry only {seq, track_id, action: "delete"}.
// - `next_seq` is the max seq returned (or `since` unchanged when empty).
// - `has_more` tells the client to loop with `since=next_seq`.
//
// Dedupe: if a track changed multiple times within the batch, only the
// latest change is returned (client gets current state, not a replay).
func (h *Handler) syncChanges(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	since := int64(parseIntDefault(r.URL.Query().Get("since"), 0))
	if since < 0 {
		since = 0
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), syncLimitDefault)
	if limit < 1 {
		limit = 1
	}
	if limit > syncLimitMax {
		limit = syncLimitMax
	}

	// Latest change row per track in the range (seq > since), then attach
	// the actual action for that row. Fetch limit+1 to know if more exist.
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT cl.seq, cl.track_id, cl.action
		FROM change_log cl
		JOIN (
			SELECT track_id, MAX(seq) AS max_seq
			FROM change_log
			WHERE seq > ?
			GROUP BY track_id
		) latest ON latest.max_seq = cl.seq
		ORDER BY cl.seq ASC
		LIMIT ?
	`, since, limit+1)
	if err != nil {
		slog.Error("syncChanges query", "err", err, "since", since)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}

	type rawChange struct {
		seq     int64
		trackID string
		action  string
	}
	var raw []rawChange
	for rows.Next() {
		var c rawChange
		if err := rows.Scan(&c.seq, &c.trackID, &c.action); err != nil {
			rows.Close()
			slog.Error("syncChanges scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		raw = append(raw, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		slog.Error("syncChanges rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}

	hasMore := len(raw) > limit
	if hasMore {
		raw = raw[:limit]
	}

	// Collect upsert IDs to fetch payloads in one query.
	var upsertIDs []string
	for _, c := range raw {
		if c.action == "upsert" {
			upsertIDs = append(upsertIDs, c.trackID)
		}
	}

	trackByID := make(map[string]apiTrack, len(upsertIDs))
	if len(upsertIDs) > 0 {
		placeholders := strings.Repeat("?,", len(upsertIDs))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]interface{}, len(upsertIDs))
		for i, id := range upsertIDs {
			args[i] = id
		}

		q := `SELECT ` + trackCols + trackFrom + ` WHERE t.id IN (` + placeholders + `)`
		tRows, err := h.DB.QueryContext(r.Context(), q, args...)
		if err != nil {
			slog.Error("syncChanges track payload", "err", err)
			writeError(w, http.StatusInternalServerError, "query failed")
			return
		}
		for tRows.Next() {
			t, err := scanTrackRow(tRows)
			if err != nil {
				tRows.Close()
				slog.Error("syncChanges track scan", "err", err)
				writeError(w, http.StatusInternalServerError, "scan failed")
				return
			}
			trackByID[t.id] = t.toAPI()
		}
		tRows.Close()
		if err := tRows.Err(); err != nil {
			slog.Error("syncChanges track rows", "err", err)
			writeError(w, http.StatusInternalServerError, "rows failed")
			return
		}
	}

	changes := make([]syncChange, 0, len(raw))
	nextSeq := since
	for _, c := range raw {
		sc := syncChange{Seq: c.seq, TrackID: c.trackID, Action: c.action}
		if c.action == "upsert" {
			if t, ok := trackByID[c.trackID]; ok {
				sc.Track = &t
			} else {
				// Track vanished between change_log entry and now — treat as
				// delete so the client drops its local copy. Shouldn't happen
				// in practice (hard delete also logs a delete), but defensive.
				sc.Action = "delete"
			}
		}
		changes = append(changes, sc)
		if c.seq > nextSeq {
			nextSeq = c.seq
		}
	}

	writeJSON(w, http.StatusOK, syncChangesResponse{
		Changes: changes,
		NextSeq: nextSeq,
		HasMore: hasMore,
	})
}
