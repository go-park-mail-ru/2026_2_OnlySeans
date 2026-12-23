package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	opReviewCreate     = "review.create"
	opReviewDelete     = "review.delete"
	opReviewGetByID    = "review.get_by_id"
	opReviewListByFilm = "review.list_by_film"
	opReviewUpdate     = "review.update"
)

const (
	reviewFilmForeignKey = "review_film_id_fkey"
	foreignKeyViolation  = "23503"

	reviewColumns = `id,
    CASE WHEN COALESCE((SELECT is_private FROM account WHERE id = review.account_id AND deleted_at IS NULL), false)
        THEN 0 ELSE account_id END,
    film_id, title, content, contains_spoilers, version, created_at, updated_at,
    CASE WHEN COALESCE((SELECT is_private FROM account WHERE id = review.account_id AND deleted_at IS NULL), false)
        THEN 'Анонимный пользователь'
        ELSE COALESCE((SELECT username FROM account WHERE id = review.account_id AND deleted_at IS NULL), '') END`

	createReviewQuery = `
		INSERT INTO review (account_id, film_id, title, content, contains_spoilers)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ` + reviewColumns

	getReviewQuery = `
		SELECT ` + reviewColumns +
		` FROM review
		WHERE id = $1 AND deleted_at IS NULL`

	listReviewsQuery = `
		SELECT ` + reviewColumns +
		`
			FROM review
			WHERE film_id = $1 AND deleted_at IS NULL
			ORDER BY id DESC
			LIMIT $2 OFFSET $3`

	countReviewsQuery = `
		SELECT count(*) FROM review
		WHERE film_id = $1 AND deleted_at IS NULL`

	updateReviewQuery = `
		UPDATE review
		SET title = $2, content = $3, contains_spoilers = $4, version = version + 1
		WHERE id = $1 AND version = $5 AND deleted_at IS NULL
		RETURNING ` + reviewColumns

	reviewVersionQuery = `
		SELECT version FROM review
		WHERE id = $1 AND deleted_at IS NULL`

	deleteReviewQuery = `
		UPDATE review SET deleted_at = now(), deleted_by = $2
		WHERE id = $1 AND deleted_at IS NULL
	`

	getFilmQuery = `SELECT id FROM film WHERE id = $1`
)

type PostgresReviewRepo struct {
	appLogger logger.Logger
	db        *sql.DB
}

func NewPostgresReviewRepo(db *sql.DB, appLogger logger.Logger) *PostgresReviewRepo {
	return &PostgresReviewRepo{
		appLogger: appLogger,
		db:        db,
	}
}

func (r *PostgresReviewRepo) GetFilmByID(ctx context.Context, id domain.FilmID) (domain.Film, error) {
	var film domain.Film
	if err := r.db.QueryRowContext(ctx, getFilmQuery, id).Scan(&film.ID); errors.Is(err, sql.ErrNoRows) {
		return domain.Film{}, domain.ErrFilmNotFound
	} else if err != nil {
		return domain.Film{}, fmt.Errorf("get film %d: %w", id, err)
	}

	return film, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanReview(row rowScanner) (domain.Review, error) {
	var review domain.Review
	err := row.Scan(
		&review.ID,
		&review.AuthorID,
		&review.FilmID,
		&review.Title,
		&review.Content,
		&review.ContainsSpoilers,
		&review.Version,
		&review.CreatedAt,
		&review.UpdatedAt,
		&review.AuthorUsername,
	)

	return review, err
}

func (r *PostgresReviewRepo) GetByID(ctx context.Context, id domain.ReviewID) (_ *domain.Review, operationErr error) {
	operationLog := storage.StartOperation(ctx, r.appLogger, storage.BackendPostgres, opReviewGetByID, map[string]any{
		logger.FieldReviewID: id,
	})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = storage.StageQuery
	review, err := scanReview(r.db.QueryRowContext(ctx, getReviewQuery, id))

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrReviewNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get review %d: %w", id, err)
	}

	return &review, nil
}

func (r *PostgresReviewRepo) Update(ctx context.Context, id domain.ReviewID, changes domain.ReviewUpdate) (_ *domain.Review, operationErr error) {
	operationLog := storage.StartOperation(ctx, r.appLogger, storage.BackendPostgres, opReviewUpdate, map[string]any{
		logger.FieldReviewID: id,
	})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = storage.StageBegin

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if err != nil {
		return nil, fmt.Errorf("update review %d: %w", id, err)
	}

	defer pgutil.Rollback(tx, &operationErr)

	operationLog.Stage = storage.StageQuery
	review, err := scanReview(tx.QueryRowContext(ctx, updateReviewQuery,
		id, changes.Input.Title, changes.Input.Content, changes.Input.ContainsSpoilers, changes.Version))

	if errors.Is(err, sql.ErrNoRows) {
		var current int
		operationLog.Stage = storage.StageQuery

		switch err := tx.QueryRowContext(ctx, reviewVersionQuery, id).Scan(&current); {
		case errors.Is(err, sql.ErrNoRows):
			return nil, domain.ErrReviewNotFound
		case err != nil:
			return nil, fmt.Errorf("update review %d: %w", id, err)
		default:
			return nil, fmt.Errorf("%w: expected version %d, actual %d",
				domain.ErrVersionConflict, changes.Version, current)
		}
	}

	if err != nil {
		return nil, fmt.Errorf("update review %d: %w", id, err)
	}

	operationLog.Stage = storage.StageCommit

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("update review %d: %w", id, err)
	}

	return &review, nil
}

func (r *PostgresReviewRepo) Delete(ctx context.Context, id domain.ReviewID, deletedBy domain.UserID) (operationErr error) {
	operationLog := storage.StartOperation(ctx, r.appLogger, storage.BackendPostgres, opReviewDelete, map[string]any{
		logger.FieldReviewID: id,
	})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = storage.StageQuery

	result, err := r.db.ExecContext(ctx, deleteReviewQuery, id, deletedBy)
	if err != nil {
		return fmt.Errorf("delete review %d: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete review %d: %w", id, err)
	}

	if affected == 0 {
		return domain.ErrReviewNotFound
	}

	return nil
}

func (r *PostgresReviewRepo) Create(ctx context.Context, authorID domain.UserID, filmID domain.FilmID, input domain.ReviewInput) (_ *domain.Review, operationErr error) {
	operationLog := storage.StartOperation(ctx, r.appLogger, storage.BackendPostgres, opReviewCreate, map[string]any{
		logger.FieldUserID: authorID,
		logger.FieldFilmID: filmID,
	})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = storage.StageQuery

	review, err := scanReview(r.db.QueryRowContext(ctx, createReviewQuery, authorID, filmID, input.Title, input.Content, input.ContainsSpoilers))
	if err == nil {
		return &review, nil
	}
	var pgErr *pgconn.PgError

	if errors.As(err, &pgErr) {
		if pgErr.Code == storage.UniqueViolation {
			return nil, domain.ErrReviewExists
		}

		if pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == reviewFilmForeignKey {
			return nil, domain.ErrFilmNotFound
		}
	}

	return nil, fmt.Errorf("create review: %w", err)
}

func (r *PostgresReviewRepo) ListByFilm(ctx context.Context, filmID domain.FilmID, limit, offset int) (_ []domain.Review, _ int, operationErr error) {
	operationLog := storage.StartOperation(ctx, r.appLogger, storage.BackendPostgres, opReviewListByFilm, map[string]any{
		logger.FieldFilmID: filmID,
		logger.FieldLimit:  limit,
		logger.FieldOffset: offset,
	})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = storage.StageBegin

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}

	defer pgutil.Rollback(tx, &operationErr)

	var total int
	operationLog.Stage = storage.StageQuery

	if err := tx.QueryRowContext(ctx, countReviewsQuery, filmID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count reviews: %w", err)
	}

	operationLog.Stage = storage.StageQuery

	rows, err := tx.QueryContext(ctx, listReviewsQuery, filmID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}

	defer pgutil.CloseRows(rows, &operationErr)

	list := make([]domain.Review, 0)

	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan review: %w", err)
		}

		list = append(list, review)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}

	operationLog.Stage = storage.StageCommit

	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("list reviews: %w", err)
	}

	return list, total, nil
}
