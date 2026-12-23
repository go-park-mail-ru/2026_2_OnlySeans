package releasecalendar_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func TestReminderDeliveryThresholdsConcurrencyAndRevision(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	today := time.Now().In(domain.ReleaseLocation)
	premiere := time.Date(today.Year(), today.Month(), today.Day(), 9, 0, 0, 0, domain.ReleaseLocation).AddDate(0, 0, 10)
	execCleanup(t, db, `UPDATE film SET world_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))

	sevenDays := premiere.AddDate(0, 0, -7)
	count, err := repo.DeliverReminders(t.Context(), sevenDays.Add(-time.Nanosecond))
	require.NoError(t, err)
	require.Zero(t, count)

	var workers sync.WaitGroup
	results := make(chan int64, 4)
	errors := make(chan error, 4)

	for range 4 {
		workers.Go(func() {
			n, err := repo.DeliverReminders(t.Context(), sevenDays)
			results <- n

			errors <- err
		})
	}

	workers.Wait()
	close(results)
	close(errors)

	var delivered int64
	for n := range results {
		delivered += n
	}

	for err := range errors {
		require.NoError(t, err)
	}

	require.EqualValues(t, 1, delivered)

	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, false, nil, false))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	count, err = repo.DeliverReminders(t.Context(), sevenDays)
	require.NoError(t, err)
	require.Zero(t, count)
	count, err = repo.DeliverReminders(t.Context(), premiere.AddDate(0, 0, -3))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	notes, total, err := repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, 3, *notes[0].RemindBeforeDays)
	require.Nil(t, notes[0].SupersededAt)
	require.NotNil(t, notes[1].SupersededAt)
	require.Contains(t, notes[0].Message, "через 3 дн.")
	require.Contains(t, notes[0].Message, "Мировая")

	premiere = premiere.AddDate(0, 0, 1)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	count, err = repo.DeliverReminders(t.Context(), premiere.AddDate(0, 0, -3))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	count, err = repo.DeliverReminders(t.Context(), premiere.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestLateSubscriptionCreatesOnlyLatestReminder(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	now := time.Now().In(domain.ReleaseLocation)
	premiere := now.AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	count, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	notes, total, err := repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, 3, *notes[0].RemindBeforeDays)
	require.Contains(t, notes[0].Message, "через 2 дн.")
	var journalCount int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_reminder_processing`).Scan(&journalCount))
	require.Equal(t, 2, journalCount)
}

func TestReminderDeliveryRollsBackOnJournalFailure(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	now := time.Now()
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	execCleanup(t, db, `CREATE FUNCTION reject_processing() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'injected journal failure'; END $$;
		CREATE TRIGGER reject_processing BEFORE INSERT ON release_reminder_processing
		FOR EACH ROW EXECUTE FUNCTION reject_processing()`)
	count, err := repo.DeliverReminders(t.Context(), now)
	require.ErrorContains(t, err, "injected journal failure")
	require.Zero(t, count)
	var notifications, processed int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification`).Scan(&notifications))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_reminder_processing`).Scan(&processed))
	require.Zero(t, notifications)
	require.Zero(t, processed)
	execCleanup(t, db, `DROP TRIGGER reject_processing ON release_reminder_processing`)
	count, err = repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}
