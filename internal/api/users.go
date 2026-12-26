// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/diwacreation3/lyrebird/internal/auth"
)

type adminUserSummary struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at"`
}

type adminListUsersResponse struct {
	Users    []adminUserSummary `json:"users"`
	MaxUsers int                `json:"max_users"`
}

type adminCreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type adminResetPasswordRequest struct {
	Password string `json:"password"`
}

const (
	minPasswordLen = 8
	maxUsernameLen = 64
	MaxUsers       = 15
)

func (h *Handler) adminListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, username, role, created_at FROM users
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		slog.Error("adminListUsers", "err", err)
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	out := []adminUserSummary{}
	for rows.Next() {
		var u adminUserSummary
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt); err != nil {
			slog.Error("adminListUsers scan", "err", err)
			writeError(w, http.StatusInternalServerError, "scan failed")
			return
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		slog.Error("adminListUsers rows", "err", err)
		writeError(w, http.StatusInternalServerError, "rows failed")
		return
	}
	writeJSON(w, http.StatusOK, adminListUsersResponse{Users: out, MaxUsers: MaxUsers})
}

func (h *Handler) adminCreateUser(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req adminCreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		writeError(w, http.StatusBadRequest, "username required")
		return
	}
	if len(username) > maxUsernameLen {
		writeError(w, http.StatusBadRequest, "username too long")
		return
	}
	if len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}

	// Single-admin policy: only the bootstrap admin exists. New accounts are
	// always role=user (consumers). Reject explicit admin attempts so the
	// caller gets a clear error rather than silently-dropped intent.
	if req.Role != "" && req.Role != "user" {
		writeError(w, http.StatusBadRequest, "new accounts must be role=user (only one admin exists)")
		return
	}

	// 15-user cap (anti-SaaS — see LICENSE/README). Admin counts as one of
	// the 15. Checked before username collision: if we're full, "limit" is
	// the actionable answer regardless of whether the name collides.
	var userCount int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		slog.Error("adminCreateUser count", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if userCount >= MaxUsers {
		writeError(w, http.StatusConflict, fmt.Sprintf("user limit reached (%d)", MaxUsers))
		return
	}

	var existing int
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM users WHERE username = ?`, username,
	).Scan(&existing); err != nil {
		slog.Error("adminCreateUser dup check", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}
	if existing > 0 {
		writeError(w, http.StatusConflict, "username already exists")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		slog.Error("adminCreateUser hash", "err", err)
		writeError(w, http.StatusInternalServerError, "hash failed")
		return
	}

	id := auth.NewUserID()
	_, err = h.DB.ExecContext(r.Context(), `
		INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES (?, ?, ?, 'user', strftime('%s','now'))
	`, id, username, hash)
	if err != nil {
		slog.Error("adminCreateUser insert", "err", err)
		writeError(w, http.StatusInternalServerError, "insert failed")
		return
	}

	var u adminUserSummary
	if err := h.DB.QueryRowContext(r.Context(),
		`SELECT id, username, role, created_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt); err != nil {
		slog.Error("adminCreateUser reload", "err", err)
		writeError(w, http.StatusInternalServerError, "reload failed")
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (h *Handler) adminResetPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req adminResetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.Password) < minPasswordLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		slog.Error("adminResetPassword hash", "err", err)
		writeError(w, http.StatusInternalServerError, "hash failed")
		return
	}

	res, err := h.DB.ExecContext(r.Context(),
		`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	if err != nil {
		slog.Error("adminResetPassword update", "err", err)
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	// Invalidate that user's sessions so they must re-login with the new password.
	if _, err := h.DB.ExecContext(r.Context(),
		`DELETE FROM sessions WHERE user_id = ?`, id,
	); err != nil {
		slog.Warn("adminResetPassword sessions", "err", err)
	}

	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) adminDeleteUser(w http.ResponseWriter, r *http.Request) {
	sess := SessionFromContext(r.Context())
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}

	if sess != nil && id == sess.UserID {
		writeError(w, http.StatusConflict, "cannot delete yourself")
		return
	}

	var role string
	err := h.DB.QueryRowContext(r.Context(),
		`SELECT role FROM users WHERE id = ?`, id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		slog.Error("adminDeleteUser lookup", "err", err)
		writeError(w, http.StatusInternalServerError, "lookup failed")
		return
	}

	// Single-admin policy: no admin can be deleted, not just the last one.
	if role == "admin" {
		writeError(w, http.StatusConflict, "cannot delete the admin account")
		return
	}

	if _, err := h.DB.ExecContext(r.Context(),
		`DELETE FROM users WHERE id = ?`, id); err != nil {
		slog.Error("adminDeleteUser delete", "err", err)
		writeError(w, http.StatusInternalServerError, "delete failed")
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}
