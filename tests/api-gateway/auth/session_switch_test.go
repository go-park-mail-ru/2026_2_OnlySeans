package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
	authpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/auth"
	userpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

type browserAuthClient struct {
	authClientStub
	sessions map[string]int64
}

func (c browserAuthClient) CheckSession(_ context.Context, id string) (authclient.SessionInfo, error) {
	userID, ok := c.sessions[id]
	if !ok {
		return authclient.SessionInfo{}, authclient.ErrSessionNotFound
	}

	return authclient.SessionInfo{UserID: userID, Role: "reader", ExpiresAt: time.Now().Add(time.Hour), LastRefreshedAt: time.Now().Add(-24 * time.Hour), RefreshSupported: true}, nil
}

func (c browserAuthClient) RefreshSession(_ context.Context, id string) (*authpb.Session, error) {
	userID, ok := c.sessions[id]
	if !ok {
		return nil, authclient.ErrSessionNotFound
	}

	return &authpb.Session{Id: id, UserId: userID, ExpiresAt: timestamppb.New(time.Now().Add(72 * time.Hour)), LastRefreshedAt: timestamppb.Now()}, nil
}

type authTransport func(*http.Request) (*http.Response, error)

func (f authTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAccountSwitchRevokesDelayedRenewalAfterLogout(t *testing.T) {
	for _, operation := range []string{"login", "register"} {
		t.Run(operation, func(t *testing.T) {
			old, err := uuid.NewV7()
			require.NoError(t, err)
			fresh, err := uuid.NewV7()
			require.NoError(t, err)

			sessions := map[string]int64{old.String(): 7}
			client := browserAuthClient{sessions: sessions}
			issue := func() (*authpb.Session, error) {
				sessions[fresh.String()] = 8
				return &authpb.Session{Id: fresh.String(), UserId: 8, ExpiresAt: timestamppb.New(time.Now().Add(72 * time.Hour))}, nil
			}
			client.login = func(context.Context, string, string) (*authpb.Session, error) { return issue() }
			client.issue = func(context.Context, int64, string) (*authpb.Session, error) { return issue() }
			client.logout = func(_ context.Context, id string) error { delete(sessions, id); return nil }
			users := userClientStub{
				create: func(context.Context, string, string, string) (int64, error) { return 8, nil },
				get:    func(_ context.Context, id int64) (*userpb.User, error) { return &userpb.User{Id: id}, nil },
			}
			auth := authhttp.NewAuthHandler(client, users, testAuthLogger(t))
			guard := middleware.NewAuthMiddleware(client, nil, nil)
			started := make(chan struct{})
			release := make(chan struct{})

			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()

			delayed := guard.Authenticate(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.WriteHeader(http.StatusNoContent)
			})
			protected := guard.Authenticate(func(w http.ResponseWriter, r *http.Request) {
				id, ok := middleware.UserIDFromContext(r.Context())
				if !ok || id != 8 {
					w.WriteHeader(http.StatusForbidden)
					return
				}

				w.WriteHeader(http.StatusNoContent)
			})
			jar, err := cookiejar.New(nil)
			require.NoError(t, err)
			address, err := url.Parse("http://example.test")
			require.NoError(t, err)

			initial := httptest.NewRecorder()
			sessioncookie.SetLogin(initial, old.String(), time.Now().Add(time.Hour), false)
			jar.SetCookies(address, initial.Result().Cookies())
			browser := &http.Client{Jar: jar, Timeout: 3 * time.Second, Transport: authTransport(func(r *http.Request) (*http.Response, error) {
				response := httptest.NewRecorder()
				switch r.URL.Path {
				case "/api/delayed":
					delayed(response, r)
				case "/api/login":
					auth.Login(response, r)
				case "/api/register":
					auth.Register(response, r)
				case "/api/logout":
					auth.Logout(response, r)
				default:
					protected(response, r)
				}
				return response.Result(), nil
			})}
			done := make(chan error, 1)

			go func() {
				response, err := browser.Get(address.String() + "/api/delayed")
				if err == nil {
					err = response.Body.Close()
				}
				done <- err
			}()
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("renewal did not start")
			}

			response, err := browser.Post(address.String()+"/api/"+operation, "application/json", strings.NewReader(`{"email":"b@example.test","username":"user-b","password":"Password1"}`))
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			require.Contains(t, []int{http.StatusOK, http.StatusCreated}, response.StatusCode)
			require.NotContains(t, sessions, old.String())
			var documented *http.Cookie

			for _, cookie := range response.Cookies() {
				if cookie.Name == authhttp.SessionCookieName && cookie.Value != "" {
					documented = cookie
				}
			}

			require.NotNil(t, documented)

			request := httptest.NewRequest(http.MethodGet, "/api/authorised", nil)
			request.AddCookie(documented)

			result := httptest.NewRecorder()
			protected(result, request)
			require.Equal(t, http.StatusNoContent, result.Code)

			response, err = browser.Post(address.String()+"/api/logout", "application/json", nil)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			require.Equal(t, http.StatusNoContent, response.StatusCode)
			require.Empty(t, sessions)
			close(release)
			require.NoError(t, <-done)

			response, err = browser.Get(address.String() + "/api/authorised")
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			require.Equal(t, http.StatusUnauthorized, response.StatusCode)
		})
	}
}

func TestAccountSwitchFailsIfRevocationFails(t *testing.T) {
	for _, operation := range []string{"login", "register"} {
		for _, failure := range []error{authclient.ErrInternal, authclient.ErrSessionNotFound} {
			t.Run(operation+"/"+failure.Error(), func(t *testing.T) {
				session := &authpb.Session{Id: "new", UserId: 8, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour))}
				var revoked []string
				client := authClientStub{
					login: func(context.Context, string, string) (*authpb.Session, error) { return session, nil },
					issue: func(context.Context, int64, string) (*authpb.Session, error) { return session, nil },
					logout: func(_ context.Context, id string) error {
						revoked = append(revoked, id)
						if id == "old" {
							return failure
						}
						return nil
					},
				}
				users := userClientStub{
					create: func(context.Context, string, string, string) (int64, error) { return 8, nil },
					get:    func(context.Context, int64) (*userpb.User, error) { return &userpb.User{Id: 8}, nil },
				}
				h := authhttp.NewAuthHandler(client, users, testAuthLogger(t))
				request := httptest.NewRequest(http.MethodPost, "/api/"+operation, strings.NewReader(`{"email":"b@example.test","username":"user-b","password":"Password1"}`))
				request.AddCookie(&http.Cookie{Name: sessioncookie.LegacyName, Value: "old"})
				request.AddCookie(&http.Cookie{Name: sessioncookie.Name("old"), Value: "old"})

				response := httptest.NewRecorder()
				if operation == "login" {
					h.Login(response, request)
				} else {
					h.Register(response, request)
				}

				if errors.Is(failure, authclient.ErrInternal) {
					require.Equal(t, http.StatusInternalServerError, response.Code)
					require.Empty(t, response.Result().Cookies())
					require.Equal(t, []string{"old", "new"}, revoked)
				} else {
					require.Contains(t, []int{http.StatusOK, http.StatusCreated}, response.Code)
					require.Equal(t, []string{"old"}, revoked)
				}
			})
		}
	}
}
