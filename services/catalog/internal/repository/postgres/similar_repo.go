package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const listSimilarFilmsQuery = `
	SELECT ` + filmColumns + `
	FROM film_similar_ranking AS ranking
	JOIN film AS f ON f.id = ranking.similar_film_id
	WHERE ranking.film_id = $1 AND f.film_type = $2
	ORDER BY ranking.position`

func (s *FilmRepo) ListSimilarFilms(ctx context.Context, id domain.FilmID) (_ []domain.Film, operationErr error) {
	operationLog := s.operations.Start(ctx, "postgres", "film.list_similar_films", map[string]any{"film_id": id})

	defer func() { operationLog.Finish(operationErr) }()

	operationLog.Stage = "begin"

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin list similar films: %w", err)
	}

	defer func() { _ = tx.Rollback() }()

	operationLog.Stage = "query"
	var filmType domain.FilmType

	err = tx.QueryRowContext(ctx, `SELECT film_type FROM film WHERE id = $1`, id).Scan(&filmType)
	if errors.Is(err, sql.ErrNoRows) {
		operationLog.NotFound = true
		return nil, domain.ErrFilmNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("load source film %d: %w", id, err)
	}

	rows, err := tx.QueryContext(ctx, listSimilarFilmsQuery, id, filmType)
	if err != nil {
		return nil, fmt.Errorf("list similar films for %d: %w", id, err)
	}

	defer func() { _ = rows.Close() }()

	films := make([]domain.Film, 0)

	for rows.Next() {
		film, err := scanFilm(rows)
		if err != nil {
			return nil, fmt.Errorf("scan similar film: %w", err)
		}

		films = append(films, film)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list similar films for %d: %w", id, err)
	}

	if err := attachGenresTx(ctx, tx, films, s.operations); err != nil {
		return nil, err
	}

	operationLog.Stage = "commit"

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit list similar films: %w", err)
	}

	return films, nil
}
