package reviews_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
)

func TestPostgresReviewRepoRedactsPrivateAuthor(t *testing.T) {
	repo, mock := newPostgresReviewRepo(t)
	created := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`FROM review\s+WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(domain.ReviewID(5)).
		WillReturnRows(sqlmock.NewRows(reviewColumns).
			AddRow(5, 0, 42, "Review", "Content", false, 1, created, created, "Анонимный пользователь"))

	got, err := repo.GetByID(context.Background(), 5)
	require.NoError(t, err)
	require.Equal(t, int64(0), int64(got.AuthorID))
	require.Equal(t, "Анонимный пользователь", got.AuthorUsername)
}

func TestPostgresReviewRepoKeepsPublicAuthor(t *testing.T) {
	repo, mock := newPostgresReviewRepo(t)
	created := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(`FROM review\s+WHERE id = \$1 AND deleted_at IS NULL`).
		WithArgs(domain.ReviewID(5)).
		WillReturnRows(sqlmock.NewRows(reviewColumns).
			AddRow(5, 7, 42, "Review", "Content", false, 1, created, created, "anna"))

	got, err := repo.GetByID(context.Background(), 5)
	require.NoError(t, err)
	require.Equal(t, int64(7), int64(got.AuthorID))
	require.Equal(t, "anna", got.AuthorUsername)
}
