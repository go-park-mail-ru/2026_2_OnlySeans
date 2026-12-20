package postgres_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestFilmLocationRepoRejectsNilDatabase(t *testing.T) {
	repo, err := postgres.NewFilmLocationRepo(nil, testutil.DiscardLogger())

	require.EqualError(t, err, "film location database is nil")
	require.Nil(t, repo)
}

func TestFilmLocationRepoLogsRowsCloseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var logs bytes.Buffer
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelDebug, "json")
	require.NoError(t, err)
	repo, err := postgres.NewFilmLocationRepo(db, appLogger)
	require.NoError(t, err)

	rows := sqlmock.NewRows([]string{"id"}).
		AddRow(1).
		CloseError(errors.New("close failed"))
	mock.ExpectQuery("FROM film_location ORDER BY id").WithArgs(int32(10), int64(20)).
		WillReturnRows(rows).RowsWillBeClosed()

	_, err = repo.ListMapAllLocations(logger.ContextWithRequestID(t.Context(), "maps-test"), 10, 20)
	require.ErrorContains(t, err, "destination arguments")
	require.NoError(t, mock.ExpectationsWereMet())
	require.Contains(t, logs.String(), "close film location rows failed")
	require.Contains(t, logs.String(), `"error":"close failed"`)
	require.Contains(t, logs.String(), "film_location.list_map")
	require.Contains(t, logs.String(), "maps-test")
}

func TestFilmLocationRepoLogsRowsIterationError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	var logs bytes.Buffer
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelInfo, "json")
	require.NoError(t, err)
	repo, err := postgres.NewFilmLocationRepo(db, appLogger)
	require.NoError(t, err)

	iterationErr := errors.New("iteration failed")
	rows := sqlmock.NewRows([]string{"id"}).AddRow(1).RowError(0, iterationErr)
	mock.ExpectQuery("FROM film_location ORDER BY id").WithArgs(int32(10), int64(20)).
		WillReturnRows(rows).RowsWillBeClosed()

	_, err = repo.ListMapAllLocations(logger.ContextWithRequestID(t.Context(), "maps-test"), 10, 20)
	require.ErrorIs(t, err, iterationErr)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Contains(t, logs.String(), "iterate film location rows failed")
	require.Contains(t, logs.String(), `"stage":"iterate_rows"`)
	require.Contains(t, logs.String(), `"level":"ERROR"`)
	require.Contains(t, logs.String(), "maps-test")
	require.NotContains(t, logs.String(), "map film locations loaded")
}

func TestFilmLocationRepoLogsCreateOnlyAfterCommit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		commitErr error
	}{
		{name: "committed"},
		{name: "commit failed", commitErr: errors.New("commit failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })

			var logs bytes.Buffer
			appLogger, err := logger.NewLogger(&logs, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			repo, err := postgres.NewFilmLocationRepo(db, appLogger)
			require.NoError(t, err)

			mock.ExpectBegin()
			mock.ExpectQuery("INSERT INTO film_location").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
			mock.ExpectQuery("FROM film_location WHERE id").WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{
				"id", "film_id", "name", "kind", "description", "address", "photos", "latitude", "longitude", "sort_order",
				"film_title", "film_year", "genres", "category", "visitable", "country",
			}).AddRow(42, 7, "Place", "filming", "", "", `[]`, nil, nil, 0, "Film", 2020, `[]`, "", false, ""))
			mock.ExpectCommit().WillReturnError(tc.commitErr)

			location, err := repo.CreateFilmLocation(t.Context(), domain.FilmLocation{
				FilmID: 7,
				Name:   "Place",
			})
			require.NoError(t, mock.ExpectationsWereMet())

			if tc.commitErr != nil {
				require.ErrorIs(t, err, tc.commitErr)
				require.Nil(t, location)
				require.NotContains(t, logs.String(), "film location created")
				require.Contains(t, logs.String(), `"stage":"commit"`)

				return
			}

			require.NoError(t, err)
			require.EqualValues(t, 42, location.ID)
			require.Contains(t, logs.String(), "film location created")
			require.Contains(t, logs.String(), `"location_id":42`)
			require.Contains(t, logs.String(), `"photo_count":0`)
		})
	}
}
