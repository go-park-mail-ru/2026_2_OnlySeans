package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const (
	savePushSubscriptionQuery = `INSERT INTO push_subscription(account_id,endpoint,p256dh,auth)
	VALUES ($1,$2,$3,$4) ON CONFLICT(endpoint) DO UPDATE
	SET p256dh=EXCLUDED.p256dh,auth=EXCLUDED.auth,
	updated_at=CASE WHEN (push_subscription.p256dh,push_subscription.auth)
	IS DISTINCT FROM (EXCLUDED.p256dh,EXCLUDED.auth)
	THEN GREATEST(clock_timestamp(),push_subscription.updated_at+interval '1 microsecond')
	ELSE push_subscription.updated_at END
	WHERE push_subscription.account_id=EXCLUDED.account_id`

	deletePushSubscriptionQuery = `DELETE FROM push_subscription WHERE account_id=$1 AND endpoint=$2`

	enqueueNotificationPushQuery = `INSERT INTO notification_push_outbox(notification_id,subscription_id,next_attempt_at)
	SELECT n.id,s.id,$5 FROM notification n
	JOIN push_subscription s ON s.account_id=n.account_id
	WHERE n.account_id=$1 AND n.film_id=$2 AND n.release_revision=$3 AND n.remind_before_days=$4
	AND n.notification_type='release_reminder' AND n.dismissed_at IS NULL AND n.superseded_at IS NULL
	ON CONFLICT(notification_id,subscription_id) DO NOTHING`
)

func (r *ReleaseRepo) SavePushSubscription(ctx context.Context, user int64, subscription domain.PushSubscription) error {
	if err := subscription.Validate(); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	if err = lockPushAccount(ctx, tx, user); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, savePushSubscriptionQuery, user, subscription.Endpoint, subscription.P256DH, subscription.Auth)
	if err != nil {
		return releaseDBError(err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return domain.ErrInvalidRelease
	}

	if _, err = tx.ExecContext(ctx, enqueueTestPushQuery, user, subscription.Endpoint); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *ReleaseRepo) DeletePushSubscription(ctx context.Context, user int64, endpoint string) error {
	_, err := r.db.ExecContext(ctx, deletePushSubscriptionQuery, user, endpoint)
	return err
}

func enqueueNotificationPush(ctx context.Context, tx *sql.Tx, current domain.ReleaseReminderCandidate, selectedDay int, now time.Time) error {
	_, err := tx.ExecContext(ctx, enqueueNotificationPushQuery, current.AccountID, current.FilmID, current.ReleaseRevision, selectedDay, now)
	return err
}
