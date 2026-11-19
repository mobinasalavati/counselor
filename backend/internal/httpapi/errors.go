// Package httpapi contains the HTTP layer: router, middleware and handlers.
package httpapi

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

// WriteError aborts the request with the standard error envelope.
func WriteError(c *gin.Context, status int, code, message string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	c.AbortWithStatusJSON(status, ErrorBody{Error: ErrorDetail{Code: code, Message: message, Details: details}})
}

// ValidationFailed answers 400 with the per-field detail of spec §3-3.
func ValidationFailed(c *gin.Context, fields map[string]string) {
	WriteError(c, http.StatusBadRequest, "validation_failed", "ورودی نامعتبر است", map[string]any{"fields": fields})
}

// Unauthenticated answers 401 for a missing, unknown or expired session.
func Unauthenticated(c *gin.Context) {
	WriteError(c, http.StatusUnauthorized, "unauthenticated", "ورود لازم است", nil)
}

// NotFound answers 404; used for missing resources and for resources owned by someone else (spec §3-3).
func NotFound(c *gin.Context) {
	WriteError(c, http.StatusNotFound, "not_found", "منبع یافت نشد", nil)
}

func retryAfterSeconds(d time.Duration) int {
	if s := int(math.Ceil(d.Seconds())); s >= 1 {
		return s
	}
	return 1
}

// RateLimited answers 429 with a Retry-After header (spec §3-3).
func RateLimited(c *gin.Context, retry time.Duration) {
	secs := retryAfterSeconds(retry)
	c.Header("Retry-After", strconv.Itoa(secs))
	WriteError(c, http.StatusTooManyRequests, "rate_limited", "تعداد درخواست‌ها بیش از حد مجاز است؛ کمی بعد دوباره تلاش کنید",
		map[string]any{"retry_after_seconds": secs})
}

// PinLocked answers 429 while a student's PIN is locked (spec §7-3).
func PinLocked(c *gin.Context, retry time.Duration) {
	secs := retryAfterSeconds(retry)
	c.Header("Retry-After", strconv.Itoa(secs))
	WriteError(c, http.StatusTooManyRequests, "pin_locked", "به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است",
		map[string]any{"retry_after_seconds": secs})
}

// internalError logs the cause with the request id and answers a generic 500.
// Callers must pass errors that carry no request data (credentials, tokens, emails).
func internalError(c *gin.Context, logger *slog.Logger, err error) {
	logger.Error("request failed",
		slog.String("request_id", RequestIDFrom(c)), slog.String("route", c.FullPath()), slog.String("error", err.Error()))
	internalErrorResponse(c)
}

// internalErrorResponse answers the generic 500 without logging.
func internalErrorResponse(c *gin.Context) {
	WriteError(c, http.StatusInternalServerError, "internal_error", "خطای داخلی سرور", nil)
}
