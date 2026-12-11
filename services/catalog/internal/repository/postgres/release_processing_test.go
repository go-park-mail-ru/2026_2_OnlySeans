package postgres

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

func closeReleaseMockDB(t *testing.T, db *sql.DB, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectClose()
	require.NoError(t, db.Close())
}

func TestPrepareReminderHandlesFilmReadErrors(t *testing.T) {
	readError := errors.New("film read failed")
	for _, tt := range []struct {
		name string
		err  error
		want error
	}{
		{name: "deleted film is skipped", err: sql.ErrNoRows},
		{name: "wrapped missing film is skipped", err: fmt.Errorf("film: %w", sql.ErrNoRows)},
		{name: "database error is preserved", err: readError, want: readError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()

			require.NoError(t, err)
			defer closeReleaseMockDB(t, db, mock)

			mock.ExpectBegin()

			tx, err := db.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT title[\s\S]*FOR UPDATE`).
				WithArgs(int64(7)).WillReturnError(tt.err)
			_, _, ready, err := NewReleaseRepo(db, nil).prepareReminder(t.Context(), tx,
				domain.ReleaseReminderCandidate{AccountID: 42, FilmID: 7, ReleaseRevision: 2}, time.Now())
			require.ErrorIs(t, err, tt.want)
			require.False(t, ready)
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestLockReminderFilmRefreshesCandidate(t *testing.T) {
	db, mock, err := sqlmock.New()

	require.NoError(t, err)
	defer closeReleaseMockDB(t, db, mock)

	mock.ExpectBegin()

	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)

	premiere := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT title, world_premiere_date, russia_premiere_date, release_revision[\s\S]*FOR UPDATE`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"title", "world", "russia", "revision"}).
			AddRow("Updated title", premiere, nil, int64(3)))

	original := domain.ReleaseReminderCandidate{AccountID: 42, FilmID: 7, Title: "Old title", ReleaseRevision: 2}
	current, err := NewReleaseRepo(db, nil).lockReminderFilm(t.Context(), tx, original)
	require.NoError(t, err)
	require.Equal(t, "Updated title", current.Title)
	require.EqualValues(t, 3, current.ReleaseRevision)
	require.EqualValues(t, 42, current.AccountID)
	require.NotNil(t, current.WorldPremiereDate)
	require.Equal(t, premiere, *current.WorldPremiereDate)
	require.Nil(t, current.RussiaPremiereDate)
	require.Equal(t, "Old title", original.Title)
	mock.ExpectQuery(`SELECT title[\s\S]*FOR UPDATE`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"title", "world", "russia", "revision"}))

	_, err = NewReleaseRepo(db, nil).lockReminderFilm(t.Context(), tx, original)
	require.ErrorIs(t, err, sql.ErrNoRows)
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefreshReminderSubscriptionReplacesStaleDays(t *testing.T) {
	db, mock, err := sqlmock.New()

	require.NoError(t, err)
	defer closeReleaseMockDB(t, db, mock)

	mock.ExpectBegin()

	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	mock.ExpectQuery(`SELECT account_id[\s\S]*FOR UPDATE`).WithArgs(int64(42), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"account_id"}).AddRow(int64(42)))
	mock.ExpectQuery(`SELECT remind_before_days[\s\S]*ORDER BY remind_before_days`).
		WithArgs(int64(42), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"remind_before_days"}).AddRow(0).AddRow(1)).
		RowsWillBeClosed()

	current, exists, err := NewReleaseRepo(db, nil).refreshReminderSubscription(t.Context(), tx,
		domain.ReleaseReminderCandidate{AccountID: 42, FilmID: 7, RemindBeforeDays: []int{7, 3}})
	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, []int{0, 1}, current.RemindBeforeDays)
	mock.ExpectRollback()
	require.NoError(t, tx.Rollback())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRefreshReminderSubscriptionMissingAndReadErrors(t *testing.T) {
	readError := errors.New("read failed")
	for _, tt := range []struct {
		name string
		err  error
		want error
	}{
		{name: "unsubscribe is not an error", err: sql.ErrNoRows},
		{name: "database error is preserved", err: readError, want: readError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()

			require.NoError(t, err)
			defer closeReleaseMockDB(t, db, mock)

			mock.ExpectBegin()

			tx, err := db.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			mock.ExpectQuery(`SELECT account_id[\s\S]*FOR UPDATE`).
				WithArgs(int64(42), int64(7)).WillReturnError(tt.err)
			_, exists, err := NewReleaseRepo(db, nil).refreshReminderSubscription(t.Context(), tx,
				domain.ReleaseReminderCandidate{AccountID: 42, FilmID: 7})
			require.ErrorIs(t, err, tt.want)
			require.False(t, exists)
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestHasProcessedReminderUsesTransactionAndThreshold(t *testing.T) {
	queryError := errors.New("query failed")
	for _, tt := range []struct {
		name      string
		processed bool
		err       error
	}{
		{name: "processed threshold exists", processed: true},
		{name: "no processed threshold"},
		{name: "database error is preserved", err: queryError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()

			require.NoError(t, err)
			defer closeReleaseMockDB(t, db, mock)

			mock.ExpectBegin()

			tx, err := db.BeginTx(t.Context(), nil)
			require.NoError(t, err)

			expected := mock.ExpectQuery(`SELECT EXISTS[\s\S]*remind_before_days\s*<=\s*\$4`).
				WithArgs(int64(42), int64(7), int64(2), 7)
			if tt.err != nil {
				expected.WillReturnError(tt.err)
			} else {
				expected.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tt.processed))
			}

			processed, err := NewReleaseRepo(db, nil).hasProcessedReminder(t.Context(), tx,
				domain.ReleaseReminderCandidate{AccountID: 42, FilmID: 7, ReleaseRevision: 2}, 7)
			require.ErrorIs(t, err, tt.err)
			require.Equal(t, tt.processed, processed)
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
