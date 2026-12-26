// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/diwacreation3/lyrebird/internal/db"
)

func setupSessionTest(t *testing.T) (*Manager, *sql.DB, func()) {
	t.Helper()
	tmp := t.TempDir()
	d, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.Migrate(d); err != nil {
		d.Close()
		t.Fatalf("Migrate: %v", err)
	}
	hash, err := HashPassword("pw")
	if err != nil {
		d.Close()
		t.Fatalf("hash: %v", err)
	}
	_, err = d.Exec(`INSERT INTO users (id, username, password_hash, role, created_at) VALUES (?,?,?,?,?)`,
		"u1", "alice", hash, "user", time.Now().Unix())
	if err != nil {
		d.Close()
		t.Fatalf("seed user: %v", err)
	}
	return NewManager(d, false, time.Hour), d, func() { d.Close() }
}

func TestSessionCreateAndLookup(t *testing.T) {
	m, _, cleanup := setupSessionTest(t)
	defer cleanup()

	token, expires, err := m.Create(context.Background(), "u1", "test-ua", "127.0.0.1")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
	if !expires.After(time.Now()) {
		t.Errorf("expires %v not in future", expires)
	}

	sess, err := m.Lookup(context.Background(), token)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if sess == nil {
		t.Fatal("Lookup returned nil for valid session")
	}
	if sess.UserID != "u1" {
		t.Errorf("UserID = %q", sess.UserID)
	}
	if sess.Username != "alice" {
		t.Errorf("Username = %q", sess.Username)
	}
	if sess.Role != "user" {
		t.Errorf("Role = %q", sess.Role)
	}
}

func TestSessionLookupUnknown(t *testing.T) {
	m, _, cleanup := setupSessionTest(t)
	defer cleanup()

	sess, err := m.Lookup(context.Background(), "not-a-real-token")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if sess != nil {
		t.Errorf("expected nil for unknown token, got %+v", sess)
	}
}

func TestSessionLookupEmpty(t *testing.T) {
	m, _, cleanup := setupSessionTest(t)
	defer cleanup()

	sess, err := m.Lookup(context.Background(), "")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if sess != nil {
		t.Errorf("expected nil for empty token, got %+v", sess)
	}
}

func TestSessionExpired(t *testing.T) {
	m, d, cleanup := setupSessionTest(t)
	defer cleanup()

	token, _, err := m.Create(context.Background(), "u1", "", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Force expiry.
	if _, err := d.Exec(`UPDATE sessions SET expires_at = ? WHERE id = ?`,
		time.Now().Add(-time.Hour).Unix(), hashToken(token)); err != nil {
		t.Fatalf("expire: %v", err)
	}

	sess, err := m.Lookup(context.Background(), token)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if sess != nil {
		t.Error("expired session should not resolve")
	}

	// Row should be gone (lazy cleanup).
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM sessions WHERE id = ?`, hashToken(token)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("expired session not deleted: %d rows remain", n)
	}
}

func TestSessionDelete(t *testing.T) {
	m, _, cleanup := setupSessionTest(t)
	defer cleanup()

	token, _, err := m.Create(context.Background(), "u1", "", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := m.Delete(context.Background(), token); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	sess, err := m.Lookup(context.Background(), token)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if sess != nil {
		t.Error("deleted session should not resolve")
	}
}

func TestSessionDeleteUnknownIsNoop(t *testing.T) {
	m, _, cleanup := setupSessionTest(t)
	defer cleanup()

	if err := m.Delete(context.Background(), "does-not-exist"); err != nil {
		t.Errorf("Delete unknown should not error, got %v", err)
	}
	if err := m.Delete(context.Background(), ""); err != nil {
		t.Errorf("Delete empty should not error, got %v", err)
	}
}

func TestCookieAttributes(t *testing.T) {
	m := NewManager(nil, true, time.Hour)
	expires := time.Now().Add(time.Hour)
	c := m.Cookie("some-token", expires)

	if c.Name != "lyrebird_session" {
		t.Errorf("Name = %q", c.Name)
	}
	if c.Value != "some-token" {
		t.Errorf("Value = %q", c.Value)
	}
	if !c.HttpOnly {
		t.Error("HttpOnly not set")
	}
	if !c.Secure {
		t.Error("Secure not set (should mirror CookieSecure)")
	}
	if c.SameSite != 0x2 { // http.SameSiteLaxMode
		t.Errorf("SameSite = %v", c.SameSite)
	}
	if c.Path != "/" {
		t.Errorf("Path = %q", c.Path)
	}

	clear := m.ClearCookie()
	if clear.MaxAge != -1 {
		t.Errorf("ClearCookie MaxAge = %d, want -1", clear.MaxAge)
	}
	if clear.Value != "" {
		t.Errorf("ClearCookie Value = %q, want empty", clear.Value)
	}
}

func TestVerifyDummyDoesNotPanic(t *testing.T) {
	// Smoke test — just needs to not panic and not hang.
	VerifyDummy("anything")
	VerifyDummy("")
}
