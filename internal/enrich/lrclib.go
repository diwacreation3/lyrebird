// SPDX-License-Identifier: AGPL-3.0-or-later

// Package enrich provides opt-in metadata enrichment from external services.
package enrich

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrDisabled = errors.New("enrichment disabled")
	ErrNotFound = errors.New("no synced lyrics found")
)

const (
	defaultBaseURL   = "https://lrclib.net"
	defaultUserAgent = "Lyrebird/0.1.0-dev (https://github.com/diwacreation3/lyrebird)"
)

// Client calls LRCLIB for synced lyrics.
type Client struct {
	Provider  string // "lrclib" | "none"
	HTTP      *http.Client
	BaseURL   string
	UserAgent string
}

func New(provider string, timeout time.Duration) *Client {
	if provider == "" {
		provider = "none"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{
		Provider:  provider,
		HTTP:      &http.Client{Timeout: timeout},
		BaseURL:   defaultBaseURL,
		UserAgent: defaultUserAgent,
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.Provider == "lrclib"
}

type lrclibResult struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// FetchLyrics queries LRCLIB for synced lyrics. Returns ErrNotFound when no
// result with syncedLyrics exists.
func (c *Client) FetchLyrics(ctx context.Context, title, artist, album string) (string, error) {
	if !c.Enabled() {
		return "", ErrDisabled
	}
	title = strings.TrimSpace(title)
	artist = strings.TrimSpace(artist)
	if title == "" {
		return "", ErrNotFound
	}

	for _, q := range buildAttempts(title, artist) {
		lrc, err := c.search(ctx, q.title, q.artist)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return "", err
		}
		if lrc != "" {
			return lrc, nil
		}
	}
	return "", ErrNotFound
}

type query struct{ title, artist string }

func buildAttempts(title, artist string) []query {
	clean := cleanTitle(title, artist)
	var out []query
	if artist != "" {
		out = append(out, query{clean, artist})
		if a2 := cleanArtist(artist); a2 != "" && a2 != artist {
			out = append(out, query{clean, a2})
		}
	}
	out = append(out, query{clean, ""})

	seen := map[query]bool{}
	var uniq []query
	for _, q := range out {
		if q.title == "" || seen[q] {
			continue
		}
		seen[q] = true
		uniq = append(uniq, q)
	}
	return uniq
}

var bracketRE = regexp.MustCompile(`(?i)\s*[\(\[][^)\]]*(official|lyric|video|audio|visualizer|hd|4k|remaster)[^)\]]*[\)\]]`)
var descRE = regexp.MustCompile(`(?i)^(official\s+)?((lyric(al)?s?\s+)?(music\s+)?(video|audio|visuali[sz]er)|lyrics?)$`)

func normalizeForMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func cleanTitle(title, artist string) string {
	t := bracketRE.ReplaceAllString(title, "")

	// Strip artist and description segments from "A - B - C" YouTube titles.
	aNorm := normalizeForMatch(cleanArtist(artist))
	if strings.Contains(t, " - ") {
		parts := strings.Split(t, " - ")
		kept := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if aNorm != "" && normalizeForMatch(p) == aNorm {
				continue
			}
			if descRE.MatchString(p) {
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) > 0 {
			t = strings.Join(kept, " - ")
		}
	}

	t = strings.TrimSpace(t)
	lower := strings.ToLower(t)
	for _, suf := range []string{
		" official video", " official music video", " lyric video", " lyrics video",
		" official audio", " audio", " visualizer",
	} {
		if strings.HasSuffix(lower, suf) {
			t = strings.TrimSpace(t[:len(t)-len(suf)])
			break
		}
	}
	return t
}

var (
	vevoRE  = regexp.MustCompile(`(?i)vevo$`)
	camelRE = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

func cleanArtist(artist string) string {
	a := strings.TrimSpace(artist)
	a = vevoRE.ReplaceAllString(a, "")
	a = camelRE.ReplaceAllString(a, "$1 $2")
	return strings.TrimSpace(a)
}

func (c *Client) search(ctx context.Context, title, artist string) (string, error) {
	q := url.Values{}
	q.Set("track_name", title)
	if artist != "" {
		q.Set("artist_name", artist)
	}
	u := strings.TrimRight(c.BaseURL, "/") + "/api/search?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("lrclib request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("lrclib status %d", resp.StatusCode)
	}

	var results []lrclibResult
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return "", fmt.Errorf("lrclib decode: %w", err)
	}
	for _, r := range results {
		if r.Instrumental {
			continue
		}
		if strings.TrimSpace(r.SyncedLyrics) != "" {
			return r.SyncedLyrics, nil
		}
	}
	return "", ErrNotFound
}
