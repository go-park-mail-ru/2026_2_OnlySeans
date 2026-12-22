package discussions

//go:generate go run github.com/mailru/easyjson/easyjson response.go

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

//easyjson:json
type createdResponse struct {
	ID string `json:"id"`
}

func (h *Handler) writeDiscussionRows(w http.ResponseWriter, r *http.Request, data [][]byte) {
	rows := make([]json.RawMessage, 0, len(data))
	for _, row := range data {
		rows = append(rows, row)
	}

	h.writeJSON(w, r, http.StatusOK, rows)
}

func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, code int, body any) {
	w.Header().Set(httpresponse.CacheControlHeader, httpresponse.PrivateNoStore)
	httpresponse.WriteJSONContext(r.Context(), w, code, body, h.appLogger)
}

func (h *Handler) writeFailure(w http.ResponseWriter, r *http.Request, code int, message string) {
	h.writeJSON(w, r, code, httpresponse.ErrorResponse{
		Error: message,
	})
}

func (h *Handler) writeMutationResult(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

var clientErrors = map[codes.Code]int{
	codes.InvalidArgument:    http.StatusBadRequest,
	codes.Unauthenticated:    http.StatusUnauthorized,
	codes.PermissionDenied:   http.StatusForbidden,
	codes.NotFound:           http.StatusNotFound,
	codes.FailedPrecondition: http.StatusConflict,
}

func (h *Handler) writeRPCError(w http.ResponseWriter, r *http.Request, err error) {
	st := status.Convert(err)
	if code, ok := clientErrors[st.Code()]; ok {
		h.writeFailure(w, r, code, st.Message())
		return
	}

	code := rpcStatus(err)

	h.appLogger.ErrorContext(r.Context(), "discussion RPC failed", map[string]any{
		logger.FieldMethod:   r.Method,
		logger.FieldPath:     r.URL.Path,
		logger.FieldGRPCCode: st.Code().String(),
		logger.FieldError:    err,
	})
	h.writeFailure(w, r, code, httpresponse.InternalErrorMessage)
}

//easyjson:json
type reactionOptions struct {
	Emojis []string `json:"emojis"`
	Limit  int      `json:"limit"`
}

func (h *Handler) writeCreatedID(w http.ResponseWriter, r *http.Request, result *pb.DiscussionID, err error) {
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeJSON(w, r, http.StatusCreated, createdResponse{
		ID: strconv.FormatInt(result.GetId(), decimalBase),
	})
}

func rpcStatus(err error) int {
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout
	}

	code := status.Code(err)
	if value, ok := clientErrors[code]; ok {
		return value
	}

	switch code {
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}
