package usecase

import (
	"context"
	"time"
)

const (
	releaseReminderInterval = time.Minute
	releaseReminderTimeout  = 15 * time.Second
)

func (u *ReleaseUseCase) RunReminders(ctx context.Context) {
	tick := time.NewTicker(releaseReminderInterval)
	defer tick.Stop()

	for {
		u.appLogger.DebugContext(ctx, "release reminder batch started", nil)
		batchCtx, cancel := context.WithTimeout(ctx, releaseReminderTimeout)
		count, err := u.repo.DeliverReminders(batchCtx, u.now())

		cancel()

		if u.metrics != nil {
			u.metrics.RecordBusinessOutcome("catalog.releaseReminderBatch", err == nil)

			for range count {
				u.metrics.RecordBusinessOutcome("catalog.releaseReminderCreated", true)
			}
		}

		if err != nil && ctx.Err() == nil {
			u.appLogger.ErrorContext(ctx, "release reminders failed", nil)
		}

		if count > 0 {
			u.appLogger.InfoContext(ctx, "release reminders delivered", map[string]any{"count": count})
		}

		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
