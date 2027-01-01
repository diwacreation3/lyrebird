// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diwacreation3/lyrebird/internal/metadata"
	"github.com/diwacreation3/lyrebird/internal/enrich"
)

const (
	maxUploadBytes  = 300 << 20 // 300 MB per file
	uploadBodyLimit = maxUploadBytes + (64 << 10)
	uploadSubdir    = "_uploads"
)

type scanTriggerResponse struct {
	Triggered bool `json:"triggered"`
}

type uploadTrackResponse struct {
	Path          string `json:"path"`
	Filename      string `json:"filename"`
	Size          int64  `json:"size"`
	ScanTriggered bool   `json:"scan_triggered"`
}

// triggerScan — admin. Starts a background scan if none is running.
// 202 when a scan starts, 409 when one is already in flight.
func (h *Handler) triggerScan(w http.ResponseWriter, r *http.Request) {
	if h.Scanner == nil {
		writeError(w, http.StatusServiceUnavailable, "scanner not configured")
		return
	}
	triggered := h.runScanInBackground()
	if !triggered {
		writeError(w, http.StatusConflict, "scan already in progress")
		return
	}
	writeJSON(w, http.StatusAccepted, scanTriggerResponse{Triggered: true})
}

// runScanInBackground starts a scan goroutine if no scan is currently running.
// Returns true when a new scan was scheduled, false when one is already in flight.
func (h *Handler) runScanInBackground() bool {
	if h.Scanner == nil {
		return false
	}
	if !h.scanMu.TryLock() {
		return false
	}
	go func() {
		defer h.scanMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		stats, err := h.Scanner.Run(ctx)
		if err != nil {
			slog.Error("background scan", "err", err)
			return
		}
		slog.Info("background scan done",
			"seen", stats.FilesSeen,
			"indexed", stats.FilesIndexed,
			"skipped", stats.FilesSkipped,
			"deleted", stats.FilesDeleted,
			"errors", len(stats.Errors),
			"duration_ms", stats.DurationMs,
		)

		// Auto-fetch missing lyrics if provider enabled.
		if h.Enrich != nil && h.Enrich.Enabled() {
			slog.Info("auto lyrics fetch: starting")
			go func() {
				fetchStats, err := enrich.FetchMissing(context.Background(), h.DB, h.Enrich)
				if err != nil {
					slog.Error("auto lyrics fetch", "err", err)
					return
				}
				slog.Info("auto lyrics fetch: done",
					"total", fetchStats.Total,
					"fetched", fetchStats.Fetched,
					"not_found", fetchStats.NotFound,
					"errors", fetchStats.Errors,
				)
			}()
		}
	}()
	return true
}

// uploadLibraryTrack — admin. Uploads an audio file into <music_root>/_uploads
// and kicks off a scan. Rejects invalid extensions and non-audio content
// (magic-byte sniff). Filename is sanitized; collisions get -1, -2 suffixes.
func (h *Handler) uploadLibraryTrack(w http.ResponseWriter, r *http.Request) {
	if h.MusicRoot == "" {
		writeError(w, http.StatusServiceUnavailable, "library root not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, uploadBodyLimit)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "file too large (max 300 MB)")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid multipart: "+err.Error())
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()

	origName := header.Filename
	if origName == "" {
		writeError(w, http.StatusBadRequest, "empty filename")
		return
	}
	if header.Size > maxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "file too large (max 300 MB)")
		return
	}
	if _, ok := metadata.FormatFromExt(origName); !ok {
		writeError(w, http.StatusBadRequest, "unsupported audio format (allowed: mp3, opus, m4a, flac)")
		return
	}

	safeName := sanitizeUploadName(origName)
	if safeName == "" {
		writeError(w, http.StatusBadRequest, "filename has no usable characters")
		return
	}

	uploadsDir := filepath.Join(h.MusicRoot, uploadSubdir)
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		slog.Error("uploadLibraryTrack mkdir", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}

	finalName, err := pickUniqueName(uploadsDir, safeName)
	if err != nil {
		slog.Error("uploadLibraryTrack pick name", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}
	fullPath := filepath.Join(uploadsDir, finalName)
	tmpPath := fullPath + ".uploading"

	out, err := os.Create(tmpPath)
	if err != nil {
		slog.Error("uploadLibraryTrack create", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}
	written, copyErr := io.Copy(out, io.LimitReader(file, maxUploadBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(tmpPath)
		slog.Error("uploadLibraryTrack copy", "err", copyErr)
		writeError(w, http.StatusInternalServerError, "write failed")
		return
	}
	if closeErr != nil {
		os.Remove(tmpPath)
		slog.Error("uploadLibraryTrack close", "err", closeErr)
		writeError(w, http.StatusInternalServerError, "write failed")
		return
	}
	if written > maxUploadBytes {
		os.Remove(tmpPath)
		writeError(w, http.StatusRequestEntityTooLarge, "file too large (max 300 MB)")
		return
	}
	if written == 0 {
		os.Remove(tmpPath)
		writeError(w, http.StatusBadRequest, "empty file")
		return
	}

	// Sniff magic bytes to make sure it's actually audio.
	head := make([]byte, 32)
	f, err := os.Open(tmpPath)
	if err != nil {
		os.Remove(tmpPath)
		slog.Error("uploadLibraryTrack sniff open", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}
	n, _ := f.Read(head)
	f.Close()
	if !looksLikeAudio(head[:n]) {
		os.Remove(tmpPath)
		writeError(w, http.StatusBadRequest, "file does not look like supported audio")
		return
	}

	if err := os.Rename(tmpPath, fullPath); err != nil {
		os.Remove(tmpPath)
		slog.Error("uploadLibraryTrack rename", "err", err)
		writeError(w, http.StatusInternalServerError, "storage failed")
		return
	}

	scanTriggered := h.runScanInBackground()

	relPath := uploadSubdir + "/" + finalName
	slog.Info("library upload stored",
		"path", relPath,
		"size", written,
		"scan_triggered", scanTriggered,
	)

	writeJSON(w, http.StatusCreated, uploadTrackResponse{
		Path:          relPath,
		Filename:      finalName,
		Size:          written,
		ScanTriggered: scanTriggered,
	})
}

func sanitizeUploadName(name string) string {
	name = filepath.Base(filepath.ToSlash(name))
	if name == "" || name == "." || name == ".." {
		return ""
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)

	var b strings.Builder
	for _, r := range base {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '.' ||
			r == '(' || r == ')' || r == '[' || r == ']':
			b.WriteRune(r)
		case r > 127:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return ""
	}
	if len(cleaned) > 120 {
		cleaned = cleaned[:120]
	}
	return cleaned + strings.ToLower(ext)
}

func pickUniqueName(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 1; i < 1000; i++ {
		full := filepath.Join(dir, candidate)
		if _, err := os.Stat(full); os.IsNotExist(err) {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	return "", fmt.Errorf("too many filename collisions for %q", name)
}

func looksLikeAudio(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	// FLAC
	if head[0] == 'f' && head[1] == 'L' && head[2] == 'a' && head[3] == 'C' {
		return true
	}
	// Ogg (Opus container)
	if head[0] == 'O' && head[1] == 'g' && head[2] == 'g' && head[3] == 'S' {
		return true
	}
	// MP3 with ID3v2 tag
	if head[0] == 'I' && head[1] == 'D' && head[2] == '3' {
		return true
	}
	// MP3 / AAC ADTS frame sync
	if head[0] == 0xFF && (head[1]&0xE0) == 0xE0 {
		return true
	}
	// MP4 / M4A: "ftyp" at offset 4
	if len(head) >= 8 && string(head[4:8]) == "ftyp" {
		return true
	}
	return false
}
