package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

const requestIDKey = "request_id"

// RequestID assigns a server-generated id (client-supplied ids are ignored to avoid log injection).
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id := hex.EncodeToString(b)
		c.Set(requestIDKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

func RequestIDFrom(c *gin.Context) string { return c.GetString(requestIDKey) }

// AccessLog logs one structured line per request. It records the route
// *template* (e.g. /s/:token), never the raw path, query string or body,
// so access tokens and PINs cannot reach the logs (spec §11-4).
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		logger.LogAttrs(c.Request.Context(), slog.LevelInfo, "request",
			slog.String("request_id", RequestIDFrom(c)),
			slog.String("method", c.Request.Method),
			slog.String("route", route),
			slog.Int("status", c.Writer.Status()),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		)
	}
}

// Recovery converts panics into a 500 envelope without echoing the panic to the client.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				// never panic with request-derived data (PINs, tokens): the panic value is logged
				logger.Error("panic recovered",
					slog.String("request_id", RequestIDFrom(c)),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				if c.Writer.Written() {
					// A partial response is already on the wire; appending an envelope would corrupt it.
					c.Abort()
					return
				}
				WriteError(c, http.StatusInternalServerError, "internal_error", "خطای داخلی سرور", nil)
			}
		}()
		c.Next()
	}
}

// maxBodyBytes bounds every request body; the largest legitimate payload (a plan with tasks) is far smaller.
const maxBodyBytes = 64 << 10

// BodyLimit makes reads past n bytes fail, so JSON binding returns an error instead of buffering.
func BodyLimit(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		c.Next()
	}
}
