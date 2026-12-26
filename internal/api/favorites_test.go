// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

func TestFavoritesAddListRemove(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	if len(list.Tracks) < 2 {
		t.Fatalf("need 2 tracks, have %d", len(list.Tracks))
	}
	t1, t2 := list.Tracks[0].ID, list.Tracks[1].ID

	// Empty initially
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/favorites", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var fr favoritesResponse
	json.Unmarshal(rec.Body.Bytes(), &fr)
	if len(fr.Tracks) != 0 {
		t.Errorf("initial favorites = %d, want 0", len(fr.Tracks))
	}

	// Add t1
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/favorites/"+t1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("add t1 status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var toggle favoriteToggleResponse
	json.Unmarshal(rec.Body.Bytes(), &toggle)
	if !toggle.Favorited {
		t.Error("add returned favorited=false")
	}

	// Add t2
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/favorites/"+t2, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("add t2 status = %d", rec.Code)
	}

	// List shows both, t2 first (most recent)
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/favorites", "")
	json.Unmarshal(rec.Body.Bytes(), &fr)
	if len(fr.Tracks) != 2 {
		t.Fatalf("favorites = %d, want 2", len(fr.Tracks))
	}
	if fr.Tracks[0].ID != t2 || fr.Tracks[1].ID != t1 {
		t.Errorf("order = [%s, %s], want [%s, %s]",
			fr.Tracks[0].ID, fr.Tracks[1].ID, t2, t1)
	}

	// Idempotent add (t1 again)
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/favorites/"+t1, "")
	if rec.Code != http.StatusOK {
		t.Errorf("duplicate add status = %d, want 200", rec.Code)
	}
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/favorites", "")
	json.Unmarshal(rec.Body.Bytes(), &fr)
	if len(fr.Tracks) != 2 {
		t.Errorf("after duplicate add, favorites = %d, want 2", len(fr.Tracks))
	}

	// Remove t1
	rec = doJSON(t, mux, cookie, "DELETE", "/api/v1/favorites/"+t1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove t1 status = %d", rec.Code)
	}
	json.Unmarshal(rec.Body.Bytes(), &toggle)
	if toggle.Favorited {
		t.Error("remove returned favorited=true")
	}

	// List has only t2
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/favorites", "")
	json.Unmarshal(rec.Body.Bytes(), &fr)
	if len(fr.Tracks) != 1 || fr.Tracks[0].ID != t2 {
		t.Errorf("after remove t1: %+v", fr.Tracks)
	}

	// Idempotent remove (t1 again) — 200 no-op
	rec = doJSON(t, mux, cookie, "DELETE", "/api/v1/favorites/"+t1, "")
	if rec.Code != http.StatusOK {
		t.Errorf("remove missing status = %d, want 200", rec.Code)
	}
}

func TestFavoritesUnknownTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	rec := doJSON(t, mux, cookie, "POST", "/api/v1/favorites/nonexistent", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestFavoritesDeletedTrackHidden(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	// Favorite it
	doJSON(t, mux, cookie, "POST", "/api/v1/favorites/"+tid, "")

	// Soft-delete
	if _, err := h.DB.Exec(`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, tid); err != nil {
		t.Fatal(err)
	}

	// List should hide it
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/favorites", "")
	var fr favoritesResponse
	json.Unmarshal(rec.Body.Bytes(), &fr)
	if len(fr.Tracks) != 0 {
		t.Errorf("deleted track still visible in favorites: %d", len(fr.Tracks))
	}

	// Add on soft-deleted track should 404
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/favorites/"+tid, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("add on deleted track status = %d, want 404", rec.Code)
	}
}

func TestFavoritesUserIsolation(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	// Alice favorites a track
	doJSON(t, mux, alice, "POST", "/api/v1/favorites/"+tid, "")

	// Create bob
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

	// Bob logs in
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

	// Bob sees no favorites
	rec = doJSON(t, mux, bobCookie, "GET", "/api/v1/favorites", "")
	var bobFr favoritesResponse
	json.Unmarshal(rec.Body.Bytes(), &bobFr)
	if len(bobFr.Tracks) != 0 {
		t.Errorf("bob sees %d favorites, want 0", len(bobFr.Tracks))
	}

	// Bob can favorite the same track independently (no conflict on PRIMARY KEY)
	rec = doJSON(t, mux, bobCookie, "POST", "/api/v1/favorites/"+tid, "")
	if rec.Code != http.StatusOK {
		t.Errorf("bob add status = %d", rec.Code)
	}

	// Alice still sees her own favorite
	rec = doJSON(t, mux, alice, "GET", "/api/v1/favorites", "")
	var aliceFr favoritesResponse
	json.Unmarshal(rec.Body.Bytes(), &aliceFr)
	if len(aliceFr.Tracks) != 1 {
		t.Errorf("alice favorites = %d, want 1", len(aliceFr.Tracks))
	}
}

func TestFavoritesUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cases := []struct {
		method, path string
	}{
		{"GET", "/api/v1/favorites"},
		{"POST", "/api/v1/favorites/anything"},
		{"DELETE", "/api/v1/favorites/anything"},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, nil, tc.method, tc.path, "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}
