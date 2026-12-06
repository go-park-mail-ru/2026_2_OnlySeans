package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/proto"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/filmlocations"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/coverage-tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	pbuser "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

type filmLocationAuthStub struct {
	authclient.AuthClient
	role accountrole.Role
}

func (s filmLocationAuthStub) CheckSession(context.Context, string) (authclient.SessionInfo, error) {
	return authclient.SessionInfo{
		LastRefreshedAt: time.Now(),
		UserID:          7,
		Role:            s.role,
	}, nil
}

type filmLocationUserStub struct {
	userclient.UserClient
	role accountrole.Role
}

func (s filmLocationUserStub) GetByID(_ context.Context, id int64) (*pbuser.User, error) {
	return &pbuser.User{
		Id:   id,
		Role: string(s.role),
	}, nil
}

func TestFilmLocationsGateway(t *testing.T) {
	log := testutil.DiscardLogger()
	client := mocks.NewMockFilmLocationServiceClient(gomock.NewController(t))
	newGateway := func(role accountrole.Role) http.Handler {
		accounts := filmLocationUserStub{role: role}
		sessions := filmLocationAuthStub{role: role}
		handler, err := router.NewRouter(router.Handlers{
			Auth:          authhttp.NewAuthHandler(sessions, accounts, log),
			FilmLocations: filmlocations.NewHandler(client, log),
		}, middleware.NewAuthMiddleware(sessions, accounts, log), nil, log)
		require.NoError(t, err)
		return handler
	}
	const publicPath = "/api/films/42/locations"
	const adminPath = "/api/admin/films/42/locations"
	const input = `{"name":"Лестница","kind":"both","coordinates":{"latitude":0,"longitude":42},"photos":["https://example.test/one.jpg","https://example.test/two.jpg"]}`
	request := func(gateway http.Handler, method, path string, signedIn bool) *httptest.ResponseRecorder {
		incoming := httptest.NewRequest(method, path, strings.NewReader(input))
		if signedIn {
			incoming.AddCookie(&http.Cookie{
				Name:  "session_id",
				Value: "test-session",
			})
		}
		outgoing := httptest.NewRecorder()
		gateway.ServeHTTP(outgoing, incoming)
		return outgoing
	}

	reader := newGateway(accountrole.Reader)
	admin := newGateway(accountrole.Admin)
	client.EXPECT().ListFilmLocations(gomock.Any(), &pb.ListFilmLocationsRequest{FilmId: 42}).
		Return(&pb.ListFilmLocationsResponse{}, nil)
	result := request(reader, http.MethodGet, publicPath, false)
	require.Equal(t, http.StatusOK, result.Code)
	require.JSONEq(t, `{"locations":[]}`, result.Body.String())

	for _, operation := range []struct{ method, path string }{
		{http.MethodGet, adminPath}, {http.MethodPost, publicPath},
		{http.MethodPatch, publicPath + "/1"}, {http.MethodDelete, publicPath + "/1"},
	} {
		require.Equal(t, http.StatusUnauthorized, request(reader, operation.method, operation.path, false).Code)
		require.Equal(t, http.StatusForbidden, request(reader, operation.method, operation.path, true).Code)
	}
	client.EXPECT().ListFilmLocations(gomock.Any(), &pb.ListFilmLocationsRequest{FilmId: 42, IncludeDrafts: true}).
		Return(&pb.ListFilmLocationsResponse{}, nil)
	require.Equal(t, http.StatusOK, request(admin, http.MethodGet, adminPath, true).Code)
	expectedRequest := &pb.CreateFilmLocationRequest{
		FilmId: 42,
		Location: &pb.FilmLocationInput{
			Name: proto.String("Лестница"),
			Kind: proto.String("both"),
			Photos: &pb.FilmLocationPhotos{
				Urls: []string{"https://example.test/one.jpg", "https://example.test/two.jpg"},
			},
			Coordinates: &pb.FilmLocationCoordinates{
				Latitude:  proto.Float64(0),
				Longitude: proto.Float64(42),
			},
		},
	}
	client.EXPECT().CreateFilmLocation(gomock.Any(), gomock.Cond(func(req *pb.CreateFilmLocationRequest) bool {
		return proto.Equal(expectedRequest, req)
	})).Return(&pb.FilmLocation{
		Id:          1,
		FilmId:      expectedRequest.FilmId,
		Name:        expectedRequest.Location.GetName(),
		Kind:        expectedRequest.Location.GetKind(),
		Photos:      expectedRequest.Location.GetPhotos().GetUrls(),
		Coordinates: expectedRequest.Location.Coordinates,
	}, nil)
	result = request(admin, http.MethodPost, publicPath, true)
	require.Equal(t, http.StatusCreated, result.Code)
	require.JSONEq(t, `{"id":1,"film_id":42,"name":"Лестница","kind":"both","description":"","sort_order":0,"published":false,"coordinates":{"latitude":0,"longitude":42},"photos":["https://example.test/one.jpg","https://example.test/two.jpg"]}`, result.Body.String())
}
