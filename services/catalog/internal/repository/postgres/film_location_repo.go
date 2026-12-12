package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

const (
	filmLocationFilmFK = "film_location_film_id_fkey"

	filmLocationColumns = `id, film_id, name, kind, description, COALESCE(address, ''),
	to_json(ARRAY(SELECT p.photo_url FROM film_location_photo p
		WHERE p.film_location_id = film_location.id GROUP BY p.photo_url ORDER BY min(p.sort_order))),
	latitude, longitude, sort_order, published,
	(SELECT f.title FROM film f WHERE f.id = film_location.film_id),
	COALESCE((SELECT f.production_year FROM film f WHERE f.id = film_location.film_id), 0),
	to_json(ARRAY(SELECT g.name FROM film_genre fg JOIN genre g ON g.id = fg.genre_id
		WHERE fg.film_id = film_location.film_id ORDER BY g.name)),
	category, visitable, country`

	listFilmLocationsQuery = `SELECT ` + filmLocationColumns + `
		FROM film_location WHERE film_id = $1 AND (published OR $2)
		ORDER BY sort_order, id`

	listPublishedFilmLocationsQuery = `SELECT ` + filmLocationColumns + `
		FROM film_location WHERE published ORDER BY film_id, sort_order, id`

	getFilmLocationQuery = `SELECT ` + filmLocationColumns + ` FROM film_location WHERE id = $1`

	filmExistsQuery = `SELECT EXISTS (SELECT 1 FROM film WHERE id = $1)`

	createFilmLocationQuery = `INSERT INTO film_location
		(film_id, name, kind, description, address, photo_url, latitude, longitude, sort_order, published, category, visitable, country)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9, $10, $11, $12, $13)
		RETURNING id`

	updateFilmLocationQuery = `UPDATE film_location SET
		name = COALESCE($3, name), kind = COALESCE($4, kind), description = COALESCE($5, description),
		address = CASE WHEN $6::text IS NULL THEN address ELSE NULLIF($6, '') END,
		photo_url = CASE WHEN $7::text IS NULL THEN photo_url ELSE NULLIF($7, '') END,
		latitude = CASE WHEN $8 THEN $9 ELSE latitude END,
		longitude = CASE WHEN $8 THEN $10 ELSE longitude END,
		sort_order = COALESCE($11, sort_order), published = COALESCE($12, published),
		category = COALESCE($13, category), visitable = COALESCE($14, visitable), country = COALESCE($15, country)
		WHERE film_id = $1 AND id = $2 RETURNING id`

	deleteFilmLocationQuery = `DELETE FROM film_location WHERE film_id = $1 AND id = $2`

	deleteExtraFilmLocationPhotosQuery = `DELETE FROM film_location_photo
		WHERE film_location_id = $1 AND sort_order > 0`

	insertExtraFilmLocationPhotosQuery = `INSERT INTO film_location_photo (film_location_id, sort_order, photo_url)
		SELECT $1, position, url FROM unnest($2::text[]) WITH ORDINALITY AS photos(url, position)`
)

type FilmLocationRepo struct {
	db *sql.DB
}

func NewFilmLocationRepo(db *sql.DB) *FilmLocationRepo {
	return &FilmLocationRepo{db: db}
}

func (r *FilmLocationRepo) ListFilmLocations(ctx context.Context, filmID domain.FilmID, includeDrafts bool) ([]domain.FilmLocation, error) {
	locations, err := r.queryFilmLocations(ctx, listFilmLocationsQuery, filmID, includeDrafts)
	if err != nil {
		return nil, err
	}

	if len(locations) == 0 {
		var exists bool
		if err := r.db.QueryRowContext(ctx, filmExistsQuery, filmID).Scan(&exists); err != nil {
			return nil, err
		}

		if !exists {
			return nil, domain.ErrFilmNotFound
		}
	}

	return locations, nil
}

func (r *FilmLocationRepo) ListPublishedLocations(ctx context.Context) ([]domain.FilmLocation, error) {
	return r.queryFilmLocations(ctx, listPublishedFilmLocationsQuery)
}

func (r *FilmLocationRepo) queryFilmLocations(ctx context.Context, query string, args ...any) ([]domain.FilmLocation, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	locations := make([]domain.FilmLocation, 0)

	for rows.Next() {
		location, err := scanFilmLocation(rows)
		if err != nil {
			return nil, err
		}

		locations = append(locations, location)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return locations, nil
}

func (r *FilmLocationRepo) CreateFilmLocation(ctx context.Context, location domain.FilmLocation) (domain.FilmLocation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.FilmLocation{}, err
	}
	defer func() { _ = tx.Rollback() }()

	latitude, longitude := filmLocationCoordinateArgs(location.Coordinates)
	var id int64
	err = tx.QueryRowContext(ctx, createFilmLocationQuery, location.FilmID, location.Name, location.Kind,
		location.Description, location.Address, location.PhotoURL, latitude, longitude, location.SortOrder, location.Published,
		location.Category, location.Visitable, location.Country).Scan(&id)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == filmLocationFilmFK {
		return domain.FilmLocation{}, domain.ErrFilmNotFound
	}

	if err != nil {
		return domain.FilmLocation{}, err
	}

	return finishFilmLocationWrite(ctx, tx, id, location.PhotoURLs)
}

func (r *FilmLocationRepo) UpdateFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64, patch domain.FilmLocationPatch) (domain.FilmLocation, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.FilmLocation{}, err
	}
	defer func() { _ = tx.Rollback() }()

	latitude, longitude := filmLocationCoordinateArgs(patch.Coordinates)
	var id int64

	err = tx.QueryRowContext(ctx, updateFilmLocationQuery,
		filmID, locationID, patch.Name, patch.Kind, patch.Description, patch.Address, patch.PhotoURL,
		patch.ClearCoordinates || patch.Coordinates != nil, latitude, longitude, patch.SortOrder, patch.Published,
		patch.Category, patch.Visitable, patch.Country).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FilmLocation{}, domain.ErrFilmLocationNotFound
	}

	if err != nil {
		return domain.FilmLocation{}, err
	}

	var photos []string
	if patch.PhotoURLs != nil {
		photos = *patch.PhotoURLs
	}

	return finishFilmLocationWrite(ctx, tx, id, photos)
}

func finishFilmLocationWrite(ctx context.Context, tx *sql.Tx, id int64, photos []string) (domain.FilmLocation, error) {
	if photos != nil {
		if _, err := tx.ExecContext(ctx, deleteExtraFilmLocationPhotosQuery, id); err != nil {
			return domain.FilmLocation{}, err
		}

		if len(photos) > 1 {
			if _, err := tx.ExecContext(ctx, insertExtraFilmLocationPhotosQuery, id, photos[1:]); err != nil {
				return domain.FilmLocation{}, err
			}
		}
	}

	location, err := scanFilmLocation(tx.QueryRowContext(ctx, getFilmLocationQuery, id))
	if err != nil {
		return domain.FilmLocation{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.FilmLocation{}, err
	}

	return location, nil
}

func (r *FilmLocationRepo) DeleteFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64) error {
	result, err := r.db.ExecContext(ctx, deleteFilmLocationQuery, filmID, locationID)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return domain.ErrFilmLocationNotFound
	}

	return err
}

func filmLocationCoordinateArgs(coordinates *domain.Coordinates) (latitude, longitude any) {
	if coordinates == nil {
		return nil, nil
	}

	return coordinates.Latitude, coordinates.Longitude
}

func scanFilmLocation(row interface{ Scan(...any) error }) (domain.FilmLocation, error) {
	var location domain.FilmLocation
	var latitude, longitude sql.NullFloat64

	var photos, genres []byte
	if err := row.Scan(&location.ID, &location.FilmID, &location.Name, &location.Kind, &location.Description,
		&location.Address, &photos, &latitude, &longitude, &location.SortOrder, &location.Published, &location.FilmTitle,
		&location.FilmYear, &genres, &location.Category, &location.Visitable, &location.Country); err != nil {
		return domain.FilmLocation{}, err
	}

	if err := json.Unmarshal(photos, &location.PhotoURLs); err != nil {
		return domain.FilmLocation{}, err
	}

	if err := json.Unmarshal(genres, &location.FilmGenres); err != nil {
		return domain.FilmLocation{}, err
	}

	if len(location.PhotoURLs) > 0 {
		location.PhotoURL = location.PhotoURLs[0]
	}

	if latitude.Valid && longitude.Valid {
		location.Coordinates = &domain.Coordinates{
			Latitude:  latitude.Float64,
			Longitude: longitude.Float64,
		}
	}

	return location, nil
}
