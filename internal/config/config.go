// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration wraps time.Duration so YAML can use "6h" / "30s" strings.
type Duration time.Duration

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return fmt.Errorf("duration must be a string like \"6h\" or \"30s\"")
	}
	parsed, err := parseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(parsed)
	return nil
}

// parseDuration parses Go duration strings ("6h", "30s", "1h30m") plus
// day ("30d") and week ("2w") suffixes that time.ParseDuration doesn't
// support. Days and weeks are integer-only ("30d", not "30.5d").
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil {
			return 0, fmt.Errorf("invalid day count %q: %w", s, err)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "w") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "w"))
		if err != nil {
			return 0, fmt.Errorf("invalid week count %q: %w", s, err)
		}
		return time.Duration(n) * 7 * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

func (d Duration) MarshalYAML() (interface{}, error) {
	return time.Duration(d).String(), nil
}

// Std returns the underlying time.Duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

type Config struct {
	Server     Server     `yaml:"server"`
	DataDir    string     `yaml:"data_dir"`
	Library    Library    `yaml:"library"`
	Admin      Admin      `yaml:"admin"`
	Enrichment Enrichment `yaml:"enrichment"`
	Transcode  Transcode  `yaml:"transcode"`
	Auth       Auth       `yaml:"auth"`
	Logging    Logging    `yaml:"logging"`
}

type Server struct {
	Listen    string `yaml:"listen"`
	PublicURL string `yaml:"public_url"`
}

type Library struct {
	MusicRoot    string   `yaml:"music_root"`
	ScanOnStart  bool     `yaml:"scan_on_start"`
	ScanInterval Duration `yaml:"scan_interval"`
}

type Admin struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"password_hash"`
}

type Enrichment struct {
	LyricsProvider string   `yaml:"lyrics_provider"`
	CoverProvider  string   `yaml:"cover_provider"`
	Timeout        Duration `yaml:"timeout"`
}

type Transcode struct {
	Enabled    bool `yaml:"enabled"`
	CacheMaxGB int  `yaml:"cache_max_gb"`
}

type Auth struct {
	SessionTTL   Duration `yaml:"session_ttl"`
	CookieSecure bool     `yaml:"cookie_secure"`
}

type Logging struct {
	Level string `yaml:"level"`
}

func defaultConfig() *Config {
	return &Config{
		Server: Server{Listen: "0.0.0.0:3699"},
		Library: Library{
			ScanOnStart:  true,
			ScanInterval: Duration(6 * time.Hour),
		},
		Admin: Admin{Username: "admin"},
		Enrichment: Enrichment{
			LyricsProvider: "lrclib",
			CoverProvider:  "none",
			Timeout:        Duration(5 * time.Second),
		},
		Transcode: Transcode{
			Enabled:    false,
			CacheMaxGB: 10,
		},
		Auth: Auth{
			SessionTTL:   Duration(30 * 24 * time.Hour),
			CookieSecure: true,
		},
		Logging: Logging{Level: "info"},
	}
}

// Load parses the config file, applies env overrides, validates.
// Unknown YAML keys are rejected.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	cfg := defaultConfig()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	if err := applyEnv(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	if c.DataDir == "" {
		return fmt.Errorf("data_dir must be set")
	}
	if c.Library.MusicRoot == "" {
		return fmt.Errorf("library.music_root must be set")
	}
	if c.Admin.Username == "" {
		return fmt.Errorf("admin.username must be set")
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("logging.level must be debug|info|warn|error, got %q", c.Logging.Level)
	}
	return nil
}

// Redacted returns a copy safe to log (password_hash masked).
func (c *Config) Redacted() *Config {
	cp := *c
	if cp.Admin.PasswordHash != "" {
		cp.Admin.PasswordHash = "<redacted>"
	}
	return &cp
}

func applyEnv(c *Config) error {
	setString := func(dst *string) func(string) error {
		return func(v string) error { *dst = v; return nil }
	}
	setBool := func(dst *bool) func(string) error {
		return func(v string) error {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return err
			}
			*dst = b
			return nil
		}
	}
	setInt := func(dst *int) func(string) error {
		return func(v string) error {
			n, err := strconv.Atoi(v)
			if err != nil {
				return err
			}
			*dst = n
			return nil
		}
	}
	setDuration := func(dst *Duration) func(string) error {
		return func(v string) error {
			d, err := parseDuration(v)
			if err != nil {
				return err
			}
			*dst = Duration(d)
			return nil
		}
	}

	bindings := []struct {
		key string
		set func(string) error
	}{
		{"LYREBIRD_SERVER_LISTEN", setString(&c.Server.Listen)},
		{"LYREBIRD_SERVER_PUBLIC_URL", setString(&c.Server.PublicURL)},
		{"LYREBIRD_DATA_DIR", setString(&c.DataDir)},
		{"LYREBIRD_LIBRARY_MUSIC_ROOT", setString(&c.Library.MusicRoot)},
		{"LYREBIRD_LIBRARY_SCAN_ON_START", setBool(&c.Library.ScanOnStart)},
		{"LYREBIRD_LIBRARY_SCAN_INTERVAL", setDuration(&c.Library.ScanInterval)},
		{"LYREBIRD_ADMIN_USERNAME", setString(&c.Admin.Username)},
		{"LYREBIRD_ENRICHMENT_LYRICS_PROVIDER", setString(&c.Enrichment.LyricsProvider)},
		{"LYREBIRD_ENRICHMENT_COVER_PROVIDER", setString(&c.Enrichment.CoverProvider)},
		{"LYREBIRD_ENRICHMENT_TIMEOUT", setDuration(&c.Enrichment.Timeout)},
		{"LYREBIRD_TRANSCODE_ENABLED", setBool(&c.Transcode.Enabled)},
		{"LYREBIRD_TRANSCODE_CACHE_MAX_GB", setInt(&c.Transcode.CacheMaxGB)},
		{"LYREBIRD_AUTH_SESSION_TTL", setDuration(&c.Auth.SessionTTL)},
		{"LYREBIRD_AUTH_COOKIE_SECURE", setBool(&c.Auth.CookieSecure)},
		{"LYREBIRD_LOGGING_LEVEL", setString(&c.Logging.Level)},
	}
	for _, b := range bindings {
		if v := os.Getenv(b.key); v != "" {
			if err := b.set(v); err != nil {
				return fmt.Errorf("%s: %w", b.key, err)
			}
		}
	}
	return nil
}
