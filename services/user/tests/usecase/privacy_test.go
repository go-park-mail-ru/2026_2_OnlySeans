package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	uc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

func TestPrivacyLogsLevelsWithoutErrorPayload(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		level string
	}{
		{"success", nil, "INFO"},
		{"invalid", domain.ErrInvalidProfileRequest, "INFO"},
		{"failure", errors.New("secret database connection string"), "ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			log, err := logger.NewLogger(&output, logger.LogLevelDebug, "json")
			require.NoError(t, err)
			repo := mocks.NewMockPrivacyRepository(gomock.NewController(t))
			repo.EXPECT().SetProfilePrivacy(gomock.Any(), int64(7), true).Return(tc.err)
			err = uc.NewPrivacyUseCase(repo, metrics.New(), log).SetPrivacy(context.Background(), 7, true)
			require.ErrorIs(t, err, tc.err)
			require.Contains(t, output.String(), `"level":"DEBUG"`)
			require.Contains(t, output.String(), `"level":"`+tc.level+`"`)
			require.NotContains(t, output.String(), "secret database")
		})
	}
}

func TestProfilePrivacyMatrix(t *testing.T) {
	for _, tc := range []struct {
		name    string
		viewer  int64
		private bool
		missing bool
		want    error
	}{
		{"owner public", 7, false, false, nil}, {"owner private", 7, true, false, nil},
		{"visitor public", 8, false, false, nil}, {"visitor private", 8, true, false, domain.ErrProfileClosed},
		{"guest", 0, false, false, domain.ErrInvalidProfileRequest}, {"deleted", 8, false, true, domain.ErrUserNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockPrivacyRepository(gomock.NewController(t))
			ctx := context.Background()

			if tc.viewer > 0 {
				var err error
				if tc.missing {
					err = domain.ErrUserNotFound
				}

				repo.EXPECT().ProfileIdentity(ctx, int64(7)).Return(domain.ProfileIdentity{ID: 7, IsPrivate: tc.private}, err)

				if tc.want == nil {
					repo.EXPECT().ProfileSection(ctx, tc.viewer, int64(7), "reviews", 20, 0).Return(domain.ProfileSection{Total: 1}, nil)
				}
			}

			_, err := uc.NewPrivacyUseCase(repo, metrics.New()).Section(ctx, tc.viewer, 7, "reviews", 20, 0)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestPrivacyValidationAndUpdate(t *testing.T) {
	repo := mocks.NewMockPrivacyRepository(gomock.NewController(t))
	u := uc.NewPrivacyUseCase(repo, metrics.New())

	ctx := context.Background()
	for _, section := range []string{"password", "email", "custom"} {
		_, err := u.Section(ctx, 8, 7, section, 20, 0)
		require.ErrorIs(t, err, domain.ErrInvalidProfileRequest)
	}

	for _, limit := range []int{0, 101} {
		_, err := u.Section(ctx, 8, 7, "reviews", limit, 0)
		require.ErrorIs(t, err, domain.ErrInvalidProfileRequest)
	}

	require.ErrorIs(t, u.SetPrivacy(ctx, 0, true), domain.ErrInvalidProfileRequest)

	for _, private := range []bool{true, false} {
		repo.EXPECT().SetProfilePrivacy(ctx, int64(7), private).Return(nil)
		require.NoError(t, u.SetPrivacy(ctx, 7, private))
	}
}
