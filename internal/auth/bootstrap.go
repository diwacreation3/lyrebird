// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// BootstrapAdmin creates the initial admin user if no admin exists.
//
// Password sources, in priority order:
//  1. ADMIN_PASSWORD env var (hashed in-process)
//  2. ADMIN_PASSWORD_FILE env var (path to file containing the password)
//  3. fallbackHash argument (from config admin.password_hash), used as-is
//
// Returns (created, err). Returns (false, nil) when an admin already exists
// — no-op; env vars are ignored after first bootstrap (write-once).
//
// Returns an error when no admin exists AND no password source is configured,
// or when admin.username is already taken by a non-admin user.
func BootstrapAdmin(ctx context.Context, db *sql.DB, username, fallbackHash string) (bool, error) {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&n); err != nil {
		return false, fmt.Errorf("count admins: %w", err)
	}
	if n > 0 {
		return false, nil
	}

	var passwordHash, source string

	switch {
	case os.Getenv("ADMIN_PASSWORD") != "":
		h, err := HashPassword(os.Getenv("ADMIN_PASSWORD"))
		if err != nil {
			return false, fmt.Errorf("hash ADMIN_PASSWORD: %w", err)
		}
		passwordHash, source = h, "ADMIN_PASSWORD env"

	case os.Getenv("ADMIN_PASSWORD_FILE") != "":
		path := os.Getenv("ADMIN_PASSWORD_FILE")
		data, err := os.ReadFile(path)
		if err != nil {
			return false, fmt.Errorf("read ADMIN_PASSWORD_FILE %s: %w", path, err)
		}
		pw := strings.TrimSpace(string(data))
		if pw == "" {
			return false, fmt.Errorf("ADMIN_PASSWORD_FILE %s is empty", path)
		}
		h, err := HashPassword(pw)
		if err != nil {
			return false, fmt.Errorf("hash ADMIN_PASSWORD_FILE: %w", err)
		}
		passwordHash, source = h, "ADMIN_PASSWORD_FILE env"

	case fallbackHash != "":
		// Format check only — VerifyPassword returns err for malformed hash, (false, nil) for valid hash + wrong password.
		if _, err := VerifyPassword("x", fallbackHash); err != nil {
			return false, fmt.Errorf("config admin.password_hash is malformed: %w", err)
		}
		passwordHash, source = fallbackHash, "config admin.password_hash"

	default:
		return false, errors.New(
			"no admin user exists and no bootstrap secret is configured: " +
				"set ADMIN_PASSWORD env var, ADMIN_PASSWORD_FILE env var, or admin.password_hash in config")
	}

	// Username collision check — non-admin user with same name blocks bootstrap.
	var existing int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE username = ?`, username).Scan(&existing); err != nil {
		return false, fmt.Errorf("check username: %w", err)
	}
	if existing > 0 {
		return false, fmt.Errorf("username %q already exists but is not an admin; set admin.username to a different value", username)
	}

	id := NewUserID()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES (?, ?, ?, 'admin', strftime('%s','now'))
	`, id, username, passwordHash); err != nil {
		return false, fmt.Errorf("insert admin user: %w", err)
	}

	slog.Info("admin user created", "username", username, "source", source)
	return true, nil
}

func NewUserID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	return fmt.Sprintf("usr_%x", b)
}
