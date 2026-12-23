package persons_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/persons/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/searchquery"
)

func TestPersonSearchRecordsValidationFailures(t *testing.T) {
	appMetrics := metrics.New()
	search := usecase.NewPersonSearchUseCase(nil, nil, appMetrics)

	_, err := search.SearchPersons(t.Context(), usecase.SearchPersonsInput{})
	require.ErrorIs(t, err, searchquery.ErrInvalidInput)
	_, err = search.CountPersons(t.Context(), usecase.CountPersonsInput{})
	require.ErrorIs(t, err, searchquery.ErrInvalidInput)

	res := httptest.NewRecorder()
	appMetrics.Handler().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, res.Code)

	lines := strings.Split(res.Body.String(), "\n")
	for _, operation := range []string{"persons.searchPersons", "persons.countPersons"} {
		require.Contains(t, lines, `business_operations_total{operation="`+operation+`",outcome="failure"} 1`)
	}
}
