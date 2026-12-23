package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	releaseReminderBatchSize = 500

	releaseFilmExistsQuery = `SELECT id FROM film WHERE id=$1`

	russiaReleaseDateQuery = `(CASE WHEN ` + testPushFilmFilter + `
		THEN (now() AT TIME ZONE 'Europe/Moscow')::date ELSE f.russia_premiere_date END)`

	releaseDateQuery = `(CASE WHEN $6::boolean THEN f.world_premiere_date ELSE ` + russiaReleaseDateQuery + ` END)`

	releaseFilterQuery = ` FROM film f
	WHERE ($1::date IS NULL OR ` + releaseDateQuery + ` >= $1)
	AND ($2::date IS NULL OR ` + releaseDateQuery + ` < $2)
	AND ($3::bigint=0 OR f.id=$3)
	AND ($4::bigint=0 OR EXISTS (SELECT 1 FROM film_genre g WHERE g.film_id=f.id AND g.genre_id=$4))
	AND ($5::bigint=0 OR EXISTS (SELECT 1 FROM release_subscription s WHERE s.film_id=f.id AND s.account_id=$5))
	`

	countReleasesQuery = `SELECT count(*)` + releaseFilterQuery

	listReleasesQuery = `SELECT f.world_premiere_date,` + russiaReleaseDateQuery + `,` + filmColumns + releaseFilterQuery +
		` ORDER BY ` + releaseDateQuery + ` NULLS LAST,f.id LIMIT $7 OFFSET $8`

	updateReleaseDatesQuery = `UPDATE film SET
	world_premiere_date=CASE WHEN $2 THEN $3::date ELSE world_premiere_date END,
	russia_premiere_date=CASE WHEN $4 THEN $5::date ELSE russia_premiere_date END
	WHERE id=$1
	`

	deleteReleaseSubscriptionQuery = `DELETE FROM release_subscription WHERE account_id=$1 AND film_id=$2`

	checkReleaseSubscriptionQuery = `SELECT
		COALESCE(COALESCE(f.russia_premiere_date, f.world_premiere_date) >= (now() AT TIME ZONE 'Europe/Moscow')::date,false),
		` + testPushFilmFilter + ` FROM film f WHERE f.id=$1 FOR UPDATE`

	releaseSubscriptionExistsQuery = `SELECT EXISTS (SELECT 1 FROM release_subscription WHERE account_id=$1 AND film_id=$2)`

	insertReleaseSubscriptionQuery = `INSERT INTO release_subscription (account_id,film_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`

	releaseNotificationsFilter     = ` FROM notification WHERE account_id=$1 AND notification_type IS DISTINCT FROM '` + testPushNotificationType + `'`
	countReleaseNotificationsQuery = `SELECT count(*)` + releaseNotificationsFilter

	listReleaseNotificationsQuery = `SELECT id,message,is_read,created_at,film_id,notification_type,release_revision,remind_before_days,superseded_at,first_shown_at,expires_at,dismissed_at` +
		releaseNotificationsFilter + ` ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`

	markReleaseNotificationReadQuery = `UPDATE notification SET is_read=true WHERE id=$1 AND account_id=$2`

	supersedeRemindersQuery = `UPDATE notification SET superseded_at=$5
		WHERE account_id=$1 AND film_id=$2 AND notification_type='release_reminder'
		AND superseded_at IS NULL AND (release_revision IS NULL OR release_revision<>$3 OR remind_before_days>$4)`
	insertReminderNotificationQuery = `INSERT INTO notification
		(account_id,film_id,release_revision,remind_before_days,message,notification_type,created_at)
		VALUES ($1,$2,$3,$4,$5,'release_reminder',$6)
		ON CONFLICT (account_id,film_id,notification_type,release_revision,remind_before_days)
	WHERE film_id IS NOT NULL AND release_revision IS NOT NULL DO NOTHING RETURNING id`
	insertReminderProcessingQuery = `INSERT INTO release_reminder_processing
		(account_id,film_id,release_revision,remind_before_days,processed_at)
		VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`

	insertReleaseSubscriptionReminderQuery = `INSERT INTO release_subscription_reminder (account_id, film_id, remind_before_days) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`

	deleteReleaseSubscriptionRemindersQuery = `DELETE FROM release_subscription_reminder WHERE account_id=$1 AND film_id=$2`

	listReminderCandidatesQuery = `WITH release_subscriptions AS (
		SELECT account_id, film_ID
		FROM release_subscription s JOIN film f ON f.id=s.film_id
		WHERE NOT (` + testPushFilmFilter + `)
		  AND EXISTS (SELECT 1 FROM release_subscription_reminder r WHERE r.account_id=s.account_id AND r.film_id=s.film_id)
		ORDER BY account_id, film_id
		LIMIT $1 OFFSET $2)
	SELECT s.account_id, s.film_id, f.title,
       f.world_premiere_date, f.russia_premiere_date,
	   f.release_revision, r.remind_before_days
	FROM release_subscriptions s
	JOIN film f ON f.id=s.film_id
	JOIN release_subscription_reminder r ON r.account_id=s.account_id AND r.film_id=s.film_id
	ORDER BY s.account_id, s.film_id, r.remind_before_days
	`

	hasProcessedReminderQuery = `
		SELECT EXISTS (
			SELECT 1 FROM release_reminder_processing
			WHERE account_id=$1 AND film_id=$2 AND release_revision=$3 AND remind_before_days<=$4
		)`

	lockReminderFilmQuery = `
		SELECT title, world_premiere_date, russia_premiere_date, release_revision
		FROM film
		WHERE id=$1
		FOR UPDATE OF film
	`

	lockReminderSubscriptionQuery = `
		SELECT account_id
		FROM release_subscription
		WHERE account_id=$1 AND film_id=$2
		FOR UPDATE OF release_subscription
	`

	listReminderDaysQuery = `
		SELECT remind_before_days
		FROM release_subscription_reminder
		WHERE account_id=$1 AND film_id=$2
		ORDER BY remind_before_days`
)

type ReleaseRepo struct {
	db           *sql.DB
	appLogger    logger.Logger
	pushObserver PushSubscriptionObserver
}

type PushSubscriptionObserver interface {
	RecordPushSubscriptionDeleted()
}

func NewReleaseRepo(db *sql.DB, appLogger logger.Logger, observers ...PushSubscriptionObserver) *ReleaseRepo {
	repo := &ReleaseRepo{
		db:        db,
		appLogger: appLogger,
	}
	if len(observers) > 0 {
		repo.pushObserver = observers[0]
	}

	return repo
}

func releaseDBError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505", "23503", "23514", "23502":
			return domain.ErrInvalidRelease
		}
	}

	return err
}

func dateArgument(t time.Time) any {
	if t.IsZero() {
		return nil
	}

	return t.Format(time.DateOnly)
}

func (r *ReleaseRepo) List(ctx context.Context, f domain.ReleaseFilter, user int64) ([]domain.Release, int64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		ReadOnly:  true,
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return nil, 0, err
	}

	defer func() { _ = tx.Rollback() }()

	if f.FilmID > 0 {
		var id int64
		if err = tx.QueryRowContext(ctx, releaseFilmExistsQuery, f.FilmID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
			return nil, 0, domain.ErrFilmNotFound
		} else if err != nil {
			return nil, 0, err
		}
	}

	args := []any{
		dateArgument(f.From),
		dateArgument(f.To),
		f.FilmID,
		f.GenreID,
		user,
		f.Region == domain.ReleaseRegionWorld,
	}
	var total int64

	if err = tx.QueryRowContext(ctx, countReleasesQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)

	rows, err := tx.QueryContext(ctx, listReleasesQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	items := []domain.Release{}

	for rows.Next() {
		var event domain.Release
		film := &event.Film

		err = rows.Scan(&event.WorldPremiereDate, &event.RussiaPremiereDate,
			&film.ID, &film.Title, &film.OriginalTitle, &film.FilmType, &film.ReleaseYear, &film.DurationMin, &film.AgeLimit, &film.Description, &film.PosterURL, &film.TrailerURL, &film.PosterStorageKey)
		if err != nil {
			_ = rows.Close()
			return nil, 0, err
		}

		items = append(items, event)
	}

	err = rows.Err()
	_ = rows.Close()

	if err != nil {
		return nil, 0, err
	}

	films := []domain.Film{}

	positions := map[domain.FilmID]int{}
	for _, event := range items {
		if _, ok := positions[event.Film.ID]; !ok {
			positions[event.Film.ID] = len(films)
			films = append(films, event.Film)
		}
	}

	if err = attachGenresTx(ctx, tx, films, storage.NewOperationRecorder(r.appLogger)); err != nil {
		return nil, 0, err
	}

	for i := range items {
		items[i].Film = films[positions[items[i].Film.ID]]
	}

	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (r *ReleaseRepo) Update(ctx context.Context, id int64, in domain.ReleaseInput) error {
	result, err := r.db.ExecContext(ctx, updateReleaseDatesQuery, id, in.WorldPremiereDateSet, in.WorldPremiereDate, in.RussiaPremiereDateSet, in.RussiaPremiereDate)
	if err != nil {
		return releaseDBError(err)
	}

	n, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return domain.ErrFilmNotFound
	}

	return nil
}

func (r *ReleaseRepo) SetSubscription(ctx context.Context, user, id int64, on bool, days []int, replaceReminders bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()
	var available, testFilm bool

	err = tx.QueryRowContext(ctx, checkReleaseSubscriptionQuery, id).Scan(&available, &testFilm)
	if errors.Is(err, sql.ErrNoRows) {
		if !on {
			return nil
		}

		return domain.ErrFilmNotFound
	}

	if err != nil {
		return err
	}

	if !on {
		if testFilm {
			if err = cancelTestPush(ctx, tx, user, id); err != nil {
				return err
			}
		}

		if _, err = tx.ExecContext(ctx, deleteReleaseSubscriptionQuery, user, id); err != nil {
			return err
		}

		return tx.Commit()
	}

	var subscribed bool
	if err = tx.QueryRowContext(ctx, releaseSubscriptionExistsQuery, user, id).Scan(&subscribed); err != nil {
		return err
	}

	if subscribed && (testFilm || !replaceReminders) {
		return tx.Commit()
	}

	if !subscribed && !available && !testFilm {
		return domain.ErrReleaseUnavailable
	}

	if testFilm {
		if err = scheduleTestPush(ctx, tx, user, id); err != nil {
			return err
		}

		return tx.Commit()
	}

	_, err = tx.ExecContext(ctx, insertReleaseSubscriptionQuery, user, id)
	if err != nil {
		return releaseDBError(err)
	}

	_, err = tx.ExecContext(ctx, deleteReleaseSubscriptionRemindersQuery, user, id)
	if err != nil {
		return releaseDBError(err)
	}

	for _, day := range days {
		_, err = tx.ExecContext(ctx, insertReleaseSubscriptionReminderQuery, user, id, day)
		if err != nil {
			return releaseDBError(err)
		}
	}

	return tx.Commit()
}

func (r *ReleaseRepo) Notifications(ctx context.Context, user int64, limit, offset int) ([]domain.Notification, int64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		ReadOnly:  true,
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return nil, 0, err
	}

	defer func() { _ = tx.Rollback() }()

	var total int64
	if err = tx.QueryRowContext(ctx, countReleaseNotificationsQuery, user).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := tx.QueryContext(ctx, listReleaseNotificationsQuery, user, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	items := []domain.Notification{}

	for rows.Next() {
		var n domain.Notification
		if err = scanReleaseNotification(rows, &n); err != nil {
			_ = rows.Close()
			return nil, 0, err
		}

		items = append(items, n)
	}

	err = rows.Err()
	_ = rows.Close()

	if err != nil {
		return nil, 0, err
	}

	if err = tx.Commit(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (r *ReleaseRepo) ReadNotification(ctx context.Context, user, id int64) error {
	result, err := r.db.ExecContext(ctx, markReleaseNotificationReadQuery, id, user)
	if err != nil {
		return err
	}

	n, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return domain.ErrNotificationNotFound
	}

	return nil
}

// одна подписка на один фильм
func (r *ReleaseRepo) DeliverReminders(ctx context.Context, now time.Time) (int64, error) {
	var delivered int64

	for offset := 0; ; {
		candidates, err := r.ListReminderCandidates(ctx, releaseReminderBatchSize, offset)
		if err != nil {
			return delivered, err
		}

		for _, candidate := range candidates {
			created, err := r.deliverReminder(ctx, candidate, now)
			if err != nil {
				return delivered, err
			}

			if created {
				delivered++
			}
		}

		if len(candidates) < releaseReminderBatchSize {
			return delivered, nil
		}

		offset += len(candidates)
	}
}

// обработка одной подписки
func (r *ReleaseRepo) deliverReminder(ctx context.Context, candidate domain.ReleaseReminderCandidate, now time.Time) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer func() { _ = tx.Rollback() }()

	current, selectedDay, ready, err := r.prepareReminder(ctx, tx, candidate, now)
	if err != nil || !ready {
		return false, err
	}

	message, err := current.ReminderMessage(now)
	if err != nil {
		return false, err
	}

	// помечаем старые напоминания как устаревшие и создаём новое
	_, err = tx.ExecContext(ctx, supersedeRemindersQuery, current.AccountID, current.FilmID, current.ReleaseRevision, selectedDay, now)
	if err != nil {
		return false, err
	}

	var notificationID int64
	err = tx.QueryRowContext(ctx, insertReminderNotificationQuery, current.AccountID, current.FilmID, current.ReleaseRevision, selectedDay, message, now).Scan(&notificationID)

	created := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	if err = enqueueNotificationPush(ctx, tx, current, selectedDay, now); err != nil {
		return false, err
	}

	for _, day := range current.RemindBeforeDays {
		if day < selectedDay {
			continue
		}

		if _, err = tx.ExecContext(ctx, insertReminderProcessingQuery, current.AccountID, current.FilmID, current.ReleaseRevision, day, now); err != nil {
			return false, err
		}
	}

	if err = tx.Commit(); err != nil {
		return false, err
	}

	if created && r.appLogger != nil {
		r.appLogger.InfoContext(ctx, "release notification created", map[string]any{
			"notification_id":    notificationID,
			"account_id":         current.AccountID,
			"film_id":            current.FilmID,
			"release_revision":   current.ReleaseRevision,
			"remind_before_days": selectedDay,
		})
	}

	return created, nil
}

func (r *ReleaseRepo) ListReminderCandidates(ctx context.Context, limit, offset int) ([]domain.ReleaseReminderCandidate, error) {
	rows, err := r.db.QueryContext(ctx, listReminderCandidatesQuery, limit, offset)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()

	items := make([]domain.ReleaseReminderCandidate, 0) // кандидаты, которые вернём
	indexes := make(map[[2]int64]int)                   // пользователь + фильм

	for rows.Next() {
		var candidate domain.ReleaseReminderCandidate
		var day int

		err = rows.Scan(&candidate.AccountID,
			&candidate.FilmID,
			&candidate.Title,
			&candidate.WorldPremiereDate,
			&candidate.RussiaPremiereDate,
			&candidate.ReleaseRevision,
			&day)
		if err != nil {
			return nil, err
		}

		key := [2]int64{candidate.AccountID, int64(candidate.FilmID)}

		index, exists := indexes[key]
		if !exists {
			index = len(items)
			indexes[key] = index

			items = append(items, candidate)
		}

		items[index].RemindBeforeDays = append(items[index].RemindBeforeDays, day)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *ReleaseRepo) hasProcessedReminder(ctx context.Context, tx *sql.Tx, candidate domain.ReleaseReminderCandidate, selectedDay int) (bool, error) {
	var processed bool
	err := tx.QueryRowContext(ctx, hasProcessedReminderQuery, candidate.AccountID, candidate.FilmID, candidate.ReleaseRevision, selectedDay).Scan(&processed)

	return processed, err
}

func (r *ReleaseRepo) lockReminderFilm(ctx context.Context, tx *sql.Tx, candidate domain.ReleaseReminderCandidate) (domain.ReleaseReminderCandidate, error) {
	err := tx.QueryRowContext(ctx, lockReminderFilmQuery, candidate.FilmID).Scan(&candidate.Title, &candidate.WorldPremiereDate, &candidate.RussiaPremiereDate, &candidate.ReleaseRevision)

	return candidate, err
}

// проверяем подписку и читаем дни
func (r *ReleaseRepo) refreshReminderSubscription(ctx context.Context, tx *sql.Tx, candidate domain.ReleaseReminderCandidate) (domain.ReleaseReminderCandidate, bool, error) {
	// блокируем подписку
	var accountID int64

	err := tx.QueryRowContext(ctx, lockReminderSubscriptionQuery, candidate.AccountID, candidate.FilmID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return candidate, false, nil
	}

	if err != nil {
		return candidate, false, err
	}

	// читаем дни
	rows, err := tx.QueryContext(ctx, listReminderDaysQuery, candidate.AccountID, candidate.FilmID)
	if err != nil {
		return candidate, false, err
	}

	defer func() { _ = rows.Close() }()

	candidate.RemindBeforeDays = make([]int, 0)

	for rows.Next() {
		var day int
		if err = rows.Scan(&day); err != nil {
			return candidate, false, err
		}

		candidate.RemindBeforeDays = append(candidate.RemindBeforeDays, day)
	}

	if err = rows.Err(); err != nil {
		return candidate, false, err
	}

	return candidate, true, nil
}

// подготовка подписки к обработке
func (r *ReleaseRepo) prepareReminder(ctx context.Context, tx *sql.Tx, candidate domain.ReleaseReminderCandidate, now time.Time) (domain.ReleaseReminderCandidate, int, bool, error) {
	current, err := r.lockReminderFilm(ctx, tx, candidate)
	if errors.Is(err, sql.ErrNoRows) {
		return candidate, 0, false, nil
	}

	if err != nil {
		return candidate, 0, false, err
	}

	if current.ReleaseRevision != candidate.ReleaseRevision {
		return current, 0, false, nil
	}

	var subscribed bool

	current, subscribed, err = r.refreshReminderSubscription(ctx, tx, current)
	if err != nil {
		return current, 0, false, err
	}

	if !subscribed || len(current.RemindBeforeDays) == 0 {
		return current, 0, false, nil
	}

	release := domain.Release{WorldPremiereDate: current.WorldPremiereDate, RussiaPremiereDate: current.RussiaPremiereDate}

	premiereDate, _, available := release.ReminderPremiere()
	if !available {
		return current, 0, false, nil
	}

	selectedDay, due, err := domain.LatestDueReminder(premiereDate, current.RemindBeforeDays, now)
	if err != nil {
		return current, 0, false, err
	}

	// рано или день премьеры закончился
	if !due {
		return current, 0, false, nil
	}

	processed, err := r.hasProcessedReminder(ctx, tx, current, selectedDay)
	if err != nil {
		return current, 0, false, err
	}

	if processed {
		return current, 0, false, nil
	}

	return current, selectedDay, true, nil
}
