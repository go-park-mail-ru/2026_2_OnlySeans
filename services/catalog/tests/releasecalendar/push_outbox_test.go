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

func TestPushSubscriptionOwnershipAndAtomicOutbox(t *testing.T) {
	db := cleanupDB(t)
	repo := postgres.NewReleaseRepo(db, nil)

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	subscription := domain.PushSubscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/token",
		P256DH:   base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}

	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))
	require.NoError(t, repo.SavePushSubscription(t.Context(), 1, subscription))
	require.ErrorIs(t, repo.SavePushSubscription(t.Context(), 999, subscription), domain.ErrInvalidRelease)
	require.NoError(t, repo.DeletePushSubscription(t.Context(), 999, subscription.Endpoint))

	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM push_subscription WHERE account_id=1`).Scan(&count))
	require.Equal(t, 1, count)

	now := time.Now()
	premiere := now.In(domain.ReleaseLocation).AddDate(0, 0, 2)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=$1 WHERE id=2`, premiere.Format(time.DateOnly))
	require.NoError(t, repo.SetSubscription(t.Context(), 1, 2, true, []int{7, 3}, true))

	execCleanup(t, db, `
		CREATE FUNCTION reject_push_job() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'injected outbox failure';
		END;
		$$;

		CREATE TRIGGER reject_push_job
			BEFORE INSERT ON notification_push_outbox
			FOR EACH ROW EXECUTE FUNCTION reject_push_job()
	`)

	_, err = repo.DeliverReminders(t.Context(), now)
	require.ErrorContains(t, err, "injected outbox failure")

	for _, table := range []string{"notification", "notification_push_outbox", "release_reminder_processing"} {
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM `+table).Scan(&count))
		require.Zero(t, count)
	}

	execCleanup(t, db, `DROP TRIGGER reject_push_job ON notification_push_outbox`)

	for range 2 {
		_, err = repo.DeliverReminders(t.Context(), now)
		require.NoError(t, err)
	}

	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification_push_outbox`).Scan(&count))
	require.Equal(t, 1, count)

	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=37`)
	runUpgrade(t, db)
	runUpgrade(t, db)

	require.NoError(t, repo.DeletePushSubscription(t.Context(), 1, subscription.Endpoint))
	require.NoError(t, repo.DeletePushSubscription(t.Context(), 1, subscription.Endpoint))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification_push_outbox`).Scan(&count))
	require.Zero(t, count)
}
