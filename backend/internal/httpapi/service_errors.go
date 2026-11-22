package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/ai"
	"konkoor/internal/domain"
)

// writeServiceError maps the shared service vocabulary to the spec §3-3 envelope:
// not found (also for another counselor's resource) -> 404, field errors -> 400, state conflicts -> 409.
// A canceled request context is answered as a generic 500 without an error log; anything else is
// logged with the request id and answered as a generic 500.
func writeServiceError(c *gin.Context, logger *slog.Logger, err error) {
	var ve *domain.ValidationError
	var ce *domain.ConflictError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		NotFound(c)
	case errors.As(err, &ve):
		ValidationFailed(c, ve.Fields)
	case errors.As(err, &ce):
		WriteError(c, http.StatusConflict, ce.Code, ce.Message, ce.Details)
	case errors.Is(err, ai.ErrNotConfigured):
		WriteError(c, http.StatusServiceUnavailable, "ai_not_configured", "سرویس هوش مصنوعی پیکربندی نشده است", nil)
	case errors.Is(err, context.Canceled):
		// The client went away mid-request; nobody reads this response and it is not a server fault.
		internalErrorResponse(c)
	default:
		internalError(c, logger, err)
	}
}
