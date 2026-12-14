package usecase

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	releaseReminderInterval = time.Minute
	releaseReminderTimeout  = 15 * time.Second
)

func (u *ReleaseUseCase) RunReminders(ctx context.Context, appLogger logger.Logger) {
	tick := time.NewTicker(releaseReminderInterval)
	defer tick.Stop()

	for {
		if appLogger != nil {
			appLogger.DebugContext(ctx, "release reminder batch started", nil)
		}
		batchCtx, cancel := context.WithTimeout(ctx, releaseReminderTimeout)
		count, err := u.repo.DeliverReminders(batchCtx, u.now())

		cancel()

		if u.metrics != nil {
			u.metrics.RecordBusinessOutcome("catalog.releaseReminderBatch", err == nil)

			for range count {
				u.metrics.RecordBusinessOutcome("catalog.releaseReminderCreated", true)
			}
		}

		if err != nil && ctx.Err() == nil && appLogger != nil {
			appLogger.ErrorContext(ctx, "release reminders failed", nil)
		}

		if count > 0 && appLogger != nil {
			appLogger.InfoContext(ctx, "release reminders delivered", map[string]any{"count": count})
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
