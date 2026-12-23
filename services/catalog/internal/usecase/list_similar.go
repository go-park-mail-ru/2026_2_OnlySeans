package usecase

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type ListSimilarFilmsUseCase interface {
	ListSimilarFilms(ctx context.Context, listSimilarFilmsInput ListSimilarFilmsInput) (*ListSimilarFilmsOutput, error)
}

type listSimilarFilmsUseCase struct {
	repo      repository.SimilarFilmReader
	metrics   BusinessMetrics
	appLogger logger.Logger
}

func NewListSimilarFilmsUseCase(repo repository.SimilarFilmReader, metrics BusinessMetrics, appLogger logger.Logger) ListSimilarFilmsUseCase {
	return &listSimilarFilmsUseCase{
		repo:      repo,
		metrics:   metrics,
		appLogger: appLogger,
	}
}

func (u *listSimilarFilmsUseCase) ListSimilarFilms(ctx context.Context, listSimilarFilmsInput ListSimilarFilmsInput) (_ *ListSimilarFilmsOutput, operationErr error) {
	defer func() {
		u.metrics.RecordBusinessOutcome("catalog.listSimilarFilms", operationErr == nil)
	}()

	if listSimilarFilmsInput.FilmID <= 0 {
		return nil, ErrInvalidFilmID
	}

	films, err := u.repo.ListSimilarFilms(ctx, listSimilarFilmsInput.FilmID)
	if err != nil {
		return nil, err
	}

	return &ListSimilarFilmsOutput{Films: films}, nil
}
