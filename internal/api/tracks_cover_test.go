// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 200, G: 50, B: 50, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func uploadCover(t *testing.T, mux *http.ServeMux, cookie *http.Cookie, trackID string, body []byte, filename string) *httptest.ResponseRecorder {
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
	req := httptest.NewRequest("POST", "/api/v1/tracks/"+trackID+"/cover", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cookie != nil {
		req.AddCookie(cookie)
	}
	mux.ServeHTTP(rec, req)
	return rec
}

func TestUploadCover(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	pngBytes := makeTestPNG(t)
	rec := uploadCover(t, mux, alice, tid, pngBytes, "cover.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tr apiTrack
	if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.CoverHash == "" {
		t.Error("cover_hash empty after upload")
	}
	if tr.CoverSource != "manual" {
		t.Errorf("cover_source = %q, want manual", tr.CoverSource)
	}

	// covers row exists with image/png
	var mime string
	if err := h.DB.QueryRow(`SELECT mime FROM covers WHERE hash = ?`, tr.CoverHash).Scan(&mime); err != nil {
		t.Fatalf("covers row: %v", err)
	}
	if mime != "image/png" {
		t.Errorf("mime = %q, want image/png", mime)
	}

	// getCover serves the new bytes
	rec = doJSON(t, mux, alice, "GET", "/api/v1/covers/"+tr.CoverHash, "")
	if rec.Code != http.StatusOK {
		t.Errorf("getCover status = %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Error("getCover body empty")
	}
}

func TestUploadCoverNotImage(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := uploadCover(t, mux, alice, tid, []byte("this is definitely not an image"), "fake.png")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "not an image") {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestUploadCoverEmptyFile(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := uploadCover(t, mux, alice, tid, []byte{}, "empty.png")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestUploadCoverMissingFile(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.Close() // no file part

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/tracks/"+tid+"/cover", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(alice)
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestUploadCoverUnknownTrack(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := uploadCover(t, mux, alice, "nonexistent", makeTestPNG(t), "cover.png")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestUploadCoverRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	var list listResponse
	getJSONAuth(t, mux, bob, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := uploadCover(t, mux, bob, tid, makeTestPNG(t), "cover.png")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestUploadCoverUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := uploadCover(t, mux, nil, "x", makeTestPNG(t), "cover.png")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestRevertCoverReturnsDiskCover(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)

	var tid string
	for _, x := range list.Tracks {
		if x.Title == "M4A Fixture" {
			tid = x.ID
			break
		}
	}
	if tid == "" {
		t.Fatal("M4A Fixture not found")
	}

	// Upload a manual cover (different bytes than the embedded one)
	rec := uploadCover(t, mux, alice, tid, makeTestPNG(t), "cover.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d", rec.Code)
	}
	var tr apiTrack
	json.Unmarshal(rec.Body.Bytes(), &tr)
	manualHash := tr.CoverHash
	if tr.CoverSource != "manual" {
		t.Fatalf("source = %q, want manual", tr.CoverSource)
	}

	// Revert → back to disk (embedded JPEG)
	rec = doJSON(t, mux, alice, "DELETE", "/api/v1/tracks/"+tid+"/cover", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("revert status = %d, body = %s", rec.Code, rec.Body.String())
	}
	json.Unmarshal(rec.Body.Bytes(), &tr)
	if tr.CoverHash == manualHash {
		t.Error("cover_hash unchanged after revert (still manual)")
	}
	if tr.CoverSource != "embedded" {
		t.Errorf("cover_source = %q, want embedded", tr.CoverSource)
	}
}

func TestRevertCoverNoDiskCover(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)

	var tid string
	for _, x := range list.Tracks {
		if x.Title == "Minimal Track" {
			tid = x.ID
			break
		}
	}
	if tid == "" {
		t.Fatal("Minimal Track not found (need a track with no disk cover)")
	}

	// Upload a manual cover
	rec := uploadCover(t, mux, alice, tid, makeTestPNG(t), "cover.png")
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d", rec.Code)
	}

	// Revert — file has no cover → track_cover row removed
	rec = doJSON(t, mux, alice, "DELETE", "/api/v1/tracks/"+tid+"/cover", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("revert status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var tr apiTrack
	json.Unmarshal(rec.Body.Bytes(), &tr)
	if tr.CoverHash != "" {
		t.Errorf("cover_hash = %q, want empty (no cover)", tr.CoverHash)
	}
}

func TestRevertCoverRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	var list listResponse
	getJSONAuth(t, mux, bob, "/api/v1/tracks?limit=100", &list)
	tid := list.Tracks[0].ID

	rec := doJSON(t, mux, bob, "DELETE", "/api/v1/tracks/"+tid+"/cover", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}
