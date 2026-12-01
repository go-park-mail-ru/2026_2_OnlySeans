package usecase_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/searchquery"
)

func TestFilmSearchRecordsValidationFailures(t *testing.T) {
	appMetrics := metrics.New()
	search := usecase.NewFilmSearchUseCase(nil, nil, nil, appMetrics)

	_, err := search.SearchFilms(t.Context(), usecase.SearchFilmsInput{})
	require.ErrorIs(t, err, searchquery.ErrInvalidInput)
	_, err = search.SuggestFilms(t.Context(), usecase.SuggestFilmsInput{})
	require.ErrorIs(t, err, searchquery.ErrInvalidInput)
	_, err = search.CountFilms(t.Context(), usecase.CountFilmsInput{Criteria: usecase.FilmSearchCriteria{Query: "a"}})
	require.ErrorIs(t, err, searchquery.ErrInvalidInput)

	res := httptest.NewRecorder()
	appMetrics.Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, res.Code)
	lines := strings.Split(res.Body.String(), "\n")
	for _, operation := range []string{"catalog.searchFilms", "catalog.suggestFilms", "catalog.countFilms"} {
		require.Contains(t, lines, `business_operations_total{operation="`+operation+`",outcome="failure"} 1`)
	}
}
