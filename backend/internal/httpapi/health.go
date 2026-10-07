package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler implements GET /api/v1/healthz: liveness plus database connectivity (spec §10).
func HealthHandler(logger *slog.Logger, db Pinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			logger.Error("health check: database ping failed",
				slog.String("request_id", RequestIDFrom(c)), slog.String("error", err.Error()))
			WriteError(c, http.StatusServiceUnavailable, "database_unavailable", "اتصال به پایگاه داده برقرار نیست", nil)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "ok"})
	}
}
