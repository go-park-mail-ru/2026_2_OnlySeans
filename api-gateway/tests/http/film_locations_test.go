package http_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/filmlocations"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/filmlocationsclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	gatewaymocks "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	pbuser "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

const filmLocationTestSessionID = "test-session"

func TestFilmLocationsGateway(t *testing.T) {
	const publicPath = "/films/42/locations"
	const locationPath = publicPath + "/1"
	const input = `{"name":"Лестница","kind":"both","coordinates":{"latitude":0,"longitude":42},"photos":["https://example.test/one.jpg","https://example.test/two.jpg"]}`

	expectedCreate := &pb.CreateFilmLocationRequest{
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

	for _, test := range []struct {
		name       string
		method     string
		path       string
		role       accountrole.Role
		signedIn   bool
		mock       func(*mocks.MockFilmLocationServiceClient)
		wantStatus int
		wantBody   string
	}{
		{
			name:   "map page",
			method: http.MethodGet,
			path:   "/film-locations?limit=25&offset=50",
			role:   accountrole.Reader,
			mock: func(client *mocks.MockFilmLocationServiceClient) {
				client.EXPECT().ListMapAllLocations(gomock.Any(), &pb.ListMapAllLocationsRequest{
					Limit:  25,
					Offset: 50,
				}).
					Return(&pb.ListMapAllLocationsResponse{
						HasMore: true,
					}, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"locations":[],"has_more":true}`,
		},
		{
			name:       "invalid map offset",
			method:     http.MethodGet,
			path:       "/film-locations?offset=-1",
			role:       accountrole.Reader,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"invalid offset"}`,
		},
		{
			name:   "public list",
			method: http.MethodGet,
			path:   publicPath,
			role:   accountrole.Reader,
			mock: func(client *mocks.MockFilmLocationServiceClient) {
				client.EXPECT().ListFilmLocations(gomock.Any(), &pb.ListFilmLocationsRequest{
					FilmId: 42,
				}).
					Return(&pb.ListFilmLocationsResponse{}, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"locations":[]}`,
		},
		{
			name:     "admin can create a location",
			method:   http.MethodPost,
			path:     publicPath,
			role:     accountrole.Admin,
			signedIn: true,
			mock: func(client *mocks.MockFilmLocationServiceClient) {
				client.EXPECT().CreateFilmLocation(gomock.Any(), gomock.Cond(func(req *pb.CreateFilmLocationRequest) bool {
					return proto.Equal(expectedCreate, req)
				})).Return(&pb.CreateFilmLocationResponse{
					Location: &pb.FilmLocation{
						Id:          1,
						FilmId:      expectedCreate.FilmId,
						Name:        expectedCreate.Location.GetName(),
						Kind:        expectedCreate.Location.GetKind(),
						Photos:      expectedCreate.Location.GetPhotos().GetUrls(),
						Coordinates: expectedCreate.Location.Coordinates,
					},
				}, nil)
			},
			wantStatus: http.StatusCreated,
			wantBody:   `{"id":1,"film_id":42,"name":"Лестница","kind":"both","description":"","sort_order":0,"coordinates":{"latitude":0,"longitude":42},"photos":["https://example.test/one.jpg","https://example.test/two.jpg"]}`,
		},
		{
			name:       "invalid argument",
			method:     http.MethodGet,
			path:       publicPath,
			role:       accountrole.Reader,
			mock:       mockFilmLocationsListError(codes.InvalidArgument),
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"invalid film location"}`,
		},
		{
			name:       "film not found",
			method:     http.MethodGet,
			path:       publicPath,
			role:       accountrole.Reader,
			mock:       mockFilmLocationsListError(codes.NotFound),
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"film not found"}`,
		},
		{
			name:       "internal error hides catalog details",
			method:     http.MethodGet,
			path:       publicPath,
			role:       accountrole.Reader,
			mock:       mockFilmLocationsListError(codes.Internal),
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"internal server error"}`,
		},
		{
			name:     "location not found",
			method:   http.MethodDelete,
			path:     locationPath,
			role:     accountrole.Admin,
			signedIn: true,
			mock: func(client *mocks.MockFilmLocationServiceClient) {
				client.EXPECT().DeleteFilmLocation(gomock.Any(), &pb.DeleteFilmLocationRequest{
					FilmId:     42,
					LocationId: 1,
				}).
					Return(nil, status.Error(codes.NotFound, "catalog error details"))
			},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"film location not found"}`,
		},
		{
			name:       "list rejects zero film ID",
			method:     http.MethodGet,
			path:       "/films/0/locations",
			role:       accountrole.Reader,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"film id must be a positive integer"}`,
		},
		{
			name:       "create rejects nonnumeric film ID",
			method:     http.MethodPost,
			path:       "/films/abc/locations",
			role:       accountrole.Admin,
			signedIn:   true,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"film id must be a positive integer"}`,
		},
		{
			name:       "update rejects negative location ID",
			method:     http.MethodPatch,
			path:       publicPath + "/-1",
			role:       accountrole.Admin,
			signedIn:   true,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"location id must be a positive integer"}`,
		},
		{
			name:       "delete rejects overflowing location ID",
			method:     http.MethodDelete,
			path:       publicPath + "/9223372036854775808",
			role:       accountrole.Admin,
			signedIn:   true,
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"location id must be a positive integer"}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			client := mocks.NewMockFilmLocationServiceClient(ctrl)

			if test.mock != nil {
				test.mock(client)
			}

			gateway := newFilmLocationsGateway(t, ctrl, client, test.role, test.signedIn)
			result := requestFilmLocations(gateway, test.method, test.path, input, test.signedIn)
			require.Equal(t, test.wantStatus, result.Code)
			require.JSONEq(t, test.wantBody, result.Body.String())
		})
	}
}

func TestFilmLocationsAdminRoutesRejectUnauthorizedRequests(t *testing.T) {
	for _, route := range []struct{ name, method, path string }{
		{"create", http.MethodPost, "/films/42/locations"},
		{"update", http.MethodPatch, "/films/42/locations/1"},
		{"delete", http.MethodDelete, "/films/42/locations/1"},
	} {
		t.Run(route.name, func(t *testing.T) {
			for _, test := range []struct {
				name       string
				signedIn   bool
				wantStatus int
			}{
				{"anonymous", false, http.StatusUnauthorized},
				{"reader", true, http.StatusForbidden},
			} {
				t.Run(test.name, func(t *testing.T) {
					ctrl := gomock.NewController(t)
					client := mocks.NewMockFilmLocationServiceClient(ctrl)
					gateway := newFilmLocationsGateway(t, ctrl, client, accountrole.Reader, test.signedIn)
					result := requestFilmLocations(gateway, route.method, route.path, "", test.signedIn)
					require.Equal(t, test.wantStatus, result.Code)
				})
			}
		})
	}
}

func mockFilmLocationsListError(code codes.Code) func(*mocks.MockFilmLocationServiceClient) {
	return func(client *mocks.MockFilmLocationServiceClient) {
		client.EXPECT().ListFilmLocations(gomock.Any(), &pb.ListFilmLocationsRequest{
			FilmId: 42,
		}).
			Return(nil, status.Error(code, "catalog error details"))
	}
}

func newFilmLocationsGateway(t *testing.T, ctrl *gomock.Controller, client pb.FilmLocationServiceClient, role accountrole.Role, signedIn bool) http.Handler {
	t.Helper()

	log := testutil.DiscardLogger()
	sessions := gatewaymocks.NewMockAuthClient(ctrl)
	accounts := gatewaymocks.NewMockUserClient(ctrl)

	if signedIn {
		const userID int64 = 7
		sessions.EXPECT().CheckSession(gomock.Any(), filmLocationTestSessionID).
			Return(authclient.SessionInfo{
				UserID: userID,
				Role:   role,
			}, nil)
		accounts.EXPECT().GetByID(gomock.Any(), userID).
			Return(&pbuser.User{
				Id:   userID,
				Role: string(role),
			}, nil)
	}

	handler, err := router.NewRouter(router.Handlers{
		Auth:          authhttp.NewAuthHandler(sessions, accounts, log),
		FilmLocations: filmlocations.NewHandler(filmlocationsclient.New(client, log), log),
	}, middleware.NewAuthMiddleware(sessions, accounts, log), nil, log)
	require.NoError(t, err)

	return handler
}

func requestFilmLocations(gateway http.Handler, method, path, body string, signedIn bool) *httptest.ResponseRecorder {
	incoming := httptest.NewRequest(method, path, strings.NewReader(body))
	if signedIn {
		incoming.AddCookie(&http.Cookie{
			Name:  "session_id",
			Value: filmLocationTestSessionID,
		})
	}

	outgoing := httptest.NewRecorder()
	gateway.ServeHTTP(outgoing, incoming)

	return outgoing
}
