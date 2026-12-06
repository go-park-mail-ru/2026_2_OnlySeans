package http_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	personshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/persons"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	personsclient "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/personscleint"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
	pbuser "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

type catalogEditorAuth struct{ authclient.AuthClient }

func (catalogEditorAuth) CheckSession(context.Context, string) (authclient.SessionInfo, error) {
	return authclient.SessionInfo{UserID: 7, Role: accountrole.Editor, LastRefreshedAt: time.Now()}, nil
}

type catalogEditorUser struct{ userclient.UserClient }

func (catalogEditorUser) GetByID(_ context.Context, id int64) (*pbuser.User, error) {
	return &pbuser.User{Id: id, Role: string(accountrole.Editor)}, nil
}

type unaryClientConn struct {
	invoke func(context.Context, string, proto.Message) (proto.Message, error)
}

func (c unaryClientConn) Invoke(ctx context.Context, method string, args, reply any, _ ...grpc.CallOption) error {
	response, err := c.invoke(ctx, method, args.(proto.Message))
	if err != nil {
		return err
	}
	proto.Merge(reply.(proto.Message), response)
	return nil
}

func (unaryClientConn) NewStream(context.Context, *grpc.StreamDesc, string, ...grpc.CallOption) (grpc.ClientStream, error) {
	return nil, status.Error(codes.Unimplemented, "unexpected streaming call")
}

type personFilmReader func(context.Context, int64) (json.RawMessage, error)

func (f personFilmReader) GetFilmJSON(ctx context.Context, id int64) (json.RawMessage, error) {
	return f(ctx, id)
}

func TestPersonRoutesForwardRequestsAndPreserveJSON(t *testing.T) {
	birth := &timestamppb.Timestamp{Seconds: 86400}
	created := &timestamppb.Timestamp{Seconds: 172800}
	person := &pb.Person{
		Id: 42, FirstName: "Ada", LastName: "Director", BirthDate: birth,
		PhotoId: proto.String("photo-key"), CreatedAt: created, UpdatedAt: created,
	}
	card := &pb.CatalogPerson{Id: 42, Name: "Ada Director", OriginalName: "Ada", PhotoUrl: proto.String("/static/photo"), BirthDate: birth, BirthPlace: "London"}
	filmCredit := &pb.FilmCredit{FilmId: 7, Role: "actor", Character: "Hero"}
	personJSON := `{"id":42,"first_name":"Ada","last_name":"Director","birth_date":"1970-01-02T00:00:00Z","photo_id":"photo-key","created_at":"1970-01-03T00:00:00Z","updated_at":"1970-01-03T00:00:00Z"}`
	cardJSON := `{"id":42,"name":"Ada Director","original_name":"Ada","photo_url":"/static/photo","photo_source":"","photo_credit":"","birth_date":"1970-01-02T00:00:00Z","birth_place":"London","biography":"","source_url":""}`

	for _, tc := range []struct {
		name, method, path, input string
		rpc                       string
		request, result           proto.Message
		err                       error
		status                    int
		response                  string
		filmReads                 int
	}{
		{name: "list", method: "GET", path: "/api/persons?limit=2&offset=4", rpc: pb.PersonService_ListPersons_FullMethodName,
			request: &pb.ListPersonsRequest{Limit: 2, Offset: 4}, result: &pb.ListPersonsResponse{Persons: []*pb.Person{person}, Total: 9},
			status: http.StatusOK, response: `{"persons":[` + personJSON + `],"total":9,"limit":2,"offset":4}`},
		{name: "get", method: "GET", path: "/api/persons/42", rpc: pb.PersonService_GetByID_FullMethodName,
			request: &pb.GetPersonRequest{PersonId: 42}, result: &pb.GetPersonResponse{Person: person},
			status: http.StatusOK, response: `{"person":` + personJSON + `}`},
		{name: "create", method: "POST", path: "/api/persons", input: `{"first_name":"Ada","last_name":"Director","birth_date":"1970-01-02"}`,
			rpc: pb.PersonService_CreatePerson_FullMethodName, request: &pb.CreatePersonRequest{FirstName: "Ada", LastName: "Director", BirthDate: birth},
			result: &pb.CreatePersonResponse{PersonId: 42}, status: http.StatusCreated, response: `{"id":42}`},
		{name: "update without birth date", method: "PUT", path: "/api/persons/42", input: `{"first_name":"Ada","last_name":"Director"}`,
			rpc: pb.PersonService_UpdatePerson_FullMethodName, request: &pb.UpdatePersonRequest{PersonId: 42, FirstName: "Ada", LastName: "Director"},
			result: &pb.UpdatePersonResponse{Person: person}, status: http.StatusOK, response: `{"person":` + personJSON + `}`},
		{name: "delete", method: "DELETE", path: "/api/persons/42", rpc: pb.PersonService_DeletePerson_FullMethodName,
			request: &pb.DeletePersonRequest{PersonId: 42}, result: &pb.DeletePersonResponse{}, status: http.StatusNoContent},
		{name: "not found", method: "GET", path: "/api/persons/42", rpc: pb.PersonService_GetByID_FullMethodName,
			request: &pb.GetPersonRequest{PersonId: 42}, err: status.Error(codes.NotFound, "missing"), status: http.StatusNotFound},
		{name: "unavailable", method: "GET", path: "/api/persons", rpc: pb.PersonService_ListPersons_FullMethodName,
			request: &pb.ListPersonsRequest{Limit: 20}, err: status.Error(codes.Unavailable, "offline"), status: http.StatusInternalServerError},
		{name: "invalid limit", method: "GET", path: "/api/persons?limit=101", status: http.StatusBadRequest},
		{name: "invalid offset", method: "GET", path: "/api/persons?offset=-1", status: http.StatusBadRequest},
		{name: "invalid id", method: "GET", path: "/api/persons/invalid", status: http.StatusBadRequest},
		{name: "invalid date", method: "POST", path: "/api/persons", input: `{"birth_date":"1970-02-30"}`, status: http.StatusBadRequest},
		{name: "malformed body", method: "PUT", path: "/api/persons/42", input: "{", status: http.StatusBadRequest},
		{name: "film credits", method: "GET", path: "/api/films/7/people", rpc: pb.PersonService_GetFilmPersons_FullMethodName,
			request: &pb.GetFilmPersonsRequest{FilmId: 7},
			result:  &pb.GetFilmPersonsResponse{People: []*pb.PersonCredit{{Person: card, Role: "actor", Character: "Hero"}}},
			status:  http.StatusOK, response: `{"people":[{"person":` + cardJSON + `,"role":"actor","character":"Hero"}]}`, filmReads: 1},
		{name: "filmography fetches each film once", method: "GET", path: "/api/people/42", rpc: pb.PersonService_GetPersonCatalog_FullMethodName,
			request: &pb.GetPersonCatalogRequest{PersonId: 42},
			result:  &pb.GetPersonCatalogResponse{Person: card, Films: []*pb.FilmCredit{filmCredit, {FilmId: 7, Role: "director"}}},
			status:  http.StatusOK, response: `{"person":` + cardJSON + `,"films":[{"film":{"id":7},"role":"actor","character":"Hero"},{"film":{"id":7},"role":"director","character":""}]}`, filmReads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rpcCalls, filmReads int
			conn := unaryClientConn{invoke: func(_ context.Context, method string, request proto.Message) (proto.Message, error) {
				rpcCalls++
				require.Equal(t, tc.rpc, method)
				require.True(t, proto.Equal(tc.request, request), "unexpected request %v", request)
				return tc.result, tc.err
			}}
			films := personFilmReader(func(_ context.Context, filmID int64) (json.RawMessage, error) {
				filmReads++
				require.EqualValues(t, 7, filmID)
				return json.RawMessage(`{"id":7}`), nil
			})
			log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			client := personsclient.NewPersonClient(pb.NewPersonServiceClient(conn))
			persons, err := personshttp.NewHandler(client, log)
			require.NoError(t, err)
			catalog, err := personshttp.NewCatalogHandler(client, films, log)
			require.NoError(t, err)
			auth := catalogEditorAuth{}
			users := catalogEditorUser{}
			handler, err := router.NewRouter(router.Handlers{
				Auth: authhttp.NewAuthHandler(auth, users, log), Persons: persons, PersonCatalog: catalog,
			}, middleware.NewAuthMiddleware(auth, users, log), []string{"http://localhost:8000"}, log)
			require.NoError(t, err)

			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.input))
			request.Header.Set("Origin", "http://localhost:8000")
			request.Header.Set("Content-Type", "application/json")
			request.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			require.Equal(t, tc.status, response.Code, response.Body.String())
			if tc.response != "" {
				require.JSONEq(t, tc.response, response.Body.String())
			}
			if tc.rpc == "" {
				require.Zero(t, rpcCalls)
			} else {
				require.Equal(t, 1, rpcCalls)
			}
			require.Equal(t, tc.filmReads, filmReads)
		})
	}
}
