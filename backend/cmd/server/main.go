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
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/accountability"
	"konkoor/internal/ai"
	"konkoor/internal/analytics"
	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/database"
	"konkoor/internal/httpapi"
	"konkoor/internal/insights"
	"konkoor/internal/motivation"
	"konkoor/internal/plans"
	"konkoor/internal/ratelimit"
	"konkoor/internal/reporting"
	"konkoor/internal/store"
	"konkoor/internal/students"
	"konkoor/internal/studystats"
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
	for _, w := range aiWarnings(cfg) {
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
	// Expired report drafts are deleted by the same cadence; reads only hide them.
	draftPurgeDone := make(chan struct{})
	go func() {
		defer close(draftPurgeDone)
		motivation.New(pool, motivation.Options{Location: cfg.Location, CutoffHour: cfg.ReportCutoffHour}).
			RunPurgeLoop(purgeCtx, logger, sessionPurgeInterval)
	}()
	// First-write-wins motivation rows are settled by a job, so the student's GET never writes.
	settleDone := make(chan struct{})
	go func() {
		defer close(settleDone)
		motivation.New(pool, motivation.Options{Location: cfg.Location, CutoffHour: cfg.ReportCutoffHour}).
			RunSettleLoop(purgeCtx, logger, motivationSettleInterval)
	}()
	defer func() {
		cancelPurge()
		<-purgeDone
		<-draftPurgeDone
		<-settleDone
	}()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           buildRouter(logger, cfg, pool, authSvc),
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

	// Drain for the AI timeout plus a margin so a counselor waiting on a provider call is answered.
	drain := shutdownTimeout(cfg.AITimeout)
	logger.Info("shutting down", slog.Duration("drain", drain))
	shutdownCtx, cancel := context.WithTimeout(context.Background(), drain)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// buildRouter wires every service into the HTTP layer. A nil Students, Plans, Reporting, Analytics, Stats or
// Insights service silently drops its routes, so this is the single place that constructs them (and is
// covered by a route-table test). reporting.New, plans.New, analytics.New and insights.New panic on a missing
// Location (and reporting.New on a cutoff hour outside 0..23), which config.Load already guarantees. Plans and
// Analytics share one Trend, so a stored analysis and a computed one use the same TREND_* thresholds.
//
// AI is enabled by a non-empty AI_API_KEY (cfg.AIEnabled): only then is there a Generator, and only then
// does the plan service write notes after a completion. Without it, completed plans store ai_status
// 'skipped', regenerate-notes answers 503 ai_not_configured and generate-next answers ai_status 'skipped'
// (the insights service is always the plans' target suggester and reports that itself).
func buildRouter(logger *slog.Logger, cfg config.Config, pool *pgxpool.Pool, authSvc *auth.Service) *gin.Engine {
	trend := analytics.TrendConfig{MinAttempted: cfg.TrendMinAttempted, DeltaThreshold: float64(cfg.TrendDeltaThreshold)}
	var gen *ai.Generator
	if cfg.AIEnabled() {
		client := ai.NewClient(ai.ClientConfig{BaseURL: cfg.AIBaseURL, APIKey: cfg.AIAPIKey, Model: cfg.AIModel})
		gen = ai.NewGenerator(client, store.New(pool), cfg.AIModel, cfg.AITimeout, logger)
	}
	// The copy-message budget (30 provider calls per hour per counselor) is not an HTTP limit: running out of it
	// answers the template message, never 429, so it lives in the service and not in httpapi.Limits.
	insightsSvc := insights.New(pool, insights.Options{
		Generator: gen, Location: cfg.Location, Trend: trend, Logger: logger, CopyBudget: ratelimit.New(30, time.Hour),
	})
	// The suggester is always set: without a provider it answers 'skipped' and generate-next copies targets.
	planOpts := plans.Options{Location: cfg.Location, Trend: trend, Suggester: insightsSvc, Logger: logger}
	if insightsSvc.Enabled() {
		planOpts.Notes = insightsSvc // a nil *Service in the interface would not be nil: set it only when enabled
	}
	return httpapi.NewRouter(httpapi.Deps{
		Motivation:     motivation.New(pool, motivation.Options{Location: cfg.Location, CutoffHour: cfg.ReportCutoffHour}),
		Accountability: accountability.New(pool, accountability.Options{Location: cfg.Location}),
		Logger:         logger,
		DB:             pool,
		Auth:           authSvc,
		Students:       students.New(pool, authSvc, students.ClockOptions{Location: cfg.Location}),
		Plans:          plans.New(pool, planOpts),
		Reporting:      reporting.New(pool, reporting.Options{Location: cfg.Location, CutoffHour: cfg.ReportCutoffHour}),
		Analytics:      analytics.New(pool, analytics.Options{Location: cfg.Location, Trend: trend}),
		Insights:       insightsSvc,
		Stats:          studystats.New(pool, studystats.Options{Location: cfg.Location, Trend: trend}),
		CookieSecure:   cfg.SessionCookieSecure,
		AIEnabled:      cfg.AIEnabled(),
		TrustedProxies: cfg.TrustedProxies,
		AllowedOrigins: cfg.AllowedOrigins,
	})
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
