// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func findTrackByTitle(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, want string) apiTrack {
	t.Helper()
	var list listResponse
	code := getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	if code != http.StatusOK {
		t.Fatalf("list status = %d", code)
	}
	for _, tr := range list.Tracks {
		if tr.Title == want {
			return tr
		}
	}
	t.Fatalf("track %q not found", want)
	return apiTrack{}
}

func TestStreamFullFile(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	tr := findTrackByTitle(t, mux, cookie, "MP3 Fixture")
	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/"+tr.ID, nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "audio/mpeg" {
		t.Errorf("Content-Type = %q, want audio/mpeg", got)
	}
	if got := rec.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges = %q, want bytes", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "inline" {
		t.Errorf("Content-Disposition = %q, want inline", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("body mismatch: got %d bytes, want %d", rec.Body.Len(), len(want))
	}
	if cl := rec.Header().Get("Content-Length"); cl != strconv.Itoa(len(want)) {
		t.Errorf("Content-Length = %q, want %d", cl, len(want))
	}
}

func TestStreamRangePartial(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	tr := findTrackByTitle(t, mux, cookie, "MP3 Fixture")
	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	if len(want) < 100 {
		t.Fatalf("fixture too small: %d bytes", len(want))
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/"+tr.ID, nil)
	req.Header.Set("Range", "bytes=0-99")
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", rec.Code)
	}
	if rec.Body.Len() != 100 {
		t.Errorf("body len = %d, want 100", rec.Body.Len())
	}
	if !bytes.Equal(rec.Body.Bytes(), want[:100]) {
		t.Error("range body mismatch")
	}
	wantRange := "bytes 0-99/" + strconv.Itoa(len(want))
	if got := rec.Header().Get("Content-Range"); got != wantRange {
		t.Errorf("Content-Range = %q, want %q", got, wantRange)
	}
}

func TestStreamRangeFromOffset(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	tr := findTrackByTitle(t, mux, cookie, "MP3 Fixture")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/"+tr.ID, nil)
	req.Header.Set("Range", "bytes=100-")
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("empty body")
	}
}

func TestStreamRangeOutOfBounds(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	tr := findTrackByTitle(t, mux, cookie, "MP3 Fixture")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/"+tr.ID, nil)
	req.Header.Set("Range", "bytes=999999999-")
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("status = %d, want 416", rec.Code)
	}
}

func TestStreamHeadRequest(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	tr := findTrackByTitle(t, mux, cookie, "MP3 Fixture")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("HEAD", "/stream/"+tr.ID, nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD body should be empty, got %d bytes", rec.Body.Len())
	}
	if rec.Header().Get("Content-Length") == "" {
		t.Error("Content-Length header missing on HEAD")
	}
}

func TestStreamUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/anything", nil)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestStreamUnknownTrack(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/stream/trk_doesnotexist", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestStreamFormatContentTypes(t *testing.T) {
	mux, cookie, cleanup := setupAPIAuthed(t)
	defer cleanup()

	cases := []struct {
		title    string
		wantType string
	}{
		{"MP3 Fixture", "audio/mpeg"},
		{"Opus Fixture", "audio/ogg"},
		{"M4A Fixture", "audio/mp4"},
		{"FLAC Fixture", "audio/flac"},
	}
	for _, tc := range cases {
		tr := findTrackByTitle(t, mux, cookie, tc.title)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/stream/"+tr.ID, nil)
		req.AddCookie(cookie)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", tc.title, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != tc.wantType {
			t.Errorf("%s: Content-Type = %q, want %q", tc.title, got, tc.wantType)
		}
	}
}
