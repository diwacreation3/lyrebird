// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

type manifestResp struct {
	Tracks     []apiTrack `json:"tracks"`
	NextCursor string     `json:"next_cursor"`
}

func getManifest(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, query string) manifestResp {
	t.Helper()
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/sync/manifest"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var r manifestResp
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return r
}

func TestManifestFull(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Fixtures: 7 live tracks.
	r := getManifest(t, mux, alice, "?limit=100")
	if len(r.Tracks) != 7 {
		t.Fatalf("tracks = %d, want 7", len(r.Tracks))
	}
	if r.NextCursor != "" {
		t.Errorf("next_cursor = %q, want empty", r.NextCursor)
	}

	// Every track carries content_hash + locked (needed for sync).
	for _, tr := range r.Tracks {
		if tr.ContentHash == "" {
			t.Errorf("track %q missing content_hash", tr.ID)
		}
		// Locked is a bool — omitempty means false is omitted from JSON.
		// No assertion needed; if it's true it must serialize.
	}
}

func TestManifestPagination(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r1 := getManifest(t, mux, alice, "?limit=3")
	if len(r1.Tracks) != 3 {
		t.Fatalf("page 1 = %d, want 3", len(r1.Tracks))
	}
	if r1.NextCursor == "" {
		t.Fatal("page 1 next_cursor = '', want non-empty")
	}

	r2 := getManifest(t, mux, alice, fmt.Sprintf("?limit=3&cursor=%s", r1.NextCursor))
	if len(r2.Tracks) != 3 {
		t.Fatalf("page 2 = %d, want 3", len(r2.Tracks))
	}
	if r2.NextCursor == "" {
		t.Fatal("page 2 next_cursor = '', want non-empty")
	}

	r3 := getManifest(t, mux, alice, fmt.Sprintf("?limit=3&cursor=%s", r2.NextCursor))
	if len(r3.Tracks) != 1 {
		t.Fatalf("page 3 = %d, want 1", len(r3.Tracks))
	}
	if r3.NextCursor != "" {
		t.Errorf("page 3 next_cursor = %q, want empty", r3.NextCursor)
	}

	// No duplicates across pages.
	seen := map[string]bool{}
	for _, tr := range append(append(r1.Tracks, r2.Tracks...), r3.Tracks...) {
		if seen[tr.ID] {
			t.Errorf("duplicate id across pages: %q", tr.ID)
		}
		seen[tr.ID] = true
	}
	if len(seen) != 7 {
		t.Errorf("unique across pages = %d, want 7", len(seen))
	}

	// Strictly ascending by id
	if len(append(append(r1.Tracks, r2.Tracks...), r3.Tracks...)) > 1 {
		all := append(append(append([]apiTrack{}, r1.Tracks...), r2.Tracks...), r3.Tracks...)
		for i := 1; i < len(all); i++ {
			if all[i].ID <= all[i-1].ID {
				t.Errorf("not ascending: %q <= %q", all[i].ID, all[i-1].ID)
			}
		}
	}
}

func TestManifestExcludesDeleted(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Delete one fixture.
	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID
	if _, err := h.DB.Exec(
		`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, tid,
	); err != nil {
		t.Fatal(err)
	}

	r := getManifest(t, mux, alice, "?limit=100")
	if len(r.Tracks) != 6 {
		t.Errorf("tracks = %d, want 6 (1 deleted)", len(r.Tracks))
	}
	for _, tr := range r.Tracks {
		if tr.ID == tid {
			t.Error("soft-deleted track still in manifest")
		}
	}
}

func TestManifestLimitClamps(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	r := getManifest(t, mux, alice, "?limit=0")
	if len(r.Tracks) > 1 {
		t.Errorf("limit=0 returned %d, want <= 1", len(r.Tracks))
	}
}

func TestManifestUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "GET", "/api/v1/sync/manifest", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestInfoPublic(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	// No cookie — /info is public.
	rec := doJSON(t, mux, nil, "GET", "/api/v1/info", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var info serverInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if info.Name != "Lyrebird" {
		t.Errorf("name = %q, want Lyrebird", info.Name)
	}
	if info.DefaultPort != 3699 {
		t.Errorf("default_port = %d, want 3699", info.DefaultPort)
	}
	if info.SyncContractVersion != 1 {
		t.Errorf("sync_contract_version = %d, want 1", info.SyncContractVersion)
	}
	if len(info.Capabilities) == 0 {
		t.Error("capabilities empty")
	}
	// Sanity: capabilities contains what we advertised
	caps := map[string]bool{}
	for _, c := range info.Capabilities {
		caps[c] = true
	}
	if !caps["sync/v1"] {
		t.Error("capabilities missing sync/v1")
	}
}
