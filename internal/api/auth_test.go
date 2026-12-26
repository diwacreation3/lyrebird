// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testLoginBody = `{"username":"alice","password":"testpass"}`

func postJSON(t *testing.T, mux *http.ServeMux, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rec, req)
	return rec
}

func loginAsAlice(t *testing.T, mux *http.ServeMux) *http.Cookie {
	t.Helper()
	rec := postJSON(t, mux, "/api/v1/auth/login", testLoginBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%q", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" && c.Value != "" {
			return c
		}
	}
	t.Fatal("no session cookie in login response")
	return nil
}

func TestLoginSuccess(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := postJSON(t, mux, "/api/v1/auth/login", testLoginBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%q", rec.Code, rec.Body.String())
	}

	var resp authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.User.Username != "alice" {
		t.Errorf("username = %q", resp.User.Username)
	}
	if resp.User.Role != "admin" {
		t.Errorf("role = %q", resp.User.Role)
	}
	if resp.User.ID != "u1" {
		t.Errorf("id = %q", resp.User.ID)
	}

	var found bool
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" && c.Value != "" && c.HttpOnly {
			found = true
		}
	}
	if !found {
		t.Error("session cookie not set or missing HttpOnly")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := postJSON(t, mux, "/api/v1/auth/login", `{"username":"alice","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" && c.Value != "" {
			t.Error("cookie set on failed login")
		}
	}
}

func TestLoginUnknownUser(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := postJSON(t, mux, "/api/v1/auth/login", `{"username":"nobody","password":"x"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	var errResp errorResponse
	json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp.Error != "invalid credentials" {
		t.Errorf("error = %q, want 'invalid credentials'", errResp.Error)
	}
}

func TestLoginMissingFields(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cases := []string{
		`{}`,
		`{"username":"alice"}`,
		`{"password":"x"}`,
		`{"username":"","password":""}`,
		`{"username":"  ","password":"x"}`,
		`not json at all`,
	}
	for _, body := range cases {
		rec := postJSON(t, mux, "/api/v1/auth/login", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body=%q status=%d, want 400", body, rec.Code)
		}
	}
}

func TestLogout(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cookie := loginAsAlice(t, mux)

	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("logout status = %d", rec.Code)
	}

	var cleared bool
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("logout did not clear session cookie")
	}

	meReq := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	meReq.AddCookie(cookie)
	meRec := httptest.NewRecorder()
	mux.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusUnauthorized {
		t.Errorf("after logout, /me status = %d, want 401", meRec.Code)
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("logout without session status = %d, want 200", rec.Code)
	}
}

func TestMeAuthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cookie := loginAsAlice(t, mux)

	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%q", rec.Code, rec.Body.String())
	}

	var resp authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.User.Username != "alice" {
		t.Errorf("username = %q", resp.User.Username)
	}
	if resp.User.Role != "admin" {
		t.Errorf("role = %q", resp.User.Role)
	}
}

func TestMeUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestMeWithBadCookie(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "lyrebird_session", Value: "not-a-valid-token"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
