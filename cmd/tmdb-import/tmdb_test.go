package main

import (
	"database/sql"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type tmdbTestTransport func(*http.Request) (*http.Response, error)

func (f tmdbTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newTestTMDB(serve func(*http.Request) string) tmdbClient {
	return tmdbClient{
		baseURL: "https://tmdb.test/3",
		token:   "test-token",
		http: &http.Client{Transport: tmdbTestTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(serve(req)))}, nil
		})},
	}
}

func TestMatchSearchesLocalizedAndOriginalTitlesAcrossPages(t *testing.T) {
	client := newTestTMDB(func(req *http.Request) string {
		require.Equal(t, "/3/search/movie", req.URL.Path)
		require.Equal(t, "Bearer test-token", req.Header.Get("Authorization"))
		query := req.URL.Query()
		require.Equal(t, "2010", query.Get("primary_release_year"))

		if query.Get("query") == "Inception" {
			return `{"total_pages":1,"results":[{"id":1,"original_title":"INCEPTION","release_date":"2010-01-01"}]}`
		}

		require.Equal(t, "Начало", query.Get("query"))

		if query.Get("page") == "1" {
			return `{"total_pages":2,"results":[{"id":1,"title":"Начало","release_date":"2010-01-01"},{"id":3,"title":"Начало","release_date":"2011-01-01"}]}`
		}

		require.Equal(t, "2", query.Get("page"))

		return `{"total_pages":2,"results":[{"id":2,"title":"Начало","release_date":"2010-02-01"}]}`
	})

	ids, err := client.matchIDs(t.Context(), catalogFilm{
		title: "Начало", originalTitle: sql.NullString{String: "Inception", Valid: true}, filmType: "movie", year: 2010,
	})
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, ids)
}

func TestKeywordsDistinguishEmptyListFromUnexpectedResponse(t *testing.T) {
	for _, tt := range []struct {
		name     string
		filmType string
		path     string
		body     string
		want     []tmdbKeyword
	}{
		{"movie keywords are deduplicated", "movie", "/3/movie/42/keywords", `{"id":42,"keywords":[{"id":8,"name":"space"},{"id":2,"name":" moon "},{"id":8,"name":"space"}]}`, []tmdbKeyword{{ID: 2, Name: "moon"}, {ID: 8, Name: "space"}}},
		{"series can have no keywords", "series", "/3/tv/42/keywords", `{"id":42,"results":[]}`, []tmdbKeyword{}},
		{"missing series results are an error", "series", "/3/tv/42/keywords", `{"id":42}`, nil},
		{"incorrect media id is an error", "movie", "/3/movie/42/keywords", `{"id":43,"keywords":[]}`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestTMDB(func(req *http.Request) string {
				require.Equal(t, tt.path, req.URL.Path)
				return tt.body
			})

			keywords, err := client.keywords(t.Context(), catalogFilm{filmType: tt.filmType, tmdbID: sql.NullInt64{Int64: 42, Valid: true}})
			if tt.want == nil {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.want, keywords)
		})
	}
}
