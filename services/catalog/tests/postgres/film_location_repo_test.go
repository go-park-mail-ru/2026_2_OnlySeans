package postgres_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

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
