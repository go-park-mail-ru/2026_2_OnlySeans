package usecase

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type PrivacyUseCase interface {
	Identity(context.Context, int64, int64) (domain.ProfileIdentity, error)
	Section(context.Context, int64, int64, string, int, int) (domain.ProfileSection, error)
	SetPrivacy(context.Context, int64, bool) error
}

type privacyUseCase struct {
	repo    repository.PrivacyRepository
	metrics BusinessMetrics
	log     logger.Logger
}

func NewPrivacyUseCase(repo repository.PrivacyRepository, metrics BusinessMetrics, logs ...logger.Logger) PrivacyUseCase {
	u := &privacyUseCase{repo: repo, metrics: metrics}
	if len(logs) > 0 {
		u.log = logs[0]
	}

	return u
}

func (u *privacyUseCase) trace(ctx context.Context, operation string, fields map[string]any) func(error) {
	if u.log == nil {
		return func(error) {}
	}

	u.log.DebugContext(ctx, operation+" started", fields)

	return func(err error) {
		switch {
		case err == nil:
			fields["outcome"] = "success"
			u.log.InfoContext(ctx, operation+" completed", fields)
		case errors.Is(err, domain.ErrProfileClosed):
			fields["outcome"] = "private_profile"
			u.log.InfoContext(ctx, operation+" denied", fields)
		case errors.Is(err, domain.ErrUserNotFound), errors.Is(err, domain.ErrInvalidProfileRequest):
			fields["outcome"] = "invalid_or_missing_profile"
			u.log.InfoContext(ctx, operation+" rejected", fields)
		default:
			fields["outcome"] = "internal_error"
			u.log.ErrorContext(ctx, operation+" failed", fields)
		}
	}
}

func (u *privacyUseCase) Identity(ctx context.Context, viewer, owner int64) (_ domain.ProfileIdentity, err error) {
	done := u.trace(ctx, "profile.identity", map[string]any{"viewer_id": viewer, "owner_id": owner})
	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.profileIdentity", err == nil) }()

	if viewer <= 0 || owner <= 0 {
		return domain.ProfileIdentity{}, domain.ErrInvalidProfileRequest
	}

	return u.repo.ProfileIdentity(ctx, owner)
}

func (u *privacyUseCase) Section(ctx context.Context, viewer, owner int64, section string, limit, offset int) (_ domain.ProfileSection, err error) {
	done := u.trace(ctx, "profile.section", map[string]any{"viewer_id": viewer, "owner_id": owner, "limit": limit, "offset": offset})
	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.profileSection", err == nil) }()

	if limit < 1 || limit > 100 || offset < 0 {
		return domain.ProfileSection{}, domain.ErrInvalidProfileRequest
	}

	switch section {
	case "favorites", "watched", "watch-later", "ratings", "reviews":
	default:
		return domain.ProfileSection{}, domain.ErrInvalidProfileRequest
	}

	identity, err := u.Identity(ctx, viewer, owner)
	if err != nil {
		return domain.ProfileSection{}, err
	}

	if identity.IsPrivate && viewer != owner {
		return domain.ProfileSection{}, domain.ErrProfileClosed
	}

	return u.repo.ProfileSection(ctx, viewer, owner, section, limit, offset)
}

func (u *privacyUseCase) SetPrivacy(ctx context.Context, viewer int64, private bool) (err error) {
	done := u.trace(ctx, "profile.privacy", map[string]any{"viewer_id": viewer, "is_private": private})
	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.setProfilePrivacy", err == nil) }()

	if viewer <= 0 {
		return domain.ErrInvalidProfileRequest
	}

	return u.repo.SetProfilePrivacy(ctx, viewer, private)
}
