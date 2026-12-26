// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type authResponse struct {
	User         userResponse `json:"user"`
	SessionToken string       `json:"session_token,omitempty"`
}

type okResponse struct {
	OK bool `json:"ok"`
}

// sessionKey is the context key under which withAuth stores the resolved session.
type sessionKey struct{}

// SessionFromContext returns the authenticated session attached to ctx by
// withAuth, or nil if the request is not authenticated.
func SessionFromContext(ctx context.Context) *auth.Session {
	s, _ := ctx.Value(sessionKey{}).(*auth.Session)
	return s
}

// withAuth wraps a handler to require a valid session cookie.
// On success, the resolved *auth.Session is attached to the request context.
func (h *Handler) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := h.Sessions.TokenFromRequest(r)
		sess, err := h.Sessions.Lookup(r.Context(), token)
		if err != nil {
			slog.Error("auth lookup", "err", err)
			writeError(w, http.StatusInternalServerError, "auth failed")
			return
		}
		if sess == nil {
			writeError(w, http.StatusUnauthorized, "not authenticated")
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, sess)
		next(w, r.WithContext(ctx))
	}
}

// requireAdmin wraps a handler to require a session with role=admin.
func (h *Handler) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return h.withAuth(func(w http.ResponseWriter, r *http.Request) {
		sess := SessionFromContext(r.Context())
		if sess == nil || sess.Role != "admin" {
			writeError(w, http.StatusForbidden, "admin required")
			return
		}
		next(w, r)
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password required")
		return
	}

	var (
		userID       string
		passwordHash string
		role         string
	)
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT id, password_hash, role FROM users WHERE username = ?`,
		req.Username).Scan(&userID, &passwordHash, &role)
	if errors.Is(err, sql.ErrNoRows) {
		auth.VerifyDummy(req.Password)
		slog.Info("login failed: unknown user", "username", req.Username)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		slog.Error("login query", "err", err)
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	ok, err := auth.VerifyPassword(req.Password, passwordHash)
	if err != nil {
		slog.Error("login verify", "err", err)
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}
	if !ok {
		slog.Info("login failed: wrong password", "username", req.Username)
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, expires, err := h.Sessions.Create(r.Context(), userID, r.UserAgent(), clientIP(r))
	if err != nil {
		slog.Error("login create session", "err", err)
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	http.SetCookie(w, h.Sessions.Cookie(token, expires))
	slog.Info("login ok", "username", req.Username, "user_id", userID)
	resp := authResponse{
		User: userResponse{ID: userID, Username: req.Username, Role: role},
	}
	// Bearer tokens are for API / mobile clients that can't use cookies.
	// Web ignores this field and continues to rely on Set-Cookie (HttpOnly).
	if r.Header.Get("X-Client") == "mobile" {
		resp.SessionToken = token
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token := h.Sessions.TokenFromRequest(r)
	if token != "" {
		if err := h.Sessions.Delete(r.Context(), token); err != nil {
			slog.Warn("logout delete", "err", err)
		}
	}
	http.SetCookie(w, h.Sessions.ClearCookie())
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	if sess == nil {
		// Defense in depth — withAuth should prevent reaching here without a session.
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	writeJSON(w, http.StatusOK, authResponse{
		User: userResponse{ID: sess.UserID, Username: sess.Username, Role: sess.Role},
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
