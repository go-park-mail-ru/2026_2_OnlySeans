package releasecalendar_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

type pushDeletionMetrics struct{ deleted int }

func (m *pushDeletionMetrics) RecordPushSubscriptionDeleted() { m.deleted++ }

func TestPushQueueConcurrentClaimLeaseAndRetry(t *testing.T) {
	db := cleanupDB(t)
	metrics := &pushDeletionMetrics{}
	repo := postgres.NewReleaseRepo(db, nil, metrics)
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	subscription := domain.PushSubscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/lease-test",
		P256DH:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))

	now := time.Now().UTC().Truncate(time.Microsecond)
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))
	_, err = repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)

	var workers sync.WaitGroup
	jobs := make(chan domain.PushJob, 4)
	errs := make(chan error, 4)

	for range 4 {
		workers.Go(func() {
			job, found, err := repo.ClaimPushJob(t.Context(), now)
			errs <- err

			if found {
				jobs <- job
			}
		})
	}

	workers.Wait()
	close(jobs)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	require.Len(t, jobs, 1)
	first := <-jobs
	require.Equal(t, 1, first.Attempts)
	require.Equal(t, subscription.Endpoint, first.Subscription.Endpoint)
	require.True(t, first.ValidUntil.After(now))

	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))
	refreshed, ready, err := repo.RefreshPushJob(t.Context(), first, now)
	require.NoError(t, err)
	require.True(t, ready)
	require.True(t, first.SubscriptionUpdatedAt.Equal(refreshed.SubscriptionUpdatedAt))

	auth := make([]byte, 16)
	auth[0] = 1
	subscription.Auth = base64.RawURLEncoding.EncodeToString(auth)
	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))
	refreshed, ready, err = repo.RefreshPushJob(t.Context(), first, now)
	require.NoError(t, err)
	require.True(t, ready)
	require.Equal(t, subscription.Auth, refreshed.Subscription.Auth)
	require.True(t, refreshed.SubscriptionUpdatedAt.After(first.SubscriptionUpdatedAt))

	_, found, err := repo.ClaimPushJob(t.Context(), now.Add(30*time.Second))
	require.NoError(t, err)
	require.False(t, found)
	reclaimed, found, err := repo.ClaimPushJob(t.Context(), now.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, 2, reclaimed.Attempts)
	require.NotEqual(t, first.LeaseToken, reclaimed.LeaseToken)
	_, ready, err = repo.RefreshPushJob(t.Context(), first, now.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, ready)

	require.NoError(t, repo.FinishPushJob(t.Context(), first, 201, true, false, false, now, now))
	var delivered bool
	require.NoError(t, db.QueryRow(`SELECT delivered_at IS NOT NULL FROM notification_push_outbox WHERE id=$1`, first.ID).Scan(&delivered))
	require.False(t, delivered)

	next := now.Add(5 * time.Minute)
	require.NoError(t, repo.FinishPushJob(t.Context(), reclaimed, 503, false, false, false, now, next))
	pending, err := repo.PendingPushRetries(t.Context(), now)
	require.NoError(t, err)
	require.EqualValues(t, 1, pending)
	_, found, err = repo.ClaimPushJob(t.Context(), next.Add(-time.Microsecond))
	require.NoError(t, err)
	require.False(t, found)
	retry, found, err := repo.ClaimPushJob(t.Context(), next)
	require.NoError(t, err)
	require.True(t, found)
	require.NoError(t, repo.FinishPushJob(t.Context(), retry, 410, false, true, true, next, next))
	var subscriptions int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM push_subscription`).Scan(&subscriptions))
	require.Zero(t, subscriptions)
	require.Equal(t, 1, metrics.deleted)

	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))
	execCleanup(t, db, `INSERT INTO notification_push_outbox(notification_id,subscription_id,next_attempt_at)
	SELECT n.id,s.id,$1 FROM notification n JOIN push_subscription s ON s.account_id=n.account_id`, next)
	oldKeysJob, found, err := repo.ClaimPushJob(t.Context(), next)
	require.NoError(t, err)
	require.True(t, found)
	execCleanup(t, db, `UPDATE push_subscription SET updated_at=updated_at+interval '1 second'`)
	require.NoError(t, repo.FinishPushJob(t.Context(), oldKeysJob, 410, false, true, true, next, next))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM push_subscription`).Scan(&subscriptions))
	require.Equal(t, 1, subscriptions)
	require.Equal(t, 1, metrics.deleted)
}

func TestPushQueueCancelsDismissedNotification(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=(now() AT TIME ZONE 'Europe/Moscow')::date+2 WHERE id=2`)
	execCleanup(t, db, `INSERT INTO push_subscription(account_id,endpoint,p256dh,auth) VALUES (1,'https://fcm.googleapis.com/test','key','auth')`)
	repo := postgres.NewReleaseRepo(db, nil)
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))

	now := time.Now()
	_, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	execCleanup(t, db, `UPDATE notification SET dismissed_at=now()`)
	_, found, err := repo.ClaimPushJob(t.Context(), now)
	require.NoError(t, err)
	require.False(t, found)
	var cancelled bool
	require.NoError(t, db.QueryRow(`SELECT cancelled_at IS NOT NULL FROM notification_push_outbox`).Scan(&cancelled))
	require.True(t, cancelled)
}

func TestPushQueueRefreshAndAttemptLimit(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=(now() AT TIME ZONE 'Europe/Moscow')::date+2 WHERE id=2`)
	execCleanup(t, db, `INSERT INTO push_subscription(account_id,endpoint,p256dh,auth) VALUES (1,'https://fcm.googleapis.com/test','key','auth')`)
	repo := postgres.NewReleaseRepo(db, nil)
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))

	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := repo.DeliverReminders(t.Context(), now)
	require.NoError(t, err)
	job, found, err := repo.ClaimPushJob(t.Context(), now)
	require.NoError(t, err)
	require.True(t, found)
	require.NoError(t, repo.ShowNotification(t.Context(), 1, job.NotificationID, now))

	current, ready, err := repo.RefreshPushJob(t.Context(), job, now)
	require.NoError(t, err)
	require.True(t, ready)
	require.WithinDuration(t, now.Add(10*time.Hour), current.ValidUntil, time.Microsecond)
	require.NoError(t, repo.DismissNotification(t.Context(), 1, job.NotificationID, now))
	_, ready, err = repo.RefreshPushJob(t.Context(), job, now)
	require.NoError(t, err)
	require.False(t, ready)

	execCleanup(t, db, `UPDATE notification SET dismissed_at=NULL`)
	execCleanup(t, db, `UPDATE notification_push_outbox SET attempts=$1,locked_until=$2`, domain.MaxPushAttempts, now)
	_, found, err = repo.ClaimPushJob(t.Context(), now)
	require.NoError(t, err)
	require.False(t, found)
	var cancelled bool
	require.NoError(t, db.QueryRow(`SELECT cancelled_at IS NOT NULL FROM notification_push_outbox`).Scan(&cancelled))
	require.True(t, cancelled)
}
