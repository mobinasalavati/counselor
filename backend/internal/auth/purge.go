package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// PurgeExpiredSessions deletes expired counselor and student sessions (indexed by expires_at, migration 00007).
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	c, err := s.q.DeleteExpiredCounselorSessions(ctx)
	if err != nil {
		return 0, fmt.Errorf("purge counselor sessions: %w", err)
	}
	st, err := s.q.DeleteExpiredStudentSessions(ctx)
	if err != nil {
		return c, fmt.Errorf("purge student sessions: %w", err)
	}
	return c + st, nil
}

// RunPurgeLoop purges once immediately and then every interval until ctx is cancelled.
func (s *Service) RunPurgeLoop(ctx context.Context, logger *slog.Logger, every time.Duration) {
	if every <= 0 { // time.NewTicker panics on a non-positive interval
		logger.Error("session purge disabled: non-positive interval", slog.Duration("interval", every))
		return
	}
	run := func() {
		n, err := s.PurgeExpiredSessions(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("session purge failed", slog.String("error", err.Error()))
			return
		}
		if n > 0 {
			logger.Info("purged expired sessions", slog.Int64("count", n))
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
