package releasecalendar_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func TestNotificationLifecycleFirstShowExpiryAndOwnership(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	now := time.Now().UTC().Truncate(time.Microsecond)
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	_, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	items, total, err := repo.ActiveNotifications(t.Context(), 1, 20, 0, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)

	id := items[0].ID
	require.Nil(t, items[0].FirstShownAt)
	require.Nil(t, items[0].ExpiresAt)
	_, _, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now.Add(time.Hour))
	require.NoError(t, err)
	items, _, err = repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.Nil(t, items[0].FirstShownAt)
	require.ErrorIs(t, repo.ShowNotification(t.Context(), 999, id, now), domain.ErrNotificationNotFound)
	require.ErrorIs(t, repo.DismissNotification(t.Context(), 999, id, now), domain.ErrNotificationNotFound)

	var workers sync.WaitGroup
	errs := make(chan error, 4)

	for range 4 {
		workers.Go(func() { errs <- repo.ShowNotification(t.Context(), 1, id, now) })
	}

	workers.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	require.NoError(t, repo.ShowNotification(t.Context(), 1, id, now.Add(time.Hour)))
	items, _, err = repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.WithinDuration(t, now, *items[0].FirstShownAt, time.Microsecond)
	require.WithinDuration(t, now.Add(10*time.Hour), *items[0].ExpiresAt, time.Microsecond)
	require.False(t, items[0].IsRead)
	require.NoError(t, repo.ReadNotification(t.Context(), 1, id))
	_, total, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now.Add(10*time.Hour-time.Microsecond))
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	_, total, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now.Add(10*time.Hour))
	require.NoError(t, err)
	require.Zero(t, total)
	require.ErrorIs(t, repo.ShowNotification(t.Context(), 1, id, now.Add(10*time.Hour)), domain.ErrNotificationNotFound)
	_, total, err = repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
}

func TestNotificationLifecycleDismissalRevisionAndPremiereCutoff(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	now := time.Now().UTC().Truncate(time.Microsecond)
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET world_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	_, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	items, _, err := repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)

	id := items[0].ID
	require.NoError(t, repo.DismissNotification(t.Context(), 1, id, now))
	require.NoError(t, repo.DismissNotification(t.Context(), 1, id, now.Add(time.Hour)))
	_, total, err := repo.ActiveNotifications(t.Context(), 1, 20, 0, now)
	require.NoError(t, err)
	require.Zero(t, total)
	items, _, err = repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.False(t, items[0].IsRead)
	require.WithinDuration(t, now, *items[0].DismissedAt, time.Microsecond)
	require.Nil(t, items[0].FirstShownAt)

	premiere = premiere.AddDate(0, 0, 1)
	execCleanup(t, db, `UPDATE film SET world_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	_, err = repo.DeliverReminders(t.Context(), now.AddDate(0, 0, 1))
	require.NoError(t, err)
	_, total, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	execCleanup(t, db, `UPDATE film SET world_premiere_date=world_premiere_date+1 WHERE id=2`)
	_, total, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now)
	require.NoError(t, err)
	require.Zero(t, total)
	_, err = repo.DeliverReminders(t.Context(), now.AddDate(0, 0, 2))
	require.NoError(t, err)
	items, _, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, now.AddDate(0, 0, 2))
	require.NoError(t, err)
	require.Len(t, items, 1)

	year, month, day := premiere.AddDate(0, 0, 2).Date()
	cutoff := time.Date(year, month, day, 0, 0, 0, 0, domain.ReleaseLocation)
	_, total, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, cutoff)
	require.NoError(t, err)
	require.Zero(t, total)
	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=36`)
	runUpgrade(t, db)
	runUpgrade(t, db)
}
