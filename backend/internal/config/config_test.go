package config_test

import (
	"slices"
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
	if cfg.ReportCutoffHour != 10 || cfg.TrendMinAttempted != 20 || cfg.TrendDeltaThreshold != 10 {
		t.Errorf("numeric defaults wrong: %+v", cfg)
	}
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":          "postgres://x",
		"HTTP_ADDR":             ":9999",
		"SESSION_COOKIE_SECURE": "false",
		"AI_TIMEOUT_SECONDS":    "30",
		"REPORT_CUTOFF_HOUR":    "3",
		"TREND_MIN_ATTEMPTED":   "5",
		"TREND_DELTA_THRESHOLD": "15",
		"AI_API_KEY":            "k",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":9999" || cfg.SessionCookieSecure || cfg.AITimeout != 30*time.Second ||
		cfg.ReportCutoffHour != 3 || cfg.TrendMinAttempted != 5 || cfg.TrendDeltaThreshold != 15 ||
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
		"REPORT_CUTOFF_HOUR":    "abc",
		"SESSION_COOKIE_SECURE": "maybe",
		"AI_TIMEOUT_SECONDS":    "0",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, key := range []string{"REPORT_CUTOFF_HOUR", "SESSION_COOKIE_SECURE", "AI_TIMEOUT_SECONDS"} {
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

func TestLoad_AITimeoutUpperBound(t *testing.T) {
	_, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_TIMEOUT_SECONDS": "99999999999"}))
	if err == nil || !strings.Contains(err.Error(), "AI_TIMEOUT_SECONDS") {
		t.Fatalf("want error naming AI_TIMEOUT_SECONDS, got %v", err)
	}

	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_TIMEOUT_SECONDS": "3600"}))
	if err != nil {
		t.Fatalf("3600 must be accepted: %v", err)
	}
	if cfg.AITimeout != time.Hour {
		t.Errorf("AITimeout = %v", cfg.AITimeout)
	}
}

func TestLoad_ErrorReturnsZeroConfig(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "REPORT_CUTOFF_HOUR": "nope"}))
	if err == nil {
		t.Fatal("expected error")
	}
	if cfg.Location != nil || cfg.DatabaseURL != "" {
		t.Errorf("Config must be zero on error, got %+v", cfg)
	}
}

func TestLoad_TrimsWhitespace(t *testing.T) {
	if _, err := config.Load(env(map[string]string{"DATABASE_URL": "   "})); err == nil {
		t.Error("whitespace-only DATABASE_URL must be an error")
	}
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "HTTP_ADDR": " :9999 "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9999" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
}

func TestLoad_ExplicitTimezoneAccepted(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "APP_TIMEZONE": "Asia/Tehran"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Location == nil || cfg.Location.String() != "Asia/Tehran" {
		t.Errorf("Location = %v", cfg.Location)
	}
}

func TestLoad_ReportCutoffHourBounds(t *testing.T) {
	for _, ok := range []string{"0", "23"} {
		cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "REPORT_CUTOFF_HOUR": ok}))
		if err != nil {
			t.Fatalf("%q must be accepted: %v", ok, err)
		}
		if want := map[string]int{"0": 0, "23": 23}[ok]; cfg.ReportCutoffHour != want {
			t.Errorf("%q: ReportCutoffHour = %d, want %d", ok, cfg.ReportCutoffHour, want)
		}
	}
	for _, bad := range []string{"24", "-1", "x"} {
		_, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "REPORT_CUTOFF_HOUR": bad}))
		if err == nil || !strings.Contains(err.Error(), "REPORT_CUTOFF_HOUR") {
			t.Fatalf("%q: want error naming REPORT_CUTOFF_HOUR, got %v", bad, err)
		}
	}
}

func TestLoad_BooleanOneIsTrue(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "SESSION_COOKIE_SECURE": "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.SessionCookieSecure {
		t.Error("SESSION_COOKIE_SECURE=1 must parse as true")
	}
}

func TestLoad_ProxyAndOriginDefaultsTrustNothing(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TrustedProxies) != 0 || len(cfg.AllowedOrigins) != 0 {
		t.Errorf("defaults must be empty: %v %v", cfg.TrustedProxies, cfg.AllowedOrigins)
	}
}

func TestLoad_ProxyAndOriginParsing(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":    "postgres://x",
		"TRUSTED_PROXIES": " 172.16.0.0/12, 10.0.0.1 ,",
		"ALLOWED_ORIGINS": "http://localhost:5173, https://App.Example.com/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"172.16.0.0/12", "10.0.0.1"}; !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
	if want := []string{"http://localhost:5173", "https://app.example.com"}; !slices.Equal(cfg.AllowedOrigins, want) {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, want)
	}
}

func TestLoad_RejectsMalformedProxyAndOrigin(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"DATABASE_URL":    "postgres://x",
		"TRUSTED_PROXIES": "not-an-ip",
		"ALLOWED_ORIGINS": "localhost:5173",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"TRUSTED_PROXIES", "ALLOWED_ORIGINS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
}

func TestLoad_ProxyValidationMatchesGin(t *testing.T) {
	// gin.SetTrustedProxies uses net.ParseIP/ParseCIDR, which reject IPv6 zones;
	// config must reject them too or NewRouter would panic at startup.
	_, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TRUSTED_PROXIES": "fe80::1%eth0"}))
	if err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatalf("zoned IPv6 must be rejected, got %v", err)
	}

	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "TRUSTED_PROXIES": "fd00::1, fd00::/8"}))
	if err != nil {
		t.Fatalf("valid IPv6 address and CIDR must be accepted: %v", err)
	}
	if want := []string{"fd00::1", "fd00::/8"}; !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
}

func TestLoad_AIBaseURLValidation(t *testing.T) {
	for _, bad := range []string{"ftp://x", "http://", "https://h/v1?x=1", "https://u:p@h/v1", "https://h/v1#frag", "h/v1"} {
		_, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_BASE_URL": bad}))
		if err == nil || !strings.Contains(err.Error(), "AI_BASE_URL") {
			t.Errorf("%q: want an error naming AI_BASE_URL, got %v", bad, err)
		}
		if err != nil && strings.Contains(err.Error(), "u:p") {
			t.Errorf("%q: the error must not echo credentials: %v", bad, err)
		}
	}

	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL": "postgres://x",
		"AI_BASE_URL":  "https://openrouter.example/api/v1/",
	}))
	if err != nil {
		t.Fatalf("a base URL with a path must be accepted: %v", err)
	}
	if cfg.AIBaseURL != "https://openrouter.example/api/v1/" {
		t.Errorf("AIBaseURL = %q", cfg.AIBaseURL)
	}
}

func TestLoad_AIModelWhitespaceKeepsDefault(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_MODEL": "   "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIModel != "gpt-4.1-mini" {
		t.Errorf("AIModel = %q, want the default", cfg.AIModel)
	}
}

func TestConfig_AIEnabled(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIEnabled() {
		t.Error("AIEnabled must be false for an empty key")
	}
	cfg, err = config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_API_KEY": "  "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIEnabled() {
		t.Error("AIEnabled must be false for a whitespace-only key")
	}
	cfg, err = config.Load(env(map[string]string{"DATABASE_URL": "postgres://x", "AI_API_KEY": "k"}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AIEnabled() {
		t.Error("AIEnabled must be true with a key")
	}
}
