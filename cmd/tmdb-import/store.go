package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type catalogFilm struct {
	id            int64
	title         string
	originalTitle sql.NullString
	filmType      string
	year          int
	tmdbID        sql.NullInt64
}

func loadFilms(ctx context.Context, db *sql.DB, filmID int64, linked bool) ([]catalogFilm, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, title, original_title, film_type, production_year, tmdb_id
		FROM film
		WHERE ($1::bigint = 0 OR id = $1) AND ((tmdb_id IS NOT NULL) = $2)
		ORDER BY id`, filmID, linked)
	if err != nil {
		return nil, fmt.Errorf("load catalog films: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var films []catalogFilm

	for rows.Next() {
		var film catalogFilm
		if err := rows.Scan(&film.id, &film.title, &film.originalTitle, &film.filmType, &film.year, &film.tmdbID); err != nil {
			return nil, fmt.Errorf("read catalog film: %w", err)
		}

		films = append(films, film)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read catalog films: %w", err)
	}

	return films, nil
}

func saveMatch(ctx context.Context, db *sql.DB, film catalogFilm, tmdbID int64) error {
	result, err := db.ExecContext(ctx, `
		UPDATE film SET tmdb_id = $1
		WHERE id = $2 AND tmdb_id IS NULL AND film_type = $3 AND production_year = $4
		  AND title = $5 AND original_title IS NOT DISTINCT FROM $6`,
		tmdbID, film.id, film.filmType, film.year, film.title, film.originalTitle)
	if err != nil {
		return fmt.Errorf("save tmdb_id %d: %w", tmdbID, err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check saved TMDB ID: %w", err)
	}

	if count == 0 {
		return errors.New("film changed while matching; rerun import")
	}

	return nil
}

func saveKeywords(ctx context.Context, db *sql.DB, film catalogFilm, keywords []tmdbKeyword) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin keyword update: %w", err)
	}

	defer func() { _ = tx.Rollback() }()

	var id int64

	err = tx.QueryRowContext(ctx, `
		SELECT id FROM film WHERE id = $1 AND tmdb_id = $2 AND film_type = $3 FOR UPDATE`,
		film.id, film.tmdbID.Int64, film.filmType).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("film mapping changed while fetching keywords; rerun import")
	}

	if err != nil {
		return fmt.Errorf("lock film for keyword update: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM film_tmdb_keyword WHERE film_id = $1`, id); err != nil {
		return fmt.Errorf("replace existing keywords: %w", err)
	}

	for _, keyword := range keywords {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO tmdb_keyword (id, name) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name
			WHERE tmdb_keyword.name IS DISTINCT FROM EXCLUDED.name`, keyword.ID, keyword.Name); err != nil {
			return fmt.Errorf("save keyword %d: %w", keyword.ID, err)
		}

		if _, err := tx.ExecContext(ctx, `INSERT INTO film_tmdb_keyword (film_id, keyword_id) VALUES ($1, $2)`, id, keyword.ID); err != nil {
			return fmt.Errorf("link keyword %d: %w", keyword.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit keyword update: %w", err)
	}

	return nil
}
