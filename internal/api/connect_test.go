// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInfoIncludesBaseURL(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	h.PublicURL = ""

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/info", nil)
	req.Host = "192.168.1.50:3699"
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var info serverInfo
	json.Unmarshal(rec.Body.Bytes(), &info)
	if info.BaseURL != "http://192.168.1.50:3699" {
		t.Errorf("base_url = %q, want http://192.168.1.50:3699", info.BaseURL)
	}
}

func TestInfoBaseURLUsesPublicURL(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	h.PublicURL = "https://music.example.com/"

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/info", nil)
	req.Host = "internal-host:3699"
	mux.ServeHTTP(rec, req)

	var info serverInfo
	json.Unmarshal(rec.Body.Bytes(), &info)
	if info.BaseURL != "https://music.example.com" {
		t.Errorf("base_url = %q, want https://music.example.com (trailing slash stripped)", info.BaseURL)
	}
}

func TestInfoBaseURLUsesForwardedHeaders(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	h.PublicURL = ""

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/info", nil)
	req.Host = "internal-host:3699"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "music.example.com")
	mux.ServeHTTP(rec, req)

	var info serverInfo
	json.Unmarshal(rec.Body.Bytes(), &info)
	if info.BaseURL != "https://music.example.com" {
		t.Errorf("base_url = %q, want https://music.example.com", info.BaseURL)
	}
}

func TestConnectQR(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/connect/qr.png", nil)
	req.Host = "192.168.1.50:3699"
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	body := rec.Body.Bytes()
	if len(body) < 100 {
		t.Errorf("body too small (%d bytes)", len(body))
	}
	want := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	for i := 0; i < len(want); i++ {
		if body[i] != want[i] {
			t.Errorf("not a PNG at byte %d: got %02x, want %02x", i, body[i], want[i])
			break
		}
	}
}

func TestConnectQRPublicNoAuth(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/connect/qr.png", nil)
	req.Host = "192.168.1.50:3699"
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 (public)", rec.Code)
	}
}
