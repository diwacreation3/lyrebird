// SPDX-License-Identifier: AGPL-3.0-or-later

package metadata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixturePath(t *testing.T, rel string) string {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "fixtures", rel)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("fixture missing: %s (%v)", p, err)
	}
	return p
}

func TestExtractMP3WithUSLTLyrics(t *testing.T) {
	m, err := Extract(fixturePath(t, "01-mp3.mp3"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Format != "mp3" {
		t.Errorf("format = %q, want mp3", m.Format)
	}
	if !m.TagsRead {
		t.Error("TagsRead = false, want true")
	}
	if m.Title != "MP3 Fixture" {
		t.Errorf("title = %q", m.Title)
	}
	if m.Artist != "Fixture Artist" {
		t.Errorf("artist = %q", m.Artist)
	}
	if m.Album != "Fixture Album" {
		t.Errorf("album = %q", m.Album)
	}
	if m.AlbumArtist != "Fixture Album Artist" {
		t.Errorf("album_artist = %q", m.AlbumArtist)
	}
	if m.TrackNo != 1 {
		t.Errorf("track_no = %d", m.TrackNo)
	}
	if m.DiscNo != 1 {
		t.Errorf("disc_no = %d", m.DiscNo)
	}
	if m.Year != 2024 {
		t.Errorf("year = %d", m.Year)
	}
	if m.Genre != "Test" {
		t.Errorf("genre = %q", m.Genre)
	}
	if m.Size <= 0 {
		t.Errorf("size = %d", m.Size)
	}
	if m.Mtime <= 0 {
		t.Errorf("mtime = %d", m.Mtime)
	}
	if m.LyricsSource != "embedded" {
		t.Errorf("lyrics source = %q, want embedded", m.LyricsSource)
	}
	if !strings.Contains(m.Lyrics, "[00:00.00]MP3 line one") {
		t.Errorf("lyrics missing first line: %q", m.Lyrics)
	}
}

func TestExtractOpusWithSidecarLRC(t *testing.T) {
	m, err := Extract(fixturePath(t, "02-opus.opus"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Format != "opus" {
		t.Errorf("format = %q, want opus", m.Format)
	}
	if m.Title != "Opus Fixture" {
		t.Errorf("title = %q", m.Title)
	}
	if m.TrackNo != 2 {
		t.Errorf("track_no = %d", m.TrackNo)
	}
	if m.LyricsSource != "sidecar" {
		t.Errorf("lyrics source = %q, want sidecar", m.LyricsSource)
	}
	if !strings.Contains(m.Lyrics, "[00:00.00]Opus line one") {
		t.Errorf("lyrics missing first line: %q", m.Lyrics)
	}
}

func TestExtractM4AWithEmbeddedCover(t *testing.T) {
	m, err := Extract(fixturePath(t, "03-m4a.m4a"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Format != "m4a" {
		t.Errorf("format = %q, want m4a", m.Format)
	}
	if m.Title != "M4A Fixture" {
		t.Errorf("title = %q", m.Title)
	}
	if m.TrackNo != 3 {
		t.Errorf("track_no = %d", m.TrackNo)
	}
	if m.CoverSource != "embedded" {
		t.Errorf("cover source = %q, want embedded", m.CoverSource)
	}
	if len(m.Cover) == 0 {
		t.Error("cover bytes empty")
	}
	if m.CoverMime != "image/jpeg" {
		t.Errorf("cover mime = %q, want image/jpeg", m.CoverMime)
	}
}

func TestExtractFLAC(t *testing.T) {
	m, err := Extract(fixturePath(t, "04-flac.flac"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Format != "flac" {
		t.Errorf("format = %q, want flac", m.Format)
	}
	if m.Title != "FLAC Fixture" {
		t.Errorf("title = %q", m.Title)
	}
	if m.TrackNo != 4 {
		t.Errorf("track_no = %d", m.TrackNo)
	}
	if m.Artist != "Fixture Artist" {
		t.Errorf("artist = %q", m.Artist)
	}
}

func TestExtractMinimalTags(t *testing.T) {
	m, err := Extract(fixturePath(t, "05-minimal.mp3"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Title != "Minimal Track" {
		t.Errorf("title = %q", m.Title)
	}
	if m.Artist != "" {
		t.Errorf("artist = %q, want empty", m.Artist)
	}
	if m.Album != "" {
		t.Errorf("album = %q, want empty", m.Album)
	}
}

func TestExtractNoTagsFallsBackToFilename(t *testing.T) {
	m, err := Extract(fixturePath(t, "06-notags.mp3"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Title != "06-notags" {
		t.Errorf("title = %q, want 06-notags (filename fallback)", m.Title)
	}
}

func TestExtractFolderCover(t *testing.T) {
	m, err := Extract(fixturePath(t, "album_with_folder_cover/07-folder-cover.mp3"))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if m.Title != "Folder Cover Track" {
		t.Errorf("title = %q", m.Title)
	}
	if m.CoverSource != "folder" {
		t.Errorf("cover source = %q, want folder", m.CoverSource)
	}
	if m.CoverMime != "image/jpeg" {
		t.Errorf("cover mime = %q, want image/jpeg", m.CoverMime)
	}
	if len(m.Cover) == 0 {
		t.Error("cover bytes empty")
	}
}

func TestExtractUnsupportedFormat(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(tmp, []byte("not audio"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(tmp); err == nil {
		t.Fatal("expected error for unsupported format, got nil")
	}
}

func TestExtractMissingFile(t *testing.T) {
	if _, err := Extract(filepath.Join(t.TempDir(), "nope.mp3")); err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}
