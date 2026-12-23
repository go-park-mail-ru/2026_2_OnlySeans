package httpresponse

//go:generate go run github.com/mailru/easyjson/easyjson json.go

import (
	"context"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/jsoncodec"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	ContentTypeHeader  = "Content-Type"
	JSONContentType    = "application/json; charset=utf-8"
	CacheControlHeader = "Cache-Control"
	NoStore            = "no-store"
	PrivateNoStore     = "private, no-store"
)
const InternalErrorMessage = "internal server error"

//easyjson:json
type ErrorResponse struct {
	Error string `json:"error"`
}

func WriteJSON(w http.ResponseWriter, status int, body any, appLogger logger.Logger) {
	WriteJSONContext(context.Background(), w, status, body, appLogger)
}

func WriteJSONContext(ctx context.Context, w http.ResponseWriter, status int, body any, appLogger logger.Logger) {
	data, err := jsoncodec.Marshal(body)
	if err != nil {
		logError(ctx, appLogger, "encode response failed", err)

		status = http.StatusInternalServerError
		data = []byte(`{"error":"` + InternalErrorMessage + `"}`)
	}

	w.Header().Set(ContentTypeHeader, JSONContentType)
	w.WriteHeader(status)

	if _, err := w.Write(append(data, '\n')); err != nil {
		logError(ctx, appLogger, "write response failed", err)
	}
}

func WriteError(w http.ResponseWriter, status int, message string, appLogger logger.Logger) {
	WriteErrorContext(context.Background(), w, status, message, appLogger)
}

func WriteErrorContext(ctx context.Context, w http.ResponseWriter, status int, message string, appLogger logger.Logger) {
	if status >= http.StatusInternalServerError {
		message = InternalErrorMessage
	}

	WriteJSONContext(ctx, w, status, ErrorResponse{
		Error: message,
	}, appLogger)
}

func logError(ctx context.Context, appLogger logger.Logger, message string, err error) {
	if appLogger != nil {
		appLogger.ErrorContext(ctx, message, map[string]any{
			logger.FieldError: err,
		})
	}
}
