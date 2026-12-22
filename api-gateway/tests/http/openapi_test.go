package http_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type openAPIRouteProbe struct{}

func (p openAPIRouteProbe) write(w http.ResponseWriter, r *http.Request, operation string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"operation": operation,
		"vars":      mux.Vars(r),
		"query":     r.URL.RawQuery,
		"body":      string(body),
	})
}

func (p openAPIRouteProbe) ListFilms(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "ListFilms")
}

func (p openAPIRouteProbe) ListGenres(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "ListGenres")
}

func (p openAPIRouteProbe) GetFilm(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "GetFilm")
}

func (p openAPIRouteProbe) ListSimilarFilms(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "ListSimilarFilms")
}

func (p openAPIRouteProbe) CreateFilm(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "CreateFilm")
}

func (p openAPIRouteProbe) UpdateFilm(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "UpdateFilm")
}

func (p openAPIRouteProbe) DeleteFilm(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "DeleteFilm")
}

func (p openAPIRouteProbe) ListCollections(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "ListCollections")
}

func (p openAPIRouteProbe) GetCollection(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "GetCollection")
}

func (p openAPIRouteProbe) GetLibrary(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "GetLibrary")
}

func (p openAPIRouteProbe) SetLibraryFilmSaved(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "SetLibraryFilmSaved")
}

func (p openAPIRouteProbe) GetPreferences(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "GetPreferences")
}

func (p openAPIRouteProbe) SavePreference(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "SavePreference")
}

func (p openAPIRouteProbe) GetAsset(w http.ResponseWriter, r *http.Request) {
	p.write(w, r, "GetAsset")
}

func TestOpenAPIRoutingPreservesHandlers(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		body      string
		cookie    bool
		role      accountrole.Role
		omitFilms bool
		status    int
		operation string
		vars      map[string]string
		query     string
	}{
		{
			name:      "film ID is passed unchanged",
			method:    "GET",
			path:      "/films/42",
			status:    200,
			operation: "GetFilm",
			vars: map[string]string{
				"id": "42",
			},
		},
		{
			name:      "similar films route preserves the film ID",
			method:    "GET",
			path:      "/films/42/similar",
			status:    200,
			operation: "ListSimilarFilms",
			vars: map[string]string{
				"id": "42",
			},
		},
		{
			name:      "invalid ID reaches original validator",
			method:    "GET",
			path:      "/films/not-a-number",
			status:    200,
			operation: "GetFilm",
			vars: map[string]string{
				"id": "not-a-number",
			},
		},
		{
			name:      "overflow ID reaches original validator",
			method:    "GET",
			path:      "/films/999999999999999999999999999",
			status:    200,
			operation: "GetFilm",
			vars: map[string]string{
				"id": "999999999999999999999999999",
			},
		},
		{
			name:      "invalid pagination reaches original validator",
			method:    "GET",
			path:      "/films?limit=bad&offset=-1&details=true",
			status:    200,
			operation: "ListFilms",
			vars:      map[string]string{},
			query:     "limit=bad&offset=-1&details=true",
		},
		{
			name:      "repeated pagination is preserved",
			method:    "GET",
			path:      "/films?limit=2&limit=3",
			status:    200,
			operation: "ListFilms",
			vars:      map[string]string{},
			query:     "limit=2&limit=3",
		},
		{
			name:   "anonymous write is rejected before handler",
			method: "POST",
			path:   "/films",
			body:   "{",
			status: 401,
		},
		{
			name:   "reader write is rejected before handler",
			method: "POST",
			path:   "/films",
			body:   "{",
			cookie: true,
			role:   accountrole.Reader,
			status: 403,
		},
		{
			name:      "admin body is not consumed by generated server",
			method:    "POST",
			path:      "/films",
			body:      "{\"title\":\"Film\"}",
			cookie:    true,
			role:      accountrole.Admin,
			status:    200,
			operation: "CreateFilm",
			vars:      map[string]string{},
		},
		{
			name:   "authentication precedes invalid path validation",
			method: "PUT",
			path:   "/films/bad",
			body:   "{}",
			status: 401,
		},
		{
			name:      "admin invalid ID reaches original handler",
			method:    "PUT",
			path:      "/films/bad",
			body:      "{}",
			cookie:    true,
			role:      accountrole.Admin,
			status:    200,
			operation: "UpdateFilm",
			vars: map[string]string{
				"id": "bad",
			},
		},
		{
			name:      "admin delete is routed",
			method:    "DELETE",
			path:      "/films/42",
			cookie:    true,
			role:      accountrole.Admin,
			status:    200,
			operation: "DeleteFilm",
			vars: map[string]string{
				"id": "42",
			},
		},
		{
			name:      "collection parameters are preserved",
			method:    "GET",
			path:      "/collections/3?limit=2&offset=1",
			status:    200,
			operation: "GetCollection",
			vars: map[string]string{
				"id": "3",
			},
			query: "limit=2&offset=1",
		},
		{
			name:   "library route remains authenticated",
			method: "GET",
			path:   "/me/library",
			status: 401,
		},
		{
			name:      "library is routed",
			method:    "GET",
			path:      "/me/library",
			cookie:    true,
			role:      accountrole.Reader,
			status:    200,
			operation: "GetLibrary",
			vars:      map[string]string{},
		},
		{
			name:   "library malformed ID keeps authentication",
			method: "PUT",
			path:   "/me/library/lists/favorite/bad",
			body:   "{}",
			status: 401,
		},
		{
			name:      "library variables and body are preserved",
			method:    "PUT",
			path:      "/me/library/lists/favorite/42",
			body:      "{\"saved\":true}",
			cookie:    true,
			role:      accountrole.Reader,
			status:    200,
			operation: "SetLibraryFilmSaved",
			vars: map[string]string{
				"list": "favorite",
				"film": "42",
			},
		},
		{
			name:      "preferences body is preserved",
			method:    "PUT",
			path:      "/me/preferences",
			body:      "{\"key\":\"frame:catalog-view\",\"value\":\"grid\"}",
			cookie:    true,
			role:      accountrole.Reader,
			status:    200,
			operation: "SavePreference",
			vars:      map[string]string{},
		},
		{
			name:      "disabled handler is not exposed",
			method:    "GET",
			path:      "/films/42",
			omitFilms: true,
			status:    404,
		},
		{
			name:   "disabled profile does not require authentication",
			method: "GET",
			path:   "/me/profile",
			status: 404,
		},
		{
			name:      "nested static key is preserved",
			method:    "GET",
			path:      "/static/posters/nested/film.png",
			status:    200,
			operation: "GetAsset",
			vars: map[string]string{
				"key": "posters/nested/film.png",
			},
		},
		{
			name:   "unknown path remains missing",
			method: "GET",
			path:   "/no-such-path",
			status: 404,
		},
		{
			name:   "unsupported method remains rejected",
			method: "PATCH",
			path:   "/films/42",
			status: 405,
		},
		{
			name:   "preflight remains handled by CORS",
			method: "OPTIONS",
			path:   "/no-such-path",
			status: 204,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appLogger, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
			require.NoError(t, err)

			auth := authStub{
				role: tt.role,
			}
			users := userStub{
				role: tt.role,
			}

			handlers := router.Handlers{
				Auth:    authhttp.NewAuthHandler(auth, users, appLogger),
				Library: openAPIRouteProbe{},
				Assets:  openAPIRouteProbe{},
			}
			if !tt.omitFilms {
				handlers.Films = openAPIRouteProbe{}
			}

			handler, err := router.NewRouter(handlers, middleware.NewAuthMiddleware(auth, users, appLogger), []string{"http://localhost:8000"}, appLogger)
			require.NoError(t, err)

			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Origin", "http://localhost:8000")
			req.Header.Set("Content-Type", "application/json")

			if tt.cookie {
				req.AddCookie(&http.Cookie{
					Name:  "session_id",
					Value: "test-session",
				})
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, "http://localhost:8000", response.Header().Get("Access-Control-Allow-Origin"))
			require.NotEmpty(t, response.Header().Get("X-Request-ID"))

			if tt.operation != "" {
				expected, err := json.Marshal(map[string]any{
					"operation": tt.operation,
					"vars":      tt.vars,
					"query":     tt.query,
					"body":      tt.body,
				})
				require.NoError(t, err)
				require.JSONEq(t, string(expected), response.Body.String())
			}
		})
	}
}
