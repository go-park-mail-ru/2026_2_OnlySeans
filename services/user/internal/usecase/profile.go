package usecase

import (
	"context"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
)

type ProfileUseCase interface {
	GetProfile(ctx context.Context, userID int64) (*domain.Profile, error)
}

type profileUseCase struct {
	metrics  BusinessMetrics
	profiles repository.ProfileReader
}

func NewProfileUseCase(profiles repository.ProfileReader, metrics BusinessMetrics) ProfileUseCase {
	return &profileUseCase{
		metrics:  metrics,
		profiles: profiles,
	}
}

func (u *profileUseCase) GetProfile(ctx context.Context, userID int64) (_ *domain.Profile, operationErr error) {
	defer func() {
		u.metrics.RecordBusinessOutcome("user.getProfile", operationErr == nil)
	}()

	profile, err := u.profiles.GetProfile(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}

	if profile == nil {
		return nil, domain.ErrUserNotFound
	}

	return profile, nil
}
