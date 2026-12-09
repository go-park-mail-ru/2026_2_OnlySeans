package usecase

import (
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
)

type ListSimilarFilmsInput struct {
	FilmID domain.FilmID
}

type ListSimilarFilmsOutput struct {
	Films []domain.Film
}
