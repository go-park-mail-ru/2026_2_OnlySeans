package postgres_test

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

type mockArrayConverter struct{}

func (mockArrayConverter) ConvertValue(value any) (driver.Value, error) {
	switch values := value.(type) {
	case []int64:
		return fmt.Sprint(values), nil
	default:
		return driver.DefaultParameterConverter.ConvertValue(value)
	}
}

func newReleaseRepo(t *testing.T) (*postgres.ReleaseRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.ValueConverterOption(mockArrayConverter{}))
	require.NoError(t, err)
	t.Cleanup(func() {
		mock.ExpectClose()
		require.NoError(t, db.Close())
		require.NoError(t, mock.ExpectationsWereMet())
	})
	return postgres.NewReleaseRepo(db, nil), mock
}

func TestReleaseRepoListsCalendarAndFilmGenres(t *testing.T) {
	repo, mock := newReleaseRepo(t)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	release := from.AddDate(0, 0, 5)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM film f`).
		WithArgs("2026-12-01", "2027-01-01", 0, 3, 7, true).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(9))
	mock.ExpectQuery(`SELECT f.world_premiere_date,f.russia_premiere_date.*LIMIT \$7 OFFSET \$8`).
		WithArgs("2026-12-01", "2027-01-01", 0, 3, 7, true, 1, 2).
		WillReturnRows(sqlmock.NewRows([]string{
			"world", "russia", "id", "title", "original_title", "type", "year", "duration",
			"age", "description", "poster", "trailer", "poster_key",
		}).AddRow(release, nil, 42, "Film", nil, "movie", 2026, nil, 12, nil, nil, nil, nil)).
		RowsWillBeClosed()
	mock.ExpectQuery(`FROM film_genre AS fg`).WithArgs([]int64{42}).
		WillReturnRows(sqlmock.NewRows([]string{"film_id", "id", "name", "slug"}).AddRow(42, 3, "Drama", "drama"))
	mock.ExpectCommit()

	items, total, err := repo.List(t.Context(), domain.ReleaseFilter{
		Region: domain.ReleaseRegionWorld, From: from, To: to, GenreID: 3, Limit: 1, Offset: 2,
	}, 7)
	require.NoError(t, err)
	require.EqualValues(t, 9, total)
	item := requireSingleRelease(t, items)
	require.Equal(t, &release, item.WorldPremiereDate)
	require.Nil(t, item.RussiaPremiereDate)
	require.Equal(t, []domain.Genre{{ID: 3, Name: "Drama", Slug: "drama"}}, item.Film.Genres)
}

func requireSingleRelease(t *testing.T, items []domain.Release) domain.Release {
	t.Helper()
	require.Len(t, items, 1)
	return items[0]
}

func TestReleaseRepoMissingFilmAndPartialUpdate(t *testing.T) {
	repo, mock := newReleaseRepo(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM film WHERE id=\$1`).WithArgs(42).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	_, _, err := repo.List(t.Context(), domain.ReleaseFilter{FilmID: 42}, 0)
	require.ErrorIs(t, err, domain.ErrFilmNotFound)

	input := domain.ReleaseInput{RussiaPremiereDateSet: true}
	mock.ExpectExec(`UPDATE film SET`).WithArgs(42, false, nil, true, nil).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.Update(t.Context(), 42, input))
	mock.ExpectExec(`UPDATE film SET`).WithArgs(42, false, nil, true, nil).WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorIs(t, repo.Update(t.Context(), 42, input), domain.ErrFilmNotFound)
	mock.ExpectExec(`UPDATE film SET`).WithArgs(42, false, nil, true, nil).WillReturnError(&pgconn.PgError{Code: "23514"})
	require.ErrorIs(t, repo.Update(t.Context(), 42, input), domain.ErrInvalidRelease)
}

func TestReleaseRepoSubscriptionsRespectAvailabilityAndAreIdempotent(t *testing.T) {
	for _, tc := range []struct {
		name       string
		available  bool
		subscribed bool
		want       error
	}{
		{name: "new subscription", available: true},
		{name: "existing subscription survives a date change", subscribed: true},
		{name: "unavailable premiere", want: domain.ErrReleaseUnavailable},
		{name: "missing film", want: domain.ErrFilmNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newReleaseRepo(t)
			mock.ExpectBegin()
			availability := mock.ExpectQuery(`SELECT COALESCE\(russia_premiere_date.*FOR SHARE`).WithArgs(42)
			if tc.want == domain.ErrFilmNotFound {
				availability.WillReturnError(sql.ErrNoRows)
			} else {
				availability.WillReturnRows(sqlmock.NewRows([]string{"available"}).AddRow(tc.available))
				mock.ExpectQuery(`SELECT EXISTS .*release_subscription`).WithArgs(7, 42).
					WillReturnRows(sqlmock.NewRows([]string{"subscribed"}).AddRow(tc.subscribed))
			}
			if tc.want == nil {
				if !tc.subscribed {
					mock.ExpectExec(`INSERT INTO release_subscription.*ON CONFLICT DO NOTHING`).
						WithArgs(7, 42).WillReturnResult(sqlmock.NewResult(0, 1))
				}
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			require.ErrorIs(t, repo.SetSubscription(t.Context(), 7, 42, true), tc.want)
		})
	}

	repo, mock := newReleaseRepo(t)
	mock.ExpectExec(`DELETE FROM release_subscription`).WithArgs(7, 42).WillReturnResult(sqlmock.NewResult(0, 0))
	require.NoError(t, repo.SetSubscription(t.Context(), 7, 42, false))
}

func TestReleaseRepoDeliversAndReadsOnlyOwnedNotifications(t *testing.T) {
	repo, mock := newReleaseRepo(t)
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	mock.ExpectExec(`WITH due AS MATERIALIZED .*INSERT INTO notification.*ON CONFLICT`).
		WithArgs(now, 500).WillReturnResult(sqlmock.NewResult(0, 2))
	delivered, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	require.EqualValues(t, 2, delivered)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM notification WHERE account_id=\$1`).WithArgs(7).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`FROM notification WHERE account_id=\$1 ORDER BY created_at DESC,id DESC`).WithArgs(7, 1, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "message", "is_read", "created_at", "film_id", "type"}).
			AddRow(9, "Premiere", false, now, 42, "release_reminder")).RowsWillBeClosed()
	mock.ExpectCommit()
	items, total, err := repo.Notifications(t.Context(), 7, 1, 0)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, items, 1)
	require.EqualValues(t, 9, items[0].ID)
	require.False(t, items[0].IsRead)
	require.EqualValues(t, 42, *items[0].FilmID)

	mock.ExpectExec(`UPDATE notification SET is_read=true WHERE id=\$1 AND account_id=\$2`).
		WithArgs(9, 7).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, repo.ReadNotification(t.Context(), 7, 9))
	mock.ExpectExec(`UPDATE notification SET is_read=true WHERE id=\$1 AND account_id=\$2`).
		WithArgs(9, 8).WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorIs(t, repo.ReadNotification(t.Context(), 8, 9), domain.ErrNotificationNotFound)
}
