// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diwacreation3/lyrebird/internal/auth"
	"github.com/diwacreation3/lyrebird/internal/db"
	"github.com/diwacreation3/lyrebird/internal/scan"
)

func setupAPI(t *testing.T) (*Handler, *http.ServeMux, func()) {
	t.Helper()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "test.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.Migrate(database); err != nil {
		database.Close()
		t.Fatalf("Migrate: %v", err)
	}

	fixtures := filepath.Join("..", "..", "testdata", "fixtures")
	if _, err := os.Stat(fixtures); err != nil {
		database.Close()
		t.Fatalf("fixtures missing: %v", err)
	}

	coversDir := filepath.Join(tmp, "covers")
	s := &scan.Scanner{
		DB:        database,
		Root:      fixtures,
		CoversDir: coversDir,
	}
	if _, err := s.Run(context.Background()); err != nil {
		database.Close()
		t.Fatalf("scan: %v", err)
	}

	hash, err := auth.HashPassword("testpass")
	if err != nil {
		database.Close()
		t.Fatalf("hash: %v", err)
	}
	_, err = database.Exec(
		`INSERT INTO users (id, username, password_hash, role, created_at) VALUES (?,?,?,?,?)`,
		"u1", "alice", hash, "admin", time.Now().Unix())
	if err != nil {
		database.Close()
		t.Fatalf("seed user: %v", err)
	}

	sessions := auth.NewManager(database, false, time.Hour)
	h := &Handler{
		DB:        database,
		CoversDir: coversDir,
		TrashDir:  filepath.Join(tmp, "trash"),
		MusicRoot: fixtures,
		Sessions:  sessions,
		Scanner:   s,
	}
	mux := http.NewServeMux()
	h.Register(mux)

	return h, mux, func() { database.Close() }
}

func setupAPIAuthed(t *testing.T) (*http.ServeMux, *http.Cookie, func()) {
	t.Helper()
	_, mux, cleanup := setupAPI(t)
	cookie := loginAsAlice(t, mux)
	return mux, cookie, cleanup
}

func getJSONAuth(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, path string, out interface{}) int {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	mux.ServeHTTP(rec, req)
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: decode %v (body=%q)", path, err, rec.Body.String())
		}
	}
	return rec.Code
}

func TestListTracks(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var resp listResponse
	code := getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &resp)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if len(resp.Tracks) != 7 {
		t.Errorf("tracks len = %d, want 7", len(resp.Tracks))
	}
	if resp.NextCursor != "" {
		t.Errorf("next_cursor = %q, want empty", resp.NextCursor)
	}

	foundMP3 := false
	for _, tr := range resp.Tracks {
		if tr.Format == "mp3" && tr.Title == "MP3 Fixture" {
			foundMP3 = true
			if tr.HasLyrics != true {
				t.Errorf("mp3 track has_lyrics = false, want true")
			}
		}
	}
	if !foundMP3 {
		t.Error("did not find MP3 Fixture track")
	}
}

func TestListTracksPagination(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var first listResponse
	code := getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=3", &first)
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if len(first.Tracks) != 3 {
		t.Fatalf("first page len = %d, want 3", len(first.Tracks))
	}
	if first.NextCursor == "" {
		t.Fatalf("first.NextCursor empty; expected more results")
	}

	var second listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=3&cursor="+first.NextCursor, &second)
	if len(second.Tracks) != 3 {
		t.Errorf("second page len = %d, want 3", len(second.Tracks))
	}

	ids := map[string]bool{}
	for _, tr := range first.Tracks {
		ids[tr.ID] = true
	}
	for _, tr := range second.Tracks {
		if ids[tr.ID] {
			t.Errorf("duplicate ID across pages: %s", tr.ID)
		}
	}
}

func TestGetTrack(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)

	var mp3ID string
	for _, tr := range list.Tracks {
		if tr.Title == "MP3 Fixture" {
			mp3ID = tr.ID
			break
		}
	}
	if mp3ID == "" {
		t.Fatal("MP3 Fixture not found in list")
	}

	var detail apiTrackDetail
	code := getJSONAuth(t, mux, cookie, "/api/v1/tracks/"+mp3ID, &detail)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if detail.Title != "MP3 Fixture" {
		t.Errorf("title = %q", detail.Title)
	}
	if detail.LyricsSource != "embedded" {
		t.Errorf("lyrics source = %q, want embedded", detail.LyricsSource)
	}
	if detail.Lyrics == "" {
		t.Error("lyrics empty")
	}
}

func TestGetTrackNotFound(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/tracks/nonexistent", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestSearch(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var resp searchResponse
	code := getJSONAuth(t, mux, cookie, "/api/v1/search?q=Fixture", &resp)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if resp.Query != "Fixture" {
		t.Errorf("query echo = %q", resp.Query)
	}
	if len(resp.Tracks) < 4 {
		t.Errorf("tracks len = %d, want >= 4", len(resp.Tracks))
	}

	var flac searchResponse
	getJSONAuth(t, mux, cookie, "/api/v1/search?q=FLAC", &flac)
	found := false
	for _, tr := range flac.Tracks {
		if tr.Format == "flac" {
			found = true
		}
	}
	if !found {
		t.Error("search q=FLAC did not return FLAC fixture")
	}
}

func TestSearchEmptyResult(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var resp searchResponse
	code := getJSONAuth(t, mux, cookie, "/api/v1/search?q=zzzznotfound", &resp)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if len(resp.Tracks) != 0 {
		t.Errorf("tracks len = %d, want 0", len(resp.Tracks))
	}
	if resp.Tracks == nil {
		t.Error("tracks is nil; want empty slice (json '[]')")
	}
}

func TestSearchMissingQ(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/search", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestGetCover(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)

	var hash string
	for _, tr := range list.Tracks {
		if tr.CoverHash != "" {
			hash = tr.CoverHash
			break
		}
	}
	if hash == "" {
		t.Fatal("no track has cover_hash")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/covers/"+hash, nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() == 0 {
		t.Error("cover body empty")
	}
	if ct := rec.Header().Get("Content-Type"); ct == "" {
		t.Error("Content-Type header missing")
	}
	if cc := rec.Header().Get("Cache-Control"); cc == "" {
		t.Error("Cache-Control header missing")
	}
}

func TestGetCoverBadHash(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/covers/deadbeef", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("short hash status = %d, want 400", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/api/v1/covers/"+
		"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", nil)
	req2.AddCookie(cookie)
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Errorf("non-hex status = %d, want 400", rec2.Code)
	}

	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/api/v1/covers/"+
		"0000000000000000000000000000000000000000000000000000000000000000", nil)
	req3.AddCookie(cookie)
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Errorf("unknown hash status = %d, want 404", rec3.Code)
	}
}

func TestSanitizeFTSQuery(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"lana", "lana*"},
		{"lana del rey", "lana* del* rey*"},
		{"  spaces  ", "spaces*"},
		{"a-b-c", "a* b* c*"},
		{"", ""},
		{"   ", ""},
		{"!!??**", ""},
	}
	for _, tc := range cases {
		got := sanitizeFTSQuery(tc.in)
		if got != tc.want {
			t.Errorf("sanitize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// --- unauthenticated access must be rejected for all protected routes ---

func TestTracksUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/tracks", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestTrackDetailUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/tracks/anything", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestSearchUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/search?q=x", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestCoverUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/covers/"+
		"0000000000000000000000000000000000000000000000000000000000000000", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestListTracksPaginationCoverage(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	seen := map[string]bool{}
	cursor := ""
	pages := 0
	for i := 0; i < 10; i++ {
		q := "/api/v1/tracks?limit=3"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		var resp listResponse
		code := getJSONAuth(t, mux, cookie, q, &resp)
		if code != http.StatusOK {
			t.Fatalf("page %d status = %d", i, code)
		}
		pages++
		for _, tr := range resp.Tracks {
			if seen[tr.ID] {
				t.Errorf("duplicate track across pages: %s", tr.ID)
			}
			seen[tr.ID] = true
		}
		if resp.NextCursor == "" {
			break
		}
		cursor = resp.NextCursor
	}
	if len(seen) != 7 {
		t.Errorf("total unique across %d pages = %d, want 7 (all fixtures)", pages, len(seen))
	}
	if pages != 3 {
		t.Errorf("page count = %d, want 3 (7 items with limit 3)", pages)
	}
}
