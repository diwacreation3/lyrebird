// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminDuplicatesNone(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "GET", "/api/v1/admin/duplicates", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp duplicatesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Groups) != 0 {
		t.Errorf("groups = %d, want 0 (fixtures are all distinct)", len(resp.Groups))
	}
}

func TestAdminDuplicatesFound(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	var list listResponse
	getJSONAuth(t, mux, alice, "/api/v1/tracks?limit=100", &list)
	if len(list.Tracks) < 2 {
		t.Fatalf("need 2 tracks, have %d", len(list.Tracks))
	}
	tid1, tid2 := list.Tracks[0].ID, list.Tracks[1].ID

	// Force two tracks to share a content_hash (simulates duplicate files).
	const fakeHash = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"
	if _, err := h.DB.Exec(
		`UPDATE tracks SET content_hash = ? WHERE id IN (?, ?)`,
		fakeHash, tid1, tid2,
	); err != nil {
		t.Fatalf("seed duplicate hash: %v", err)
	}

	rec := doJSON(t, mux, alice, "GET", "/api/v1/admin/duplicates", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp duplicatesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(resp.Groups))
	}
	g := resp.Groups[0]
	if g.ContentHash != fakeHash {
		t.Errorf("hash = %q, want %q", g.ContentHash, fakeHash)
	}
	if len(g.Tracks) != 2 {
		t.Fatalf("tracks in group = %d, want 2", len(g.Tracks))
	}
}

func TestAdminDeleteDuplicate(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	// Create two real files in _uploads/ with identical content.
	src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "01-mp3.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	uploadsDir := filepath.Join("..", "..", "testdata", "fixtures", "_uploads")
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(uploadsDir)
	})
	if err := os.WriteFile(filepath.Join(uploadsDir, "deldup1.mp3"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadsDir, "deldup2.mp3"), src, 0o644); err != nil {
		t.Fatal(err)
	}

	// Run scanner so both files are indexed with hashes.
	if _, err := h.Scanner.Run(t.Context()); err != nil {
		t.Fatalf("scan: %v", err)
	}

	var id1, id2 string
	if err := h.DB.QueryRow(
		`SELECT id FROM tracks WHERE path = '_uploads/deldup1.mp3'`).Scan(&id1); err != nil {
		t.Fatalf("find deldup1: %v", err)
	}
	if err := h.DB.QueryRow(
		`SELECT id FROM tracks WHERE path = '_uploads/deldup2.mp3'`).Scan(&id2); err != nil {
		t.Fatalf("find deldup2: %v", err)
	}

	// Sanity: duplicates list shows them.
	rec := doJSON(t, mux, alice, "GET", "/api/v1/admin/duplicates", "")
	var resp duplicatesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Groups) < 1 {
		t.Fatalf("expected >= 1 duplicate group, got %d", len(resp.Groups))
	}

	// Delete id2.
	rec = doJSON(t, mux, alice, "DELETE", "/api/v1/admin/duplicates/"+id2, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var dr deleteDuplicateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &dr); err != nil {
		t.Fatal(err)
	}
	if !dr.OK {
		t.Error("ok = false")
	}
	if dr.TrashedPath == "" {
		t.Error("trashed_path empty")
	}
	if _, err := os.Stat(dr.TrashedPath); err != nil {
		t.Errorf("trashed file not on disk at %s: %v", dr.TrashedPath, err)
	}

	// Original file is gone from music_root.
	if _, err := os.Stat(filepath.Join(uploadsDir, "deldup2.mp3")); !os.IsNotExist(err) {
		t.Errorf("file still on disk after trash: %v", err)
	}

	// Track is soft-deleted in DB.
	var deletedAt *int64
	if err := h.DB.QueryRow(
		`SELECT deleted_at FROM tracks WHERE id = ?`, id2).Scan(&deletedAt); err != nil {
		t.Fatal(err)
	}
	if deletedAt == nil {
		t.Error("track not soft-deleted")
	}

	// Duplicates list no longer includes id2 (and id1 no longer has a partner).
	rec = doJSON(t, mux, alice, "GET", "/api/v1/admin/duplicates", "")
	json.Unmarshal(rec.Body.Bytes(), &resp)
	for _, g := range resp.Groups {
		for _, tr := range g.Tracks {
			if tr.ID == id2 {
				t.Errorf("deleted track still in duplicates list")
			}
		}
	}
}

func TestAdminDeleteDuplicateUnknown(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()
	alice := loginAsAlice(t, mux)

	rec := doJSON(t, mux, alice, "DELETE", "/api/v1/admin/duplicates/nonexistent", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestAdminDuplicatesRequiresAdmin(t *testing.T) {
	h, mux, cleanup := setupAPI(t)
	defer cleanup()
	seedBob(t, h)
	bob := loginAsBob(t, mux)

	rec := doJSON(t, mux, bob, "GET", "/api/v1/admin/duplicates", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("GET status = %d, want 403", rec.Code)
	}
	rec = doJSON(t, mux, bob, "DELETE", "/api/v1/admin/duplicates/x", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("DELETE status = %d, want 403", rec.Code)
	}
}

func TestAdminDuplicatesUnauthenticated(t *testing.T) {
	_, mux, cleanup := setupAPI(t)
	defer cleanup()

	rec := doJSON(t, mux, nil, "GET", "/api/v1/admin/duplicates", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET status = %d, want 401", rec.Code)
	}
	rec = doJSON(t, mux, nil, "DELETE", "/api/v1/admin/duplicates/x", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("DELETE status = %d, want 401", rec.Code)
	}
}
