// SPDX-License-Identifier: AGPL-3.0-or-later

// Package webui serves the SvelteKit SPA from an embedded filesystem.
package webui

import (
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
)

// StaticHandler serves the SvelteKit SPA from an fs.FS whose root contains
// index.html and _app/ (i.e. the output of `npm run build` in web/).
//
// Routing rules, in order:
//
//  1. "/" or "/index.html"       -> index.html
//  2. existing file              -> serve with cache headers by path
//  3. missing file under _app/   -> 404 (assets are content-hashed)
//  4. missing file with a known
//     asset extension            -> 404 (favicon, robots, etc.)
//  5. path under backend namespaces
//     (api/, stream/, healthz)  -> 404 (never fall through to SPA)
//  6. everything else            -> index.html (client-side routing)
//
// Cache-Control: `_app/immutable/*` get one-year immutable caching (safe
// because Vite content-hashes filenames); index.html is no-cache; other
// files get one hour.
type StaticHandler struct {
	FS fs.FS
}

func (s *StaticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/")

	// 1. root and explicit index
	if path == "" || path == "index.html" {
		s.serveFile(w, r, "index.html")
		return
	}

	// 2. existing file
	if _, err := fs.Stat(s.FS, path); err == nil {
		s.serveFile(w, r, path)
		return
	}

	// 3. missing asset under _app/ -> hard 404 (content-hashed; no fallthrough)
	if strings.HasPrefix(path, "_app/") {
		http.NotFound(w, r)
		return
	}

	// 5. backend namespaces are never SPA routes (checked before extension rule
	// because /api/v1/foo.bar is still an API path, not an asset)
	if isBackendNamespace(path) {
		http.NotFound(w, r)
		return
	}

	// 4. missing file with a known asset extension -> hard 404
	if isAssetExtension(filepath.Ext(path)) {
		http.NotFound(w, r)
		return
	}

	// 6. SPA fallback for client-side routes
	s.serveFile(w, r, "index.html")
}

func (s *StaticHandler) serveFile(w http.ResponseWriter, r *http.Request, path string) {
	f, err := s.FS.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}

	switch {
	case strings.HasPrefix(path, "_app/immutable/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case path == "index.html":
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}

	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "not seekable", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, stat.Name(), stat.ModTime(), rs)
}

func isBackendNamespace(path string) bool {
	return strings.HasPrefix(path, "api/") ||
		strings.HasPrefix(path, "stream/") ||
		path == "healthz" ||
		strings.HasPrefix(path, "healthz/")
}

func isAssetExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".js", ".css", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg",
		".ico", ".webp", ".woff", ".woff2", ".ttf", ".eot",
		".txt", ".xml", ".json", ".wasm":
		return true
	}
	return false
}
