package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	authpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/auth"
	userpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

type logoutRPC struct {
	authpb.AuthServiceClient
	failure error
}

func (c logoutRPC) Logout(context.Context, *authpb.LogoutRequest, ...grpc.CallOption) (*authpb.LogoutResponse, error) {
	return &authpb.LogoutResponse{}, c.failure
}

func TestLogoutClientMapsSessionErrors(t *testing.T) {
	for _, code := range []codes.Code{codes.OK, codes.InvalidArgument, codes.NotFound, codes.Unauthenticated, codes.Unavailable, codes.Internal} {
		t.Run(code.String(), func(t *testing.T) {
			failure := status.Error(code, "session failure")
			err := authclient.NewAuthClient(logoutRPC{failure: failure}).Logout(t.Context(), "broken")

			switch code {
			case codes.OK:
				require.NoError(t, err)
			case codes.InvalidArgument, codes.NotFound, codes.Unauthenticated:
				require.ErrorIs(t, err, authclient.ErrSessionNotFound)
			default:
				require.ErrorIs(t, err, authclient.ErrInternal)
				require.Equal(t, code, status.Code(err))
			}
		})
	}
}

type loginLogoutRPC struct{ logoutRPC }

func (loginLogoutRPC) Login(context.Context, *authpb.LoginRequest, ...grpc.CallOption) (*authpb.LoginResponse, error) {
	return &authpb.LoginResponse{Session: &authpb.Session{Id: uuid.NewString(), UserId: 8, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour))}}, nil
}

func (c loginLogoutRPC) IssueSession(ctx context.Context, _ *authpb.IssueSessionRequest, _ ...grpc.CallOption) (*authpb.IssueSessionResponse, error) {
	response, err := c.Login(ctx, nil)
	return &authpb.IssueSessionResponse{Session: response.Session}, err
}

func TestMalformedCookieDoesNotBlockLoginOrRegistration(t *testing.T) {
	for _, operation := range []string{"login", "register"} {
		for _, cookieName := range []string{"session_id", "session_id_broken"} {
			t.Run(operation+"/"+cookieName, func(t *testing.T) {
				client := authclient.NewAuthClient(loginLogoutRPC{logoutRPC: logoutRPC{failure: status.Error(codes.InvalidArgument, "invalid session id format")}})
				users := userClientStub{
					create: func(context.Context, string, string, string) (int64, error) { return 8, nil },
					get:    func(context.Context, int64) (*userpb.User, error) { return &userpb.User{Id: 8}, nil },
				}
				h := authhttp.NewAuthHandler(client, users, testAuthLogger(t))
				request := httptest.NewRequest(http.MethodPost, "/api/"+operation, strings.NewReader(`{"email":"b@example.test","username":"user-b","password":"Password1"}`))
				request.AddCookie(&http.Cookie{Name: cookieName, Value: "broken"})

				response := httptest.NewRecorder()

				if operation == "login" {
					h.Login(response, request)
					require.Equal(t, http.StatusOK, response.Code)
				} else {
					h.Register(response, request)
					require.Equal(t, http.StatusCreated, response.Code)
				}
				var cleared, issued bool

				for _, cookie := range response.Result().Cookies() {
					if cookie.Name == cookieName && (cookie.MaxAge < 0 || (cookieName == "session_id" && cookie.Value != "broken")) {
						cleared = true
					}

					if cookie.Name == "session_id" && cookie.Value != "" {
						issued = true
					}
				}

				require.True(t, cleared)
				require.True(t, issued)
			})
		}
	}
}
