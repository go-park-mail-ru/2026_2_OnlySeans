package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
	authpb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/auth"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

type sessionClient struct {
	authclient.AuthClient
	check   func(context.Context, string) (authclient.SessionInfo, error)
	refresh func(context.Context, string) (*authpb.Session, error)
}

func (s sessionClient) CheckSession(ctx context.Context, id string) (authclient.SessionInfo, error) {
	return s.check(ctx, id)
}

func (s sessionClient) RefreshSession(ctx context.Context, id string) (*authpb.Session, error) {
	return s.refresh(ctx, id)
}

type roleClient struct {
	userclient.UserClient
	role  accountrole.Role
	err   error
	calls int
}

func (s *roleClient) GetByID(_ context.Context, _ int64) (*pb.User, error) {
	s.calls++

	return &pb.User{
		Role: string(s.role),
	}, s.err
}

func TestAuthenticate(t *testing.T) {
	tests := []struct {
		name   string
		cookie *http.Cookie
		err    error
		status int
		calls  int
	}{
		{
			name:   "missing cookie",
			status: http.StatusUnauthorized,
		},
		{
			name: "empty cookie",
			cookie: &http.Cookie{
				Name: sessioncookie.Name,
			},
			status: http.StatusUnauthorized,
		},
		{
			name: "active session",
			cookie: &http.Cookie{
				Name:  sessioncookie.Name,
				Value: "session",
			},
			status: http.StatusNoContent,
			calls:  1,
		},
		{
			name: "expired or unknown session",
			cookie: &http.Cookie{
				Name:  sessioncookie.Name,
				Value: "session",
			},
			err:    authclient.ErrSessionNotFound,
			status: http.StatusUnauthorized,
			calls:  1,
		},
		{
			name: "auth service unavailable",
			cookie: &http.Cookie{
				Name:  sessioncookie.Name,
				Value: "session",
			},
			err:    authclient.ErrInternal,
			status: http.StatusInternalServerError,
			calls:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			appLogger, err := logger.NewLogger(&logs, logger.LogLevelInfo, "json")
			require.NoError(t, err)

			calls := 0
			auth := sessionClient{
				check: func(_ context.Context, id string) (authclient.SessionInfo, error) {
					calls++
					require.Equal(t, "session", id)
					return authclient.SessionInfo{RefreshSupported: true, LastRefreshedAt: time.Now(),
						UserID: 7,
						Role:   accountrole.Reader,
					}, tt.err
				},
			}
			guard := middleware.NewAuthMiddleware(auth, nil, appLogger)
			called := false
			handler := guard.Authenticate(func(w http.ResponseWriter, r *http.Request) {
				called = true
				id, ok := middleware.UserIDFromContext(r.Context())
				require.True(t, ok)
				require.EqualValues(t, 7, id)

				role, ok := middleware.RoleFromContext(r.Context())
				require.True(t, ok)
				require.Equal(t, accountrole.Reader, role)
				w.WriteHeader(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodGet, "/api/authorised", nil)
			if tt.cookie != nil {
				request.AddCookie(tt.cookie)
			}

			response := httptest.NewRecorder()
			handler(response, request)
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, tt.calls, calls)
			require.Equal(t, tt.status == http.StatusNoContent, called)
		})
	}
}

func TestPermissions(t *testing.T) {
	tests := []struct {
		name          string
		authenticated bool
		role          accountrole.Role
		err           error
		adminStatus   int
		editorStatus  int
	}{
		{
			name:         "anonymous",
			adminStatus:  http.StatusUnauthorized,
			editorStatus: http.StatusUnauthorized,
		},
		{
			name:          "reader",
			authenticated: true,
			role:          accountrole.Reader,
			adminStatus:   http.StatusForbidden,
			editorStatus:  http.StatusForbidden,
		},
		{
			name:          "editor",
			authenticated: true,
			role:          accountrole.Editor,
			adminStatus:   http.StatusForbidden,
			editorStatus:  http.StatusNoContent,
		},
		{
			name:          "admin",
			authenticated: true,
			role:          accountrole.Admin,
			adminStatus:   http.StatusNoContent,
			editorStatus:  http.StatusNoContent,
		},
		{
			name:          "unknown role",
			authenticated: true,
			role:          accountrole.Role("other"),
			adminStatus:   http.StatusForbidden,
			editorStatus:  http.StatusForbidden,
		},
		{
			name:          "deleted account",
			authenticated: true,
			err:           userclient.ErrUserNotFound,
			adminStatus:   http.StatusUnauthorized,
			editorStatus:  http.StatusUnauthorized,
		},
		{
			name:          "user service unavailable",
			authenticated: true,
			err:           userclient.ErrInternal,
			adminStatus:   http.StatusInternalServerError,
			editorStatus:  http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		for _, kind := range []accountrole.Role{accountrole.Admin, accountrole.Editor} {
			t.Run(tt.name+"/"+string(kind), func(t *testing.T) {
				var logs bytes.Buffer
				appLogger, err := logger.NewLogger(&logs, logger.LogLevelInfo, "json")
				require.NoError(t, err)
				users := &roleClient{
					role: tt.role,
					err:  tt.err,
				}
				guard := middleware.NewAuthMiddleware(nil, users, appLogger)
				next := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
				handler := guard.RequireAdmin(next)
				want := tt.adminStatus

				if kind == accountrole.Editor {
					handler = guard.RequireCatalogEditor(next)
					want = tt.editorStatus
				}

				request := httptest.NewRequest(http.MethodPost, "/api/persons", nil)
				if tt.authenticated {
					request = request.WithContext(middleware.ContextWithUserID(request.Context(), 7))
				}

				response := httptest.NewRecorder()
				handler(response, request)
				require.Equal(t, want, response.Code)

				if tt.authenticated {
					require.Equal(t, 1, users.calls)
				} else {
					require.Zero(t, users.calls)
				}
			})
		}
	}
}

func TestRequestLogging(t *testing.T) {
	tests := []struct {
		name   string
		status int
		level  string
	}{
		{
			name:   "success",
			status: http.StatusNoContent,
			level:  "INFO",
		},
		{
			name:   "client error",
			status: http.StatusBadRequest,
			level:  "WARN",
		},
		{
			name:   "server error",
			status: http.StatusInternalServerError,
			level:  "ERROR",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			appLogger, err := logger.NewLogger(&logs, logger.LogLevelInfo, "json")
			require.NoError(t, err)

			handler := middleware.WithRequestID(middleware.WithLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.NotEmpty(t, logger.RequestID(r.Context()))
				w.WriteHeader(tt.status)
			}), appLogger))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/films?token=private", nil))
			var entry map[string]any
			require.NoError(t, json.Unmarshal(logs.Bytes(), &entry))
			require.Equal(t, tt.level, entry["level"])
			require.Equal(t, "/api/films", entry["path"])
			require.Equal(t, "GET", entry["method"])
			require.EqualValues(t, tt.status, entry["status"])
			require.Equal(t, response.Header().Get("X-Request-ID"), entry["request_id"])
			require.Contains(t, entry, "duration_ms")
			require.NotContains(t, logs.String(), "private")
		})
	}
}

func TestCORSAndCSRF(t *testing.T) {
	const origin = "http://localhost:8000"

	tests := []struct {
		name    string
		method  string
		origin  string
		status  int
		allowed bool
	}{
		{
			name:    "trusted preflight",
			method:  http.MethodOptions,
			origin:  origin,
			status:  http.StatusNoContent,
			allowed: true,
		},
		{
			name:   "untrusted preflight",
			method: http.MethodOptions,
			origin: "http://evil.example",
			status: http.StatusNoContent,
		},
		{
			name:    "trusted write",
			method:  http.MethodPost,
			origin:  origin,
			status:  http.StatusOK,
			allowed: true,
		},
		{
			name:   "untrusted write rejected",
			method: http.MethodPost,
			origin: "http://evil.example",
			status: http.StatusForbidden,
		},
		{
			name:   "safe request from untrusted origin",
			method: http.MethodGet,
			origin: "http://evil.example",
			status: http.StatusOK,
		},
		{
			name:   "no origin",
			method: http.MethodGet,
			status: http.StatusOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, err := middleware.WithCORSAndCSRF(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }), []string{origin})
			require.NoError(t, err)

			request := httptest.NewRequest(tt.method, "/api/films", nil)
			request.Header.Set("Origin", tt.origin)

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, "GET, POST, PUT, PATCH, DELETE, OPTIONS", response.Header().Get("Access-Control-Allow-Methods"))

			if tt.allowed {
				require.Equal(t, origin, response.Header().Get("Access-Control-Allow-Origin"))
			} else {
				require.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
			}
		})
	}
}

func TestAuthenticateRefreshesOnlyOnNewDay(t *testing.T) {
	for _, last := range []time.Time{{}, time.Now().AddDate(0, 0, -1), time.Now()} {
		calls := 0
		expires := time.Now().Add(72 * time.Hour).Truncate(time.Second)
		client := sessionClient{
			check: func(context.Context, string) (authclient.SessionInfo, error) {
				return authclient.SessionInfo{
					RefreshSupported: true,
					UserID:           7,
					Role:             accountrole.Reader,
					ExpiresAt:        expires,
					LastRefreshedAt:  last,
				}, nil
			},
			refresh: func(context.Context, string) (*authpb.Session, error) {
				calls++
				return &authpb.Session{
					Id:        "session",
					UserId:    7,
					Role:      string(accountrole.Reader),
					ExpiresAt: timestamppb.New(expires),
				}, nil
			},
		}
		guard := middleware.NewAuthMiddleware(client, nil, nil)
		guard.CookieSecure = true
		req := httptest.NewRequest(http.MethodGet, "/api/authorised", nil)
		req.AddCookie(&http.Cookie{
			Name:  sessioncookie.Name,
			Value: "session",
		})

		w := httptest.NewRecorder()
		guard.Authenticate(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(w, req)
		require.Equal(t, http.StatusNoContent, w.Code)

		if last.IsZero() || last.Before(time.Now().Add(-time.Hour)) {
			require.Equal(t, 1, calls)
		} else {
			require.Zero(t, calls)
		}

		cookies := w.Result().Cookies()
		require.Len(t, cookies, 1)
		require.Equal(t, sessioncookie.Name, cookies[0].Name)
		require.Equal(t, "session", cookies[0].Value)
		require.True(t, expires.Equal(cookies[0].Expires))
	}
}

func TestOptionalAuthenticationSharesSessionCheck(t *testing.T) {
	checks := 0
	client := sessionClient{
		check: func(context.Context, string) (authclient.SessionInfo, error) {
			checks++
			return authclient.SessionInfo{
				RefreshSupported: true,
				UserID:           7,
				Role:             accountrole.Reader,
				LastRefreshedAt:  time.Now(),
			}, nil
		},
	}
	guard := middleware.NewAuthMiddleware(client, nil, nil)
	next := http.HandlerFunc(guard.Authenticate(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/authorised", nil)
	req.AddCookie(&http.Cookie{
		Name:  sessioncookie.Name,
		Value: "session",
	})

	w := httptest.NewRecorder()
	guard.OptionalAuthenticate(next).ServeHTTP(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, 1, checks)
}

func TestOptionalAuthenticationAllowsGuestAndRefreshesPublicRequest(t *testing.T) {
	checks := 0
	refreshes := 0
	client := sessionClient{
		check: func(context.Context, string) (authclient.SessionInfo, error) {
			checks++
			return authclient.SessionInfo{
				RefreshSupported: true,
				UserID:           7,
				Role:             accountrole.Reader,
			}, nil
		},
		refresh: func(context.Context, string) (*authpb.Session, error) {
			refreshes++
			return &authpb.Session{
				Id:        "session",
				UserId:    7,
				ExpiresAt: timestamppb.New(time.Now().Add(72 * time.Hour)),
			}, nil
		},
	}
	guard := middleware.NewAuthMiddleware(client, nil, nil)
	handler := guard.OptionalAuthenticate(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	guest := httptest.NewRecorder()
	handler.ServeHTTP(guest, httptest.NewRequest(http.MethodGet, "/api/films", nil))
	require.Equal(t, http.StatusNoContent, guest.Code)
	require.Zero(t, checks)

	req := httptest.NewRequest(http.MethodGet, "/api/films", nil)
	req.AddCookie(&http.Cookie{
		Name:  sessioncookie.Name,
		Value: "session",
	})

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Equal(t, 1, checks)
	require.Equal(t, 1, refreshes)
	require.Len(t, w.Result().Cookies(), 1)
}

func TestAuthenticateUsesRouteRefreshPolicy(t *testing.T) {
	for _, tc := range []struct {
		path         string
		allowRefresh bool
	}{
		{path: "/api/authorised", allowRefresh: true},
		{path: "/api/v2/sign-out"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			expiry := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
			lastRefreshed := time.Now()
			if !tc.allowRefresh {
				lastRefreshed = lastRefreshed.AddDate(0, 0, -1)
			}

			client := sessionClient{
				check: func(context.Context, string) (authclient.SessionInfo, error) {
					return authclient.SessionInfo{
						UserID:           7,
						ExpiresAt:        expiry,
						LastRefreshedAt:  lastRefreshed,
						RefreshSupported: true,
					}, nil
				},
				refresh: func(context.Context, string) (*authpb.Session, error) {
					t.Fatal("unexpected session refresh")
					return nil, nil
				},
			}
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.AddCookie(&http.Cookie{
				Name:  sessioncookie.Name,
				Value: "session",
			})

			guard := middleware.NewAuthMiddleware(client, nil, nil)
			authenticate := guard.Authenticate
			if !tc.allowRefresh {
				authenticate = guard.AuthenticateWithoutRefresh
			}

			w := httptest.NewRecorder()
			authenticate(func(w http.ResponseWriter, r *http.Request) {
				id, ok := middleware.UserIDFromContext(r.Context())
				require.True(t, ok)
				require.EqualValues(t, 7, id)
				w.WriteHeader(http.StatusNoContent)
			})(w, req)
			require.Equal(t, http.StatusNoContent, w.Code)
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))

			cookies := w.Result().Cookies()
			if !tc.allowRefresh {
				require.Empty(t, cookies)
				return
			}

			require.Len(t, cookies, 1)
			require.Equal(t, sessioncookie.Name, cookies[0].Name)
			require.True(t, expiry.Equal(cookies[0].Expires))
		})
	}
}

func TestOldAuthResponseDoesNotRefresh(t *testing.T) {
	client := sessionClient{check: func(context.Context, string) (authclient.SessionInfo, error) {
		return authclient.SessionInfo{
			UserID: 7,
			Role:   accountrole.Reader,
		}, nil
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/authorised", nil)
	req.AddCookie(&http.Cookie{
		Name:  sessioncookie.Name,
		Value: "session",
	})

	w := httptest.NewRecorder()
	middleware.NewAuthMiddleware(client, nil, nil).Authenticate(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Empty(t, w.Result().Cookies())
}

type middlewareTransport func(*http.Request) (*http.Response, error)

func (f middlewareTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuthenticateRecoversLostRenewalCookie(t *testing.T) {
	initialExpiry := time.Now().Add(2 * time.Second).UTC().Truncate(time.Second)
	expiry := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	storedExpiry := initialExpiry
	last := time.Now().Add(-24 * time.Hour)
	refreshes := 0
	client := sessionClient{
		check: func(context.Context, string) (authclient.SessionInfo, error) {
			return authclient.SessionInfo{
				UserID:           7,
				ExpiresAt:        storedExpiry,
				LastRefreshedAt:  last,
				RefreshSupported: true,
			}, nil
		},
		refresh: func(_ context.Context, id string) (*authpb.Session, error) {
			refreshes++
			last = time.Now()
			storedExpiry = expiry
			return &authpb.Session{
				Id:              id,
				UserId:          7,
				ExpiresAt:       timestamppb.New(expiry),
				LastRefreshedAt: timestamppb.New(last),
			}, nil
		},
	}
	guard := middleware.NewAuthMiddleware(client, nil, nil)
	handler := guard.Authenticate(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	address, err := url.Parse("http://example.test/api/authorised")
	require.NoError(t, err)
	jar.SetCookies(address, []*http.Cookie{{
		Name:    sessioncookie.Name,
		Value:   "session",
		Path:    "/",
		Expires: initialExpiry,
	}})

	dropCookie := true
	browser := &http.Client{
		Jar: jar,
		Transport: middlewareTransport(func(r *http.Request) (*http.Response, error) {
			recorder := httptest.NewRecorder()
			handler(recorder, r)
			response := recorder.Result()

			if dropCookie {
				response.Header.Del("Set-Cookie")
				dropCookie = false
			}

			return response, nil
		}),
	}
	response, err := browser.Get(address.String())
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, 204, response.StatusCode)
	require.Equal(t, 1, refreshes)

	response, err = browser.Get(address.String())
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, 204, response.StatusCode)
	require.Equal(t, 1, refreshes)

	cookies := response.Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, sessioncookie.Name, cookies[0].Name)
	require.True(t, expiry.Equal(cookies[0].Expires))

	timer := time.NewTimer(time.Until(initialExpiry) + 20*time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
	}
	require.True(t, time.Now().After(initialExpiry))

	response, err = browser.Get(address.String())
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, 204, response.StatusCode)
	require.Equal(t, 1, refreshes)
	require.Len(t, jar.Cookies(address), 1)
	require.Equal(t, sessioncookie.Name, jar.Cookies(address)[0].Name)
}

func TestMigrateSessionCookies(t *testing.T) {
	expires := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	const id = "old-session"
	for _, tc := range []struct {
		name    string
		primary bool
		scoped  bool
	}{
		{"primary only stays untouched", true, false},
		{"existing pair becomes one", true, true},
		{"scoped session survives migration", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := sessionClient{check: func(_ context.Context, got string) (authclient.SessionInfo, error) {
				require.Equal(t, id, got)
				return authclient.SessionInfo{UserID: 7, RefreshSupported: true, LastRefreshedAt: time.Now(), ExpiresAt: expires}, nil
			}}
			req := httptest.NewRequest(http.MethodGet, "/api/me/profile", nil)
			if tc.primary {
				req.AddCookie(&http.Cookie{Name: sessioncookie.Name, Value: id})
			}
			if tc.scoped {
				req.AddCookie(&http.Cookie{Name: sessioncookie.ScopedName(id), Value: id})
			}
			w := httptest.NewRecorder()
			guard := middleware.NewAuthMiddleware(client, nil, nil)
			guard.Authenticate(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })(w, req)
			require.Equal(t, http.StatusNoContent, w.Code)
			cookies := w.Result().Cookies()
			if !tc.scoped {
				require.Empty(t, cookies)
				return
			}
			require.Len(t, cookies, 2)
			require.Equal(t, sessioncookie.ScopedName(id), cookies[0].Name)
			require.Negative(t, cookies[0].MaxAge)
			require.Equal(t, sessioncookie.Name, cookies[1].Name)
			require.Equal(t, id, cookies[1].Value)
			require.True(t, expires.Equal(cookies[1].Expires))
		})
	}
}
