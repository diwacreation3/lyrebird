// SPDX-License-Identifier: AGPL-3.0-or-later

// Package metadata extracts tags, embedded/sidecar lyrics, and cover art
// from audio files. It is a best-effort reader: files with no tags still
// produce a Metadata (title from filename).
package metadata

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"
)

// Metadata is the extracted, normalised representation of one audio file.
type Metadata struct {
	Path        string
	Size        int64
	Mtime       int64
	Format      string

	Title       string
	Artist      string
	Album       string
	AlbumArtist string
	TrackNo     int
	DiscNo      int
	Year        int
	Genre       string

	Lyrics       string
	LyricsSource string

	Cover       []byte
	CoverMime   string
	CoverSource string

	TagsRead bool
}

// Extract reads tags, lyrics, and cover art from a single audio file.
func Extract(path string) (*Metadata, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}

	format, ok := formatFromExt(path)
	if !ok {
		return nil, fmt.Errorf("unsupported audio format: %s", filepath.Ext(path))
	}

	m := &Metadata{
		Path:   path,
		Size:   fi.Size(),
		Mtime:  fi.ModTime().Unix(),
		Format: format,
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	t, tagErr := tag.ReadFrom(f)
	if tagErr != nil {
		m.Title = filenameTitle(path)
		if err := applyLyrics(m, path, ""); err != nil {
			return nil, err
		}
		if err := applyCover(m, path, nil); err != nil {
			return nil, err
		}
		return m, nil
	}
	m.TagsRead = true

	m.Title = strings.TrimSpace(t.Title())
	m.Artist = strings.TrimSpace(t.Artist())
	m.Album = strings.TrimSpace(t.Album())
	m.AlbumArtist = strings.TrimSpace(t.AlbumArtist())
	m.Genre = strings.TrimSpace(t.Genre())

	if n, _ := t.Track(); n > 0 {
		m.TrackNo = n
	}
	if n, _ := t.Disc(); n > 0 {
		m.DiscNo = n
	}
	if y := t.Year(); y > 0 {
		m.Year = y
	}

	if m.Title == "" {
		m.Title = filenameTitle(path)
	}

	// Lyrics: USLT via t.Lyrics(), then TXXX frames via Raw(), then sidecar.
	embeddedLyrics := strings.TrimSpace(t.Lyrics())
	if embeddedLyrics == "" {
		embeddedLyrics = lyricsFromRaw(t.Raw())
	}
	if err := applyLyrics(m, path, embeddedLyrics); err != nil {
		return nil, err
	}

	if err := applyCover(m, path, t.Picture()); err != nil {
		return nil, err
	}

	return m, nil
}

// lyricsFromRaw finds embedded lyrics in the raw tag map.
// Handles:
//   - simple string keys (Vorbis/FLAC style): LYRICS, UNSYNCEDLYRICS, etc.
//   - TXXX user-defined text frames (what ffmpeg writes): stored by
//     dhowden/tag under "TXXX", "TXXX_1", "TXXX_2", ... as *tag.Comm with
//     Description = "lyrics"/"LYRICS" and Text = the lyrics body.
func lyricsFromRaw(raw map[string]interface{}) string {
	if raw == nil {
		return ""
	}
	for _, key := range []string{"LYRICS", "lyrics", "UNSYNCEDLYRICS", "unsyncedlyrics", "UNSYNCED LYRICS"} {
		if v, ok := raw[key].(string); ok {
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		}
	}
	for key, val := range raw {
		if !strings.HasPrefix(key, "TXXX") {
			continue
		}
		comm, ok := val.(*tag.Comm)
		if !ok || comm == nil {
			continue
		}
		if (strings.EqualFold(strings.TrimSpace(comm.Description), "LYRICS") || strings.EqualFold(strings.TrimSpace(comm.Description), "USLT")) {
			if s := strings.TrimSpace(comm.Text); s != "" {
				return s
			}
		}
	}
	return ""
}

func formatFromExt(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		return "mp3", true
	case ".opus":
		return "opus", true
	case ".m4a":
		return "m4a", true
	case ".flac":
		return "flac", true
	}
	return "", false
}

func filenameTitle(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func applyLyrics(m *Metadata, path, embedded string) error {
	if embedded != "" {
		m.Lyrics = embedded
		m.LyricsSource = "embedded"
		return nil
	}
	sidecar := strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"
	data, err := os.ReadFile(sidecar)
	if err == nil {
		if s := strings.TrimSpace(string(data)); s != "" {
			m.Lyrics = s
			m.LyricsSource = "sidecar"
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("read sidecar %s: %w", sidecar, err)
	}
	return nil
}

func applyCover(m *Metadata, path string, embedded *tag.Picture) error {
	if embedded != nil && len(embedded.Data) > 0 {
		m.Cover = embedded.Data
		m.CoverMime = mimeFromExt(embedded.Ext)
		m.CoverSource = "embedded"
		return nil
	}
	dir := filepath.Dir(path)
	for _, name := range []string{"folder.jpg", "folder.jpeg", "folder.png", "cover.jpg", "cover.jpeg", "cover.png", "album.jpg", "album.jpeg", "album.png", "front.jpg", "front.jpeg", "front.png"} {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if err == nil {
			m.Cover = data
			m.CoverMime = mimeFromExt(filepath.Ext(name))
			m.CoverSource = "folder"
			return nil
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("read folder cover %s: %w", p, err)
		}
	}
	return nil
}

func mimeFromExt(ext string) string {
	ext = strings.ToLower(strings.TrimPrefix(ext, "."))
	switch ext {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	}
	return "application/octet-stream"
}

// FormatFromExt returns the normalised format name for a file extension
// ("mp3", "opus", "m4a", "flac") and whether it is supported.
func FormatFromExt(path string) (string, bool) {
	return formatFromExt(path)
}
