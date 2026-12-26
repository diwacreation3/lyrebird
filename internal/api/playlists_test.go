// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

func createTestPlaylist(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, name string) playlistSummary {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/playlists", strings.NewReader(`{"name":"`+name+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create playlist status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var p playlistSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return p
}

func doJSON(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	mux.ServeHTTP(rec, req)
	return rec
}

func TestPlaylistCRUD(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	p := createTestPlaylist(t, mux, cookie, "My Mix")
	if p.Name != "My Mix" || p.ID == "" || p.TrackCount != 0 {
		t.Errorf("create returned %+v", p)
	}

	// List includes it
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/playlists", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list listPlaylistsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Playlists) != 1 || list.Playlists[0].ID != p.ID {
		t.Errorf("list = %+v", list)
	}

	// Get returns empty tracks
	rec = doJSON(t, mux, cookie, "GET", "/api/v1/playlists/"+p.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	var detail playlistDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Name != "My Mix" || len(detail.Tracks) != 0 {
		t.Errorf("detail = %+v", detail)
	}

	// Rename
	rec = doJSON(t, mux, cookie, "PATCH", "/api/v1/playlists/"+p.ID, `{"name":"Renamed"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Name != "Renamed" {
		t.Errorf("renamed to %q", detail.Name)
	}

	// Delete
	rec = doJSON(t, mux, cookie, "DELETE", "/api/v1/playlists/"+p.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d", rec.Code)
	}

	rec = doJSON(t, mux, cookie, "GET", "/api/v1/playlists/"+p.ID, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("after delete, get status = %d, want 404", rec.Code)
	}
}

func TestPlaylistValidation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	// Empty name
	rec := doJSON(t, mux, cookie, "POST", "/api/v1/playlists", `{"name":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty name status = %d, want 400", rec.Code)
	}

	// Too long
	longName := strings.Repeat("a", 200)
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/playlists", `{"name":"`+longName+`"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("long name status = %d, want 400", rec.Code)
	}

	// Invalid JSON
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/playlists", `not json`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid json status = %d, want 400", rec.Code)
	}
}

func TestPlaylistUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cases := []struct {
		method, path, body string
	}{
		{"GET", "/api/v1/playlists", ""},
		{"POST", "/api/v1/playlists", `{"name":"x"}`},
		{"GET", "/api/v1/playlists/whatever", ""},
		{"PATCH", "/api/v1/playlists/whatever", `{"name":"y"}`},
		{"DELETE", "/api/v1/playlists/whatever", ""},
		{"POST", "/api/v1/playlists/whatever/tracks", `{"track_id":"t1"}`},
		{"DELETE", "/api/v1/playlists/whatever/tracks/t1", ""},
		{"PUT", "/api/v1/playlists/whatever/order", `{"track_ids":[]}`},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, nil, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}

func TestPlaylistNotOwned(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Add a second user, bob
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

	// Alice creates a playlist
	p := createTestPlaylist(t, mux, alice, "Alice's Mix")

	// Bob logs in
	rec := postJSON(t, mux, "/api/v1/auth/login", `{"username":"bob","password":"bobpw"}`)
	var bob *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" {
			bob = c
			break
		}
	}
	if bob == nil {
		t.Fatal("bob login failed")
	}

	// Bob can't access Alice's playlist (should get 404, not 403)
	for _, tc := range []struct {
		method, path, body string
	}{
		{"GET", "/api/v1/playlists/" + p.ID, ""},
		{"PATCH", "/api/v1/playlists/" + p.ID, `{"name":"hijack"}`},
		{"DELETE", "/api/v1/playlists/" + p.ID, ""},
	} {
		rec := doJSON(t, mux, bob, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s as bob: status = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}

	// Bob's playlist list is empty
	rec = doJSON(t, mux, bob, "GET", "/api/v1/playlists", "")
	var list listPlaylistsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Playlists) != 0 {
		t.Errorf("bob sees %d playlists, want 0", len(list.Playlists))
	}
}

func TestPlaylistTrackOperations(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	// Get two fixture track IDs
	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	if len(list.Tracks) < 2 {
		t.Fatalf("not enough tracks: %d", len(list.Tracks))
	}
	t1, t2 := list.Tracks[0].ID, list.Tracks[1].ID

	p := createTestPlaylist(t, mux, cookie, "Track Ops")

	// Add t1
	rec := doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p.ID+"/tracks",
		`{"track_id":"`+t1+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add t1 status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var addResp addTrackResponse
	json.Unmarshal(rec.Body.Bytes(), &addResp)
	if !addResp.Added || len(addResp.Playlist.Tracks) != 1 || addResp.Playlist.Tracks[0].ID != t1 {
		t.Errorf("add resp = %+v", addResp)
	}

	// Add t2
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p.ID+"/tracks",
		`{"track_id":"`+t2+`"}`)
	json.Unmarshal(rec.Body.Bytes(), &addResp)
	if len(addResp.Playlist.Tracks) != 2 {
		t.Errorf("after add t2, len = %d", len(addResp.Playlist.Tracks))
	}
	// Order should be t1, t2
	if addResp.Playlist.Tracks[0].ID != t1 || addResp.Playlist.Tracks[1].ID != t2 {
		t.Errorf("order = [%s, %s], want [%s, %s]",
			addResp.Playlist.Tracks[0].ID, addResp.Playlist.Tracks[1].ID, t1, t2)
	}

	// Duplicate add — idempotent
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p.ID+"/tracks",
		`{"track_id":"`+t1+`"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("duplicate add status = %d, want 200", rec.Code)
	}
	json.Unmarshal(rec.Body.Bytes(), &addResp)
	if addResp.Added {
		t.Error("duplicate add returned added=true")
	}

	// Add unknown track → 404
	rec = doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p.ID+"/tracks",
		`{"track_id":"nope"}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown track status = %d, want 404", rec.Code)
	}

	// Reorder: swap [t1, t2] → [t2, t1]
	rec = doJSON(t, mux, cookie, "PUT", "/api/v1/playlists/"+p.ID+"/order",
		`{"track_ids":["`+t2+`","`+t1+`"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("reorder status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var detail playlistDetail
	json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail.Tracks[0].ID != t2 || detail.Tracks[1].ID != t1 {
		t.Errorf("after reorder: [%s, %s]", detail.Tracks[0].ID, detail.Tracks[1].ID)
	}

	// Reorder with wrong set → 400
	rec = doJSON(t, mux, cookie, "PUT", "/api/v1/playlists/"+p.ID+"/order",
		`{"track_ids":["`+t1+`"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("partial reorder status = %d, want 400", rec.Code)
	}

	// Reorder with unknown track → 400
	rec = doJSON(t, mux, cookie, "PUT", "/api/v1/playlists/"+p.ID+"/order",
		`{"track_ids":["`+t1+`","`+t2+`","unknown"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown-in-reorder status = %d, want 400", rec.Code)
	}

	// Remove t1
	rec = doJSON(t, mux, cookie, "DELETE", "/api/v1/playlists/"+p.ID+"/tracks/"+t1, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove t1 status = %d", rec.Code)
	}
	json.Unmarshal(rec.Body.Bytes(), &detail)
	if len(detail.Tracks) != 1 || detail.Tracks[0].ID != t2 {
		t.Errorf("after remove: %+v", detail.Tracks)
	}
}

func TestPlaylistDeletedTracksHidden(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	p := createTestPlaylist(t, mux, cookie, "Hidden Test")
	doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p.ID+"/tracks", `{"track_id":"`+tid+`"}`)

	// Soft-delete the track
	if _, err := h.DB.Exec(`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, tid); err != nil {
		t.Fatal(err)
	}

	// Playlist detail should not show deleted tracks
	rec := doJSON(t, mux, cookie, "GET", "/api/v1/playlists/"+p.ID, "")
	var detail playlistDetail
	json.Unmarshal(rec.Body.Bytes(), &detail)
	if len(detail.Tracks) != 0 {
		t.Errorf("deleted track still shown: %d tracks", len(detail.Tracks))
	}
}

func TestListPlaylistsContainsTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	p1 := createTestPlaylist(t, mux, cookie, "With Track")
	createTestPlaylist(t, mux, cookie, "Empty")

	rec := doJSON(t, mux, cookie, "POST", "/api/v1/playlists/"+p1.ID+"/tracks", `{"track_id":"`+tid+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("add track status = %d", rec.Code)
	}

	rec = doJSON(t, mux, cookie, "GET", "/api/v1/playlists?track_id="+tid, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list with track_id status = %d", rec.Code)
	}
	var resp listPlaylistsResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Playlists) != 2 {
		t.Fatalf("playlists = %d, want 2", len(resp.Playlists))
	}
	for _, p := range resp.Playlists {
		if p.ContainsTrack == nil {
			t.Errorf("playlist %q missing contains_track", p.Name)
			continue
		}
		want := p.ID == p1.ID
		if *p.ContainsTrack != want {
			t.Errorf("playlist %q contains_track = %v, want %v", p.Name, *p.ContainsTrack, want)
		}
	}
}
