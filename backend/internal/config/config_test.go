package config_test

import (
	"strings"
	"testing"
	"time"

	"konkoor/internal/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if !cfg.SessionCookieSecure {
		t.Error("SessionCookieSecure must default to true (secure by default)")
	}
	if cfg.AIBaseURL != "https://api.openai.com/v1" || cfg.AIModel != "gpt-4.1-mini" {
		t.Errorf("AI defaults wrong: %q %q", cfg.AIBaseURL, cfg.AIModel)
	}
	if cfg.AITimeout != 90*time.Second {
		t.Errorf("AITimeout = %v", cfg.AITimeout)
	}
	if cfg.AppTimezone != "Asia/Tehran" || cfg.Location.String() != "Asia/Tehran" {
		t.Errorf("timezone = %q / %v", cfg.AppTimezone, cfg.Location)
	}
	if cfg.ReportBackfillDays != 7 || cfg.TrendMinAttempted != 20 || cfg.TrendDeltaThreshold != 10 {
		t.Errorf("numeric defaults wrong: %+v", cfg)
	}
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":          "postgres://x",
		"HTTP_ADDR":             ":9999",
		"SESSION_COOKIE_SECURE": "false",
		"AI_TIMEOUT_SECONDS":    "30",
		"REPORT_BACKFILL_DAYS":  "3",
		"TREND_MIN_ATTEMPTED":   "5",
		"TREND_DELTA_THRESHOLD": "15",
		"AI_API_KEY":            "k",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":9999" || cfg.SessionCookieSecure || cfg.AITimeout != 30*time.Second ||
		cfg.ReportBackfillDays != 3 || cfg.TrendMinAttempted != 5 || cfg.TrendDeltaThreshold != 15 ||
		cfg.AIAPIKey != "k" {
		t.Errorf("overrides not applied: %+v", cfg)
	}
}

func TestLoad_DatabaseURLRequired(t *testing.T) {
	_, err := config.Load(env(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("want DATABASE_URL error, got %v", err)
	}
}

func TestLoad_RejectsNonTehranTimezone(t *testing.T) {
	_, err := config.Load(env(map[string]string{"DATABASE_URL": "x", "APP_TIMEZONE": "UTC"}))
	if err == nil || !strings.Contains(err.Error(), "APP_TIMEZONE") {
		t.Fatalf("want APP_TIMEZONE error, got %v", err)
	}
}

func TestLoad_ReportsEveryInvalidValue(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"DATABASE_URL":          "x",
		"REPORT_BACKFILL_DAYS":  "abc",
		"SESSION_COOKIE_SECURE": "maybe",
		"AI_TIMEOUT_SECONDS":    "0",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, key := range []string{"REPORT_BACKFILL_DAYS", "SESSION_COOKIE_SECURE", "AI_TIMEOUT_SECONDS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error should mention %s: %v", key, err)
		}
	}
}

// Spec §3-1: a report filed at 00:30 Tehran time is still the previous day in UTC.
func TestLoad_TehranLocationOffset(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	utc := time.Date(2026, 1, 1, 21, 0, 0, 0, time.UTC)
	local := utc.In(cfg.Location)
	if local.Day() != 2 || local.Hour() != 0 || local.Minute() != 30 {
		t.Errorf("got %v, want 2026-01-02 00:30 in Tehran", local)
	}
}
