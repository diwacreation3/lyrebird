// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/diwacreation3/lyrebird/internal/enrich"
)

func TestFetchLyricsEndpoint(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)
	tr := findTrackByTitle(t, mux, cookie, "M4A Fixture")

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"trackName":"M4A Fixture","artistName":"Fixture Artist","instrumental":false,"syncedLyrics":"[00:00.00]fetched line"}]`))
	}))
	defer srv.Close()

	ec := enrich.New("lrclib", 2*time.Second)
	ec.BaseURL = srv.URL
	h.Enrich = ec

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/tracks/"+tr.ID+"/lyrics/fetch", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp fetchLyricsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Fetched || resp.LyricsSource != "lrclib" {
		t.Errorf("resp = %+v", resp)
	}

	var detail apiTrackDetail
	getJSONAuth(t, mux, cookie, "/api/v1/tracks/"+tr.ID, &detail)
	if detail.LyricsSource != "lrclib" || !strings.Contains(detail.Lyrics, "fetched line") {
		t.Errorf("detail lyrics = %q source = %q", detail.Lyrics, detail.LyricsSource)
	}

	// Second call must not hit the provider (already present).
	before := hits
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/api/v1/tracks/"+tr.ID+"/lyrics/fetch", nil)
	req2.AddCookie(cookie)
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Errorf("second call status = %d", rec2.Code)
	}
	if hits != before {
		t.Errorf("provider hit again: %d -> %d", before, hits)
	}
}

func TestFetchLyricsDisabledEndpoint(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)
	tr := findTrackByTitle(t, mux, cookie, "M4A Fixture")
	h.Enrich = enrich.New("none", time.Second)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/tracks/"+tr.ID+"/lyrics/fetch", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestFetchLyricsUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/tracks/x/lyrics/fetch", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
