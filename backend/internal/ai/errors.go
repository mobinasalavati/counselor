package ai

import (
	"context"
	"errors"
)

// Sentinel errors. Their messages are fixed strings: no provider text, URL or key is ever
// added to them, so they are safe to log and to store.
var (
	ErrNotConfigured = errors.New("ai: provider is not configured")
	ErrTimeout       = errors.New("ai: provider call timed out")
	ErrUnavailable   = errors.New("ai: provider is unavailable")
	ErrRejected      = errors.New("ai: provider rejected the request")
	ErrInvalidOutput = errors.New("ai: provider returned an unusable reply")
)

// ErrorCode maps err to the short code stored in ai_generations.error / plan_analyses.ai_error
// and written to logs: not_configured, timeout, unavailable, rejected, invalid_output, canceled
// or (for anything else) internal.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrNotConfigured):
		return "not_configured"
	case errors.Is(err, ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrUnavailable):
		return "unavailable"
	case errors.Is(err, ErrRejected):
		return "rejected"
	case errors.Is(err, ErrInvalidOutput):
		return "invalid_output"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "internal"
	}
}
