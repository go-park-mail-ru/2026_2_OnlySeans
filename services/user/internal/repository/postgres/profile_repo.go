package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	opProfileGetProfile = "profile.get_profile"
)

type ProfileRepo struct {
	db         pgutil.DB
	operations storage.OperationRecorder
}

var _ repository.ProfileReader = (*ProfileRepo)(nil)

func NewProfileRepo(db pgutil.DB, appLogger logger.Logger, observers ...storage.ExternalObserver) *ProfileRepo {
	return &ProfileRepo{
		db:         db,
		operations: storage.NewOperationRecorder(appLogger, observers...),
	}
}

const (
	getProfileUserQuery = `
        SELECT a.id, a.email, a.username, a.created_at,
            (SELECT storage_key FROM file WHERE id = a.avatar_file_id),
            (SELECT count(*) FROM review WHERE account_id = a.id AND deleted_at IS NULL)
            ,COALESCE(latest.film_id,0),COALESCE(latest.film_title,''),COALESCE(latest.title,''),COALESCE(latest.content,''),COALESCE(latest.score,0)
        FROM account AS a
        LEFT JOIN LATERAL (
            SELECT r.film_id,f.title AS film_title,r.title,r.content,fr.score
            FROM review r JOIN film f ON f.id=r.film_id
            LEFT JOIN film_rating fr ON fr.account_id=r.account_id AND fr.film_id=r.film_id
            WHERE r.account_id=a.id AND r.deleted_at IS NULL
            ORDER BY r.created_at DESC,r.id DESC LIMIT 1
        ) latest ON true WHERE a.id = $1 AND a.deleted_at IS NULL`

	profileFilmColumns = `
        f.id, f.title, f.production_year, f.film_type, f.age_limit,
        COALESCE((SELECT string_agg(g.name, ', ' ORDER BY g.name)
            FROM film_genre AS fg JOIN genre AS g ON g.id = fg.genre_id WHERE fg.film_id = f.id), ''),
        (SELECT fl.external_url FROM film_file AS ff JOIN file AS fl ON fl.id = ff.file_id
            WHERE ff.film_id = f.id AND ff.file_role = 'poster' ORDER BY ff.sort_order LIMIT 1),
        (SELECT CASE WHEN fl.external_url IS NULL THEN fl.storage_key END
            FROM film_file AS ff JOIN file AS fl ON fl.id = ff.file_id
            WHERE ff.film_id = f.id AND ff.file_role = 'poster' ORDER BY ff.sort_order LIMIT 1),
        COALESCE((SELECT avg(score) FROM film_rating WHERE film_id = f.id), 0)`

	getProfileFavoritesQuery = `SELECT ` + profileFilmColumns + `
        FROM folder AS folder
        JOIN folder_item AS item ON item.folder_id = folder.id
        JOIN film AS f ON f.id = item.film_id
        WHERE folder.account_id = $1 AND folder.folder_type = 'favorite'
        ORDER BY item.created_at DESC, f.id`

	getProfileRatingsQuery = `SELECT ` + profileFilmColumns + `, rating.score
        FROM film_rating AS rating JOIN film AS f ON f.id = rating.film_id
        WHERE rating.account_id = $1
        ORDER BY rating.updated_at DESC, f.id`
)

func (r *ProfileRepo) GetProfile(ctx context.Context, id int64) (_ *domain.Profile, operationErr error) {
	operation := r.operations.Start(ctx, storage.BackendPostgres, opProfileGetProfile, map[string]any{
		logger.FieldUserID: id,
	})

	operation.Stage = storage.StageBegin

	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrUserNotFound)
		operation.Finish(operationErr)
	}()

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("begin profile read: %w", err)
	}

	defer pgutil.Rollback(tx, &operationErr)

	profile := &domain.Profile{}

	err = tx.QueryRowContext(ctx, getProfileUserQuery, id).Scan(&profile.User.ID, &profile.User.Email, &profile.User.Username, &profile.User.CreatedAt, &profile.User.AvatarFilename, &profile.Reviews, &profile.LatestReview.FilmID, &profile.LatestReview.FilmTitle, &profile.LatestReview.Title, &profile.LatestReview.Content, &profile.LatestReview.Score)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("read profile user: %w", err)
	}

	profile.Favorites, err = readProfileFilms(ctx, tx, getProfileFavoritesQuery, id, false)
	if err != nil {
		return nil, fmt.Errorf("read profile favorites: %w", err)
	}

	profile.Ratings, err = readProfileFilms(ctx, tx, getProfileRatingsQuery, id, true)
	if err != nil {
		return nil, fmt.Errorf("read profile ratings: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit profile read: %w", err)
	}

	return profile, nil
}

func readProfileFilms(ctx context.Context, tx *sql.Tx, query string, id int64, withScore bool) (_ []domain.ProfileFilm, operationErr error) {
	rows, err := tx.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}

	defer pgutil.CloseRows(rows, &operationErr)

	films := make([]domain.ProfileFilm, 0)

	for rows.Next() {
		var film domain.ProfileFilm
		values := []any{&film.ID, &film.Title, &film.Year, &film.Type, &film.AgeLimit, &film.Genres, &film.PosterURL, &film.PosterStorageKey, &film.Average}
		var score int32

		if withScore {
			values = append(values, &score)
		}

		if err := rows.Scan(values...); err != nil {
			return nil, err
		}

		if withScore {
			film.Score = &score
		}

		films = append(films, film)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return films, nil
}
