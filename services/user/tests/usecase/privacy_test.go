package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	uc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

func TestPrivacyConstructorRequiresLogger(t *testing.T) {
	require.PanicsWithValue(t, "privacy usecase logger is required", func() {
		uc.NewGetProfileIdentityUseCase(nil, nil, metrics.New())
	})
	require.PanicsWithValue(t, "privacy usecase logger is required", func() {
		uc.NewGetProfileSectionUseCase(nil, nil, metrics.New())
	})
	require.PanicsWithValue(t, "privacy usecase logger is required", func() {
		uc.NewSetProfilePrivacyUseCase(nil, nil, metrics.New())
	})
}

func TestProfileIdentityAccess(t *testing.T) {
	for _, tc := range []struct {
		name          string
		viewer, owner int64
		private       bool
		want          error
	}{
		{"public visitor", 8, 7, false, nil},
		{"private visitor identity", 8, 7, true, nil},
		{"guest", 0, 7, false, domain.ErrInvalidProfileRequest},
		{"invalid owner", 8, 0, false, domain.ErrInvalidProfileRequest},
		{"missing owner", 8, 7, false, domain.ErrUserNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockPrivacyRepository(gomock.NewController(t))

			expected := domain.ProfileIdentity{ID: tc.owner, IsPrivate: tc.private}
			if tc.viewer > 0 && tc.owner > 0 {
				repo.EXPECT().ProfileIdentity(gomock.Any(), tc.owner).Return(expected, tc.want)
			}

			identity, err := uc.NewGetProfileIdentityUseCase(repo, testutil.DiscardLogger(), metrics.New()).GetProfileIdentity(t.Context(), tc.viewer, tc.owner)
			require.ErrorIs(t, err, tc.want)

			if tc.want == nil {
				require.Equal(t, expected, identity)
			}
		})
	}
}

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
			err = uc.NewSetProfilePrivacyUseCase(repo, log, metrics.New()).SetProfilePrivacy(context.Background(), 7, true)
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
					repo.EXPECT().ProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: tc.viewer, OwnerID: int64(7), Section: "reviews", Limit: 20, Offset: 0}).Return(domain.ProfileSection{Total: 1}, nil)
				}
			}

			_, err := uc.NewGetProfileSectionUseCase(repo, testutil.DiscardLogger(), metrics.New()).GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: tc.viewer, OwnerID: 7, Section: "reviews", Limit: 20, Offset: 0})
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestPrivacyValidationAndUpdate(t *testing.T) {
	repo := mocks.NewMockPrivacyRepository(gomock.NewController(t))
	sections := uc.NewGetProfileSectionUseCase(repo, testutil.DiscardLogger(), metrics.New())
	privacy := uc.NewSetProfilePrivacyUseCase(repo, testutil.DiscardLogger(), metrics.New())

	ctx := context.Background()
	for _, section := range []string{"password", "email", "custom"} {
		_, err := sections.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: 8, OwnerID: 7, Section: section, Limit: 20, Offset: 0})
		require.ErrorIs(t, err, domain.ErrInvalidProfileRequest)
	}

	for _, limit := range []int{0, 101} {
		_, err := sections.GetProfileSection(ctx, domain.ProfileSectionRequest{ViewerID: 8, OwnerID: 7, Section: "reviews", Limit: limit, Offset: 0})
		require.ErrorIs(t, err, domain.ErrInvalidProfileRequest)
	}

	require.ErrorIs(t, privacy.SetProfilePrivacy(ctx, 0, true), domain.ErrInvalidProfileRequest)

	for _, private := range []bool{true, false} {
		repo.EXPECT().SetProfilePrivacy(ctx, int64(7), private).Return(nil)
		require.NoError(t, privacy.SetProfilePrivacy(ctx, 7, private))
	}
}
