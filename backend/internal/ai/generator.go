package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/store"
)

// recordTimeout bounds the ai_generations insert, which must succeed even when the request
// context is already cancelled.
const recordTimeout = 5 * time.Second

// Generator runs one Provider call under a single timeout and records it in ai_generations.
// No database transaction is held while the provider is called.
type Generator struct {
	p       Provider
	q       *store.Queries
	model   string
	timeout time.Duration
	logger  *slog.Logger
}

// NewGenerator returns a Generator. model is only recorded; the Provider decides what it sends.
func NewGenerator(p Provider, q *store.Queries, model string, timeout time.Duration, logger *slog.Logger) *Generator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Generator{p: p, q: q, model: model, timeout: timeout, logger: logger}
}

// Generate calls the provider with ctx bounded by the generator timeout (the provider retry
// happens inside that bound). If validate is non-nil it is run on the reply, and a failure
// becomes ErrInvalidOutput. Every call is recorded, successful or not; a failed record is
// logged and never changes the result. planID <= 0 records no plan.
func (g *Generator) Generate(ctx context.Context, planID int64, req Request, validate func(content string) error) (Response, error) {
	if g.p == nil {
		return Response{}, ErrNotConfigured
	}
	callCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	resp, err := g.p.Complete(callCtx, req)
	if err == nil && validate != nil {
		if verr := validate(resp.Content); verr != nil {
			// The validator message may quote the reply; keep only the sentinel.
			err = fmt.Errorf("%w: reply failed validation", ErrInvalidOutput)
		}
	}
	if err != nil && errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrTimeout) {
		err = ErrTimeout
	}

	g.record(ctx, planID, req.Purpose, resp, err)
	if err != nil {
		return Response{}, err
	}
	return resp, nil
}

func (g *Generator) record(ctx context.Context, planID int64, purpose Purpose, resp Response, genErr error) {
	status, code := "ok", pgtype.Text{}
	if genErr != nil {
		c := ErrorCode(genErr)
		status, code = "failed", pgtype.Text{String: c, Valid: true}
		if c == "timeout" {
			status = "timeout"
		}
	}
	params := store.InsertAIGenerationParams{
		Purpose:          string(purpose),
		Model:            g.model,
		PromptTokens:     int4(resp.PromptTokens),
		CompletionTokens: int4(resp.CompletionTokens),
		Status:           status,
		Error:            code,
	}
	if planID > 0 {
		params.PlanID = pgtype.Int8{Int64: planID, Valid: true}
	}

	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := g.q.InsertAIGeneration(recCtx, params); err != nil {
		// Only the purpose and the generation outcome are logged: never prompts, replies or the
		// database error text.
		g.logger.Error("ai: recording the generation failed",
			"purpose", string(purpose), "status", status, "error", code.String)
	}
}

func int4(n *int) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*n), Valid: true}
}
