// SPDX-License-Identifier: AGPL-3.0-or-later

package enrich

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCleanTitle(t *testing.T) {
	cases := []struct{ title, artist, want string }{
		{"Sia - Snowman Official Video", "Sia", "Snowman"},
		{"Lana Del Rey - Doin' Time", "LanaDelReyVEVO", "Doin' Time"},
		{"Bipul Chettri - Asaar", "Bipul Chettri", "Asaar"},
		{"Kasari Bhanu - Official Lyrical Video - Swoopna Suman", "Swoopna Suman", "Kasari Bhanu"},
		{"Cinnamon Girl", "Lana Del Rey", "Cinnamon Girl"},
	}
	for _, tc := range cases {
		if got := cleanTitle(tc.title, tc.artist); got != tc.want {
			t.Errorf("cleanTitle(%q,%q) = %q, want %q", tc.title, tc.artist, got, tc.want)
		}
	}
}

func TestFetchLyrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"trackName":"Song","artistName":"Artist","instrumental":false,"syncedLyrics":"[00:01.00]Hello"}]`))
	}))
	defer srv.Close()

	c := New("lrclib", 2*time.Second)
	c.BaseURL = srv.URL
	lrc, err := c.FetchLyrics(context.Background(), "Song", "Artist", "")
	if err != nil {
		t.Fatalf("FetchLyrics: %v", err)
	}
	if lrc != "[00:01.00]Hello" {
		t.Errorf("lrc = %q", lrc)
	}
}

func TestFetchLyricsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := New("lrclib", 2*time.Second)
	c.BaseURL = srv.URL
	if _, err := c.FetchLyrics(context.Background(), "Nope", "Nobody", ""); err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestFetchLyricsInstrumentalSkipped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"instrumental":true,"syncedLyrics":"[00:01.00]ignored"}]`))
	}))
	defer srv.Close()

	c := New("lrclib", 2*time.Second)
	c.BaseURL = srv.URL
	if _, err := c.FetchLyrics(context.Background(), "X", "Y", ""); err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestFetchLyricsDisabled(t *testing.T) {
	c := New("none", time.Second)
	if _, err := c.FetchLyrics(context.Background(), "X", "Y", ""); err != ErrDisabled {
		t.Errorf("err = %v, want ErrDisabled", err)
	}
}
