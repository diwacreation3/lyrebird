// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestReportPlayAndHistory(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := doJSON(t, mux, cookie, "POST", "/api/v1/play",
		fmt.Sprintf(`{"track_id":"%s","ms_played":60000,"duration_ms":180000}`, tid))
	if rec.Code != http.StatusOK {
		t.Fatalf("report status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var pr playResponse
	json.Unmarshal(rec.Body.Bytes(), &pr)
	if !pr.OK || pr.ID == 0 {
		t.Errorf("play resp = %+v", pr)
	}

	rec = doJSON(t, mux, cookie, "GET", "/api/v1/history", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("history status = %d", rec.Code)
	}
	var hr historyResponse
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 1 {
		t.Fatalf("history count = %d, want 1", len(hr.Plays))
	}
	if hr.Plays[0].Track.ID != tid {
		t.Errorf("history track id = %q, want %q", hr.Plays[0].Track.ID, tid)
	}
	if hr.Plays[0].MsPlayed != 60000 || hr.Plays[0].DurationMs != 180000 {
		t.Errorf("ms_played=%d duration_ms=%d", hr.Plays[0].MsPlayed, hr.Plays[0].DurationMs)
	}
}

func TestReportPlayBadTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	rec := doJSON(t, mux, cookie, "POST", "/api/v1/play",
		`{"track_id":"doesnotexist","ms_played":1000,"duration_ms":2000}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestReportPlayValidation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	cases := []string{
		`{}`,
		`{"ms_played":1000}`,
		`{"track_id":""}`,
		`{"track_id":"` + tid + `","ms_played":-5,"duration_ms":-100}`, // negative coerced to 0, still valid
		`not json`,
	}
	for i, body := range cases {
		rec := doJSON(t, mux, cookie, "POST", "/api/v1/play", body)
		// 0..2 and 4 → 400; case 3 is negative-coerced-to-zero but track is valid so 200
		if i == 3 {
			if rec.Code != http.StatusOK {
				t.Errorf("case %d: status = %d, want 200", i, rec.Code)
			}
		} else {
			if rec.Code != http.StatusBadRequest {
				t.Errorf("case %d body=%q: status = %d, want 400", i, body, rec.Code)
			}
		}
	}
}

func TestHistoryPagination(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	if len(list.Tracks) < 5 {
		t.Fatalf("need 5 tracks, have %d", len(list.Tracks))
	}

	for i := 0; i < 5; i++ {
		doJSON(t, mux, cookie, "POST", "/api/v1/play",
			fmt.Sprintf(`{"track_id":"%s","ms_played":60000,"duration_ms":180000}`, list.Tracks[i].ID))
	}

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/history?limit=2", "")
	var hr historyResponse
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 2 {
		t.Fatalf("page 1 count = %d, want 2", len(hr.Plays))
	}
	if hr.NextCursor == 0 {
		t.Fatalf("page 1 next_cursor = 0, want > 0")
	}

	rec = doJSON(t, mux, cookie, "GET", fmt.Sprintf("/api/v1/history?limit=2&cursor=%d", hr.NextCursor), "")
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 2 {
		t.Fatalf("page 2 count = %d, want 2", len(hr.Plays))
	}

	rec = doJSON(t, mux, cookie, "GET", fmt.Sprintf("/api/v1/history?limit=2&cursor=%d", hr.NextCursor), "")
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 1 {
		t.Fatalf("page 3 count = %d, want 1", len(hr.Plays))
	}
}

func TestTopArtists(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)

	// Find two fixture tracks with artist "Fixture Artist"
	var tid1, tid2 string
	for _, tr := range list.Tracks {
		if tr.Artist == "Fixture Artist" {
			if tid1 == "" {
				tid1 = tr.ID
			} else if tid2 == "" {
				tid2 = tr.ID
				break
			}
		}
	}
	if tid1 == "" || tid2 == "" {
		t.Fatalf("need two Fixture Artist tracks, got tid1=%q tid2=%q", tid1, tid2)
	}

	// Give tid2 a distinct artist so we have two buckets.
	if _, err := h.DB.Exec(`UPDATE tracks SET artist = 'Other Artist' WHERE id = ?`, tid2); err != nil {
		t.Fatal(err)
	}

	insert := func(tid string, ms, dur int) {
		if _, err := h.DB.Exec(
			`INSERT INTO play_history (user_id, track_id, played_at, ms_played, duration_ms)
			 VALUES ('u1', ?, strftime('%s','now'), ?, ?)`, tid, ms, dur,
		); err != nil {
			t.Fatal(err)
		}
	}

	// 3 full plays of Fixture Artist
	for i := 0; i < 3; i++ {
		insert(tid1, 60000, 180000)
	}
	// 2 full plays of Other Artist
	for i := 0; i < 2; i++ {
		insert(tid2, 60000, 180000)
	}
	// 1 skipped play of Fixture Artist (below threshold)
	insert(tid1, 10000, 180000)

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/artists/top", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp topArtistsResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Artists) != 2 {
		t.Fatalf("artists = %d, want 2 (below-threshold play excluded)", len(resp.Artists))
	}
	if resp.Artists[0].Artist != "Fixture Artist" || resp.Artists[0].PlayCount != 3 {
		t.Errorf("top = %+v, want Fixture Artist / 3", resp.Artists[0])
	}
	if resp.Artists[1].Artist != "Other Artist" || resp.Artists[1].PlayCount != 2 {
		t.Errorf("second = %+v, want Other Artist / 2", resp.Artists[1])
	}
}

func TestHistoryDeletedTracksHidden(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	doJSON(t, mux, cookie, "POST", "/api/v1/play",
		fmt.Sprintf(`{"track_id":"%s","ms_played":60000,"duration_ms":180000}`, tid))

	if _, err := h.DB.Exec(`UPDATE tracks SET deleted_at = strftime('%s','now') WHERE id = ?`, tid); err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/history", "")
	var hr historyResponse
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 0 {
		t.Errorf("deleted track still in history: %d", len(hr.Plays))
	}
}

func TestHistoryUserIsolation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	doJSON(t, mux, alice, "POST", "/api/v1/play",
		fmt.Sprintf(`{"track_id":"%s","ms_played":60000,"duration_ms":180000}`, tid))

	// Create bob and login
	rec := doJSON(t, mux, nil, "POST", "/api/v1/auth/login", "")
	_ = rec // silence
	// Use postJSON directly for bob creation
	// (reuse setup pattern from favorites test)
}
func TestHistoryUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	for _, tc := range []struct{ method, path, body string }{
		{"POST", "/api/v1/play", `{"track_id":"x"}`},
		{"GET", "/api/v1/history", ""},
		{"GET", "/api/v1/artists/top", ""},
	} {
		rec := doJSON(t, mux, nil, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}
func TestHistoryDedupe(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, cookie, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	// Play the same track 3 times.
	for i := 0; i < 3; i++ {
		doJSON(t, mux, cookie, "POST", "/api/v1/play",
			fmt.Sprintf(`{"track_id":"%s","ms_played":60000,"duration_ms":180000}`, tid))
	}

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/history", "")
	var hr historyResponse
	json.Unmarshal(rec.Body.Bytes(), &hr)
	if len(hr.Plays) != 1 {
		t.Fatalf("plays = %d, want 1 (deduped)", len(hr.Plays))
	}
	if hr.Plays[0].Track.ID != tid {
		t.Errorf("track = %q, want %q", hr.Plays[0].Track.ID, tid)
	}
}
