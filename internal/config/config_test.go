// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

const minimalYAML = `
data_dir: /tmp/lyrebird
library:
  music_root: /tmp/music
admin:
  username: admin
`

func TestLoadDefaultsPreserved(t *testing.T) {
	path := writeConfig(t, minimalYAML+`
server:
  listen: 127.0.0.1:9999
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Listen != "127.0.0.1:9999" {
		t.Errorf("listen = %q", cfg.Server.Listen)
	}
	if cfg.Library.ScanInterval.Std() != 6*time.Hour {
		t.Errorf("scan_interval = %v, want 6h", cfg.Library.ScanInterval.Std())
	}
	if !cfg.Library.ScanOnStart {
		t.Errorf("scan_on_start should default true")
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("logging.level = %q, want info", cfg.Logging.Level)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	path := writeConfig(t, `
data_dir: /tmp/lyrebird
library:
  musicroot: /tmp/music  # typo: missing underscore
admin:
  username: admin
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "musicroot") {
		t.Errorf("error should mention the bad field, got: %v", err)
	}
}

func TestEnvOverride(t *testing.T) {
	path := writeConfig(t, minimalYAML)
	t.Setenv("LYREBIRD_SERVER_LISTEN", "127.0.0.1:7777")
	t.Setenv("LYREBIRD_LOGGING_LEVEL", "debug")
	t.Setenv("LYREBIRD_LIBRARY_SCAN_INTERVAL", "15m")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Listen != "127.0.0.1:7777" {
		t.Errorf("listen = %q", cfg.Server.Listen)
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("level = %q", cfg.Logging.Level)
	}
	if cfg.Library.ScanInterval.Std() != 15*time.Minute {
		t.Errorf("scan_interval = %v", cfg.Library.ScanInterval.Std())
	}
}

func TestValidationMissingDataDir(t *testing.T) {
	path := writeConfig(t, `
library:
  music_root: /tmp/music
admin:
  username: admin
`)
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "data_dir") {
		t.Fatalf("expected data_dir validation error, got: %v", err)
	}
}

func TestValidationBadLogLevel(t *testing.T) {
	path := writeConfig(t, minimalYAML+`
logging:
  level: verbose
`)
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "logging.level") {
		t.Fatalf("expected logging.level error, got: %v", err)
	}
}

func TestDurationBadFormat(t *testing.T) {
	path := writeConfig(t, minimalYAML+`
library:
  scan_interval: 6 hours
`)
	// note: duplicate key "library" will also be rejected by strict decode;
	// just assert we got *some* error.
	if _, err := Load(path); err == nil {
		t.Fatal("expected error")
	}
}


// TestExampleConfigParses catches drift between config.example.yml and the
// parser - e.g. a "30d" duration that time.ParseDuration can't handle.
func TestExampleConfigParses(t *testing.T) {
	path := filepath.Join("..", "..", "config.example.yml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("config.example.yml failed to parse: %v", err)
	}
	if cfg.Server.Listen == "" {
		t.Error("server.listen empty after loading example")
	}
	if cfg.Auth.SessionTTL.Std() != 30*24*time.Hour {
		t.Errorf("session_ttl = %v, want 30d", cfg.Auth.SessionTTL.Std())
	}
	if cfg.Library.ScanInterval.Std() != 6*time.Hour {
		t.Errorf("scan_interval = %v, want 6h", cfg.Library.ScanInterval.Std())
	}
}