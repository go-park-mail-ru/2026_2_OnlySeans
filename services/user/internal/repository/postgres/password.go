package postgres

import (
	"context"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
)

func (r *PostgresUserRepo) UpdatePassword(ctx context.Context, userID int64, expectedHash, nextHash string) (operationErr error) {
	operation := r.operations.Start(ctx, "postgres", "account.change_password", map[string]any{"user_id": userID})

	defer func() { operation.Finish(operationErr) }()

	result, err := r.db.ExecContext(ctx, `
        UPDATE account SET password_hash = $3
        WHERE id = $1 AND password_hash = $2 AND deleted_at IS NULL`, userID, expectedHash, nextHash)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read changed password count: %w", err)
	}

	if changed == 0 {
		return domain.ErrPasswordChanged
	}

	return nil
}
