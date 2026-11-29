package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	passwordutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/password"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/utils"
)

// ChangePassword verifies the current password and updates only the hash that was verified.
func (u *userUseCase) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if err := utils.ValidatePasswordLength(current); err != nil {
		return domain.ErrWrongPassword
	}
	if err := utils.ValidatePassword(next); err != nil {
		return domain.ErrInvalidPassword
	}
	if current == next {
		return domain.ErrInvalidPassword
	}
	user, err := u.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("read password owner: %w", err)
	}
	if err := u.passwordHasher.Verify(current, user.PasswordHash); err != nil {
		if errors.Is(err, passwordutil.ErrPasswordMismatch) {
			return domain.ErrWrongPassword
		}
		return fmt.Errorf("verify current password: %w", err)
	}
	hash, err := u.passwordHasher.Hash(next)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	return u.userRepo.UpdatePassword(ctx, userID, user.PasswordHash, hash)
}
