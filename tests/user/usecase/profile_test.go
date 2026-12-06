package usecase_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/coverage-tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	uc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

func TestGetProfileUseCase(t *testing.T) {
	failure := errors.New("storage unavailable")
	for _, tc := range []struct {
		name             string
		user             int64
		profile          *domain.Profile
		repoErr, wantErr error
	}{
		{
			name: "success",
			user: 7,
			profile: &domain.Profile{
				User: domain.User{
					ID: 7,
				},
				Reviews: 3,
			},
		},
		{
			name:    "not found",
			user:    7,
			repoErr: domain.ErrUserNotFound,
			wantErr: domain.ErrUserNotFound,
		},
		{
			name:    "nil result",
			user:    7,
			wantErr: domain.ErrUserNotFound,
		},
		{
			name:    "database failure",
			user:    7,
			repoErr: failure,
			wantErr: failure,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mocks.NewMockProfileReader(ctrl)

			if tc.user > 0 {
				repo.EXPECT().GetProfile(t.Context(), tc.user).Return(tc.profile, tc.repoErr)
			}

			usecase := uc.NewProfileUseCase(repo, metrics.New())
			result, err := usecase.GetProfile(t.Context(), tc.user)
			require.ErrorIs(t, err, tc.wantErr)

			if err != nil {
				require.Nil(t, result)
			} else {
				require.Equal(t, tc.profile, result)
			}
		})
	}
}
