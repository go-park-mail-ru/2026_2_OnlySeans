package usecase

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type GetProfileIdentityUseCase interface {
	GetProfileIdentity(context.Context, int64, int64) (domain.ProfileIdentity, error)
}

type getProfileIdentityUseCase struct {
	repo      repository.PrivacyRepository
	metrics   BusinessMetrics
	appLogger logger.Logger
}

func NewGetProfileIdentityUseCase(repo repository.PrivacyRepository, appLogger logger.Logger, metrics BusinessMetrics) GetProfileIdentityUseCase {
	if appLogger == nil {
		panic("privacy usecase logger is required")
	}

	return &getProfileIdentityUseCase{repo: repo, metrics: metrics, appLogger: appLogger}
}

func (u *getProfileIdentityUseCase) GetProfileIdentity(ctx context.Context, viewer, owner int64) (_ domain.ProfileIdentity, err error) {
	done := traceProfile(ctx, u.appLogger, "profile.identity", map[string]any{"viewer_id": viewer, "owner_id": owner})

	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.profileIdentity", err == nil) }()

	if viewer <= 0 || owner <= 0 {
		return domain.ProfileIdentity{}, domain.ErrInvalidProfileRequest
	}

	return u.repo.ProfileIdentity(ctx, owner)
}
