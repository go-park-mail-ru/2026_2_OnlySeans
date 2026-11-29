package sessioncookie_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
)

func TestSetWritesScopedSessionCookie(t *testing.T) {
	expires := time.Now().Add(72 * time.Hour).Truncate(time.Second)

	response := httptest.NewRecorder()
	sessioncookie.Set(response, "abc", expires, true)

	cookies := response.Result().Cookies()
	require.Len(t, cookies, 1)

	cookie := cookies[0]
	require.Equal(t, sessioncookie.ScopedName("abc"), cookie.Name)
	require.Equal(t, "abc", cookie.Value)
	require.Equal(t, "/", cookie.Path)
	require.True(t, expires.Equal(cookie.Expires))
	require.True(t, cookie.HttpOnly)
	require.True(t, cookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
}

func TestCandidates(t *testing.T) {
	tests := []struct {
		name   string
		cookie *http.Cookie
		want   string
	}{
		{name: "no cookie"},
		{
			name:   "other cookie",
			cookie: &http.Cookie{Name: "other", Value: "abc"},
		},
		{
			name:   "empty value",
			cookie: &http.Cookie{Name: sessioncookie.Name},
		},
		{
			name:   "session cookie",
			cookie: &http.Cookie{Name: sessioncookie.Name, Value: "abc"},
			want:   "abc",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.cookie != nil {
				request.AddCookie(tt.cookie)
			}

			candidates := sessioncookie.Candidates(request)
			if tt.want == "" {
				require.Empty(t, candidates)
				return
			}

			require.Len(t, candidates, 1)
			require.Equal(t, tt.want, candidates[0].Value)
		})
	}
}

func TestClearExpiresSessionCookie(t *testing.T) {
	response := httptest.NewRecorder()
	sessioncookie.Clear(response, httptest.NewRequest(http.MethodGet, "/", nil), true)

	cookies := response.Result().Cookies()
	require.Len(t, cookies, 1)

	cookie := cookies[0]
	require.Equal(t, sessioncookie.Name, cookie.Name)
	require.Empty(t, cookie.Value)
	require.Equal(t, "/", cookie.Path)
	require.Equal(t, -1, cookie.MaxAge)
	require.True(t, cookie.HttpOnly)
	require.True(t, cookie.Secure)
}
