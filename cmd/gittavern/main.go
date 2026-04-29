package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gittavern/gittavern/internal/sshgit"
	"github.com/gittavern/gittavern/internal/store"
	"github.com/gittavern/gittavern/internal/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg := configFromEnv()
	repoStore, err := store.New(cfg.DataDir)
	if err != nil {
		logger.Error("failed to initialize store", "error", err)
		os.Exit(1)
	}

	webServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           web.New(repoStore, cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	sshServer, err := sshgit.NewServer(repoStore, cfg.SSHAddr, logger)
	if err != nil {
		logger.Error("failed to initialize ssh server", "error", err)
		os.Exit(1)
	}

	errs := make(chan error, 2)
	go func() {
		logger.Info("web ui listening", "url", "http://"+cfg.HTTPAddr)
		if err := webServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()
	go func() {
		logger.Info("git ssh listening", "addr", cfg.SSHAddr)
		if err := sshServer.ListenAndServe(); err != nil {
			errs <- err
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errs:
		logger.Error("server failed", "error", err)
		os.Exit(1)
	case sig := <-signals:
		logger.Info("shutdown requested", "signal", sig.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = webServer.Shutdown(ctx)
	_ = sshServer.Close()
}

func configFromEnv() web.Config {
	return web.Config{
		DataDir:  envOr("GITTAVERN_DATA_DIR", ".gittavern-data"),
		HTTPAddr: envOr("GITTAVERN_HTTP_ADDR", "127.0.0.1:8080"),
		SSHAddr:  envOr("GITTAVERN_SSH_ADDR", "127.0.0.1:2222"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
