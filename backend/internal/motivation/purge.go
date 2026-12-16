package motivation

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// PurgeExpiredDrafts deletes report drafts past their expiry. Reads only hide an expired draft; this
// job is the one place that removes it.
func (s *Service) PurgeExpiredDrafts(ctx context.Context) (int64, error) {
	return s.q.PurgeExpiredReportDrafts(ctx, pgtype.Timestamptz{Time: s.now(), Valid: true})
}

// RunPurgeLoop purges once at start and then every interval until ctx is cancelled.
func (s *Service) RunPurgeLoop(ctx context.Context, logger *slog.Logger, every time.Duration) {
	if every <= 0 {
		logger.Error("draft purge disabled: non-positive interval", slog.Duration("interval", every))
		return
	}
	run := func() {
		n, err := s.PurgeExpiredDrafts(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("draft purge failed", slog.String("error", err.Error()))
			return
		}
		if n > 0 {
			logger.Info("purged expired report drafts", slog.Int64("count", n))
		}
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
