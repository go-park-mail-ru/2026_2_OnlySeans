package usecase

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type GetProfileSectionUseCase interface {
	GetProfileSection(context.Context, domain.ProfileSectionRequest) (domain.ProfileSection, error)
}

type getProfileSectionUseCase struct {
	repo      repository.PrivacyRepository
	metrics   BusinessMetrics
	appLogger logger.Logger
}

func NewGetProfileSectionUseCase(repo repository.PrivacyRepository, appLogger logger.Logger, metrics BusinessMetrics) GetProfileSectionUseCase {
	if appLogger == nil {
		panic("privacy usecase logger is required")
	}

	return &getProfileSectionUseCase{repo: repo, metrics: metrics, appLogger: appLogger}
}

func (u *getProfileSectionUseCase) GetProfileSection(ctx context.Context, request domain.ProfileSectionRequest) (_ domain.ProfileSection, err error) {
	viewer, owner := request.ViewerID, request.OwnerID
	section, limit, offset := request.Section, request.Limit, request.Offset

	done := traceProfile(ctx, u.appLogger, "profile.section", map[string]any{"viewer_id": viewer, "owner_id": owner, "limit": limit, "offset": offset})

	defer func() { done(err) }()
	defer func() { u.metrics.RecordBusinessOutcome("user.profileSection", err == nil) }()

	if viewer <= 0 || owner <= 0 || limit < 1 || limit > 100 || offset < 0 {
		return domain.ProfileSection{}, domain.ErrInvalidProfileRequest
	}

	switch section {
	case "favorites", "watched", "watch-later", "ratings", "reviews":
	default:
		return domain.ProfileSection{}, domain.ErrInvalidProfileRequest
	}

	identity, err := u.repo.ProfileIdentity(ctx, owner)
	if err != nil {
		return domain.ProfileSection{}, err
	}

	if identity.IsPrivate && viewer != owner {
		return domain.ProfileSection{}, domain.ErrProfileClosed
	}

	return u.repo.ProfileSection(ctx, request)
}
