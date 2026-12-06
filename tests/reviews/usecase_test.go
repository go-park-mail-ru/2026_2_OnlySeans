package reviews_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
)

const (
	existingFilm domain.FilmID = 1
	missingFilm  domain.FilmID = 999
)

var errStorage = errors.New("storage is down")

type filmRepository struct {
	err error
}

func (repo filmRepository) GetFilmByID(_ context.Context, id domain.FilmID) (domain.Film, error) {
	if repo.err != nil {
		return domain.Film{}, repo.err
	}

	if id != existingFilm {
		return domain.Film{}, domain.ErrFilmNotFound
	}

	return domain.Film{ID: id}, nil
}

func TestReviewUseCasesWorkflow(t *testing.T) {
	reviewsRepo := repository.NewInMemoryReviewRepo()
	operations, err := usecase.NewOperations(reviewsRepo, filmRepository{}, newReviewsTestLogger())
	require.NoError(t, err)

	created, err := operations.Create(t.Context(), usecase.NewCreateReviewInput(7, existingFilm, validInput()))
	require.NoError(t, err)
	require.Equal(t, domain.ReviewID(1), created.ID)

	list, err := operations.List(t.Context(), usecase.NewListReviewsInput(existingFilm, 20, 0))
	require.NoError(t, err)
	require.Equal(t, 1, list.Total)
	require.Len(t, list.Reviews, 1)

	updated, err := operations.Update(t.Context(), usecase.NewUpdateReviewInput(7, created.ID, domain.ReviewInput{
		Title:   "Новый заголовок",
		Content: validContent,
	}, 1))
	require.NoError(t, err)
	require.Equal(t, 2, updated.Review.Version)

	require.NoError(t, operations.Delete(t.Context(), usecase.NewDeleteReviewInput(7, created.ID)))
}

func TestCreateReviewRejectsMissingFilm(t *testing.T) {
	operations, err := usecase.NewOperations(repository.NewInMemoryReviewRepo(), filmRepository{}, newReviewsTestLogger())
	require.NoError(t, err)

	_, err = operations.Create(t.Context(), usecase.NewCreateReviewInput(7, missingFilm, validInput()))
	require.ErrorIs(t, err, domain.ErrFilmNotFound)
}

func TestCreateReviewReturnsFilmStorageError(t *testing.T) {
	operations, err := usecase.NewOperations(repository.NewInMemoryReviewRepo(), filmRepository{err: errStorage}, newReviewsTestLogger())
	require.NoError(t, err)

	_, err = operations.Create(t.Context(), usecase.NewCreateReviewInput(7, existingFilm, validInput()))
	require.ErrorIs(t, err, errStorage)
}
