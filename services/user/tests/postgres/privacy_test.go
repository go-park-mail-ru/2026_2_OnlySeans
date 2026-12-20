package postgres_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	pg "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository/postgres"
)

func TestPrivacyRepositoryClosedDoesNotReadSections(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, db.Close()) })

	repo := pg.NewProfileRepo(db, nil)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT is_private FROM account").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"is_private"}).AddRow(true))
	mock.ExpectRollback()

	_, err = repo.ProfileSection(context.Background(), domain.ProfileSectionRequest{ViewerID: 8, OwnerID: 7, Section: "reviews", Limit: 20, Offset: 0})
	require.ErrorIs(t, err, domain.ErrProfileClosed)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPrivacyRepositoryIdentityAndUpdate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { mock.ExpectClose(); require.NoError(t, db.Close()) })

	repo := pg.NewProfileRepo(db, nil)
	ctx := context.Background()

	mock.ExpectQuery("SELECT a.id, a.username").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "username", "avatar", "is_private"}).AddRow(7, "anna", nil, true))

	identity, err := repo.ProfileIdentity(ctx, 7)
	require.NoError(t, err)
	require.True(t, identity.IsPrivate)
	mock.ExpectExec("UPDATE account SET is_private").WithArgs(int64(7), false).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.SetProfilePrivacy(ctx, 7, false))
	mock.ExpectQuery("SELECT a.id, a.username").WithArgs(int64(9)).WillReturnError(sql.ErrNoRows)

	_, err = repo.ProfileIdentity(ctx, 9)
	require.ErrorIs(t, err, domain.ErrUserNotFound)
	mock.ExpectExec("UPDATE account SET is_private").WithArgs(int64(9), true).WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorIs(t, repo.SetProfilePrivacy(ctx, 9, true), domain.ErrUserNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}
