package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/sessioncookie"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/grpcutil"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	SessionCookieName  = "session_id"
	roleUser           = "reader"
	requestBodyField   = "body"
	authOperationField = "operation"
)

type AuthHandler struct {
	authClient   authclient.AuthClient
	userClient   userclient.UserClient
	appLogger    logger.Logger
	CookieSecure bool
}

func NewAuthHandler(ac authclient.AuthClient, uc userclient.UserClient, appLogger logger.Logger) *AuthHandler {
	return &AuthHandler{
		authClient: ac,
		userClient: uc,
		appLogger:  appLogger,
	}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	l := h.appLogger

	if r.Method != http.MethodPost {
		httpresponse.WriteErrorContext(ctx, w, http.StatusMethodNotAllowed, "method not supported", l)
		return
	}

	var req registerRequest
	if err := httprequest.DecodeJSON(w, r, &req); err != nil {
		httprequest.LogRejected(l, r, requestBodyField, err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, httprequest.ErrInvalidBody.Error(), l)

		return
	}

	req.Email = strings.TrimSpace(req.Email)
	req.Username = strings.TrimSpace(req.Username)

	userID, err := h.userClient.CreateUser(ctx, req.Email, req.Username, req.Password)
	if err != nil {
		writeRegisterError(ctx, w, err, l)
		return
	}

	user, err := h.userClient.GetByID(ctx, userID)
	if err != nil {
		writeRegisterError(ctx, w, err, l)
		return
	}

	session, err := h.authClient.IssueSession(ctx, userID, roleUser)
	if err != nil {
		writeRegisterError(ctx, w, err, l)
		return
	}

	if err = h.replaceSessionCookie(w, r, session.GetId(), session.GetExpiresAt().AsTime()); err != nil {
		writeRegisterError(ctx, w, err, l)
		return
	}
	httpresponse.WriteJSONContext(ctx, w, http.StatusCreated, toAuthResponse(user), l)
}

func writeRegisterError(ctx context.Context, w http.ResponseWriter, err error, appLogger logger.Logger) {
	switch {
	case errors.Is(err, userclient.ErrInvalidEmail),
		errors.Is(err, userclient.ErrInvalidUsername),
		errors.Is(err, userclient.ErrInvalidPassword):
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, err.Error(), appLogger)
	case errors.Is(err, userclient.ErrUserExists):
		httpresponse.WriteErrorContext(ctx, w, http.StatusConflict, userclient.ErrUserExists.Error(), appLogger)
	case errors.Is(err, userclient.ErrUsernameTaken):
		httpresponse.WriteErrorContext(ctx, w, http.StatusConflict, userclient.ErrUsernameTaken.Error(), appLogger)
	default:
		logAuthFailure(ctx, appLogger, "register", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, middleware.ErrInternal.Error(), appLogger)
	}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	l := h.appLogger

	if r.Method != http.MethodPost {
		httpresponse.WriteErrorContext(ctx, w, http.StatusMethodNotAllowed, "method not supported", l)
		return
	}

	var req loginRequest
	if err := httprequest.DecodeJSON(w, r, &req); err != nil {
		httprequest.LogRejected(l, r, requestBodyField, err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, httprequest.ErrInvalidBody.Error(), l)

		return
	}

	req.Email = strings.TrimSpace(req.Email)

	session, err := h.authClient.Login(ctx, req.Email, req.Password)
	if err != nil {
		writeLoginError(ctx, w, err, l)
		return
	}

	user, err := h.userClient.GetByID(ctx, session.GetUserId())
	if err != nil {
		writeLoginError(ctx, w, err, l)
		return
	}

	if err = h.replaceSessionCookie(w, r, session.GetId(), session.GetExpiresAt().AsTime()); err != nil {
		writeLoginError(ctx, w, err, l)
		return
	}
	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, toAuthResponse(user), l)
}

func writeLoginError(ctx context.Context, w http.ResponseWriter, err error, appLogger logger.Logger) {
	switch {
	case errors.Is(err, authclient.ErrInvalidEmail),
		errors.Is(err, authclient.ErrInvalidPassword),
		errors.Is(err, authclient.ErrInvalidArgument):
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, err.Error(), appLogger)
	case errors.Is(err, authclient.ErrInvalidCredentials):
		httpresponse.WriteErrorContext(ctx, w, http.StatusUnauthorized, authclient.ErrInvalidCredentials.Error(), appLogger)
	default:
		logAuthFailure(ctx, appLogger, "login", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, middleware.ErrInternal.Error(), appLogger)
	}
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	l := h.appLogger

	if r.Method != http.MethodPost {
		httpresponse.WriteErrorContext(ctx, w, http.StatusMethodNotAllowed, "method not supported", l)
		return
	}

	if err := h.revokeSessions(r, ""); err != nil {
		logAuthFailure(ctx, l, "logout", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, middleware.ErrInternal.Error(), l)

		return
	}

	w.Header().Set("Cache-Control", "private, no-store")
	sessioncookie.Clear(w, r, h.CookieSecure)

	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) revokeSessions(r *http.Request, keepID string) error {
	seen := map[string]bool{keepID: true}
	for _, cookie := range sessioncookie.Candidates(r) {
		if seen[cookie.Value] {
			continue
		}

		seen[cookie.Value] = true

		if err := h.authClient.Logout(r.Context(), cookie.Value); err != nil && !errors.Is(err, authclient.ErrSessionNotFound) {
			return err
		}
	}

	return nil
}

func (h *AuthHandler) replaceSessionCookie(w http.ResponseWriter, r *http.Request, sessionID string, expiresAt time.Time) error {
	if err := h.revokeSessions(r, sessionID); err != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Second)
		defer cancel()

		cleanupErr := h.authClient.Logout(ctx, sessionID)
		if errors.Is(cleanupErr, authclient.ErrSessionNotFound) {
			cleanupErr = nil
		}

		return errors.Join(err, cleanupErr)
	}

	if len(sessioncookie.Candidates(r)) > 0 {
		sessioncookie.Clear(w, r, h.CookieSecure)
	}

	w.Header().Set("Cache-Control", "private, no-store")
	sessioncookie.SetLogin(w, sessionID, expiresAt, h.CookieSecure)

	return nil
}

func (h *AuthHandler) Authorised(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	l := h.appLogger

	id, ok := middleware.UserIDFromContext(ctx)
	if !ok {
		httpresponse.WriteErrorContext(ctx, w, http.StatusUnauthorized, middleware.ErrUnauthorized.Error(), l)
		return
	}

	user, err := h.userClient.GetByID(ctx, id)
	if err != nil {
		logAuthFailure(ctx, l, "authorised.get_user", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, middleware.ErrInternal.Error(), l)

		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, toAuthResponse(user), l)
}

func (h *AuthHandler) CanEditPersons(ctx context.Context, userID int64) (bool, error) {
	user, err := h.userClient.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}

	role := user.GetRole()

	return role == middleware.RoleAdmin || role == middleware.RoleEditor, nil
}

func logAuthFailure(ctx context.Context, appLogger logger.Logger, operation string, err error) {
	if appLogger == nil {
		return
	}

	fields := grpcutil.ErrorFields(err)
	fields[authOperationField] = operation
	appLogger.ErrorContext(ctx, "authentication request failed", fields)
}
