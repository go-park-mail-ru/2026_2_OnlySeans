package user

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields password.go

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
)

//easyjson:json
type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *ProfileHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	id, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusUnauthorized, "unauthorized", h.appLogger)
		return
	}

	var body changePasswordRequest
	if err := httprequest.DecodeJSON(w, r, &body); err != nil {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "invalid request body", h.appLogger)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	err := h.userClient.ChangePassword(ctx, id, body.CurrentPassword, body.NewPassword)
	code, message := http.StatusInternalServerError, "could not change password"

	switch status.Code(err) {
	case codes.OK:
		w.WriteHeader(http.StatusNoContent)
		return
	case codes.PermissionDenied:
		code, message = http.StatusBadRequest, "wrong current password"
	case codes.InvalidArgument:
		code, message = http.StatusBadRequest, "invalid new password"
	case codes.NotFound, codes.Unauthenticated:
		code, message = http.StatusUnauthorized, "unauthorized"
	case codes.Aborted:
		code, message = http.StatusConflict, "password changed concurrently"
	case codes.DeadlineExceeded:
		code, message = http.StatusGatewayTimeout, "password change timed out"
	case codes.Unavailable:
		code, message = http.StatusServiceUnavailable, "password service unavailable"
	}

	httpresponse.WriteErrorContext(r.Context(), w, code, message, h.appLogger)
}
