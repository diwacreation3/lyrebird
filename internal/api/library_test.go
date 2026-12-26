// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// uploadAudio posts an audio file to /api/v1/library/upload via multipart.
// Pass cookie=nil to test unauthenticated access.
func uploadAudio(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, body []byte, filename string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("multipart: %v", err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatalf("write part: %v", err)
	}
	mw.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/library/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	mux.ServeHTTP(rec, req)
	return rec
}

func TestUploadLibraryTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Use the mp3 fixture as upload payload.
	mp3, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	rec := uploadAudio(t, mux, alice, mp3, "My Song.mp3")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp uploadTrackResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Filename != "My Song.mp3" {
		t.Errorf("filename = %q, want 'My Song.mp3'", resp.Filename)
	}
	if resp.Path != "_uploads/My Song.mp3" {
		t.Errorf("path = %q, want '_uploads/My Song.mp3'", resp.Path)
	}
	if resp.Size != int64(len(mp3)) {
		t.Errorf("size = %d, want %d", resp.Size, len(mp3))
	}

	// File landed on disk.
	onDisk := filepath.Join("..", "..", "testdata", "fixtures", "_uploads", "My Song.mp3")
	st, err := os.Stat(onDisk)
	if err != nil {
		t.Fatalf("uploaded file missing on disk at %s: %v", onDisk, err)
	}
	if st.Size() != int64(len(mp3)) {
		t.Errorf("disk size = %d, want %d", st.Size(), len(mp3))
	}

	// Cleanup: remove the _uploads folder so subsequent tests see a clean state.
	t.Cleanup(func() {
		os.RemoveAll(filepath.Join("..", "..", "testdata", "fixtures", "_uploads"))
	})
}

func TestUploadLibraryTrackCollision(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	mp3, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	t.Cleanup(func() {
		os.RemoveAll(filepath.Join("..", "..", "testdata", "fixtures", "_uploads"))
	})

	// First upload.
	rec := uploadAudio(t, mux, alice, mp3, "same.mp3")
	if rec.Code != http.StatusCreated {
		t.Fatalf("first status = %d", rec.Code)
	}
	var r1 uploadTrackResponse
	json.Unmarshal(rec.Body.Bytes(), &r1)

	// Second upload with same name — should get -1 suffix.
	rec = uploadAudio(t, mux, alice, mp3, "same.mp3")
	if rec.Code != http.StatusCreated {
		t.Fatalf("second status = %d", rec.Code)
	}
	var r2 uploadTrackResponse
	json.Unmarshal(rec.Body.Bytes(), &r2)

	if r2.Filename == r1.Filename {
		t.Errorf("collision not resolved: both got %q", r1.Filename)
	}
	if r2.Filename != "same-1.mp3" {
		t.Errorf("second filename = %q, want 'same-1.mp3'", r2.Filename)
	}
}

func TestUploadLibraryTrackInvalidExtension(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := uploadAudio(t, mux, alice, []byte("this is not music"), "notes.txt")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestUploadLibraryTrackNotAudio(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := uploadAudio(t, mux, alice, []byte("plain text pretending to be audio"), "fake.mp3")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestUploadLibraryTrackMissingFile(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/library/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(alice)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestUploadLibraryTrackRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	mp3, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	rec := uploadAudio(t, mux, bob, mp3, "x.mp3")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestUploadLibraryTrackUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := uploadAudio(t, mux, nil, []byte("x"), "x.mp3")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestTriggerScan(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "POST", "/api/v1/library/scan", "")
	// Either 202 (started) or 409 (in-flight). Both valid; we assert response shape.
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 202 or 409 (body = %s)", rec.Code, rec.Body.String())
	}
	if rec.Code == http.StatusAccepted {
		var resp scanTriggerResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if !resp.Triggered {
			t.Error("202 response has triggered=false")
		}
	}
}

func TestTriggerScanRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	rec := doJSON(t, mux, bob, "POST", "/api/v1/library/scan", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestTriggerScanUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "POST", "/api/v1/library/scan", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
