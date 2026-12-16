package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/accountability"
	"konkoor/internal/analytics"
	"konkoor/internal/auth"
	"konkoor/internal/insights"
	"konkoor/internal/motivation"
	"konkoor/internal/plans"
	"konkoor/internal/reporting"
	"konkoor/internal/students"
	"konkoor/internal/studystats"
)

type Deps struct {
	Motivation     *motivation.Service
	Accountability *accountability.Service
	Logger         *slog.Logger
	DB             Pinger
	TrustedProxies []string            // validated by config.Load; empty = trust no proxy
	AllowedOrigins []string            // extra allowed Origin values for mutating requests
	Auth           *auth.Service       // nil disables all authentication routes
	Students       *students.Service   // nil disables the student and subject routes
	Plans          *plans.Service      // nil disables the plan and task routes
	Reporting      *reporting.Service  // nil disables the student plan and report routes
	Analytics      *analytics.Service  // nil disables the dashboard, analysis and history routes
	Insights       *insights.Service   // nil disables regenerate-notes
	Stats          *studystats.Service // nil disables the stats and weekly report routes
	Limits         *Limits             // nil = production limits
	CookieSecure   bool                // SESSION_COOKIE_SECURE
	AIEnabled      bool                // cfg.AIEnabled(): reported on GET /auth/me so the UI can hide AI-only controls
}

// NewRouter builds the engine. All API routes live under /api/v1 (spec §3-3).
func NewRouter(d Deps) *gin.Engine {
	if d.Auth == nil && (d.Motivation != nil || d.Accountability != nil || d.Students != nil || d.Plans != nil || d.Reporting != nil || d.Analytics != nil || d.Insights != nil || d.Stats != nil) {
		// Without Auth, no counselor route is registered at all; fail loudly instead of silently serving nothing.
		panic("httpapi: workspace, student work, analytics, insights and stats services require Deps.Auth")
	}
	r := gin.New()
	if err := ConfigureProxies(r, d.TrustedProxies); err != nil {
		// config.Load already rejected malformed values, so this is a programming error.
		panic("httpapi: invalid trusted proxies: " + err.Error())
	}
	// Order matters: Recovery sits inside AccessLog so panics are logged as 500.
	r.Use(RequestID(), AccessLog(d.Logger), Recovery(d.Logger), BodyLimit(maxBodyBytes), OriginCheck(d.AllowedOrigins))
	r.NoRoute(func(c *gin.Context) {
		WriteError(c, http.StatusNotFound, "not_found", "منبع یافت نشد", nil)
	})

	v1 := r.Group("/api/v1")
	v1.GET("/healthz", HealthHandler(d.Logger, d.DB))
	if d.Auth != nil {
		limits := d.Limits
		if limits == nil {
			limits = NewLimits()
		}
		registerAuthRoutes(r, v1, d, limits)
	}
	return r
}
