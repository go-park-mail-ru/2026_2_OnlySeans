package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/password"
)

type passwordRepo struct {
	repository.UserRepository
	user      domain.User
	updates   int
	updateErr error
}

func (r *passwordRepo) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	if id != r.user.ID {
		return domain.User{}, domain.ErrUserNotFound
	}

	return r.user, nil
}

func (r *passwordRepo) UpdatePassword(_ context.Context, id int64, expected, next string) error {
	if id != r.user.ID || expected != r.user.PasswordHash {
		return domain.ErrPasswordChanged
	}

	r.updates++
	if r.updateErr != nil {
		return r.updateErr
	}

	r.user.PasswordHash = next

	return nil
}

func TestChangePassword(t *testing.T) {
	hasher := &password.BcryptPasswordService{}
	original, err := hasher.Hash("OldPassword7")
	require.NoError(t, err)

	for _, tc := range []struct {
		name      string
		current   string
		next      string
		updateErr error
		wantErr   error
		updates   int
	}{
		{name: "success", current: "OldPassword7", next: "NewPassword8", updates: 1},
		{name: "wrong current", current: "WrongPassword7", next: "NewPassword8", wantErr: domain.ErrWrongPassword},
		{name: "short new", current: "OldPassword7", next: "Short1", wantErr: domain.ErrInvalidPassword},
		{name: "same password", current: "OldPassword7", next: "OldPassword7", wantErr: domain.ErrInvalidPassword},
		{name: "concurrent update", current: "OldPassword7", next: "NewPassword8", updateErr: domain.ErrPasswordChanged, wantErr: domain.ErrPasswordChanged, updates: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &passwordRepo{user: domain.User{ID: 7, PasswordHash: original}, updateErr: tc.updateErr}
			uc := usecase.NewUserUseCase(repo, nil, nil, hasher, nil, nil)
			err := uc.ChangePassword(context.Background(), 7, tc.current, tc.next)
			require.ErrorIs(t, err, tc.wantErr)
			require.Equal(t, tc.updates, repo.updates)

			if tc.wantErr != nil {
				require.Equal(t, original, repo.user.PasswordHash)
				return
			}

			require.NoError(t, hasher.Verify(tc.next, repo.user.PasswordHash))
			require.True(t, errors.Is(hasher.Verify(tc.current, repo.user.PasswordHash), password.ErrPasswordMismatch))
		})
	}
}
