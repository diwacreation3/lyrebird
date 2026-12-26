// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"log/slog"
	"net/http"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// publicBaseURL returns the base URL to advertise to clients (QR codes,
// login-page display, /api/v1/info base_url). Priority:
//   1. Handler.PublicURL (config server.public_url)
//   2. X-Forwarded-Proto / X-Forwarded-Host (behind reverse proxy)
//   3. request scheme (TLS or not) + r.Host
func (h *Handler) publicBaseURL(r *http.Request) string {
	if h.PublicURL != "" {
		return strings.TrimRight(h.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	}
	host := r.Host
	if hh := r.Header.Get("X-Forwarded-Host"); hh != "" {
		host = hh
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

// connectQR — GET /api/v1/connect/qr.png (public, no auth)
//
// Returns a 512x512 PNG QR code encoding the server's base URL as plain
// text. The login page's "Connect mobile app" card displays this image next
// to the URL. The Kotlin app scans the QR, extracts the URL, and treats it
// as the base for /api/v1/info + login.
func (h *Handler) connectQR(w http.ResponseWriter, r *http.Request) {
	baseURL := h.publicBaseURL(r)
	if baseURL == "" {
		writeError(w, http.StatusInternalServerError, "cannot determine server url")
		return
	}

	png, err := qrcode.Encode(baseURL, qrcode.Medium, 512)
	if err != nil {
		slog.Error("connectQR encode", "err", err, "url", baseURL)
		writeError(w, http.StatusInternalServerError, "qr encoding failed")
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if _, err := w.Write(png); err != nil {
		slog.Error("connectQR write", "err", err)
	}
}
