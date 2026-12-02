package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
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
		writeRegistrationWithoutSession(ctx, w, userID, err, l)
		return
	}

	session, err := h.authClient.IssueSession(ctx, userID, accountrole.Reader)
	if err != nil {
		writeRegistrationWithoutSession(ctx, w, userID, err, l)
		return
	}

	if err := h.startSession(w, r, session.GetId(), session.GetExpiresAt().AsTime()); err != nil {
		writeRegistrationWithoutSession(ctx, w, userID, err, l)
		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusCreated, toAuthResponse(user), l)
}

func writeRegistrationWithoutSession(ctx context.Context, w http.ResponseWriter, userID int64, err error, appLogger logger.Logger) {
	logAuthFailure(ctx, appLogger, "register.session", err)
	w.Header().Set("Cache-Control", "private, no-store")
	httpresponse.WriteJSONContext(ctx, w, http.StatusCreated, registrationRequiresLoginResponse{
		UserID:        userID,
		LoginRequired: true,
		Message:       "Account created. Please log in.",
	}, appLogger)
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

	if err := h.startSession(w, r, session.GetId(), session.GetExpiresAt().AsTime()); err != nil {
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

func (h *AuthHandler) startSession(w http.ResponseWriter, r *http.Request, sessionID string, expiresAt time.Time) error {
	w.Header().Set("Cache-Control", "private, no-store")

	if err := h.revokeSessions(r, sessionID); err != nil {
		return errors.Join(err, h.authClient.Logout(r.Context(), sessionID))
	}

	sessioncookie.ClearScoped(w, sessioncookie.Candidates(r), h.CookieSecure)
	sessioncookie.Set(w, sessionID, expiresAt, h.CookieSecure)

	return nil
}

func (h *AuthHandler) revokeSessions(r *http.Request, keep string) error {
	seen := map[string]bool{keep: true}
	var result error

	for _, cookie := range sessioncookie.Candidates(r) {
		if seen[cookie.Value] {
			continue
		}

		seen[cookie.Value] = true

		if err := h.authClient.Logout(r.Context(), cookie.Value); err != nil && !errors.Is(err, authclient.ErrSessionNotFound) {
			result = errors.Join(result, err)
		}
	}

	return result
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

	return accountrole.Role(user.GetRole()).CanEditCatalog(), nil
}

func logAuthFailure(ctx context.Context, appLogger logger.Logger, operation string, err error) {
	if appLogger == nil {
		return
	}

	fields := grpcutil.ErrorFields(err)
	fields[authOperationField] = operation
	appLogger.ErrorContext(ctx, "authentication request failed", fields)
}
