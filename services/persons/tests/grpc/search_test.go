package grpc_test

import (
	"context"
	"database/sql/driver"
	"fmt"
	"io"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	personsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/persons/internal/delivery/grpc"
	postgres "github.com/go-park-mail-ru/2026_2_OnlySeans/services/persons/internal/repository/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/persons/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
)

type roleArrayConverter struct{}

func (roleArrayConverter) ConvertValue(value any) (driver.Value, error) {
	if roles, ok := value.([]usecase.SearchPersonRole); ok {
		return fmt.Sprint(roles), nil
	}
	return driver.DefaultParameterConverter.ConvertValue(value)
}

func newPersonSearch(t *testing.T) (*personsgrpc.SearchHandler, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.ValueConverterOption(roleArrayConverter{}))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, mock.ExpectationsWereMet())
		mock.ExpectClose()
		require.NoError(t, db.Close())
	})
	log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
	require.NoError(t, err)
	return personsgrpc.NewSearchHandler(usecase.NewPersonSearchUseCase(postgres.NewPersonSearchRepo(db, log), log, metrics.New())), mock
}

func personSearchRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"total", "id", "name", "original_name", "photo", "roles", "works_count"})
}

func TestPersonSearchForwardsRolesAndPreservesPaginationTotals(t *testing.T) {
	h, mock := newPersonSearch(t)
	filter := &pb.PersonRoleFilter{
		Include: []pb.SearchPersonRole{pb.SearchPersonRole_SEARCH_PERSON_ROLE_ACTOR},
		Exclude: []pb.SearchPersonRole{pb.SearchPersonRole_SEARCH_PERSON_ROLE_DIRECTOR},
		Mode:    pb.PersonRoleFilterMode_PERSON_ROLE_FILTER_MODE_ANY,
	}
	mock.ExpectQuery(regexp.QuoteMeta("row_number() OVER (ORDER BY m.created_at DESC, m.id)")).
		WithArgs("Ada_", "Ada!_%", "%Ada!_%", "[actor]", "[director]", true, 2, 1, true).
		WillReturnRows(personSearchRows().AddRow(6, 42, "Ada", "Ada", "/static/ada.png", `["actor"]`, 3)).RowsWillBeClosed()
	result, err := h.SearchPersons(t.Context(), &pb.SearchPersonsRequest{
		Query: " Ada_ ", Roles: filter, Sort: pb.PersonSearchSort_PERSON_SEARCH_SORT_ADDED_AT,
		Limit: 2, Offset: 1, IncludeWorksCount: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 6, result.GetTotal())
	require.Len(t, result.GetPersons(), 1)
	card := result.GetPersons()[0]
	require.EqualValues(t, 42, card.GetId())
	require.Equal(t, "/static/ada.png", card.GetPhotoUrl())
	require.EqualValues(t, 3, card.GetWorksCount())
	require.Equal(t, filter.GetInclude(), card.GetRoles())

	mock.ExpectQuery(regexp.QuoteMeta("row_number() OVER (ORDER BY m.match_kind, m.score DESC, m.id)")).
		WithArgs("Ada_", "Ada!_%", "%Ada!_%", "[]", "[]", false, 2, 50, false).
		WillReturnRows(personSearchRows().AddRow(6, nil, "", "", nil, "[]", nil)).RowsWillBeClosed()
	empty, err := h.SearchPersons(t.Context(), &pb.SearchPersonsRequest{Query: "Ada_", Limit: 2, Offset: 50})
	require.NoError(t, err)
	require.Empty(t, empty.GetPersons())
	require.EqualValues(t, 6, empty.GetTotal())

	mock.ExpectQuery("SELECT total FROM totals").
		WithArgs("Ada_", "Ada!_%", "%Ada!_%", "[actor]", "[director]", true).
		WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(6))
	total, err := h.CountPersons(t.Context(), &pb.CountPersonsRequest{Query: "Ada_", Roles: filter})
	require.NoError(t, err)
	require.EqualValues(t, 6, total.GetTotal())
}

func TestPersonSearchRejectsInvalidFiltersAndPropagatesTimeout(t *testing.T) {
	h, mock := newPersonSearch(t)
	for _, req := range []*pb.SearchPersonsRequest{
		{Query: "A", Limit: 2},
		{Query: "Ada", Limit: 2, Sort: pb.PersonSearchSort(99)},
		{Query: "Ada", Limit: 2, Roles: &pb.PersonRoleFilter{Include: []pb.SearchPersonRole{pb.SearchPersonRole(99)}}},
		{Query: "Ada", Limit: 2, Offset: -1},
	} {
		_, err := h.SearchPersons(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}

	mock.ExpectQuery("SELECT total FROM totals").WillReturnError(context.DeadlineExceeded)
	_, err := h.CountPersons(t.Context(), &pb.CountPersonsRequest{Query: "Ada"})
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))

	mock.ExpectQuery("WITH name_matches").WillReturnRows(personSearchRows().AddRow(1, 42, "Ada", "", nil, "{", nil))
	_, err = h.SearchPersons(t.Context(), &pb.SearchPersonsRequest{Query: "Ada", Limit: 1})
	require.Equal(t, codes.Internal, status.Code(err))
}
