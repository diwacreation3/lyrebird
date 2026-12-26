// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Session is a resolved, valid session belonging to a user.
type Session struct {
	ID        string // sha256(token), hex
	UserID    string
	Username  string
	Role      string
	ExpiresAt time.Time
}

// Manager owns session creation, lookup, and cookie handling.
type Manager struct {
	DB           *sql.DB
	CookieName   string
	CookieSecure bool
	SessionTTL   time.Duration
}

// NewManager builds a Manager with sensible defaults.
// CookieName defaults to "lyrebird_session"; TTL should be set from config.
func NewManager(db *sql.DB, cookieSecure bool, ttl time.Duration) *Manager {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	return &Manager{
		DB:           db,
		CookieName:   "lyrebird_session",
		CookieSecure: cookieSecure,
		SessionTTL:   ttl,
	}
}

// Create issues a new session for userID. Returns (token, expires, err).
// The raw token is what goes in the cookie; only its sha256 is stored.
func (m *Manager) Create(ctx context.Context, userID, userAgent, ip string) (string, time.Time, error) {
	token, err := generateToken()
	if err != nil {
		return "", time.Time{}, err
	}
	id := hashToken(token)
	now := time.Now()
	expires := now.Add(m.SessionTTL)

	_, err = m.DB.ExecContext(ctx, `
		INSERT INTO sessions (id, user_id, created_at, expires_at, user_agent, ip)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, userID, now.Unix(), expires.Unix(), nullableStr(userAgent), nullableStr(ip))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert session: %w", err)
	}
	return token, expires, nil
}

// Lookup resolves a raw token to a Session. Returns (nil, nil) when the
// token is empty, unknown, or expired (expired sessions are deleted lazily).
// Returns a non-nil error only for DB failures.
func (m *Manager) Lookup(ctx context.Context, token string) (*Session, error) {
	if token == "" {
		return nil, nil
	}
	id := hashToken(token)

	var (
		s           Session
		expiresUnix int64
	)
	err := m.DB.QueryRowContext(ctx, `
		SELECT s.user_id, s.expires_at, u.username, u.role
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.id = ?
	`, id).Scan(&s.UserID, &expiresUnix, &s.Username, &s.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lookup session: %w", err)
	}

	if time.Now().Unix() > expiresUnix {
		// Expired: clean up lazily, report as not-found.
		_, _ = m.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
		return nil, nil
	}

	s.ID = id
	s.ExpiresAt = time.Unix(expiresUnix, 0)
	return &s, nil
}

// Delete removes the session for the given raw token. No-op if unknown.
func (m *Manager) Delete(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	_, err := m.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, hashToken(token))
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// Cookie builds the Set-Cookie value for a freshly created session.
func (m *Manager) Cookie(token string, expires time.Time) *http.Cookie {
	maxAge := int(time.Until(expires).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	return &http.Cookie{
		Name:     m.CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   m.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

// ClearCookie returns a Set-Cookie that expires the session cookie immediately.
func (m *Manager) ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     m.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
}

// TokenFromRequest pulls the raw session token from the incoming request's
// cookies. Returns "" if the cookie is absent.
// TokenFromRequest pulls the raw session token from the incoming request.
// Prefers Authorization: Bearer <token> (API / mobile clients); falls back
// to the session cookie (web).
// TokenFromRequest pulls the raw session token from the incoming request.
// Prefers Authorization: Bearer <token> (API / mobile clients); falls back
// to the session cookie (web).
func (m *Manager) TokenFromRequest(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	c, err := r.Cookie(m.CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func nullableStr(s string) sql.NullString {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
