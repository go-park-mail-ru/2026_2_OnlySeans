package usecase

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	pushPollInterval = 5 * time.Second
	pushBatchSize    = 50
	pushSendTimeout  = 12 * time.Second
	pushMaxTTL       = 10 * time.Hour
)

type PushJobRepository interface {
	ClaimPushJob(context.Context, time.Time) (domain.PushJob, bool, error)
	RefreshPushJob(context.Context, domain.PushJob, time.Time) (domain.PushJob, bool, error)
	PendingPushRetries(context.Context, time.Time) (int64, error)
	FinishPushJob(context.Context, domain.PushJob, int, bool, bool, bool, time.Time, time.Time) error
}

type PushSender interface {
	Send(context.Context, domain.PushJob, int) (int, time.Duration, error)
}

type PushWorker struct {
	repo     PushJobRepository
	sender   PushSender
	now      func() time.Time
	observer storage.ExternalObserver
}

func NewPushWorker(repo PushJobRepository, sender PushSender, observers ...storage.ExternalObserver) *PushWorker {
	worker := &PushWorker{repo: repo, sender: sender, now: time.Now}
	if len(observers) > 0 {
		worker.observer = observers[0]
	}

	return worker
}

func (w *PushWorker) ProcessOne(ctx context.Context) (bool, error) {
	return w.processOne(ctx, nil)
}

func (w *PushWorker) processOne(ctx context.Context, appLogger logger.Logger) (bool, error) {
	if appLogger != nil {
		appLogger.DebugContext(ctx, "push queue poll started", nil)
	}
	job, found, err := w.repo.ClaimPushJob(ctx, w.now())
	if err != nil || !found {
		return false, err
	}

	now := w.now()

	job, ready, err := w.repo.RefreshPushJob(ctx, job, now)
	if err != nil {
		return true, err
	}

	if !ready {
		return true, w.repo.FinishPushJob(ctx, job, 0, false, true, false, now, now)
	}

	ttl := int(job.ValidUntil.Sub(now) / time.Second)
	if ttl > int(pushMaxTTL/time.Second) {
		ttl = int(pushMaxTTL / time.Second)
	}

	if ttl <= 0 {
		return true, w.repo.FinishPushJob(ctx, job, 0, false, true, false, now, now)
	}

	sendCtx, cancel := context.WithTimeout(ctx, pushSendTimeout)
	if appLogger != nil {
		appLogger.InfoContext(ctx, "push attempt started", map[string]any{
			"notification_id": job.NotificationID, "job_id": job.ID, "attempt": job.Attempts,
		})
	}

	started := time.Now()
	status, retryAfter, sendErr := w.sender.Send(sendCtx, job, ttl)

	cancel()

	now = w.now()
	delivered := sendErr == nil && status >= 200 && status < 300
	if appLogger != nil && sendErr != nil {
		appLogger.ErrorContext(ctx, "push transport failed", map[string]any{"job_id": job.ID, "attempt": job.Attempts})
	}
	invalid := sendErr == nil && (status == 404 || status == 410)
	retry := sendErr != nil || status == 429 || status == 408 || status >= 500
	terminal := !delivered && (!retry || job.Attempts >= domain.MaxPushAttempts)

	if w.observer != nil {
		outcome := "rejected"

		switch {
		case delivered:
			outcome = "accepted"
		case invalid:
			outcome = "invalid_subscription"
		case sendErr != nil:
			outcome = "transport_error"
		case retry:
			outcome = "retryable"
		}

		w.observer.ObserveExternal("web_push", "send", outcome, time.Since(started))
	}

	backoff := time.Minute
	for attempt := 1; attempt < job.Attempts && backoff < time.Hour; attempt++ {
		backoff *= 2
	}

	if backoff > time.Hour {
		backoff = time.Hour
	}

	if retryAfter > backoff {
		backoff = retryAfter
	}

	next := now.Add(backoff)
	if !next.Before(job.ValidUntil) && !delivered {
		terminal = true
	}

	err = w.repo.FinishPushJob(ctx, job, status, delivered, terminal, invalid, now, next)
	if appLogger != nil {
		appLogger.InfoContext(ctx, "push attempt completed", map[string]any{
			"notification_id": job.NotificationID, "job_id": job.ID, "attempt": job.Attempts,
			"status": status, "accepted": delivered, "cancelled": terminal, "state_saved": err == nil,
		})
	}

	return true, err
}

func (w *PushWorker) Run(ctx context.Context, appLogger logger.Logger) {
	ticker := time.NewTicker(pushPollInterval)
	defer ticker.Stop()

	for {
		for range pushBatchSize {
			processed, err := w.processOne(ctx, appLogger)
			if err != nil {
				if ctx.Err() == nil && appLogger != nil {
					appLogger.ErrorContext(ctx, "push queue processing failed", nil)
				}

				break
			}

			if !processed {
				break
			}
		}

		if observer, ok := w.observer.(interface{ SetPushPendingRetries(int64) }); ok {
			pending, err := w.repo.PendingPushRetries(ctx, w.now())
			if err == nil {
				observer.SetPushPendingRetries(pending)
			} else if appLogger != nil && ctx.Err() == nil {
				appLogger.ErrorContext(ctx, "push retry queue measurement failed", nil)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
