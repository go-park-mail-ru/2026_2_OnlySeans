package postgres

import (
	"context"
	"database/sql"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const (
	testPushFilmFilter       = `f.original_title IS NOT DISTINCT FROM 'OnlySeans Notification Test'`
	testPushNotificationType = "release_test_push"
	testPushNotification     = `n.notification_type IS NOT DISTINCT FROM '` + testPushNotificationType + `'`
	testPushValidUntil       = `(n.created_at+interval '10 minutes')`

	lockPushAccountQuery = `SELECT id FROM account WHERE id=$1 FOR NO KEY UPDATE`
	createTestPushQuery  = `INSERT INTO notification
		(account_id,film_id,message,notification_type,created_at)
		SELECT $1,id,'Тестовое уведомление: ' || title,'` + testPushNotificationType + `',clock_timestamp()
		FROM film WHERE id=$2`
	deleteTestPushQuery = `DELETE FROM notification
		WHERE account_id=$1 AND film_id=$2 AND notification_type='` + testPushNotificationType + `'`
	enqueueTestPushQuery = `INSERT INTO notification_push_outbox (notification_id,subscription_id,next_attempt_at)
		SELECT n.id,s.id,n.created_at+interval '15 seconds'
		FROM notification n JOIN push_subscription s ON s.account_id=n.account_id
		WHERE n.account_id=$1 AND ` + testPushNotification + `
		AND ` + testPushValidUntil + `>clock_timestamp() AND ($2::text IS NULL OR s.endpoint=$2)
		ON CONFLICT (notification_id,subscription_id) DO NOTHING`
)

// Serialize test reminder changes with browser registration for the same account.
func lockPushAccount(ctx context.Context, tx *sql.Tx, user int64) error {
	var id int64

	err := tx.QueryRowContext(ctx, lockPushAccountQuery, user).Scan(&id)
	if err == sql.ErrNoRows {
		return domain.ErrInvalidRelease
	}

	return err
}

func scheduleTestPush(ctx context.Context, tx *sql.Tx, user, film int64) error {
	if err := lockPushAccount(ctx, tx, user); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, insertReleaseSubscriptionQuery, user, film); err != nil {
		return releaseDBError(err)
	}

	if _, err := tx.ExecContext(ctx, createTestPushQuery, user, film); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, enqueueTestPushQuery, user, nil)

	return err
}

func cancelTestPush(ctx context.Context, tx *sql.Tx, user, film int64) error {
	if err := lockPushAccount(ctx, tx, user); err != nil {
		return err
	}

	// Deleting the test notification also cancels all of its outbox jobs.
	_, err := tx.ExecContext(ctx, deleteTestPushQuery, user, film)

	return err
}
