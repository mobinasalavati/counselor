package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Deps struct {
	Logger         *slog.Logger
	DB             Pinger
	TrustedProxies []string // validated by config.Load; empty = trust no proxy
	AllowedOrigins []string // extra allowed Origin values for mutating requests
}

// NewRouter builds the engine. All API routes live under /api/v1 (spec §3-3).
func NewRouter(d Deps) *gin.Engine {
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
	return r
}
