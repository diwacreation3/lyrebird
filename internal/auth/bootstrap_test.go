// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diwacreation3/lyrebird/internal/db"
)

func setupBootstrapDB(t *testing.T) (*sql.DB, func()) {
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
	return d, func() { d.Close() }
}

func clearAdminEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("ADMIN_PASSWORD_FILE", "")
}

func TestBootstrapNoAdminNoPassword(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)

	created, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err == nil {
		t.Fatal("expected error when no password source, got nil")
	}
	if created {
		t.Error("created should be false on error")
	}
	if !strings.Contains(err.Error(), "ADMIN_PASSWORD") {
		t.Errorf("error should mention ADMIN_PASSWORD, got: %v", err)
	}
}

func TestBootstrapFromEnv(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)
	t.Setenv("ADMIN_PASSWORD", "s3cret-pw")

	created, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if !created {
		t.Error("created = false, want true")
	}

	var hash string
	if err := d.QueryRow(`SELECT password_hash FROM users WHERE username='admin'`).Scan(&hash); err != nil {
		t.Fatalf("query hash: %v", err)
	}
	ok, err := VerifyPassword("s3cret-pw", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Error("stored hash does not match ADMIN_PASSWORD")
	}
}

func TestBootstrapFromEnvFile(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)

	pwFile := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(pwFile, []byte("file-password\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_PASSWORD_FILE", pwFile)

	created, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if !created {
		t.Error("created = false, want true")
	}

	var hash string
	if err := d.QueryRow(`SELECT password_hash FROM users WHERE username='admin'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("file-password", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Error("stored hash does not match file password")
	}
}

func TestBootstrapFromConfigHash(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)

	hash, err := HashPassword("config-pw")
	if err != nil {
		t.Fatal(err)
	}

	created, err := BootstrapAdmin(context.Background(), d, "admin", hash)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if !created {
		t.Error("created = false, want true")
	}

	var storedHash string
	if err := d.QueryRow(`SELECT password_hash FROM users WHERE username='admin'`).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash != hash {
		t.Error("stored hash differs from config hash (should be used as-is)")
	}
}

func TestBootstrapMalformedConfigHash(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)

	created, err := BootstrapAdmin(context.Background(), d, "admin", "not-a-valid-hash")
	if err == nil {
		t.Fatal("expected error for malformed hash")
	}
	if created {
		t.Error("created should be false on error")
	}
}

func TestBootstrapAdminAlreadyExists(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)
	t.Setenv("ADMIN_PASSWORD", "first-pw")

	created1, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err != nil {
		t.Fatalf("Bootstrap 1: %v", err)
	}
	if !created1 {
		t.Error("first bootstrap did not create admin")
	}

	// Second call: env changed, but admin exists → no-op
	t.Setenv("ADMIN_PASSWORD", "second-pw")
	created2, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err != nil {
		t.Fatalf("Bootstrap 2: %v", err)
	}
	if created2 {
		t.Error("second bootstrap should not create admin")
	}

	var hash string
	if err := d.QueryRow(`SELECT password_hash FROM users WHERE username='admin'`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	ok, _ := VerifyPassword("first-pw", hash)
	if !ok {
		t.Error("original password no longer works")
	}
	ok, _ = VerifyPassword("second-pw", hash)
	if ok {
		t.Error("new env password should not work (env is write-once)")
	}
}

func TestBootstrapUsernameCollision(t *testing.T) {
	d, cleanup := setupBootstrapDB(t)
	defer cleanup()
	clearAdminEnv(t)
	t.Setenv("ADMIN_PASSWORD", "pw")

	if _, err := d.Exec(
		`INSERT INTO users (id, username, password_hash, role, created_at) VALUES (?,?,?,?,strftime('%s','now'))`,
		"usr_other", "admin", "dummy", "user"); err != nil {
		t.Fatal(err)
	}

	_, err := BootstrapAdmin(context.Background(), d, "admin", "")
	if err == nil {
		t.Fatal("expected error for username collision")
	}
	if !strings.Contains(err.Error(), "not an admin") {
		t.Errorf("error should mention collision, got: %v", err)
	}
}
