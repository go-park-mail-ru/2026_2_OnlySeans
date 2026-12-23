package releasecalendar_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func TestActiveMessageAndUnreadCountUseCurrentState(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	now := time.Now().UTC().Truncate(time.Microsecond)
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	execCleanup(t, db, `INSERT INTO push_subscription(account_id,endpoint,p256dh,auth) VALUES (1,'https://fcm.googleapis.com/presentation','key','auth')`)
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	_, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)

	count, err := repo.UnreadNotifications(t.Context(), 1, now)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	count, err = repo.UnreadNotifications(t.Context(), 999, now)
	require.NoError(t, err)
	require.Zero(t, count)
	items, _, err := repo.ActiveNotifications(t.Context(), 1, 20, 0, now.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Contains(t, items[0].Message, "через 1 дн.")
	require.Nil(t, items[0].FirstShownAt)

	year, month, day := premiere.Date()
	morning := time.Date(year, month, day, 12, 0, 0, 0, domain.ReleaseLocation)
	items, _, err = repo.ActiveNotifications(t.Context(), 1, 20, 0, morning)
	require.NoError(t, err)
	require.Contains(t, items[0].Message, "Сегодня премьера")
	job, found, err := repo.ClaimPushJob(t.Context(), morning)
	require.NoError(t, err)
	require.True(t, found)
	require.Contains(t, job.Message, "Сегодня премьера")
	history, _, err := repo.Notifications(t.Context(), 1, 20, 0)
	require.NoError(t, err)
	require.Contains(t, history[0].Message, "через 2 дн.")

	require.NoError(t, repo.ReadNotification(t.Context(), 1, items[0].ID))
	count, err = repo.UnreadNotifications(t.Context(), 1, morning)
	require.NoError(t, err)
	require.Zero(t, count)
	execCleanup(t, db, `UPDATE notification SET is_read=false`)
	require.NoError(t, repo.DismissNotification(t.Context(), 1, items[0].ID, morning))
	count, err = repo.UnreadNotifications(t.Context(), 1, morning)
	require.NoError(t, err)
	require.Zero(t, count)
	_, ready, err := repo.RefreshPushJob(t.Context(), job, morning)
	require.NoError(t, err)
	require.False(t, ready)
}
