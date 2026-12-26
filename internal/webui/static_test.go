// SPDX-License-Identifier: AGPL-3.0-or-later

package webui

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func fakeBuild() fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!DOCTYPE html><html><body>SPA SHELL</body></html>"),
		},
		"favicon.svg": &fstest.MapFile{Data: []byte("<svg>icon</svg>")},
		"robots.txt":  &fstest.MapFile{Data: []byte("User-agent: *\n")},
		"_app/version.json": &fstest.MapFile{Data: []byte(`{"version":"1"}`)},
		"_app/immutable/entry/start.abc123.js": &fstest.MapFile{Data: []byte("console.log('start')")},
		"_app/immutable/chunks/main.def456.js": &fstest.MapFile{Data: []byte("console.log('main')")},
		"_app/immutable/assets/app.ghi789.css": &fstest.MapFile{Data: []byte("body{}")},
	}
}

func hit(h *StaticHandler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	h.ServeHTTP(rec, req)
	return rec
}

func TestRootServesIndex(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "SPA SHELL") {
		t.Errorf("body = %q", rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("index Cache-Control = %q, want no-cache", cc)
	}
}

func TestImmutableAssetCacheHeader(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/_app/immutable/entry/start.abc123.js")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("immutable Cache-Control = %q", cc)
	}
	if !strings.Contains(rec.Body.String(), "console.log('start')") {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestImmutableCSSCacheHeader(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/_app/immutable/assets/app.ghi789.css")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("CSS Cache-Control = %q", cc)
	}
}

func TestVersionJSONGetsShortCache(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/_app/version.json")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Errorf("version.json Cache-Control = %q", cc)
	}
}

func TestFaviconServed(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/favicon.svg")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<svg>icon</svg>") {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestSPAFallback(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	cases := []string{"/login", "/artists", "/artists/foo/albums/bar", "/search"}
	for _, path := range cases {
		rec := hit(h, "GET", path)
		if rec.Code != 200 {
			t.Errorf("%s: status = %d", path, rec.Code)
			continue
		}
		if !strings.Contains(rec.Body.String(), "SPA SHELL") {
			t.Errorf("%s: body = %q", path, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control = %q", path, cc)
		}
	}
}

func TestMissingImmutableAsset404(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "GET", "/_app/immutable/entry/doesnotexist.js")
	if rec.Code != 404 {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestMissingAssetExtension404(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	for _, path := range []string{"/missing.png", "/nope.svg", "/foo.js", "/bar.css"} {
		rec := hit(h, "GET", path)
		if rec.Code != 404 {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}

func TestBackendNamespace404(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	// These should never fall through to SPA HTML
	for _, path := range []string{"/api/v1/tracks", "/api/v1/typo", "/api/anything", "/stream/xyz", "/healthz/extra"} {
		rec := hit(h, "GET", path)
		if rec.Code != 404 {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "SPA SHELL") {
			t.Errorf("%s: SPA shell leaked into backend namespace", path)
		}
	}
}

func TestPostNotAllowed(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "POST", "/")
	if rec.Code != 405 {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

func TestHeadIndex(t *testing.T) {
	h := &StaticHandler{FS: fakeBuild()}
	rec := hit(h, "HEAD", "/")
	if rec.Code != 200 {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD body should be empty, got %d bytes", rec.Body.Len())
	}
	if rec.Header().Get("Content-Length") == "" {
		t.Error("Content-Length missing on HEAD")
	}
}
