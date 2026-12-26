// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

func TestProgressPutGetDelete(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	// GET before any PUT → 404
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("initial GET status = %d, want 404", rec.Code)
	}

	// PUT
	rec = doJSON(t, mux, cookie, "PUT", "/api/v1/progress/"+tid, `{"position_ms":42000}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body=%s", rec.Code, rec.Body.String())
	}

	// GET
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET after PUT status = %d", rec.Code)
	}
	var pr progressGetResponse
	json.Unmarshal(rec.Body.Bytes(), &pr)
	if pr.PositionMs != 42000 {
		t.Errorf("position = %d, want 42000", pr.PositionMs)
	}
	if pr.TrackID != tid {
		t.Errorf("track_id = %q, want %q", pr.TrackID, tid)
	}
	if pr.UpdatedAt == 0 {
		t.Error("updated_at = 0")
	}

	// Upsert
	rec = doJSON(t, mux, cookie, "PUT", "/api/v1/progress/"+tid, `{"position_ms":90000}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("second PUT status = %d", rec.Code)
	}
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/progress/"+tid, "")
	json.Unmarshal(rec.Body.Bytes(), &pr)
	if pr.PositionMs != 90000 {
		t.Errorf("after upsert position = %d, want 90000", pr.PositionMs)
	}

	// DELETE
	rec = doJSON(t, mux, cookie, "DELETE", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d", rec.Code)
	}
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE status = %d, want 404", rec.Code)
	}
}

func TestProgressValidation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	cases := []struct {
		body string
		want int
	}{
		{`{"position_ms":-1}`, http.StatusBadRequest},
		{`{"position_ms":900000000}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, cookie, "PUT", "/api/v1/progress/"+tid, tc.body)
		if rec.Code != tc.want {
			t.Errorf("body=%q status=%d want %d", tc.body, rec.Code, tc.want)
		}
	}
}

func TestProgressUnknownTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	rec := doJSON(t, mux, cookie, "PUT", "/api/v1/progress/nonexistent", `{"position_ms":1000}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestProgressUserIsolation(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	doJSON(t, mux, alice, "PUT", "/api/v1/progress/"+tid, `{"position_ms":30000}`)

	hash, err := auth.HashPassword("bobpw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec(
		`INSERT INTO users (id, username, password_hash, role, created_at) VALUES ('u2','bob',?,'user',strftime('%s','now'))`,
		hash,
	); err != nil {
		t.Fatalf("seed bob: %v", err)
	}

	rec := postJSON(t, mux, "/api/v1/auth/login", `{"username":"bob","password":"bobpw"}`)
	var bobCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" {
			bobCookie = c
			break
		}
	}
	if bobCookie == nil {
		t.Fatal("bob login failed")
	}

	rec = doJSON(t, mux, bobCookie, "GET", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("bob GET status = %d, want 404 (isolation)", rec.Code)
	}

	rec = doJSON(t, mux, alice, "GET", "/api/v1/progress/"+tid, "")
	if rec.Code != http.StatusOK {
		t.Errorf("alice GET status = %d", rec.Code)
	}
}

func TestProgressList(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	t1 := list.Tracks[0].ID
	t2 := list.Tracks[1].ID

	// Below the 10s floor — excluded from list
	doJSON(t, mux, cookie, "PUT", "/api/v1/progress/"+t1, `{"position_ms":5000}`)
	// Meaningful — included
	doJSON(t, mux, cookie, "PUT", "/api/v1/progress/"+t2, `{"position_ms":45000}`)

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/progress", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var resp progressListResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Items) != 1 {
		t.Fatalf("items = %d, want 1 (small position filtered)", len(resp.Items))
	}
	if resp.Items[0].TrackID != t2 {
		t.Errorf("item track = %q, want %q", resp.Items[0].TrackID, t2)
	}
	if resp.Items[0].PositionMs != 45000 {
		t.Errorf("position = %d, want 45000", resp.Items[0].PositionMs)
	}
	if resp.Items[0].Track.ID != t2 {
		t.Error("joined track missing or wrong")
	}
}

func TestProgressUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	for _, tc := range []struct{ method, path, body string }{
		{"PUT", "/api/v1/progress/x", `{"position_ms":1000}`},
		{"GET", "/api/v1/progress/x", ""},
		{"DELETE", "/api/v1/progress/x", ""},
		{"GET", "/api/v1/progress", ""},
	} {
		rec := doJSON(t, mux, nil, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}
