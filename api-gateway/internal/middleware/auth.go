package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessionpolicy"
)

type Authenticator interface {
	Authenticate(ctx context.Context, sessionID string) (int64, error)
}

type AuthMiddleware struct {
	CookieSecure bool
	authClient   authclient.AuthClient
	userClient   userclient.UserClient
	appLogger    logger.Logger
}

func NewAuthMiddleware(ac authclient.AuthClient, uc userclient.UserClient, l logger.Logger) *AuthMiddleware {
	return &AuthMiddleware{
		authClient: ac,
		userClient: uc,
		appLogger:  l,
	}
}

type sessionCheckKey struct{}

type sessionCheckResult struct {
	session authclient.SessionInfo
	err     error
}

func (m *AuthMiddleware) checkSession(w http.ResponseWriter, r *http.Request, allowRefresh bool) (authclient.SessionInfo, error) {
	if cached, ok := r.Context().Value(sessionCheckKey{}).(sessionCheckResult); ok {
		return cached.session, cached.err
	}

	candidates := sessioncookie.Candidates(r)
	if len(candidates) == 0 {
		return authclient.SessionInfo{}, authclient.ErrSessionNotFound
	}

	sessionID := candidates[0].Value

	session, err := m.authClient.CheckSession(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, authclient.ErrSessionNotFound) {
			sessioncookie.ClearScoped(w, candidates, m.CookieSecure)
		}

		return authclient.SessionInfo{}, err
	}

	canSetCookie := allowRefresh && session.RefreshSupported

	renew := canSetCookie && sessionpolicy.NeedsRefresh(session.LastRefreshedAt, time.Now())
	if renew {
		refreshed, refreshErr := m.authClient.RefreshSession(r.Context(), sessionID)
		if refreshErr != nil {
			return authclient.SessionInfo{}, refreshErr
		}

		if refreshed == nil || refreshed.GetId() != sessionID || refreshed.GetExpiresAt() == nil ||
			!refreshed.GetExpiresAt().AsTime().After(time.Now()) {
			return authclient.SessionInfo{}, authclient.ErrInternal
		}

		session.UserID = refreshed.GetUserId()
		session.Role = accountrole.Role(refreshed.GetRole())
		session.ExpiresAt = refreshed.GetExpiresAt().AsTime()
		session.LastRefreshedAt = refreshed.GetLastRefreshedAt().AsTime()
	}

	// Resend the confirmed expiry on a session check to recover a lost renewal response.
	// Ordinary same-day requests do not write the browser cookie.
	migrate := candidates[0].Name != sessioncookie.Name || len(candidates) > 1
	if canSetCookie && (renew || migrate || r.URL.Path == "/authorised") && session.ExpiresAt.After(time.Now()) {
		sessioncookie.ClearScoped(w, candidates, m.CookieSecure)
		sessioncookie.Set(w, sessionID, session.ExpiresAt, m.CookieSecure)
	}

	w.Header().Set("Cache-Control", "private, no-store")

	return session, nil
}

// SocketUserID rechecks the original cookie on every command, including after logout.
func (m *AuthMiddleware) SocketUserID(r *http.Request) (int64, error) {
	cookies := sessioncookie.Candidates(r)
	if len(cookies) == 0 {
		return 0, nil
	}

	session, err := m.authClient.CheckSession(r.Context(), cookies[0].Value)
	if errors.Is(err, authclient.ErrSessionNotFound) {
		return 0, nil
	}

	return session.UserID, err
}

func (m *AuthMiddleware) OptionalAuthenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" || strings.HasPrefix(r.URL.Path, "/static/") || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		session, err := m.checkSession(w, r, true)
		ctx := context.WithValue(r.Context(), sessionCheckKey{}, sessionCheckResult{
			session: session,
			err:     err,
		})

		if err == nil {
			ctx = ContextWithUserID(ctx, session.UserID)
			ctx = ContextWithRole(ctx, session.Role)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *AuthMiddleware) Authenticate(next http.HandlerFunc) http.HandlerFunc {
	return m.authenticate(next, true)
}

func (m *AuthMiddleware) AuthenticateWithoutRefresh(next http.HandlerFunc) http.HandlerFunc {
	return m.authenticate(next, false)
}

func (m *AuthMiddleware) authenticate(next http.HandlerFunc, allowRefresh bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := m.checkSession(w, r, allowRefresh)
		if errors.Is(err, authclient.ErrSessionNotFound) {
			httpresponse.WriteErrorContext(r.Context(), w, http.StatusUnauthorized, ErrUnauthorized.Error(), m.appLogger)
			return
		}

		if err != nil {
			httpresponse.WriteErrorContext(r.Context(), w, http.StatusInternalServerError, ErrInternal.Error(), m.appLogger)
			return
		}

		ctx := ContextWithUserID(r.Context(), session.UserID)
		ctx = ContextWithRole(ctx, session.Role)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

func (m *AuthMiddleware) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := m.appLogger

		userID, ok := UserIDFromContext(ctx)
		if !ok {
			l.WarnContext(ctx, "admin access rejected: missing user context", map[string]any{
				"method": r.Method,
				"path":   r.URL.Path,
			})
			httpresponse.WriteErrorContext(ctx, w, http.StatusUnauthorized, ErrUnauthorized.Error(), l)

			return
		}

		role, ok := m.getUserRole(w, r, userID)
		if !ok {
			return
		}

		if role != accountrole.Admin {
			l.WarnContext(ctx, "admin access forbidden", map[string]any{
				"user_id": userID,
				"method":  r.Method,
				"path":    r.URL.Path,
			})
			httpresponse.WriteErrorContext(ctx, w, http.StatusForbidden, ErrForbidden.Error(), l)

			return
		}

		next(w, r)
	}
}

func writeError(ctx context.Context, w http.ResponseWriter, status int, err error) {
	httpresponse.WriteErrorContext(ctx, w, status, err.Error(), nil)
}

func (m *AuthMiddleware) RequireCatalogEditor(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := m.appLogger

		userID, ok := UserIDFromContext(ctx)
		if !ok {
			l.WarnContext(ctx, "catalog modification rejected: missing user context", map[string]any{
				"method": r.Method,
				"path":   r.URL.Path,
			})
			writeError(ctx, w, http.StatusUnauthorized, ErrUnauthorized)

			return
		}

		role, ok := m.getUserRole(w, r, userID)
		if !ok {
			return
		}

		if !role.CanEditCatalog() {
			l.WarnContext(ctx, "catalog modification forbidden", map[string]any{
				"user_id": userID,
				"method":  r.Method,
				"path":    r.URL.Path,
			})
			writeError(ctx, w, http.StatusForbidden, ErrForbidden)

			return
		}

		next(w, r)
	}
}

func (m *AuthMiddleware) getUserRole(w http.ResponseWriter, r *http.Request, userID int64) (accountrole.Role, bool) {
	ctx := r.Context()
	user, err := m.userClient.GetByID(ctx, userID)

	if errors.Is(err, userclient.ErrUserNotFound) {
		m.appLogger.WarnContext(ctx, "role check rejected: user not found", map[string]any{
			"user_id": userID,
			"method":  r.Method,
			"path":    r.URL.Path,
		})
		writeError(ctx, w, http.StatusUnauthorized, ErrUnauthorized)

		return "", false
	}

	if err != nil {
		m.appLogger.ErrorContext(ctx, "get user role failed", map[string]any{
			"error":   err,
			"user_id": userID,
			"method":  r.Method,
			"path":    r.URL.Path,
		})
		writeError(ctx, w, http.StatusInternalServerError, ErrInternal)

		return "", false
	}

	return accountrole.Role(user.GetRole()), true
}
