// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func loginMobile(t *testing.T, mux *http.ServeMux, username, password string) string {
	t.Helper()
	body := `{"username":"` + username + `","password":"` + password + `"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client", "mobile")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mobile login status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.SessionToken == "" {
		t.Fatal("session_token missing from login response with X-Client: mobile")
	}
	return resp.SessionToken
}

func bearerGet(t *testing.T, mux *http.ServeMux, token, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	mux.ServeHTTP(rec, req)
	return rec
}

func TestLoginMobileIncludesToken(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/login",
		strings.NewReader(`{"username":"alice","password":"testpass"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client", "mobile")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp authResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.SessionToken == "" {
		t.Error("session_token = empty, want non-empty with X-Client: mobile")
	}
	if len(resp.SessionToken) < 20 {
		t.Errorf("session_token too short: %q", resp.SessionToken)
	}
}

func TestLoginWithoutMobileHeaderOmitsToken(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := postJSON(t, mux, "/api/v1/auth/login", testLoginBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp authResponse
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.SessionToken != "" {
		t.Errorf("session_token = %q, want omitted without X-Client: mobile", resp.SessionToken)
	}
}

func TestBearerAuthOnProtectedEndpoints(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	token := loginMobile(t, mux, "alice", "testpass")

	paths := []string{
		"/api/v1/auth/me",
		"/api/v1/tracks?limit=2",
		"/api/v1/playlists",
		"/api/v1/favorites",
		"/api/v1/history?limit=5",
		"/api/v1/sync/changes?since=0&limit=5",
		"/api/v1/sync/manifest?limit=5",
		"/api/v1/sync/head",
		"/api/v1/progress",
	}
	for _, path := range paths {
		rec := bearerGet(t, mux, token, path)
		if rec.Code != http.StatusOK {
			t.Errorf("bearer GET %s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestBearerAuthOnStream(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	token := loginMobile(t, mux, "alice", "testpass")

	rec := bearerGet(t, mux, token, "/api/v1/tracks?limit=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var list listResponse
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Tracks) == 0 {
		t.Fatal("no tracks")
	}
	tid := list.Tracks[0].ID

	rec = bearerGet(t, mux, token, "/stream/"+tid)
	if rec.Code != http.StatusOK {
		t.Errorf("bearer /stream status = %d, want 200", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("stream body empty")
	}
}

func TestBearerLogout(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	token := loginMobile(t, mux, "alice", "testpass")

	rec := bearerGet(t, mux, token, "/api/v1/auth/me")
	if rec.Code != http.StatusOK {
		t.Fatalf("pre-logout /me = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d", rec.Code)
	}

	rec = bearerGet(t, mux, token, "/api/v1/auth/me")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("post-logout /me = %d, want 401", rec.Code)
	}
}

func TestBearerInvalidToken(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := bearerGet(t, mux, "not-a-real-token", "/api/v1/auth/me")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestBearerMalformedHeaderFallsBackToCookie(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cookie := loginAsAlice(t, mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "NotBearer some-token")
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 (cookie fallback)", rec.Code)
	}
}

func TestBearerTakesPrecedenceOverCookie(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cookie := loginAsAlice(t, mux)
	token := loginMobile(t, mux, "alice", "testpass")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("cookie-only /me after logout = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(cookie)
	req.Header.Set("Authorization", "Bearer "+token)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("bearer+cookie /me = %d, want 200", rec.Code)
	}
}

func TestBearerInvalidTakesPrecedenceOverValidCookie(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cookie := loginAsAlice(t, mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(cookie)
	req.Header.Set("Authorization", "Bearer garbage-token")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("invalid bearer + valid cookie = %d, want 401 (fail closed)", rec.Code)
	}
}

func TestSyncHead(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/sync/head", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp struct {
		Seq int64 `json:"seq"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Seq <= 0 {
		t.Errorf("seq = %d, want > 0", resp.Seq)
	}
}

func TestSyncHeadMatchesLatestSeq(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	cookie := loginAsAlice(t, mux)

	rec := doJSON(t, mux, cookie, "GET", "/api/v1/sync/head", "")
	var head struct {
		Seq int64 `json:"seq"`
	}
	json.Unmarshal(rec.Body.Bytes(), &head)

	rec = doJSON(t, mux, cookie, "GET",
		"/api/v1/sync/changes?since="+itoa(head.Seq)+"&limit=100", "")
	var sc syncResp
	json.Unmarshal(rec.Body.Bytes(), &sc)
	if len(sc.Changes) != 0 {
		t.Errorf("changes after head = %d, want 0", len(sc.Changes))
	}
}

func TestSyncHeadUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "GET", "/api/v1/sync/head", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestBearerSyncHead(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	token := loginMobile(t, mux, "alice", "testpass")
	rec := bearerGet(t, mux, token, "/api/v1/sync/head")
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer /sync/head status = %d", rec.Code)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
