package usecase

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type SetProfilePrivacyUseCase interface {
	SetProfilePrivacy(context.Context, int64, bool) error
}

type setProfilePrivacyUseCase struct {
	repo      repository.PrivacyRepository
	metrics   BusinessMetrics
	appLogger logger.Logger
}

func NewSetProfilePrivacyUseCase(repo repository.PrivacyRepository, appLogger logger.Logger, metrics BusinessMetrics) SetProfilePrivacyUseCase {
	if appLogger == nil {
		panic("privacy usecase logger is required")
	}

	return &setProfilePrivacyUseCase{repo: repo, metrics: metrics, appLogger: appLogger}
}

func (u *setProfilePrivacyUseCase) SetProfilePrivacy(ctx context.Context, viewer int64, private bool) (err error) {
	done := traceProfile(ctx, u.appLogger, "profile.privacy", map[string]any{"viewer_id": viewer, "is_private": private})

	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.setProfilePrivacy", err == nil) }()

	if viewer <= 0 {
		return domain.ErrInvalidProfileRequest
	}

	return u.repo.SetProfilePrivacy(ctx, viewer, private)
}
