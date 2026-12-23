package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	filmLocationBackend = "postgres"

	filmLocationListForFilmOperation = "film_location.list_for_film"
	filmLocationListMapOperation     = "film_location.list_map"
	filmLocationCreateOperation      = "film_location.create"
	filmLocationUpdateOperation      = "film_location.update"
	filmLocationDeleteOperation      = "film_location.delete"

	filmLocationStageList           = "list"
	filmLocationStageCheckFilm      = "check_film"
	filmLocationStageScan           = "scan_rows"
	filmLocationStageIterate        = "iterate_rows"
	filmLocationStageBegin          = "begin"
	filmLocationStageInsert         = "insert"
	filmLocationStageUpdate         = "update"
	filmLocationStageWritePhotos    = "write_photos"
	filmLocationStageReadAfterWrite = "read_after_write"
	filmLocationStageCommit         = "commit"
	filmLocationStageDelete         = "delete"

	filmLocationFilmFK = "film_location_film_id_fkey"

	filmLocationColumns = `id, film_id, name, kind, description, COALESCE(address, ''),
	to_json(ARRAY(SELECT p.photo_url FROM film_location_photo p
		WHERE p.film_location_id = film_location.id ORDER BY p.sort_order)),
	latitude, longitude, sort_order,
	(SELECT f.title FROM film f WHERE f.id = film_location.film_id),
	COALESCE((SELECT f.production_year FROM film f WHERE f.id = film_location.film_id), 0),
	to_json(ARRAY(SELECT g.name FROM film_genre fg JOIN genre g ON g.id = fg.genre_id
		WHERE fg.film_id = film_location.film_id ORDER BY g.name)),
	category, visitable, country`

	listFilmLocationsQuery = `SELECT ` + filmLocationColumns + `
		FROM film_location WHERE film_id = $1
		ORDER BY sort_order, id`

	listMapAllLocationsQuery = `SELECT ` + filmLocationColumns + `
		FROM film_location ORDER BY id LIMIT $1 OFFSET $2`

	getFilmLocationQuery = `SELECT ` + filmLocationColumns + ` FROM film_location WHERE id = $1`

	filmExistsQuery = `SELECT EXISTS (SELECT 1 FROM film WHERE id = $1)`

	createFilmLocationQuery = `INSERT INTO film_location
		(film_id, name, kind, description, address, latitude, longitude, sort_order, published, category, visitable, country)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, TRUE, $9, $10, $11)
		RETURNING id`

	updateFilmLocationQuery = `UPDATE film_location SET
		name = COALESCE($3, name), kind = COALESCE($4, kind), description = COALESCE($5, description),
		address = CASE WHEN $6::text IS NULL THEN address ELSE NULLIF($6, '') END,
		latitude = CASE WHEN $7 THEN $8 ELSE latitude END,
		longitude = CASE WHEN $7 THEN $9 ELSE longitude END,
		sort_order = COALESCE($10, sort_order),
		category = COALESCE($11, category), visitable = COALESCE($12, visitable), country = COALESCE($13, country)
		WHERE film_id = $1 AND id = $2 RETURNING id`

	deleteFilmLocationQuery = `DELETE FROM film_location WHERE film_id = $1 AND id = $2`

	deleteFilmLocationPhotosQuery = `DELETE FROM film_location_photo WHERE film_location_id = $1`

	insertFilmLocationPhotosQuery = `INSERT INTO film_location_photo (film_location_id, sort_order, photo_url)
		SELECT $1, position - 1, url FROM unnest($2::text[]) WITH ORDINALITY AS photos(url, position)`

	deleteFilmLocationPrimaryPhotoQuery = `DELETE FROM film_location_photo
		WHERE film_location_id = $1 AND (sort_order = (
            SELECT min(sort_order) FROM film_location_photo WHERE film_location_id = $1
        ) OR photo_url = $2)`

	insertFilmLocationPrimaryPhotoQuery = `INSERT INTO film_location_photo (film_location_id, sort_order, photo_url)
		VALUES ($1, 0, $2)`
)

type FilmLocationRepo struct {
	db         *sql.DB
	logger     logger.Logger
	operations storage.OperationRecorder
}

func NewFilmLocationRepo(db *sql.DB, appLogger logger.Logger) (*FilmLocationRepo, error) {
	if db == nil {
		return nil, errors.New("film location database is nil")
	}

	if appLogger == nil {
		return nil, errors.New("film location logger is required")
	}

	return &FilmLocationRepo{
		db:         db,
		logger:     appLogger,
		operations: storage.NewOperationRecorder(appLogger),
	}, nil
}

func (r *FilmLocationRepo) ListFilmLocations(ctx context.Context, filmID domain.FilmID) (_ []domain.FilmLocation, operationErr error) {
	operation := r.operations.Start(ctx, filmLocationBackend, filmLocationListForFilmOperation, map[string]any{
		"film_id": filmID,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = filmLocationStageList

	locations, err := r.queryFilmLocations(ctx, operation, listFilmLocationsQuery, filmID)
	if err != nil {
		return nil, err
	}

	if len(locations) == 0 {
		operation.Stage = filmLocationStageCheckFilm

		var exists bool
		if err := r.db.QueryRowContext(ctx, filmExistsQuery, filmID).Scan(&exists); err != nil {
			return nil, err
		}

		if !exists {
			operation.NotFound = true
			return nil, domain.ErrFilmNotFound
		}
	}

	r.logger.InfoContext(ctx, "film locations loaded", map[string]any{
		"film_id":        filmID,
		"location_count": len(locations),
	})

	return locations, nil
}

func (r *FilmLocationRepo) ListMapAllLocations(ctx context.Context, limit int32, offset int64) (_ []domain.FilmLocation, operationErr error) {
	operation := r.operations.Start(ctx, filmLocationBackend, filmLocationListMapOperation, map[string]any{
		"limit":  limit,
		"offset": offset,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = filmLocationStageList

	locations, err := r.queryFilmLocations(ctx, operation, listMapAllLocationsQuery, limit, offset)
	if err != nil {
		return nil, err
	}

	r.logger.InfoContext(ctx, "map film locations loaded", map[string]any{
		"limit":          limit,
		"offset":         offset,
		"location_count": len(locations),
	})

	return locations, nil
}

func (r *FilmLocationRepo) queryFilmLocations(ctx context.Context, operation *storage.Operation, query string, args ...any) ([]domain.FilmLocation, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer func() {
		if err := rows.Close(); err != nil {
			fields := map[string]any{
				"error": err.Error(),
			}

			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				fields["error"] = "postgres error: SQLSTATE " + pgErr.Code
			}

			r.logger.WarnContext(ctx, "close film location rows failed", fields)
		}
	}()

	locations := make([]domain.FilmLocation, 0)

	for rows.Next() {
		location, err := scanFilmLocation(rows)
		if err != nil {
			operation.Stage = filmLocationStageScan
			return nil, err
		}

		locations = append(locations, location)
	}

	if err := rows.Err(); err != nil {
		operation.Stage = filmLocationStageIterate

		r.logger.ErrorContext(ctx, "iterate film location rows failed", map[string]any{
			"rows_read": len(locations),
		})

		return nil, err
	}

	return locations, nil
}

func (r *FilmLocationRepo) CreateFilmLocation(ctx context.Context, location domain.FilmLocation) (_ *domain.FilmLocation, operationErr error) {
	operation := r.operations.Start(ctx, filmLocationBackend, filmLocationCreateOperation, map[string]any{
		"film_id": location.FilmID,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = filmLocationStageBegin

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}

	defer r.rollbackFilmLocationWrite(ctx, tx)

	operation.Stage = filmLocationStageInsert
	latitude, longitude := filmLocationCoordinateArgs(location.Coordinates)
	var id int64
	err = tx.QueryRowContext(ctx, createFilmLocationQuery, location.FilmID, location.Name, location.Kind,
		location.Description, location.Address, latitude, longitude, location.SortOrder,
		location.Category, location.Visitable, location.Country).Scan(&id)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == filmLocationFilmFK {
		operation.NotFound = true
		return nil, domain.ErrFilmNotFound
	}

	if err != nil {
		return nil, err
	}

	photos := location.PhotoURLs
	if photos == nil && location.PhotoURL != "" {
		photos = []string{location.PhotoURL}
	}

	operation.Stage = filmLocationStageWritePhotos

	if err := insertFilmLocationPhotos(ctx, tx, id, photos); err != nil {
		return nil, err
	}

	saved, err := finishFilmLocationWrite(ctx, tx, id, operation)
	if err != nil {
		return nil, err
	}

	r.logger.InfoContext(ctx, "film location created", map[string]any{
		"film_id":     saved.FilmID,
		"location_id": saved.ID,
		"photo_count": len(saved.PhotoURLs),
	})

	return saved, nil
}

func (r *FilmLocationRepo) UpdateFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64, patch domain.FilmLocationPatch) (_ *domain.FilmLocation, operationErr error) {
	operation := r.operations.Start(ctx, filmLocationBackend, filmLocationUpdateOperation, map[string]any{
		"film_id":     filmID,
		"location_id": locationID,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = filmLocationStageBegin

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}

	defer r.rollbackFilmLocationWrite(ctx, tx)

	operation.Stage = filmLocationStageUpdate
	latitude, longitude := filmLocationCoordinateArgs(patch.Coordinates)
	var id int64

	err = tx.QueryRowContext(ctx, updateFilmLocationQuery,
		filmID, locationID, patch.Name, patch.Kind, patch.Description, patch.Address,
		patch.ShouldClearCoordinates() || patch.Coordinates != nil, latitude, longitude, patch.SortOrder,
		patch.Category, patch.Visitable, patch.Country).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		operation.NotFound = true
		return nil, domain.ErrFilmLocationNotFound
	}

	if err != nil {
		return nil, err
	}

	operation.Stage = filmLocationStageWritePhotos

	if patch.PhotoURLs != nil {
		if err := replaceFilmLocationPhotos(ctx, tx, id, *patch.PhotoURLs); err != nil {
			return nil, err
		}
	}

	if patch.PhotoURLs == nil && patch.PhotoURL != nil {
		if err := updateFilmLocationPrimaryPhoto(ctx, tx, id, *patch.PhotoURL); err != nil {
			return nil, err
		}
	}

	saved, err := finishFilmLocationWrite(ctx, tx, id, operation)
	if err != nil {
		return nil, err
	}

	r.logger.InfoContext(ctx, "film location updated", map[string]any{
		"film_id":               saved.FilmID,
		"location_id":           saved.ID,
		"photo_count":           len(saved.PhotoURLs),
		"gallery_replaced":      patch.PhotoURLs != nil,
		"primary_photo_updated": patch.PhotoURLs == nil && patch.PhotoURL != nil,
	})

	return saved, nil
}

func (r *FilmLocationRepo) rollbackFilmLocationWrite(ctx context.Context, tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		r.logger.ErrorContext(ctx, "rollback film location transaction failed", map[string]any{
			"error_type": fmt.Sprintf("%T", err),
		})
	}
}

func replaceFilmLocationPhotos(ctx context.Context, tx *sql.Tx, id int64, photos []string) error {
	if _, err := tx.ExecContext(ctx, deleteFilmLocationPhotosQuery, id); err != nil {
		return err
	}

	return insertFilmLocationPhotos(ctx, tx, id, photos)
}

func insertFilmLocationPhotos(ctx context.Context, tx *sql.Tx, id int64, photos []string) error {
	if len(photos) == 0 {
		return nil
	}

	_, err := tx.ExecContext(ctx, insertFilmLocationPhotosQuery, id, photos)

	return err
}

func updateFilmLocationPrimaryPhoto(ctx context.Context, tx *sql.Tx, id int64, photo string) error {
	if _, err := tx.ExecContext(ctx, deleteFilmLocationPrimaryPhotoQuery, id, photo); err != nil || photo == "" {
		return err
	}

	_, err := tx.ExecContext(ctx, insertFilmLocationPrimaryPhotoQuery, id, photo)

	return err
}

func finishFilmLocationWrite(ctx context.Context, tx *sql.Tx, id int64, operation *storage.Operation) (*domain.FilmLocation, error) {
	operation.Stage = filmLocationStageReadAfterWrite

	location, err := scanFilmLocation(tx.QueryRowContext(ctx, getFilmLocationQuery, id))
	if err != nil {
		return nil, err
	}

	operation.Stage = filmLocationStageCommit

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &location, nil
}

func (r *FilmLocationRepo) DeleteFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64) (operationErr error) {
	operation := r.operations.Start(ctx, filmLocationBackend, filmLocationDeleteOperation, map[string]any{
		"film_id":     filmID,
		"location_id": locationID,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = filmLocationStageDelete

	result, err := r.db.ExecContext(ctx, deleteFilmLocationQuery, filmID, locationID)
	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		operation.NotFound = true
		return domain.ErrFilmLocationNotFound
	}

	r.logger.InfoContext(ctx, "film location deleted", map[string]any{
		"film_id":       filmID,
		"location_id":   locationID,
		"rows_affected": count,
	})

	return nil
}

func filmLocationCoordinateArgs(coordinates *domain.Coordinates) (*float64, *float64) {
	if coordinates == nil {
		return nil, nil
	}

	return &coordinates.Latitude, &coordinates.Longitude
}

func scanFilmLocation(row interface{ Scan(...any) error }) (domain.FilmLocation, error) {
	var location domain.FilmLocation
	var latitude, longitude sql.NullFloat64

	var photos, genres []byte
	if err := row.Scan(&location.ID, &location.FilmID, &location.Name, &location.Kind, &location.Description,
		&location.Address, &photos, &latitude, &longitude, &location.SortOrder, &location.FilmTitle,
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
