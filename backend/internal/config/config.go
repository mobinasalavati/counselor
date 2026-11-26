// Package config loads and validates the environment variables of spec §11-1.
package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // distroless/static ships no zoneinfo; embed it so LoadLocation works there.
)

// domainTimezone is fixed and non-configurable in V2 (spec §3-1).
const domainTimezone = "Asia/Tehran"

// maxAITimeoutSeconds bounds AI_TIMEOUT_SECONDS so the Duration conversion cannot overflow.
const maxAITimeoutSeconds = 3600

// Config holds the validated application settings. It contains secrets
// (DatabaseURL, AIAPIKey) and must never be logged whole.
type Config struct {
	HTTPAddr            string
	DatabaseURL         string
	SessionCookieSecure bool
	AIBaseURL           string
	AIAPIKey            string
	AIModel             string
	AITimeout           time.Duration
	AppTimezone         string
	Location            *time.Location
	ReportCutoffHour    int // Tehran hour (0..23) at which yesterday's report closes; 0 = only today
	TrendMinAttempted   int
	TrendDeltaThreshold int
	TrustedProxies      []string // IPs/CIDRs whose X-Forwarded-For is trusted; empty = trust none
	AllowedOrigins      []string // extra browser origins allowed on mutating requests (same-host is always allowed)
}

// AIEnabled reports whether AI generation is configured: an empty AI_API_KEY disables it.
func (c Config) AIEnabled() bool { return c.AIAPIKey != "" }

// Load reads configuration through getenv (os.Getenv in production) and
// reports every invalid value at once, not just the first.
func Load(getenv func(string) string) (Config, error) {
	var errs []error

	str := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	boolean := func(key string, def bool) bool {
		v := str(key, "")
		if v == "" {
			return def
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %q is not a boolean", key, v))
			return def
		}
		return b
	}
	// boundedInt parses an integer in [1, max]; max keeps callers safe from overflow.
	boundedInt := func(key string, def, max int) int {
		v := str(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: %q is not a positive integer", key, v))
			return def
		}
		if n > max {
			errs = append(errs, fmt.Errorf("%s: %d exceeds the maximum of %d", key, n, max))
			return def
		}
		return n
	}
	positiveInt := func(key string, def int) int { return boundedInt(key, def, math.MaxInt32) }
	// hourOfDay parses an integer hour in [0, 23].
	hourOfDay := func(key string, def int) int {
		v := str(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 23 {
			errs = append(errs, fmt.Errorf("%s: %q is not an hour between 0 and 23", key, v))
			return def
		}
		return n
	}
	list := func(key string) []string {
		var out []string
		for _, p := range strings.Split(getenv(key), ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}

	cfg := Config{
		HTTPAddr:            str("HTTP_ADDR", ":8080"),
		DatabaseURL:         str("DATABASE_URL", ""),
		SessionCookieSecure: boolean("SESSION_COOKIE_SECURE", true),
		AIBaseURL:           str("AI_BASE_URL", "https://api.openai.com/v1"),
		AIAPIKey:            str("AI_API_KEY", ""),
		AIModel:             str("AI_MODEL", "gpt-4.1-mini"),
		AITimeout:           time.Duration(boundedInt("AI_TIMEOUT_SECONDS", 90, maxAITimeoutSeconds)) * time.Second,
		AppTimezone:         str("APP_TIMEZONE", domainTimezone),
		ReportCutoffHour:    hourOfDay("REPORT_CUTOFF_HOUR", 10),
		TrendMinAttempted:   positiveInt("TREND_MIN_ATTEMPTED", 20),
		TrendDeltaThreshold: positiveInt("TREND_DELTA_THRESHOLD", 10),
	}

	for _, p := range list("TRUSTED_PROXIES") {
		// Same parsers as gin.SetTrustedProxies (they reject IPv6 zones), so a value that
		// passes here can never make NewRouter panic.
		if _, _, err := net.ParseCIDR(p); err != nil && net.ParseIP(p) == nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP address or CIDR", p))
			continue
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, p)
	}
	for _, o := range list("ALLOWED_ORIGINS") {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS: %q is not an origin such as https://example.com", o))
			continue
		}
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, strings.ToLower(u.Scheme+"://"+u.Host))
	}

	// The value is not echoed: it may carry credentials (https://user:pass@host).
	if u, err := url.Parse(cfg.AIBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		errs = append(errs, errors.New("AI_BASE_URL must be an http(s) URL such as https://api.example.com/v1, "+
			"without credentials, query or fragment"))
	}

	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.AppTimezone != domainTimezone {
		errs = append(errs, fmt.Errorf("APP_TIMEZONE must be %s in V2, got %q", domainTimezone, cfg.AppTimezone))
	} else if loc, err := time.LoadLocation(cfg.AppTimezone); err != nil {
		errs = append(errs, fmt.Errorf("APP_TIMEZONE: %w", err))
	} else {
		cfg.Location = loc
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}
