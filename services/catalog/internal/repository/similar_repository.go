package repository

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

type SimilarFilmReader interface {
	ListSimilarFilms(ctx context.Context, filmID domain.FilmID) ([]domain.Film, error)
}
