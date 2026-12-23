package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const (
	pushLeaseDuration     = time.Minute
	pushJobValidityFilter = `n.dismissed_at IS NULL AND n.superseded_at IS NULL
	AND (n.expires_at IS NULL OR n.expires_at>$1)
	AND ((` + testPushNotification + ` AND ` + testPushFilmFilter + ` AND ` + testPushValidUntil + `>$1)
		OR (NOT (` + testPushFilmFilter + `) AND n.release_revision=f.release_revision
		AND COALESCE(f.russia_premiere_date,f.world_premiere_date)>=($1::timestamptz AT TIME ZONE 'Europe/Moscow')::date))`

	pushValidUntilQuery = `CASE WHEN ` + testPushNotification + ` THEN ` + testPushValidUntil + `
		ELSE LEAST(n.expires_at,(COALESCE(f.russia_premiere_date,f.world_premiere_date)+1)::timestamp AT TIME ZONE 'Europe/Moscow') END`

	cancelStalePushJobsQuery = `UPDATE notification_push_outbox o SET cancelled_at=$1,locked_until=NULL,lease_token=NULL
	WHERE o.id IN (SELECT q.id FROM notification_push_outbox q
	WHERE q.delivered_at IS NULL AND q.cancelled_at IS NULL
	AND (q.locked_until IS NULL OR q.locked_until<=$1)
	AND (q.attempts>=$2 OR NOT EXISTS (SELECT 1 FROM notification n JOIN film f ON f.id=n.film_id
	WHERE n.id=q.notification_id AND ` + pushJobValidityFilter + `)) LIMIT 500)`

	claimPushJobQuery = `WITH candidate AS (
	SELECT o.id FROM notification_push_outbox o
	JOIN notification n ON n.id=o.notification_id JOIN film f ON f.id=n.film_id
	WHERE o.delivered_at IS NULL AND o.cancelled_at IS NULL AND o.next_attempt_at<=$1
	AND o.attempts<$4
	AND (o.locked_until IS NULL OR o.locked_until<=$1) AND ` + pushJobValidityFilter + `
	ORDER BY o.next_attempt_at,o.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED
	) UPDATE notification_push_outbox o SET locked_until=$2,lease_token=$3,attempts=o.attempts+1
	FROM candidate c,notification n,film f,push_subscription s
	WHERE o.id=c.id AND n.id=o.notification_id AND f.id=n.film_id AND s.id=o.subscription_id
	RETURNING o.id,o.notification_id,o.subscription_id,o.attempts,n.film_id,n.message,
	s.endpoint,s.p256dh,s.auth,s.updated_at,
	` + pushValidUntilQuery + `,f.title,f.world_premiere_date,f.russia_premiere_date,` + testPushNotification

	refreshPushJobQuery = `SELECT n.film_id,n.message,s.endpoint,s.p256dh,s.auth,s.updated_at,
	` + pushValidUntilQuery + `,f.title,f.world_premiere_date,f.russia_premiere_date,` + testPushNotification + `
	FROM notification_push_outbox o JOIN notification n ON n.id=o.notification_id
	JOIN film f ON f.id=n.film_id JOIN push_subscription s ON s.id=o.subscription_id
	WHERE o.id=$2 AND o.lease_token=$3 AND o.locked_until>$1
	AND o.delivered_at IS NULL AND o.cancelled_at IS NULL AND ` + pushJobValidityFilter

	finishPushJobQuery = `UPDATE notification_push_outbox SET
	delivered_at=CASE WHEN $3 THEN $5 ELSE delivered_at END,
	cancelled_at=CASE WHEN $4 THEN $5 ELSE cancelled_at END,
	last_status=NULLIF($6,0),next_attempt_at=$7,locked_until=NULL,lease_token=NULL
	WHERE id=$1 AND lease_token=$2 AND delivered_at IS NULL AND cancelled_at IS NULL`

	deleteExpiredPushSubscriptionQuery = `DELETE FROM push_subscription s WHERE s.id=$1 AND s.updated_at=$2
	AND EXISTS (SELECT 1 FROM notification_push_outbox WHERE id=$3 AND lease_token=$4)`

	countPendingPushRetriesQuery = `SELECT count(*) FROM notification_push_outbox o
	JOIN notification n ON n.id=o.notification_id JOIN film f ON f.id=n.film_id
	WHERE o.delivered_at IS NULL AND o.cancelled_at IS NULL
	AND o.attempts>0 AND o.attempts<$2 AND (o.locked_until IS NULL OR o.locked_until<=$1)
	AND ` + pushJobValidityFilter
)

func (r *ReleaseRepo) PendingPushRetries(ctx context.Context, now time.Time) (int64, error) {
	var count int64
	err := r.db.QueryRowContext(ctx, countPendingPushRetriesQuery, now, domain.MaxPushAttempts).Scan(&count)

	return count, err
}

func (r *ReleaseRepo) ClaimPushJob(ctx context.Context, now time.Time) (domain.PushJob, bool, error) {
	if _, err := r.db.ExecContext(ctx, cancelStalePushJobsQuery, now, domain.MaxPushAttempts); err != nil {
		return domain.PushJob{}, false, err
	}

	job := domain.PushJob{LeaseToken: uuid.NewString()}
	var candidate domain.ReleaseReminderCandidate

	err := r.db.QueryRowContext(ctx, claimPushJobQuery, now, now.Add(pushLeaseDuration), job.LeaseToken, domain.MaxPushAttempts).Scan(
		&job.ID, &job.NotificationID, &job.SubscriptionID, &job.Attempts, &job.FilmID, &job.Message,
		&job.Subscription.Endpoint, &job.Subscription.P256DH, &job.Subscription.Auth, &job.SubscriptionUpdatedAt, &job.ValidUntil,
		&candidate.Title, &candidate.WorldPremiereDate, &candidate.RussiaPremiereDate, &job.TestNotification)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PushJob{}, false, nil
	}

	if err != nil {
		return job, false, err
	}

	if !job.TestNotification {
		job.Message, err = candidate.ReminderMessage(now)
	}

	return job, err == nil, err
}

func (r *ReleaseRepo) RefreshPushJob(ctx context.Context, job domain.PushJob, now time.Time) (domain.PushJob, bool, error) {
	var candidate domain.ReleaseReminderCandidate

	err := r.db.QueryRowContext(ctx, refreshPushJobQuery, now, job.ID, job.LeaseToken).Scan(
		&job.FilmID, &job.Message, &job.Subscription.Endpoint, &job.Subscription.P256DH,
		&job.Subscription.Auth, &job.SubscriptionUpdatedAt, &job.ValidUntil,
		&candidate.Title, &candidate.WorldPremiereDate, &candidate.RussiaPremiereDate, &job.TestNotification)
	if errors.Is(err, sql.ErrNoRows) {
		return job, false, nil
	}

	if err != nil {
		return job, false, err
	}

	if !job.TestNotification {
		job.Message, err = candidate.ReminderMessage(now)
	}

	return job, err == nil, err
}

func (r *ReleaseRepo) FinishPushJob(ctx context.Context, job domain.PushJob, status int, delivered, cancel, invalidSubscription bool, now, next time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()
	var deleted int64

	if invalidSubscription {
		result, deleteErr := tx.ExecContext(ctx, deleteExpiredPushSubscriptionQuery, job.SubscriptionID, job.SubscriptionUpdatedAt, job.ID, job.LeaseToken)
		if deleteErr != nil {
			return deleteErr
		}

		deleted, err = result.RowsAffected()
		if err != nil {
			return err
		}
	}

	if _, err = tx.ExecContext(ctx, finishPushJobQuery, job.ID, job.LeaseToken, delivered, cancel, now, status, next); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return err
	}

	if deleted > 0 && r.pushObserver != nil {
		r.pushObserver.RecordPushSubscriptionDeleted()
	}

	return nil
}
