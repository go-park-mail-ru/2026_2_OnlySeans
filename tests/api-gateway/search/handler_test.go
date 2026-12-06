package search_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/openapi"
	searchhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/search"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	catalog "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	persons "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
)

type searchClient struct {
	suggest     func(*catalog.SearchSuggestionsRequest) (*catalog.SearchSuggestionsResponse, error)
	searchFilms func(*catalog.SearchFilmsRequest) (*catalog.SearchFilmsResponse, error)
	countFilms  func(*catalog.CountFilmsRequest) (*catalog.CountFilmsResponse, error)
}

func (c searchClient) Suggest(_ context.Context, req *catalog.SearchSuggestionsRequest, _ ...grpc.CallOption) (*catalog.SearchSuggestionsResponse, error) {
	return c.suggest(req)
}

func (c searchClient) SearchFilms(_ context.Context, req *catalog.SearchFilmsRequest, _ ...grpc.CallOption) (*catalog.SearchFilmsResponse, error) {
	return c.searchFilms(req)
}

func (c searchClient) CountFilms(_ context.Context, req *catalog.CountFilmsRequest, _ ...grpc.CallOption) (*catalog.CountFilmsResponse, error) {
	return c.countFilms(req)
}

type peopleClient struct {
	searchPersons func(*persons.SearchPersonsRequest) (*persons.SearchPersonsResponse, error)
	countPersons  func(*persons.CountPersonsRequest) (*persons.CountPersonsResponse, error)
}

func (c peopleClient) SearchPersons(_ context.Context, req *persons.SearchPersonsRequest, _ ...grpc.CallOption) (*persons.SearchPersonsResponse, error) {
	return c.searchPersons(req)
}

func (c peopleClient) CountPersons(_ context.Context, req *persons.CountPersonsRequest, _ ...grpc.CallOption) (*persons.CountPersonsResponse, error) {
	return c.countPersons(req)
}

func TestSuggestKeepsHTTPContract(t *testing.T) {
	var request *catalog.SearchSuggestionsRequest
	client := searchClient{suggest: func(req *catalog.SearchSuggestionsRequest) (*catalog.SearchSuggestionsResponse, error) {
		request = req

		return &catalog.SearchSuggestionsResponse{
			Films:      []*catalog.FilmSuggestion{{Id: 1, Title: "Film", Year: 2010, FilmType: "movie"}},
			FilmCounts: &catalog.FilmSearchCounts{Movies: 6, Series: 1},
		}, nil
	}}
	handler := newSearchRouter(t, searchhttp.NewHandler(client, nil, nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/search/suggest?q=+%D0%9D%D0%BE%D0%BB%D0%B0%D0%BD+", nil))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "Нолан", request.GetQuery())
	require.EqualValues(t, 3, request.GetLimit())
	require.JSONEq(t, `{
  "counts":{"movies":6,"series":1,"persons":0,"total":7},
  "films":[{"id":1,"title":"Film","year":2010,"film_type":"movie","poster_url":null,"original_title":null,
             "genres":[],"matched_persons":[],"title_match":false}],
  "persons":[]
 }`, response.Body.String())
}

func TestSuggestRejectsInvalidParametersBeforeCallingCatalog(t *testing.T) {
	handler := newSearchRouter(t, searchhttp.NewHandler(nil, nil, nil))

	for _, query := range []string{"", "q=x", "q=one&q=two", "q=film&limit=0", "q=film&limit=NaN", "q=film&limit=6", "q=film&limit="} {
		t.Run(query, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/search/suggest?"+query, nil))
			require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
		})
	}
}

func TestSearchFilmsUsesGeneratedParamsAndCountsAllTabs(t *testing.T) {
	var filmRequest *catalog.SearchFilmsRequest
	var personRequest *persons.CountPersonsRequest
	films := searchClient{searchFilms: func(req *catalog.SearchFilmsRequest) (*catalog.SearchFilmsResponse, error) {
		filmRequest = req
		return &catalog.SearchFilmsResponse{Counts: &catalog.FilmSearchCounts{Movies: 5, Series: 3}}, nil
	}}
	people := peopleClient{countPersons: func(req *persons.CountPersonsRequest) (*persons.CountPersonsResponse, error) {
		personRequest = req
		return &persons.CountPersonsResponse{Total: 2}, nil
	}}
	handler := newSearchRouter(t, searchhttp.NewHandler(films, people, nil))
	url := "/api/search/films?q=film&type=series&limit=1&offset=40&age_rating=12&age_rating=16&" +
		"genre_include=drama&genre_include=crime&genre_mode=any&role_include=director&release_from=2020-02-29"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, url, nil))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, catalog.FilmSearchType_FILM_SEARCH_TYPE_SERIES, filmRequest.GetFilmType())
	require.EqualValues(t, 40, filmRequest.GetPagination().GetOffset())
	require.Equal(t, []int32{12, 16}, filmRequest.GetCriteria().GetAgeRatings())
	require.Equal(t, []string{"drama", "crime"}, filmRequest.GetCriteria().GetGenres().GetInclude())
	require.Equal(t, catalog.FilmFilterMode_FILM_FILTER_MODE_ANY, filmRequest.GetCriteria().GetGenres().GetMode())
	require.Equal(t, "2020-02-29", filmRequest.GetCriteria().GetReleaseFrom())
	require.Equal(t, []persons.SearchPersonRole{persons.SearchPersonRole_SEARCH_PERSON_ROLE_DIRECTOR}, personRequest.GetRoles().GetInclude())
	require.JSONEq(t, `{"films":[],"counts":{"movies":5,"series":3,"persons":2,"total":10}}`, response.Body.String())
}

func TestSearchPersonsRequestsFilmCountsAndWorksCount(t *testing.T) {
	var filmRequest *catalog.CountFilmsRequest
	var personRequest *persons.SearchPersonsRequest
	films := searchClient{countFilms: func(req *catalog.CountFilmsRequest) (*catalog.CountFilmsResponse, error) {
		filmRequest = req
		return &catalog.CountFilmsResponse{Counts: &catalog.FilmSearchCounts{Movies: 1}}, nil
	}}
	people := peopleClient{searchPersons: func(req *persons.SearchPersonsRequest) (*persons.SearchPersonsResponse, error) {
		personRequest = req
		works := int64(4)

		return &persons.SearchPersonsResponse{
			Total: 2,
			Persons: []*persons.PersonSuggestion{
				{Id: 6, Name: "Director", WorksCount: &works, Roles: []persons.SearchPersonRole{persons.SearchPersonRole_SEARCH_PERSON_ROLE_DIRECTOR}},
			},
		}, nil
	}}
	handler := newSearchRouter(t, searchhttp.NewHandler(films, people, nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/search/persons?q=film&country_exclude=GB&sort=added_at&limit=1", nil))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, []string{"GB"}, filmRequest.GetCriteria().GetCountries().GetExclude())
	require.True(t, personRequest.GetIncludeWorksCount())
	require.Equal(t, persons.PersonSearchSort_PERSON_SEARCH_SORT_ADDED_AT, personRequest.GetSort())
	var body openapi.SearchPersonsResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	require.Equal(t, openapi.SearchCounts{Movies: 1, Persons: 2, Total: 3}, body.Counts)
	require.Len(t, body.Persons, 1)
	require.EqualValues(t, 4, body.Persons[0].WorksCount)
	require.Equal(t, []openapi.SearchPersonRole{"director"}, body.Persons[0].Roles)
}

func newSearchRouter(t *testing.T, search *searchhttp.Handler) http.Handler {
	t.Helper()

	appLogger, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
	require.NoError(t, err)

	handler, err := router.NewRouter(router.Handlers{Search: search}, middleware.NewAuthMiddleware(nil, nil, appLogger), nil, appLogger)
	require.NoError(t, err)

	return handler
}

func TestCatalogueFiltersDoNotSearchPersons(t *testing.T) {
	var request *catalog.SearchFilmsRequest
	films := searchClient{searchFilms: func(req *catalog.SearchFilmsRequest) (*catalog.SearchFilmsResponse, error) {
		request = req
		return &catalog.SearchFilmsResponse{Counts: &catalog.FilmSearchCounts{Movies: 27, Series: 3}}, nil
	}}
	// A nil people client makes an accidental unbounded person count fail this test.
	handler := newSearchRouter(t, searchhttp.NewHandler(films, nil, nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/search/films?q=&genre_include=drama&country_exclude=US&type=movie&limit=20&offset=20", nil))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Empty(t, request.GetCriteria().GetQuery())
	require.Equal(t, []string{"drama"}, request.GetCriteria().GetGenres().GetInclude())
	require.Equal(t, []string{"US"}, request.GetCriteria().GetCountries().GetExclude())
	require.EqualValues(t, 20, request.GetPagination().GetOffset())
	require.Equal(t, catalog.FilmSearchType_FILM_SEARCH_TYPE_MOVIE, request.GetFilmType())
	require.JSONEq(t, `{"films":[],"counts":{"movies":27,"series":3,"persons":0,"total":30}}`, response.Body.String())
}

func TestPersonalFilmSearchUsesSessionAndListModes(t *testing.T) {
	logger, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
	require.NoError(t, err)
	var received *catalog.SearchFilmsRequest
	handler := searchhttp.NewHandler(searchClient{searchFilms: func(req *catalog.SearchFilmsRequest) (*catalog.SearchFilmsResponse, error) {
		received = req
		return &catalog.SearchFilmsResponse{}, nil
	}}, nil, logger)
	for _, tc := range []struct {
		query   string
		account int64
		status  int
	}{
		{"list_favorite=only", 0, http.StatusUnauthorized},
		{"list_favorite=only&list_favorite=hide", 7, http.StatusBadRequest},
		{"list_watchlater=invalid", 7, http.StatusBadRequest},
		{"list_favorite=only&list_watchlater=only&list_watched=hide", 7, http.StatusOK},
	} {
		t.Run(tc.query, func(t *testing.T) {
			received = nil
			r := httptest.NewRequest(http.MethodGet, router.MyFilmsPath+"?"+tc.query, nil)
			if tc.account > 0 {
				r = r.WithContext(middleware.ContextWithUserID(r.Context(), tc.account))
			}
			w := httptest.NewRecorder()
			handler.SearchFilms(w, r, openapi.SearchFilmsParams{})
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status != http.StatusOK {
				require.Nil(t, received)
				return
			}
			f := received.GetCriteria().GetLibrary()
			require.Equal(t, tc.account, f.GetAccountId())
			require.ElementsMatch(t, []string{"favorite", "watch_later"}, f.GetInclude())
			require.Equal(t, []string{"watched"}, f.GetExclude())
			require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		})
	}
}

func TestSearchRejectsMalformedFiltersBeforeRPC(t *testing.T) {
	handler := newSearchRouter(t, searchhttp.NewHandler(nil, nil, nil))
	for _, endpoint := range []string{"/api/search/films", "/api/search/persons"} {
		for _, query := range []string{
			"limit=bad", "offset=bad", "offset=-1", "year_from=bad", "year_to=bad",
			"release_from=2026-02-30", "release_to=2026-02-30", "rating_from=bad", "rating_to=bad",
			"age_rating=bad", "sort=relevance&sort=added_at", "match=all&match=title",
			"genre_mode=all&genre_mode=any", "country_mode=all&country_mode=any", "role_mode=all&role_mode=any",
		} {
			t.Run(endpoint+"/"+query, func(t *testing.T) {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, endpoint+"?q=film&"+query, nil))
				require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			})
		}
	}
}

func TestFilmSearchSerializesFullCard(t *testing.T) {
	films := searchClient{searchFilms: func(req *catalog.SearchFilmsRequest) (*catalog.SearchFilmsResponse, error) {
		criteria := req.GetCriteria()
		require.EqualValues(t, 2000, criteria.GetYearFrom())
		require.EqualValues(t, 2026, criteria.GetYearTo())
		require.Equal(t, 6.5, criteria.GetRatingFrom())
		require.Equal(t, 10.0, criteria.GetRatingTo())
		require.Equal(t, "2026-12-31", criteria.GetReleaseTo())
		require.Equal(t, []string{"US"}, criteria.GetCountries().GetInclude())
		return &catalog.SearchFilmsResponse{
			Counts: &catalog.FilmSearchCounts{Movies: 1},
			Films: []*catalog.FilmSearchResult{{
				Film: &catalog.FilmSuggestion{
					Id: 42, Title: "Film", Year: 2026, FilmType: "movie",
					PosterUrl: proto.String("/static/poster.png"), Genres: []string{"Drama"}, TitleMatch: true,
					MatchedPersons: []*catalog.SearchMatchedPerson{{Id: 7, Name: "Ada", Roles: []persons.SearchPersonRole{
						persons.SearchPersonRole_SEARCH_PERSON_ROLE_ACTOR,
					}}},
				},
				AgeLimit: 12, Rating: proto.Float64(8.5), ReviewCount: 2, ReleaseDate: proto.String("2026-06-01"),
				AddedAt: &timestamppb.Timestamp{Seconds: 86400}, Description: proto.String("Story"),
			}},
		}, nil
	}}
	people := peopleClient{countPersons: func(*persons.CountPersonsRequest) (*persons.CountPersonsResponse, error) {
		return &persons.CountPersonsResponse{Total: 1}, nil
	}}
	handler := newSearchRouter(t, searchhttp.NewHandler(films, people, nil))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/search/films?q=film&year_from=2000&year_to=2026"+
		"&release_to=2026-12-31&country_include=US&rating_from=6.5&rating_to=10", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"counts":{"movies":1,"series":0,"persons":1,"total":2},"films":[{
		"id":42,"title":"Film","original_title":null,"year":2026,"film_type":"movie","poster_url":"/static/poster.png",
		"genres":["Drama"],"title_match":true,"matched_persons":[{"id":7,"name":"Ada","roles":["actor"]}],
		"age_limit":12,"rating":8.5,"review_count":2,"release_date":"2026-06-01","added_at":"1970-01-02T00:00:00Z","description":"Story"
	}]}`, w.Body.String())
}

func TestSearchMapsUpstreamFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		code codes.Code
		want int
	}{
		{"bad criteria", codes.InvalidArgument, http.StatusBadRequest},
		{"timeout", codes.DeadlineExceeded, http.StatusGatewayTimeout},
		{"offline", codes.Unavailable, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			client := searchClient{suggest: func(*catalog.SearchSuggestionsRequest) (*catalog.SearchSuggestionsResponse, error) {
				return nil, status.Error(tc.code, "upstream details")
			}}
			handler := newSearchRouter(t, searchhttp.NewHandler(client, nil, log))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/search/suggest?q=film", nil))
			require.Equal(t, tc.want, w.Code, w.Body.String())
			if tc.want >= 500 {
				require.NotContains(t, w.Body.String(), "upstream details")
			}
		})
	}
}
