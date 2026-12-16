// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diwacreation3/lyrebird/internal/config"
	"github.com/diwacreation3/lyrebird/internal/db"
)

// version is overridden at build time via -ldflags.
var version = "0.1.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "config.yml", "path to config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	healthcheck := flag.Bool("healthcheck", false, "probe local /healthz and exit 0 (ok) or 1 (fail)")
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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"ok":true,"version":%q}`+"\n", version)
	})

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
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			slog.Error("shutdown error", "err", err)
			return 1
		}
	}
	return 0
}

func runHealthcheck(configPath string) int {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		return 1
	}
	addr := cfg.Server.Listen
	// When the server binds to a wildcard, probe loopback.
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
