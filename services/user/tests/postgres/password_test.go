package postgres_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
)

func TestUpdatePasswordChecksPreviousHash(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed int64
		wantErr error
	}{
		{name: "updated", changed: 1},
		{name: "concurrent change", changed: 0, wantErr: domain.ErrPasswordChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newPostgresUserRepo(t)
			mock.ExpectExec("UPDATE account SET password_hash = \\$3").
				WithArgs(int64(7), "verified-hash", "new-hash").
				WillReturnResult(sqlmock.NewResult(0, tc.changed))
			require.ErrorIs(t, repo.UpdatePassword(context.Background(), 7, "verified-hash", "new-hash"), tc.wantErr)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
