package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
	authpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/auth"
	userpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

const registerBody = `{"email":"new@example.test","username":"new-user","password":"Password123"}`

func TestRegisterThenRepeatThenLogin(t *testing.T) {
	created := false
	sessions := map[string]bool{"old": true}
	session := &authpb.Session{Id: "new", UserId: 8, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour))}
	users := userClientStub{
		create: func(context.Context, string, string, string) (int64, error) {
			if created {
				return 0, userclient.ErrUserExists
			}
			created = true
			return 8, nil
		},
		get: func(context.Context, int64) (*userpb.User, error) {
			return &userpb.User{Id: 8, Email: "new@example.test", Username: "new-user"}, nil
		},
	}
	auth := authClientStub{
		issue: func(context.Context, int64, accountrole.Role) (*authpb.Session, error) {
			sessions["new"] = true
			return session, nil
		},
		login: func(context.Context, string, string) (*authpb.Session, error) {
			require.True(t, created)
			sessions["new"] = true
			return session, nil
		},
		logout: func(_ context.Context, id string) error {
			delete(sessions, id)
			return nil
		},
	}
	h := authhttp.NewAuthHandler(auth, users, testAuthLogger(t))
	request := func(path string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(registerBody))
		r.AddCookie(&http.Cookie{Name: sessioncookie.Name, Value: "old"})

		return r
	}

	registered := httptest.NewRecorder()
	h.Register(registered, request("/api/register"))
	require.Equal(t, http.StatusCreated, registered.Code)
	require.NotContains(t, registered.Body.String(), "login_required")
	require.Equal(t, "private, no-store", registered.Header().Get("Cache-Control"))
	require.Len(t, registered.Result().Cookies(), 1)
	require.Equal(t, "new", registered.Result().Cookies()[0].Value)
	require.Equal(t, map[string]bool{"new": true}, sessions)

	repeated := httptest.NewRecorder()
	h.Register(repeated, request("/api/register"))
	require.Equal(t, http.StatusConflict, repeated.Code)
	require.Empty(t, repeated.Result().Cookies())

	loggedIn := httptest.NewRecorder()
	h.Login(loggedIn, request("/api/login"))
	require.Equal(t, http.StatusOK, loggedIn.Code)
	require.Len(t, loggedIn.Result().Cookies(), 1)
	require.Equal(t, sessioncookie.Name, loggedIn.Result().Cookies()[0].Name)
	require.Equal(t, map[string]bool{"new": true}, sessions)
}

func TestRegistrationRequiresLoginIfSessionCannotBeIssued(t *testing.T) {
	users := userClientStub{
		create: func(context.Context, string, string, string) (int64, error) { return 8, nil },
		get: func(context.Context, int64) (*userpb.User, error) {
			return &userpb.User{Id: 8, Email: "new@example.test", Username: "new-user"}, nil
		},
	}
	auth := authClientStub{
		issue: func(context.Context, int64, accountrole.Role) (*authpb.Session, error) {
			return nil, authclient.ErrInternal
		},
		logout: func(context.Context, string) error { return nil },
	}
	h := authhttp.NewAuthHandler(auth, users, testAuthLogger(t))

	response := httptest.NewRecorder()
	h.Register(response, httptest.NewRequest(http.MethodPost, "/api/register", strings.NewReader(registerBody)))

	require.Equal(t, http.StatusCreated, response.Code)
	require.JSONEq(t, `{"user_id":8,"login_required":true,"message":"Account created. Please log in."}`, response.Body.String())
	require.Equal(t, "private, no-store", response.Header().Get("Cache-Control"))
	require.Empty(t, response.Result().Cookies())
}

func TestAccountSwitchRequiresRevokingOldSession(t *testing.T) {
	for _, operation := range []string{"login", "register"} {
		t.Run(operation, func(t *testing.T) {
			session := &authpb.Session{Id: "new", UserId: 8, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour))}
			users := userClientStub{
				create: func(context.Context, string, string, string) (int64, error) { return 8, nil },
				get:    func(context.Context, int64) (*userpb.User, error) { return &userpb.User{Id: 8}, nil },
			}
			var revoked []string

			auth := authClientStub{
				issue: func(context.Context, int64, accountrole.Role) (*authpb.Session, error) { return session, nil },
				login: func(context.Context, string, string) (*authpb.Session, error) { return session, nil },
				logout: func(_ context.Context, id string) error {
					revoked = append(revoked, id)

					if id == "old" {
						return authclient.ErrInternal
					}

					return nil
				},
			}
			h := authhttp.NewAuthHandler(auth, users, testAuthLogger(t))
			request := httptest.NewRequest(http.MethodPost, "/api/"+operation, strings.NewReader(registerBody))
			request.AddCookie(&http.Cookie{Name: sessioncookie.Name, Value: "old"})
			request.AddCookie(&http.Cookie{Name: sessioncookie.ScopedName("old"), Value: "old"})

			response := httptest.NewRecorder()

			if operation == "register" {
				h.Register(response, request)
				require.Equal(t, http.StatusCreated, response.Code)
				require.JSONEq(t, `{"user_id":8,"login_required":true,"message":"Account created. Please log in."}`, response.Body.String())
			} else {
				h.Login(response, request)
				require.Equal(t, http.StatusInternalServerError, response.Code)
			}

			require.Empty(t, response.Result().Cookies())
			require.Equal(t, []string{"old", "new"}, revoked)
		})
	}
}
