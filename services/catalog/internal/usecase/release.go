package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/releaselimits"
)

const (
	maxReleaseRangeDays = 62
	maxReleaseRange     = maxReleaseRangeDays * 24 * time.Hour
)

type ReleaseUseCase struct {
	repo      repository.ReleaseRepository
	now       func() time.Time
	metrics   BusinessMetrics
	appLogger logger.Logger
}

func (u *ReleaseUseCase) traceNotification(ctx context.Context, operation string, user int64) func(error) {
	fields := map[string]any{"operation": operation, "user_id": user}
	u.appLogger.DebugContext(ctx, "notification operation started", fields)

	return func(err error) {
		switch {
		case err == nil:
			fields["outcome"] = "success"
			u.appLogger.InfoContext(ctx, "notification operation completed", fields)
		case errors.Is(err, domain.ErrUnauthorized), errors.Is(err, domain.ErrInvalidRelease), errors.Is(err, domain.ErrNotificationNotFound), errors.Is(err, domain.ErrReleaseUnavailable):
			fields["outcome"] = "rejected"
			u.appLogger.InfoContext(ctx, "notification operation rejected", fields)
		default:
			fields["outcome"] = "failed"
			u.appLogger.ErrorContext(ctx, "notification operation failed", fields)
		}
	}
}

func NewReleaseUseCase(repo repository.ReleaseRepository, appLogger logger.Logger, observers ...BusinessMetrics) *ReleaseUseCase {
	if appLogger == nil {
		panic("release usecase logger is required")
	}

	usecase := &ReleaseUseCase{
		repo:      repo,
		now:       time.Now,
		appLogger: appLogger,
	}
	if len(observers) > 0 {
		usecase.metrics = observers[0]
	}

	return usecase
}

func ReleasePagination(limit, offset int) (int, int, error) {
	if limit == 0 {
		limit = releaselimits.DefaultLimit
	}

	if limit < releaselimits.MinLimit || limit > releaselimits.MaxLimit || offset < releaselimits.MinOffset {
		return 0, 0, domain.ErrInvalidRelease
	}

	return limit, offset, nil
}

func (u *ReleaseUseCase) List(ctx context.Context, f domain.ReleaseFilter, user int64) ([]domain.Release, int64, error) {
	var err error

	f.Limit, f.Offset, err = ReleasePagination(f.Limit, f.Offset)
	if err != nil {
		return nil, 0, err
	}

	if f.Region != "" && f.Region != domain.ReleaseRegionWorld && f.Region != domain.ReleaseRegionRussia {
		return nil, 0, domain.ErrInvalidRelease
	}

	if f.FilmID < 0 || f.GenreID < 0 || user < 0 {
		return nil, 0, domain.ErrInvalidRelease
	}

	if f.Featured {
		now := u.now().In(domain.ReleaseLocation)
		f.From = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		f.To = f.From.AddDate(0, 0, maxReleaseRangeDays)
	}

	if f.FilmID == 0 && user == 0 && (f.From.IsZero() || f.To.IsZero()) {
		return nil, 0, domain.ErrInvalidRelease
	}

	if f.From.IsZero() != f.To.IsZero() || (!f.From.IsZero() && (!f.To.After(f.From) || f.To.Sub(f.From) > maxReleaseRange)) {
		return nil, 0, domain.ErrInvalidRelease
	}

	items, total, err := u.repo.List(ctx, f, user)
	if err != nil {
		return nil, 0, fmt.Errorf("list releases: %w", err)
	}

	return items, total, nil
}

func (u *ReleaseUseCase) Update(ctx context.Context, id int64, input domain.ReleaseInput) error {
	if id <= 0 {
		return domain.ErrInvalidRelease
	}

	if err := input.Validate(); err != nil {
		return err
	}

	return u.repo.Update(ctx, id, input)
}

func (u *ReleaseUseCase) SetSubscription(ctx context.Context, user, id int64, subscribed bool, requestedDays []int) (err error) {
	done := u.traceNotification(ctx, "subscription.set", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if id <= 0 {
		return domain.ErrInvalidRelease
	}

	var days []int

	if subscribed {
		var err error

		days, err = domain.NormalizeReminderDays(requestedDays)
		if err != nil {
			return err
		}
	}

	replaceReminders := requestedDays != nil

	return u.repo.SetSubscription(ctx, user, id, subscribed, days, replaceReminders)
}

func (u *ReleaseUseCase) Notifications(ctx context.Context, user int64, limit, offset int) (_ []domain.Notification, _ int64, err error) {
	done := u.traceNotification(ctx, "notification.list", user)

	defer func() { done(err) }()

	if user <= 0 {
		return nil, 0, domain.ErrUnauthorized
	}

	limit, offset, err = ReleasePagination(limit, offset)
	if err != nil {
		return nil, 0, err
	}

	return u.repo.Notifications(ctx, user, limit, offset)
}

func (u *ReleaseUseCase) ReadNotification(ctx context.Context, user, id int64) (err error) {
	done := u.traceNotification(ctx, "notification.read", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if id <= 0 {
		return domain.ErrInvalidRelease
	}

	return u.repo.ReadNotification(ctx, user, id)
}

func (u *ReleaseUseCase) ActiveNotifications(ctx context.Context, user int64, limit, offset int) (_ []domain.Notification, _ int64, err error) {
	done := u.traceNotification(ctx, "notification.active", user)

	defer func() { done(err) }()

	if user <= 0 {
		return nil, 0, domain.ErrUnauthorized
	}

	limit, offset, err = ReleasePagination(limit, offset)
	if err != nil {
		return nil, 0, err
	}

	return u.repo.ActiveNotifications(ctx, user, limit, offset, u.now())
}

func (u *ReleaseUseCase) UnreadNotifications(ctx context.Context, user int64) (_ int64, err error) {
	done := u.traceNotification(ctx, "notification.unread", user)

	defer func() { done(err) }()

	if user <= 0 {
		return 0, domain.ErrUnauthorized
	}

	return u.repo.UnreadNotifications(ctx, user, u.now())
}

func (u *ReleaseUseCase) ShowNotification(ctx context.Context, user, id int64) (err error) {
	done := u.traceNotification(ctx, "notification.show", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if id <= 0 {
		return domain.ErrInvalidRelease
	}

	return u.repo.ShowNotification(ctx, user, id, u.now())
}

func (u *ReleaseUseCase) DismissNotification(ctx context.Context, user, id int64) (err error) {
	done := u.traceNotification(ctx, "notification.dismiss", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if id <= 0 {
		return domain.ErrInvalidRelease
	}

	return u.repo.DismissNotification(ctx, user, id, u.now())
}

func (u *ReleaseUseCase) SavePushSubscription(ctx context.Context, user int64, subscription domain.PushSubscription) (err error) {
	done := u.traceNotification(ctx, "push_subscription.save", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if err := subscription.Validate(); err != nil {
		return err
	}

	return u.repo.SavePushSubscription(ctx, user, subscription)
}

func (u *ReleaseUseCase) DeletePushSubscription(ctx context.Context, user int64, endpoint string) (err error) {
	done := u.traceNotification(ctx, "push_subscription.delete", user)

	defer func() { done(err) }()

	if user <= 0 {
		return domain.ErrUnauthorized
	}

	if endpoint == "" || len(endpoint) > domain.MaxPushEndpointLength {
		return domain.ErrInvalidRelease
	}

	return u.repo.DeletePushSubscription(ctx, user, endpoint)
}
