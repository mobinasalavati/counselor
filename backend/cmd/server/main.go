package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/database"
	"konkoor/internal/httpapi"
)

func main() {
	// `server healthcheck` is used by the Docker HEALTHCHECK: the distroless image has no curl/shell.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	if len(os.Args) > 1 && os.Args[1] == "create-counselor" {
		os.Exit(createCounselorCmd(os.Args[2:]))
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	gin.SetMode(gin.ReleaseMode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Spec §11-2: goose up runs before the server starts listening.
	if err := database.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	authSvc, err := auth.New(pool, auth.Options{})
	if err != nil {
		return err
	}
	for _, w := range proxyWarnings(cfg.TrustedProxies) {
		logger.Warn(w)
	}

	// Expired sessions are deleted hourly (indexes: migration 00007). The loop stops when ctx is
	// cancelled (signal) or run returns; this defer is registered after pool.Close's, so it runs
	// first and waits for the goroutine, which guarantees no purge query touches a closed pool.
	purgeCtx, cancelPurge := context.WithCancel(ctx)
	purgeDone := make(chan struct{})
	go func() {
		defer close(purgeDone)
		authSvc.RunPurgeLoop(purgeCtx, logger, sessionPurgeInterval)
	}()
	defer func() {
		cancelPurge()
		<-purgeDone
	}()

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(httpapi.Deps{
			Logger:         logger,
			DB:             pool,
			Auth:           authSvc,
			CookieSecure:   cfg.SessionCookieSecure,
			TrustedProxies: cfg.TrustedProxies,
			AllowedOrigins: cfg.AllowedOrigins,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      130 * time.Second, // above nginx's 120s proxy_read_timeout for LLM calls (spec §8-5)
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.String("addr", cfg.HTTPAddr), slog.String("timezone", cfg.AppTimezone))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		stop() // restore default signal handling so a second Ctrl-C force-quits during drain
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func healthcheck() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/v1/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
