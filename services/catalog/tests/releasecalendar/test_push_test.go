package releasecalendar_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func TestTestFilmPushResubscribe(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)
	ctx := t.Context()
	const userID, filmID = 1, 2
	execCleanup(t, db, `UPDATE film SET original_title='OnlySeans Notification Test',
		russia_premiere_date=(now() AT TIME ZONE 'Europe/Moscow')::date-2 WHERE id=$1`, filmID)

	var today time.Time
	require.NoError(t, db.QueryRow(`SELECT (now() AT TIME ZONE 'Europe/Moscow')::date`).Scan(&today))
	items, total, err := repo.List(ctx, domain.ReleaseFilter{From: today, To: today.AddDate(0, 0, 1), Limit: 10}, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, today.Format(time.DateOnly), items[0].RussiaPremiereDate.Format(time.DateOnly))

	subscribe := func() {
		t.Helper()
		require.NoError(t, repo.SetSubscription(ctx, userID, filmID, true, []int{7, 3}, false))
	}
	unsubscribe := func() {
		t.Helper()
		require.NoError(t, repo.SetSubscription(ctx, userID, filmID, false, nil, false))
	}

	subscribe()
	subscribe()

	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification_push_outbox`).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_subscription_reminder`).Scan(&count))
	require.Zero(t, count)

	_, total, err = repo.Notifications(ctx, userID, 10, 0)
	require.NoError(t, err)
	require.Zero(t, total)

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	device := domain.PushSubscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/test-film",
		P256DH:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
	require.NoError(t, repo.SavePushSubscription(ctx, userID, device))
	require.NoError(t, repo.SavePushSubscription(ctx, userID, device))

	var created, due time.Time
	require.NoError(t, db.QueryRow(`SELECT n.created_at,o.next_attempt_at
		FROM notification_push_outbox o JOIN notification n ON n.id=o.notification_id`).Scan(&created, &due))
	require.Equal(t, 15*time.Second, due.Sub(created))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification_push_outbox`).Scan(&count))
	require.Equal(t, 1, count)

	_, found, err := repo.ClaimPushJob(ctx, due.Add(-time.Millisecond))
	require.NoError(t, err)
	require.False(t, found)

	first, found, err := repo.ClaimPushJob(ctx, due)
	require.NoError(t, err)
	require.True(t, found)
	require.True(t, first.TestNotification)
	require.Contains(t, first.Message, "Release fixture")
	refreshed, valid, err := repo.RefreshPushJob(ctx, first, due)
	require.NoError(t, err)
	require.True(t, valid)
	require.True(t, refreshed.TestNotification)
	require.NoError(t, repo.FinishPushJob(ctx, refreshed, 201, true, false, false, due, due))

	unsubscribe()
	subscribe()
	require.NoError(t, db.QueryRow(`SELECT next_attempt_at FROM notification_push_outbox`).Scan(&due))
	second, found, err := repo.ClaimPushJob(ctx, due)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, first.NotificationID, second.NotificationID)

	unsubscribe()

	_, valid, err = repo.RefreshPushJob(ctx, second, due)
	require.NoError(t, err)
	require.False(t, valid)
	subscribe()
	unsubscribe()

	_, found, err = repo.ClaimPushJob(ctx, due.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, found)
}
