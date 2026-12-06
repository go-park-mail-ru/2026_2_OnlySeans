package usecase_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/coverage-tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

type accountAvatar struct {
	repository.AvatarRepository
	file *domain.AvatarFile
	err  error
}

func (a accountAvatar) GetAvatar(context.Context, int64) (*domain.AvatarFile, error) {
	return a.file, a.err
}

func TestCurrentAvatarAbsence(t *testing.T) {
	for _, tt := range []struct {
		name    string
		avatar  accountAvatar
		wantErr error
	}{
		{"no image assigned", accountAvatar{err: domain.ErrAvatarNotFound}, nil},
		{"account missing", accountAvatar{err: domain.ErrUserNotFound}, domain.ErrUserNotFound},
		{"assigned image missing in storage", accountAvatar{file: &domain.AvatarFile{Filename: "missing.png"}}, domain.ErrAvatarNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			storage := mocks.NewMockFileStorage(gomock.NewController(t))
			if tt.avatar.file != nil {
				storage.EXPECT().CheckObject(t.Context(), tt.avatar.file.Filename).Return(domain.ErrFileNotFound)
			}
			users := usecase.NewUserUseCase(nil, tt.avatar, storage, nil, nil, metrics.New())
			url, err := users.GetAvatarURL(t.Context(), 1)
			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, url)
		})
	}
}
