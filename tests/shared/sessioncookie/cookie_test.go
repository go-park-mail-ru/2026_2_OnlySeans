package sessioncookie_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
)

func TestRenewalOfOlderSessionCannotReplaceNewerLogin(t *testing.T) {
	old, err := uuid.NewV7()
	require.NoError(t, err)
	fresh, err := uuid.NewV7()
	require.NoError(t, err)

	response := httptest.NewRecorder()
	sessioncookie.Set(response, old.String(), time.Now().Add(72*time.Hour), false)

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{
		Name:  sessioncookie.Name(fresh.String()),
		Value: fresh.String(),
	})
	request.AddCookie(response.Result().Cookies()[0])
	candidates := sessioncookie.Candidates(request)
	require.Len(t, candidates, 2)
	require.Equal(t, fresh.String(), candidates[0].Value)
}
