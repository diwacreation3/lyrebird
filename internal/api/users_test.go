// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

func seedBob(t *testing.T, h *Handler) {
	t.Helper()
	hash, err := auth.HashPassword("bobpw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec(
		`INSERT INTO users (id, username, password_hash, role, created_at)
		 VALUES ('u2','bob',?,'user',strftime('%s','now'))`,
		hash,
	); err != nil {
		t.Fatalf("seed bob: %v", err)
	}
}

func loginAsBob(t *testing.T, mux *http.ServeMux) *http.Cookie {
	t.Helper()
	rec := postJSON(t, mux, "/api/v1/auth/login", `{"username":"bob","password":"bobpw"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob login status = %d, body = %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "lyrebird_session" && c.Value != "" {
			return c
		}
	}
	t.Fatal("no session cookie for bob")
	return nil
}

func TestAdminListUsers(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)
	seedBob(t, h)

	rec := doJSON(t, mux, alice, "GET", "/api/v1/admin/users", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "argon2") || strings.Contains(rec.Body.String(), "password") {
		t.Error("response contains password-related field")
	}
	var resp adminListUsersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Users) != 2 {
		t.Fatalf("users = %d, want 2", len(resp.Users))
	}
	if resp.Users[0].Username != "alice" {
		t.Errorf("users[0] = %q, want alice", resp.Users[0].Username)
	}
}

func TestAdminCreateUser(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users",
		`{"username":"carol","password":"carolpw123","role":"user"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var u adminUserSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	if u.Username != "carol" || u.Role != "user" || u.ID == "" {
		t.Errorf("resp = %+v", u)
	}

	// Carol can log in
	rec = postJSON(t, mux, "/api/v1/auth/login",
		`{"username":"carol","password":"carolpw123"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("carol login status = %d", rec.Code)
	}
}

func TestAdminCreateUserValidation(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	cases := []struct {
		body string
		want int
	}{
		{`{"username":"","password":"password1"}`, http.StatusBadRequest},
		{`{"username":"x","password":"short"}`, http.StatusBadRequest},
		{`{"username":"x","password":"password1","role":"superuser"}`, http.StatusBadRequest},
		{`{"username":"x","password":"password1","role":"admin"}`, http.StatusBadRequest},
		{`not json`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users", tc.body)
		if rec.Code != tc.want {
			t.Errorf("body=%q status=%d want %d", tc.body, rec.Code, tc.want)
		}
	}
}

func TestAdminCreateUserDuplicate(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users",
		`{"username":"ALICE","password":"password123"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestAdminCreateUserForcesRoleUser(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Creating without role works, forces 'user'
	rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users",
		`{"username":"dave","password":"davepw12345"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var u adminUserSummary
	json.Unmarshal(rec.Body.Bytes(), &u)
	if u.Role != "user" {
		t.Errorf("role = %q, want user (single-admin policy)", u.Role)
	}

	// Explicit role=user is accepted (harmless)
	rec = doJSON(t, mux, alice, "POST", "/api/v1/admin/users",
		`{"username":"eve","password":"evepw123456","role":"user"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("explicit role=user status = %d", rec.Code)
	}

	// Explicit role=admin is rejected
	rec = doJSON(t, mux, alice, "POST", "/api/v1/admin/users",
		`{"username":"frank","password":"frankpw1234","role":"admin"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("role=admin status = %d, want 400", rec.Code)
	}

	// frank must not exist
	var exists int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE username = 'frank'`).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists != 0 {
		t.Errorf("frank row created despite rejected request")
	}
}

func TestAdminResetPassword(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users/u2/password",
		`{"password":"newbobpw123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, mux, bob, "GET", "/api/v1/auth/me", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("bob /me after reset status = %d, want 401", rec.Code)
	}

	rec = postJSON(t, mux, "/api/v1/auth/login", `{"username":"bob","password":"bobpw"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("old pw status = %d, want 401", rec.Code)
	}

	rec = postJSON(t, mux, "/api/v1/auth/login",
		`{"username":"bob","password":"newbobpw123"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("new pw status = %d, want 200", rec.Code)
	}
}

func TestAdminResetPasswordValidation(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)
	seedBob(t, h)

	rec := doJSON(t, mux, alice, "POST", "/api/v1/admin/users/u2/password",
		`{"password":"short"}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestAdminDeleteUser(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	rec := doJSON(t, mux, alice, "DELETE", "/api/v1/admin/users/u2", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, mux, bob, "GET", "/api/v1/auth/me", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("bob /me after delete status = %d, want 401", rec.Code)
	}

	rec = postJSON(t, mux, "/api/v1/auth/login", `{"username":"bob","password":"bobpw"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("bob login after delete status = %d, want 401", rec.Code)
	}
}

func TestAdminCannotDeleteSelf(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "DELETE", "/api/v1/admin/users/u1", "")
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}

func TestAdminDeleteUnknownUser(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "DELETE", "/api/v1/admin/users/nope", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestAdminCannotDeleteAnyAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Force-insert a second admin via DB (bypassing API policy) to prove
	// the endpoint refuses to delete admins in any scenario.
	hash, err := auth.HashPassword("admin2pw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec(
		`INSERT INTO users (id, username, password_hash, role, created_at)
		 VALUES ('u_admin2','admin2',?,'admin',strftime('%s','now'))`,
		hash,
	); err != nil {
		t.Fatalf("seed admin2: %v", err)
	}

	rec := doJSON(t, mux, alice, "DELETE", "/api/v1/admin/users/u_admin2", "")
	if rec.Code != http.StatusConflict {
		t.Errorf("delete admin2 status = %d, want 409", rec.Code)
	}
}

func TestAdminUpdateRoleRouteGone(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// PATCH route no longer exists → 405 (path matches DELETE handler, wrong method) or 404
	rec := doJSON(t, mux, alice, "PATCH", "/api/v1/admin/users/u1", `{"role":"user"}`)
	if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
		t.Errorf("PATCH role status = %d, want 405 or 404 (route removed)", rec.Code)
	}
}

func TestAdminRoutesRequireAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux) // role=user

	cases := []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/users", ""},
		{"POST", "/api/v1/admin/users", `{"username":"x","password":"password1"}`},
		{"POST", "/api/v1/admin/users/u1/password", `{"password":"password1"}`},
		{"DELETE", "/api/v1/admin/users/u1", ""},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, bob, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as user: status = %d, want 403", tc.method, tc.path, rec.Code)
		}
	}
}

func TestAdminRoutesUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	cases := []struct{ method, path, body string }{
		{"GET", "/api/v1/admin/users", ""},
		{"POST", "/api/v1/admin/users", `{"username":"x","password":"password1"}`},
		{"POST", "/api/v1/admin/users/u1/password", `{"password":"password1"}`},
		{"DELETE", "/api/v1/admin/users/u1", ""},
	}
	for _, tc := range cases {
		rec := doJSON(t, mux, nil, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s unauth: status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}
