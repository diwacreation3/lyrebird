// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diwacreation3/lyrebird/internal/api"
	"github.com/diwacreation3/lyrebird/internal/auth"
	"github.com/diwacreation3/lyrebird/internal/config"
	"github.com/diwacreation3/lyrebird/internal/db"
	"github.com/diwacreation3/lyrebird/internal/enrich"
	"github.com/diwacreation3/lyrebird/internal/scan"
	"github.com/diwacreation3/lyrebird/internal/webui"
	"github.com/diwacreation3/lyrebird/web"
)

var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "config.yml", "path to config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	healthcheck := flag.Bool("healthcheck", false, "probe local /healthz and exit 0 (ok) or 1 (fail)")
	scanOnly := flag.Bool("scan", false, "run a one-shot library scan and exit")
	fetchLyrics := flag.Bool("fetch-lyrics", false, "fetch missing lyrics from configured provider and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("lyrebird", version)
		return 0
	}
	if *healthcheck {
		return runHealthcheck(*configPath)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		return 1
	}

	setupLogging(cfg)
	enrichClient := enrich.New(cfg.Enrichment.LyricsProvider, cfg.Enrichment.Timeout.Std())

	slog.Info("lyrebird starting",
		"version", version,
		"listen", cfg.Server.Listen,
		"music_root", cfg.Library.MusicRoot,
		"data_dir", cfg.DataDir,
	)

	dbPath := filepath.Join(cfg.DataDir, "server.db")
	database, err := db.Open(dbPath)
	if err != nil {
		slog.Error("open db", "err", err)
		return 1
	}
	defer func() {
		if err := database.Close(); err != nil {
			slog.Error("close db", "err", err)
		}
	}()

	if err := db.Migrate(database); err != nil {
		slog.Error("migrate db", "err", err)
		return 1
	}
	slog.Info("database ready", "path", dbPath)

	scanner := &scan.Scanner{
		DB:        database,
		Root:      cfg.Library.MusicRoot,
		CoversDir: filepath.Join(cfg.DataDir, "covers"),
		Opts:      scan.DefaultOptions(),
	}

	if *scanOnly {
		stats, err := scanner.Run(context.Background())
		if err != nil {
			slog.Error("scan failed", "err", err)
			return 1
		}
		printScanStats(stats)
		// Auto-fetch lyrics if provider enabled.
		if enrichClient.Enabled() {
			slog.Info("auto lyrics fetch: starting")
			fetchStats, err := enrich.FetchMissing(context.Background(), database, enrichClient)
			if err != nil {
				slog.Error("auto lyrics fetch", "err", err)
			} else {
				slog.Info("auto lyrics fetch: done",
					"total", fetchStats.Total,
					"fetched", fetchStats.Fetched,
					"not_found", fetchStats.NotFound,
					"errors", fetchStats.Errors,
				)
			}
		}
		return 0
	}
	if *fetchLyrics {
		if !enrichClient.Enabled() {
			slog.Error("lyrics fetch disabled: set enrichment.lyrics_provider: lrclib in config")
			return 1
		}
		stats, err := enrich.FetchMissing(context.Background(), database, enrichClient)
		if err != nil {
			slog.Error("fetch lyrics", "err", err)
			return 1
		}
		slog.Info("fetch lyrics: done",
			"total", stats.Total, "fetched", stats.Fetched,
			"not_found", stats.NotFound, "errors", stats.Errors)
		return 0
	}

	// Bootstrap admin user on first run (server mode only; --scan skips this).
	created, err := auth.BootstrapAdmin(context.Background(), database, cfg.Admin.Username, cfg.Admin.PasswordHash)
	if err != nil {
		slog.Error("admin bootstrap failed", "err", err)
		return 1
	}
	if created {
		slog.Info("first-run admin created; ADMIN_PASSWORD env will be ignored on subsequent starts")
	}

	sessions := auth.NewManager(database, cfg.Auth.CookieSecure, cfg.Auth.SessionTTL.Std())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"ok":true,"version":%q}`+"\n", version)
	})
	apiHandler := &api.Handler{
		DB:        database,
		CoversDir: filepath.Join(cfg.DataDir, "covers"),
		TrashDir:  filepath.Join(cfg.DataDir, "trash"),
		MusicRoot: cfg.Library.MusicRoot,
		PublicURL: cfg.Server.PublicURL,
		Sessions:  sessions,
		Enrich:    enrichClient,
		Scanner:   scanner,
		Version:   version,
	}
	apiHandler.Register(mux)
	staticFS, err := fs.Sub(web.BuildFS, "build")
	if err != nil {
		slog.Error("web build missing from binary", "err", err)
		return 1
	}
	mux.Handle("GET /", &webui.StaticHandler{FS: staticFS})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		slog.Error("listen", "addr", cfg.Server.Listen, "err", err)
		return 1
	}
	slog.Info("listening", "addr", ln.Addr().String())

	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	if cfg.Library.ScanOnStart {
		go func() {
			slog.Info("scan: starting (scan_on_start)")
			stats, err := scanner.Run(bgCtx)
			if err != nil {
				slog.Error("scan failed", "err", err)
				return
			}
			printScanStats(stats)
			// Auto-fetch lyrics if provider enabled.
			if enrichClient.Enabled() {
				slog.Info("auto lyrics fetch: starting")
				fetchStats, err := enrich.FetchMissing(bgCtx, database, enrichClient)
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
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			slog.Error("server error", "err", err)
			return 1
		}
	case sig := <-sigCh:
		slog.Info("shutting down", "signal", sig.String())
		bgCancel()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			slog.Error("shutdown error", "err", err)
			return 1
		}
	}
	return 0
}

func printScanStats(stats *scan.Stats) {
	slog.Info("scan: summary",
		"seen", stats.FilesSeen,
		"indexed", stats.FilesIndexed,
		"skipped", stats.FilesSkipped,
		"deleted", stats.FilesDeleted,
		"covers", stats.CoversWritten,
		"lyrics", stats.LyricsWritten,
		"errors", len(stats.Errors),
		"duration_ms", stats.DurationMs,
	)
	for i, e := range stats.Errors {
		if i >= 10 {
			slog.Warn("scan: errors truncated", "total", len(stats.Errors))
			break
		}
		slog.Warn("scan: error", "detail", e)
	}
}

func runHealthcheck(configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		return 1
	}
	addr := cfg.Server.Listen
	for _, prefix := range []string{"0.0.0.0:", "[::]:"} {
		if strings.HasPrefix(addr, prefix) {
			addr = "127.0.0.1:" + strings.TrimPrefix(addr, prefix)
			break
		}
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func setupLogging(cfg *config.Config) {
	var level slog.Level
	switch cfg.Logging.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(h))
}
