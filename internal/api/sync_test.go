// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

type syncResp struct {
	Changes []syncChange `json:"changes"`
	NextSeq int64        `json:"next_seq"`
	HasMore bool         `json:"has_more"`
}

func getSync(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, query string) syncResp {
	t.Helper()
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/sync/changes"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("sync status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var r syncResp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return r
}

func TestSyncChangesEmpty(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// setupAPI inserts + scans fixtures → some change_log rows exist.
	// Query with a very high since → nothing.
	r := getSync(t, mux, alice, "?since=999999999")
	if len(r.Changes) != 0 {
		t.Errorf("changes = %d, want 0", len(r.Changes))
	}
	if r.NextSeq != 999999999 {
		t.Errorf("next_seq = %d, want 999999999 (echoed since)", r.NextSeq)
	}
	if r.HasMore {
		t.Error("has_more = true, want false")
	}
}

func TestSyncChangesFirstSync(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Fixtures: 7 tracks indexed by setupAPI's scan. Each insert logged.
	r := getSync(t, mux, alice, "?since=0&limit=2000")
	if len(r.Changes) == 0 {
		t.Fatal("no changes returned for since=0")
	}
	if r.HasMore {
		t.Error("has_more = true with limit=2000, want false")
	}

	// Every change should be an upsert (no deletes yet).
	for _, c := range r.Changes {
		if c.Action != "upsert" {
			t.Errorf("action = %q, want upsert for initial sync", c.Action)
			continue
		}
		if c.Track == nil {
			t.Errorf("upsert change missing track payload: seq=%d", c.Seq)
			continue
		}
		if c.Track.ID != c.TrackID {
			t.Errorf("track.id = %q, track_id = %q", c.Track.ID, c.TrackID)
		}
		if c.Track.ContentHash == "" {
			t.Errorf("track %q has empty content_hash", c.TrackID)
		}
	}

	// Unique tracks: no duplicate track_id in one batch.
	seen := map[string]bool{}
	for _, c := range r.Changes {
		if seen[c.TrackID] {
			t.Errorf("duplicate track_id in batch: %q", c.TrackID)
		}
		seen[c.TrackID] = true
	}
}

func TestSyncChangesIncrementalNoNew(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getSync(t, mux, alice, "?since=0&limit=2000")
	if r1.NextSeq == 0 {
		t.Fatal("initial sync returned next_seq = 0")
	}

	// Immediately sync again at next_seq — should be empty.
	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=2000", r1.NextSeq))
	if len(r2.Changes) != 0 {
		t.Errorf("changes = %d after catching up, want 0", len(r2.Changes))
	}
	if r2.NextSeq != r1.NextSeq {
		t.Errorf("next_seq = %d, want %d (unchanged)", r2.NextSeq, r1.NextSeq)
	}
	if r2.HasMore {
		t.Error("has_more = true, want false")
	}
}

func TestSyncChangesSeesUpdate(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getSync(t, mux, alice, "?since=0&limit=2000")

	// Edit one track via admin PATCH.
	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID
	rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/"+tid,
		`{"title":"Sync Renamed"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", rec.Code, rec.Body.String())
	}

	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=2000", r1.NextSeq))
	if len(r2.Changes) == 0 {
		t.Fatal("expected at least one change after update")
	}
	var found *syncChange
	for i := range r2.Changes {
		if r2.Changes[i].TrackID == tid {
			found = &r2.Changes[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("edited track %q not in sync changes", tid)
	}
	if found.Action != "upsert" {
		t.Errorf("action = %q, want upsert", found.Action)
	}
	if found.Track == nil || found.Track.Title != "Sync Renamed" {
		t.Errorf("payload title wrong: %+v", found.Track)
	}
	if !found.Track.Locked {
		t.Error("locked flag = false, want true after admin edit")
	}
}

func TestSyncChangesSeesDelete(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getSync(t, mux, alice, "?since=0&limit=2000")

	// Soft-delete one track (simulates scan finding a removed file).
	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID
	if _, err := h.DB.Exec(
		`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, tid,
	); err != nil {
		t.Fatal(err)
	}

	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=2000", r1.NextSeq))
	var found *syncChange
	for i := range r2.Changes {
		if r2.Changes[i].TrackID == tid {
			found = &r2.Changes[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("deleted track %q not in sync changes", tid)
	}
	if found.Action != "delete" {
		t.Errorf("action = %q, want delete", found.Action)
	}
	if found.Track != nil {
		t.Errorf("delete row should omit track payload, got %+v", found.Track)
	}
}

func TestSyncChangesDedupeWithinBatch(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getSync(t, mux, alice, "?since=0&limit=2000")

	// Three edits to the same track — three change_log rows.
	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID
	for i, title := range []string{"Edit One", "Edit Two", "Edit Three"} {
		rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/"+tid,
			fmt.Sprintf(`{"title":"%s"}`, title))
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %d status = %d, body = %s", i, rec.Code, rec.Body.String())
		}
	}

	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=2000", r1.NextSeq))

	// Should be exactly one row for this track — the latest.
	count := 0
	var found *syncChange
	for i := range r2.Changes {
		if r2.Changes[i].TrackID == tid {
			count++
			found = &r2.Changes[i]
		}
	}
	if count != 1 {
		t.Errorf("track %q appeared %d times in batch, want 1 (deduped)", tid, count)
	}
	if found != nil && found.Track != nil && found.Track.Title != "Edit Three" {
		t.Errorf("payload title = %q, want 'Edit Three' (latest state)", found.Track.Title)
	}
}

func TestSyncChangesPagination(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Fixtures = 7 tracks → 7 changes in the log. Fetch in pages of 3.
	r1 := getSync(t, mux, alice, "?since=0&limit=3")
	if len(r1.Changes) != 3 {
		t.Fatalf("page 1 len = %d, want 3", len(r1.Changes))
	}
	if !r1.HasMore {
		t.Error("page 1 has_more = false, want true")
	}

	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=3", r1.NextSeq))
	if len(r2.Changes) != 3 {
		t.Fatalf("page 2 len = %d, want 3", len(r2.Changes))
	}
	if !r2.HasMore {
		t.Error("page 2 has_more = false, want true")
	}

	r3 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=3", r2.NextSeq))
	if len(r3.Changes) != 1 {
		t.Fatalf("page 3 len = %d, want 1 (7-3-3)", len(r3.Changes))
	}
	if r3.HasMore {
		t.Error("page 3 has_more = true, want false")
	}

	// No overlap across pages.
	seen := map[string]bool{}
	for _, c := range append(append(r1.Changes, r2.Changes...), r3.Changes...) {
		if seen[c.TrackID] {
			t.Errorf("duplicate track_id across pages: %q", c.TrackID)
		}
		seen[c.TrackID] = true
	}
	if len(seen) != 7 {
		t.Errorf("unique track_ids across all pages = %d, want 7", len(seen))
	}
}

func TestSyncChangesCoverChangeAppears(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getSync(t, mux, alice, "?since=0&limit=2000")

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	// Upload a new cover — this triggers change_log via track_cover trigger.
	pngBytes := makeTestPNG(t)
	rec := uploadCover(t, mux, alice, tid, pngBytes, "cover.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload cover status = %d, body = %s", rec.Code, rec.Body.String())
	}

	r2 := getSync(t, mux, alice, fmt.Sprintf("?since=%d&limit=2000", r1.NextSeq))
	found := false
	for _, c := range r2.Changes {
		if c.TrackID == tid && c.Action == "upsert" && c.Track != nil {
			if c.Track.CoverSource == "manual" {
				found = true
			}
		}
	}
	if !found {
		t.Error("cover upload did not surface as sync change with cover_source=manual")
	}
}

func TestSyncChangesLimitClamps(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// limit > 2000 gets clamped to 2000
	r := getSync(t, mux, alice, "?since=0&limit=99999")
	if len(r.Changes) > 2000 {
		t.Errorf("changes = %d, want <= 2000 (limit clamped)", len(r.Changes))
	}

	// limit=0 → clamped to 1
	r = getSync(t, mux, alice, "?since=0&limit=0")
	if len(r.Changes) > 1 {
		t.Errorf("changes = %d with limit=0, want <= 1", len(r.Changes))
	}
}

func TestSyncChangesUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "GET", "/api/v1/sync/changes?since=0", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
