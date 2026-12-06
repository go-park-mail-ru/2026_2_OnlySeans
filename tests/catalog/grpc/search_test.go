package grpc_test

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	cataloggrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	persons "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
)

type searchArrayConverter struct{}

func (searchArrayConverter) ConvertValue(value any) (driver.Value, error) {
	switch values := value.(type) {
	case []string, []int32:
		return fmt.Sprint(values), nil
	default:
		return driver.DefaultParameterConverter.ConvertValue(value)
	}
}

type personSuggestions struct {
	persons.PersonSearchServiceClient
	query chan *persons.SearchPersonsRequest
}

func (s personSuggestions) SearchPersons(_ context.Context, req *persons.SearchPersonsRequest, _ ...grpc.CallOption) (*persons.SearchPersonsResponse, error) {
	s.query <- req
	return &persons.SearchPersonsResponse{Total: 5, Persons: []*persons.PersonSuggestion{{Id: 7, Name: "Ada"}}}, nil
}

func newCatalogSearch(t *testing.T) (*cataloggrpc.SearchHandler, sqlmock.Sqlmock, <-chan *persons.SearchPersonsRequest) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.ValueConverterOption(searchArrayConverter{}))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, mock.ExpectationsWereMet())
		mock.ExpectClose()
		require.NoError(t, db.Close())
	})
	log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
	require.NoError(t, err)
	queries := make(chan *persons.SearchPersonsRequest, 1)
	return cataloggrpc.NewSearchHandler(
		usecase.NewFilmSearchUseCase(postgres.NewFilmSearchRepo(db, log), log, metrics.New()),
		personSuggestions{query: queries},
	), mock, queries
}

func searchRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"movies", "series", "id", "title", "original_title", "film_type", "year", "duration", "age", "description",
		"external_url", "storage_key", "trailer", "genres", "title_match", "credits", "score", "votes", "reviews", "release", "created_at",
	})
}

func TestCatalogSearchReturnsRankedCardsAndCounts(t *testing.T) {
	h, mock, _ := newCatalogSearch(t)
	release := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("row_number() OVER (ORDER BY m.average_score DESC NULLS LAST, m.id)")).
		WithArgs("Ada%", "Ada!%%", "%Ada!%%", false, "[drama]", "[]", true, "[]", "[]", false,
			nil, nil, release, nil, nil, nil, "[12]", true, 0, "[]", "[]", "movie", 2, 1).
		WillReturnRows(searchRows().AddRow(5, 2, 42, "Ada in Film", nil, "movie", 2026, 90, 12, "Story",
			nil, "posters/sample.png", nil, `[{"id":3,"name":"Drama","slug":"drama"}]`, true,
			`[{"id":7,"name":"Ada","roles":["actor","director"]}]`, 8.5, 2, 3, release, release)).RowsWillBeClosed()

	result, err := h.SearchFilms(t.Context(), &pb.SearchFilmsRequest{
		Criteria: &pb.FilmSearchCriteria{
			Query: " Ada% ", Match: pb.FilmSearchMatch_FILM_SEARCH_MATCH_TITLE,
			ReleaseFrom: proto.String("2026-06-01"), AgeRatings: []int32{12},
			Genres: &pb.FilmFacetFilter{Include: []string{"drama"}, Mode: pb.FilmFilterMode_FILM_FILTER_MODE_ANY},
		},
		FilmType:   pb.FilmSearchType_FILM_SEARCH_TYPE_MOVIE,
		Sort:       pb.FilmSearchSort_FILM_SEARCH_SORT_RATING,
		Pagination: &pb.Pagination{Limit: proto.Int64(2), Offset: 1},
	})
	require.NoError(t, err)
	require.EqualValues(t, 5, result.GetCounts().GetMovies())
	require.EqualValues(t, 2, result.GetCounts().GetSeries())
	require.Len(t, result.GetFilms(), 1)
	card := result.GetFilms()[0]
	require.Equal(t, "2026-06-01", card.GetReleaseDate())
	require.Equal(t, 8.5, card.GetRating())
	require.Equal(t, "/static/posters/sample.png", card.GetFilm().GetPosterUrl())
	require.Equal(t, []string{"Drama"}, card.GetFilm().GetGenres())
	require.Equal(t, []persons.SearchPersonRole{
		persons.SearchPersonRole_SEARCH_PERSON_ROLE_ACTOR, persons.SearchPersonRole_SEARCH_PERSON_ROLE_DIRECTOR,
	}, card.GetFilm().GetMatchedPersons()[0].GetRoles())
}

func TestCatalogSearchAssemblesSuggestionsAndPreservesEmptyPageTotals(t *testing.T) {
	h, mock, people := newCatalogSearch(t)
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("row_number() OVER (ORDER BY m.match_kind, m.score DESC, m.id)")).
		WillReturnRows(searchRows().AddRow(4, 1, 42, "Ada", nil, "movie", 2026, nil, 12, nil, nil, nil, nil,
			"[]", true, "[]", 0, 0, 0, nil, day))
	result, err := h.Suggest(t.Context(), &pb.SearchSuggestionsRequest{Query: "Ada", Limit: 2})
	require.NoError(t, err)
	require.Equal(t, "Ada", result.GetFilms()[0].GetTitle())
	require.EqualValues(t, 7, result.GetPersons()[0].GetId())
	require.EqualValues(t, 5, result.GetPersonsCount())
	require.Equal(t, "Ada", (<-people).GetQuery())

	mock.ExpectQuery(regexp.QuoteMeta("row_number() OVER (ORDER BY m.created_at DESC, m.id)")).
		WillReturnRows(searchRows().AddRow(4, 1, nil, "", nil, "", 0, nil, 0, nil, nil, nil, nil, "[]", false, "[]", 0, 0, 0, nil, day))
	empty, err := h.SearchFilms(t.Context(), &pb.SearchFilmsRequest{
		Sort: pb.FilmSearchSort_FILM_SEARCH_SORT_ADDED_AT, Pagination: &pb.Pagination{Offset: 50},
	})
	require.NoError(t, err)
	require.Empty(t, empty.GetFilms())
	require.EqualValues(t, 4, empty.GetCounts().GetMovies())

	mock.ExpectQuery("SELECT movies, series FROM totals").WillReturnRows(sqlmock.NewRows([]string{"movies", "series"}).AddRow(4, 1))
	count, err := h.CountFilms(t.Context(), &pb.CountFilmsRequest{})
	require.NoError(t, err)
	require.EqualValues(t, 1, count.GetCounts().GetSeries())
}

func TestCatalogSearchRejectsInvalidQueriesBeforePostgres(t *testing.T) {
	h, _, _ := newCatalogSearch(t)
	for _, req := range []*pb.SearchFilmsRequest{
		{Criteria: &pb.FilmSearchCriteria{ReleaseFrom: proto.String("2026-02-30")}},
		{Criteria: &pb.FilmSearchCriteria{ReleaseTo: proto.String("June")}},
		{Criteria: &pb.FilmSearchCriteria{Query: "x"}},
		{Criteria: &pb.FilmSearchCriteria{Match: pb.FilmSearchMatch(99)}},
		{FilmType: pb.FilmSearchType(99)},
		{Sort: pb.FilmSearchSort(99)},
		{Pagination: &pb.Pagination{Limit: proto.Int64(101)}},
	} {
		_, err := h.SearchFilms(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", req)
	}
	_, err := h.Suggest(t.Context(), &pb.SearchSuggestionsRequest{Query: "n", Limit: 2})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCatalogSearchDoesNotExposeStorageFailures(t *testing.T) {
	h, mock, _ := newCatalogSearch(t)
	mock.ExpectQuery("SELECT movies, series FROM totals").WillReturnError(fmt.Errorf("private query failure"))
	_, err := h.CountFilms(t.Context(), &pb.CountFilmsRequest{})
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "private query failure")

	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, genres, credits string
	}{
		{name: "malformed genres", genres: "{", credits: "[]"},
		{name: "malformed credits", genres: "[]", credits: "{"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock.ExpectQuery("WITH query_words").WillReturnRows(searchRows().
				AddRow(1, 0, 42, "Film", nil, "movie", 2026, nil, 12, nil, nil, nil, nil,
					tc.genres, true, tc.credits, 0, 0, 0, nil, day)).RowsWillBeClosed()
			res, err := h.SearchFilms(t.Context(), &pb.SearchFilmsRequest{Criteria: &pb.FilmSearchCriteria{Query: "Film"}})
			require.Equal(t, codes.Internal, status.Code(err))
			require.Nil(t, res)
		})
	}
}
