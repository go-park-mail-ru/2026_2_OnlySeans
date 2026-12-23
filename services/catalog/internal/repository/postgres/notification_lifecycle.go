package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const (
	activeNotificationFilter = ` FROM notification n JOIN film f ON f.id=n.film_id
		WHERE n.account_id=$1 AND n.notification_type='release_reminder'
		AND n.release_revision=f.release_revision
		AND n.superseded_at IS NULL AND n.dismissed_at IS NULL
		AND (n.expires_at IS NULL OR n.expires_at>$2)
		AND COALESCE(f.russia_premiere_date,f.world_premiere_date)>=($2::timestamptz AT TIME ZONE 'Europe/Moscow')::date`

	countActiveNotificationsQuery = `SELECT count(*)` + activeNotificationFilter
	countUnreadNotificationsQuery = `SELECT count(*)` + activeNotificationFilter + ` AND NOT n.is_read`

	listActiveNotificationsQuery = `SELECT n.id,n.message,n.is_read,n.created_at,n.film_id,n.notification_type,
		n.release_revision,n.remind_before_days,n.superseded_at,n.first_shown_at,n.expires_at,n.dismissed_at,
		f.title,f.world_premiere_date,f.russia_premiere_date` +
		activeNotificationFilter + ` ORDER BY n.created_at DESC,n.id DESC LIMIT $3 OFFSET $4`

	showNotificationQuery = `UPDATE notification n
		SET first_shown_at=COALESCE(n.first_shown_at,$3),
		expires_at=COALESCE(n.expires_at,$3::timestamptz+interval '10 hours')
		FROM film f WHERE f.id=n.film_id AND n.id=$2 AND n.account_id=$1
		AND n.notification_type='release_reminder' AND n.release_revision=f.release_revision
		AND n.superseded_at IS NULL AND n.dismissed_at IS NULL
		AND (n.expires_at IS NULL OR n.expires_at>$3)
		AND COALESCE(f.russia_premiere_date,f.world_premiere_date)>=($3::timestamptz AT TIME ZONE 'Europe/Moscow')::date`

	dismissNotificationQuery = `UPDATE notification SET dismissed_at=COALESCE(dismissed_at,$3)
		WHERE account_id=$1 AND id=$2`
)

func scanReleaseNotification(row interface{ Scan(...any) error }, n *domain.Notification, extra ...any) error {
	fields := []any{&n.ID, &n.Message, &n.IsRead, &n.CreatedAt, &n.FilmID, &n.Type,
		&n.ReleaseRevision, &n.RemindBeforeDays, &n.SupersededAt, &n.FirstShownAt, &n.ExpiresAt, &n.DismissedAt}

	return row.Scan(append(fields, extra...)...)
}

func (r *ReleaseRepo) UnreadNotifications(ctx context.Context, user int64, now time.Time) (int64, error) {
	var count int64
	err := r.db.QueryRowContext(ctx, countUnreadNotificationsQuery, user, now).Scan(&count)

	return count, err
}

func (r *ReleaseRepo) ActiveNotifications(ctx context.Context, user int64, limit, offset int, now time.Time) ([]domain.Notification, int64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, err
	}

	defer func() { _ = tx.Rollback() }()

	var total int64
	if err = tx.QueryRowContext(ctx, countActiveNotificationsQuery, user, now).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := tx.QueryContext(ctx, listActiveNotificationsQuery, user, now, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	defer func() { _ = rows.Close() }()

	items := make([]domain.Notification, 0)

	for rows.Next() {
		var n domain.Notification

		var candidate domain.ReleaseReminderCandidate
		if err = scanReleaseNotification(rows, &n, &candidate.Title, &candidate.WorldPremiereDate, &candidate.RussiaPremiereDate); err != nil {
			return nil, 0, err
		}

		n.Message, err = candidate.ReminderMessage(now)
		if err != nil {
			return nil, 0, err
		}

		items = append(items, n)
	}

	if err = rows.Err(); err != nil {
		return nil, 0, err
	}

	if err = rows.Close(); err != nil {
		return nil, 0, err
	}

	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (r *ReleaseRepo) ShowNotification(ctx context.Context, user, id int64, now time.Time) error {
	result, err := r.db.ExecContext(ctx, showNotificationQuery, user, id, now)
	return notificationMutationResult(result, err)
}

func (r *ReleaseRepo) DismissNotification(ctx context.Context, user, id int64, now time.Time) error {
	result, err := r.db.ExecContext(ctx, dismissNotificationQuery, user, id, now)
	return notificationMutationResult(result, err)
}

func notificationMutationResult(result sql.Result, err error) error {
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return domain.ErrNotificationNotFound
	}

	return nil
}
