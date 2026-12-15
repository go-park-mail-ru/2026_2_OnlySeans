package repository

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

type FilmLocationRepository interface {
	ListFilmLocations(ctx context.Context, filmID domain.FilmID) ([]domain.FilmLocation, error)
	ListMapAllLocations(ctx context.Context, limit int32, offset int64) ([]domain.FilmLocation, error)
	CreateFilmLocation(ctx context.Context, location domain.FilmLocation) (*domain.FilmLocation, error)
	UpdateFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64, patch domain.FilmLocationPatch) (*domain.FilmLocation, error)
	DeleteFilmLocation(ctx context.Context, filmID domain.FilmID, locationID int64) error
}
