// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestPatchTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/"+tid,
		`{"title":"Manual Title","artist":"Manual Artist","year":1999}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tr apiTrack
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Title != "Manual Title" {
		t.Errorf("title = %q", tr.Title)
	}
	if tr.Artist != "Manual Artist" {
		t.Errorf("artist = %q", tr.Artist)
	}
	if tr.Year != 1999 {
		t.Errorf("year = %d", tr.Year)
	}
	if !tr.Locked {
		t.Error("locked = false, want true after edit")
	}

	// GET reflects changes
	var detail apiTrackDetail
	getJSONAuth(t, mux, alice, "/api/v1/tracks/"+tid, &detail)
	if detail.Title != "Manual Title" {
		t.Errorf("detail title = %q", detail.Title)
	}
	if !detail.Locked {
		t.Error("detail locked = false")
	}

	// Search finds the new title (FTS trigger fires on UPDATE)
	var sr searchResponse
	getJSONAuth(t, mux, alice, "/api/v1/search?q=Manual", &sr)
	found := false
	for _, x := range sr.Tracks {
		if x.ID == tid {
			found = true
		}
	}
	if !found {
		t.Error("search did not find track after title edit")
	}
}

func TestPatchTrackValidation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	cases := []struct {
		body string
		want int
	}{
		{`{}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
		{`{"year":-1}`, http.StatusBadRequest},
		{`{"year":99999}`, http.StatusBadRequest},
		{`{"track_no":-5}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/"+tid, tc.body)
		if rec.Code != tc.want {
			t.Errorf("body=%q status=%d want %d", tc.body, rec.Code, tc.want)
		}
	}
}

func TestPatchTrackNotFound(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/nonexistent",
		`{"title":"X"}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestPatchTrackRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	var list listResponse
	getJSONAuth(t, mux, bob, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := doJSON(t, mux, bob, "PATCH", "/api/v1/tracks/"+tid, `{"title":"Hacked"}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestUnlockTrackRestoresDiskTitle(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)

	var tid string
	for _, x := range list.Tracks {
		if x.Title == "MP3 Fixture" {
			tid = x.ID
			break
		}
	}
	if tid == "" {
		t.Fatal("MP3 Fixture not found")
	}

	// Overwrite title
	rec := doJSON(t, mux, alice, "PATCH", "/api/v1/tracks/"+tid,
		`{"title":"Overwritten"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// Unlock → re-extracts from disk
	rec = doJSON(t, mux, alice, "POST", "/api/v1/tracks/"+tid+"/unlock", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tr apiTrack
	json.Unmarshal(rec.Body.Bytes(), &tr)
	if tr.Title != "MP3 Fixture" {
		t.Errorf("after unlock title = %q, want 'MP3 Fixture'", tr.Title)
	}
	if tr.Locked {
		t.Error("locked = true after unlock")
	}
}

func TestUnlockRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	var list listResponse
	getJSONAuth(t, mux, bob, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := doJSON(t, mux, bob, "POST", "/api/v1/tracks/"+tid+"/unlock", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestUnlockUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "POST", "/api/v1/tracks/x/unlock", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
