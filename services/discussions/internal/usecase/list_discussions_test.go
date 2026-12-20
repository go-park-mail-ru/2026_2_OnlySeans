package usecase

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/stretchr/testify/require"
)

type listRepositoryStub struct {
	filmExists func(context.Context, domain.FilmID) (bool, error)
	list       func(context.Context, *domain.FilmID, *domain.ListPosition, int) ([]domain.ListEntry, error)
}

func (r listRepositoryStub) FilmExists(ctx context.Context, filmID domain.FilmID) (bool, error) {
	return r.filmExists(ctx, filmID)
}

func (r listRepositoryStub) List(ctx context.Context, filmID *domain.FilmID, after *domain.ListPosition, limit int) ([]domain.ListEntry, error) {
	return r.list(ctx, filmID, after, limit)
}

func TestListDiscussionsCursorResumesAfterLastReturnedTopic(t *testing.T) {
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	first := domain.ListEntry{
		Discussion: domain.Discussion{ID: "first"},
		Position:   domain.ListPosition{CreatedAt: createdAt, RowID: 2},
	}
	second := domain.ListEntry{
		Discussion: domain.Discussion{ID: "second"},
		Position:   domain.ListPosition{CreatedAt: createdAt, RowID: 1},
	}
	uc := NewListDiscussionsUseCase(listRepositoryStub{
		list: func(_ context.Context, filmID *domain.FilmID, after *domain.ListPosition, limit int) ([]domain.ListEntry, error) {
			require.Nil(t, filmID)
			require.Equal(t, 2, limit)
			if after == nil {
				return []domain.ListEntry{first, second}, nil
			}
			require.Equal(t, first.Position, *after)
			return []domain.ListEntry{second}, nil
		},
	}, testutil.DiscardLogger(), metrics.New())
	var limit int32 = 1
	page, err := uc.Run(t.Context(), ListDiscussionsInput{Limit: &limit})
	require.NoError(t, err)
	require.Equal(t, []domain.Discussion{first.Discussion}, page.Discussions)
	require.NotNil(t, page.NextCursor)

	next, err := uc.Run(t.Context(), ListDiscussionsInput{Limit: &limit, Cursor: page.NextCursor})
	require.NoError(t, err)
	require.Equal(t, []domain.Discussion{second.Discussion}, next.Discussions)
	require.Nil(t, next.NextCursor)
}

func TestListDiscussionsMissingFilm(t *testing.T) {
	const missingFilmID domain.FilmID = 42
	uc := NewListDiscussionsUseCase(listRepositoryStub{
		filmExists: func(_ context.Context, id domain.FilmID) (bool, error) {
			require.Equal(t, missingFilmID, id)
			return false, nil
		},
	}, testutil.DiscardLogger(), metrics.New())
	filmID := missingFilmID
	_, err := uc.Run(t.Context(), ListDiscussionsInput{FilmID: &filmID})
	require.ErrorIs(t, err, domain.ErrFilmNotFound)
}

func TestListDiscussionsRecordsBusinessOutcomes(t *testing.T) {
	appMetrics := metrics.New()
	uc := NewListDiscussionsUseCase(listRepositoryStub{
		list: func(context.Context, *domain.FilmID, *domain.ListPosition, int) ([]domain.ListEntry, error) {
			return nil, nil
		},
	}, testutil.DiscardLogger(), appMetrics)

	_, err := uc.Run(t.Context(), ListDiscussionsInput{})
	require.NoError(t, err)
	var invalidLimit int32
	_, err = uc.Run(t.Context(), ListDiscussionsInput{Limit: &invalidLimit})
	require.ErrorIs(t, err, ErrInvalidLimit)

	response := httptest.NewRecorder()
	appMetrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), "business_operations_total{operation=\"discussions.listDiscussions\",outcome=\"success\"} 1\n")
	require.Contains(t, response.Body.String(), "business_operations_total{operation=\"discussions.listDiscussions\",outcome=\"failure\"} 1\n")
}

func TestListDiscussionsRejectsCursorFromDifferentFilm(t *testing.T) {
	filmID, otherFilmID := domain.FilmID(7), domain.FilmID(8)
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	uc := NewListDiscussionsUseCase(listRepositoryStub{
		filmExists: func(_ context.Context, id domain.FilmID) (bool, error) {
			require.Equal(t, filmID, id)
			return true, nil
		},
		list: func(_ context.Context, id *domain.FilmID, after *domain.ListPosition, limit int) ([]domain.ListEntry, error) {
			require.Equal(t, &filmID, id)
			require.Nil(t, after)
			require.Equal(t, 2, limit)
			return []domain.ListEntry{
				{Position: domain.ListPosition{CreatedAt: createdAt, RowID: 2}},
				{Position: domain.ListPosition{CreatedAt: createdAt, RowID: 1}},
			}, nil
		},
	}, testutil.DiscardLogger(), metrics.New())

	limit := int32(1)
	page, err := uc.Run(t.Context(), ListDiscussionsInput{FilmID: &filmID, Limit: &limit})
	require.NoError(t, err)
	require.NotNil(t, page.NextCursor)
	_, err = uc.Run(t.Context(), ListDiscussionsInput{FilmID: &otherFilmID, Cursor: page.NextCursor})
	require.ErrorIs(t, err, ErrInvalidCursor)
	_, err = uc.Run(t.Context(), ListDiscussionsInput{Cursor: page.NextCursor})
	require.ErrorIs(t, err, ErrInvalidCursor)
}
