package reviews

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/premiere"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/reviewsclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

const (
	defaultLimit  = 20
	minLimit      = 1
	maxLimit      = 100
	defaultOffset = 0
)

const (
	idVar           = "id"
	decimalBase     = 10
	idBitSize       = 64
	paginationField = "pagination"
	bodyField       = "body"
)

var (
	ErrInvalidID      = errors.New("id must be a positive integer")
	ErrInvalidLimit   = fmt.Errorf("limit must be an integer from %d to %d", minLimit, maxLimit)
	ErrInvalidOffset  = errors.New("offset must be a non-negative integer")
	ErrInvalidVersion = errors.New("version must be positive")
)

type Handler struct {
	client    reviewsclient.Client
	appLogger logger.Logger
}

func NewHandler(client reviewsclient.Client, appLogger logger.Logger) (*Handler, error) {
	if client == nil || appLogger == nil {
		return nil, errors.New("reviews client and logger are required")
	}

	return &Handler{client: client, appLogger: appLogger}, nil
}

func (h *Handler) ListFilmReviews(w http.ResponseWriter, r *http.Request) {
	filmID, ok := pathID(r)
	if !ok {
		h.reject(w, r, idVar, ErrInvalidID)
		return
	}

	limit, offset, err := pagination(r)
	if err != nil {
		h.reject(w, r, paginationField, err)
		return
	}

	result, err := h.client.ListReviews(r.Context(), filmID, limit, offset)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, reviewsPage{
		Reviews: toReviewDTOs(result.GetReviews()),
		Total:   result.GetTotal(),
		Limit:   limit,
		Offset:  offset,
	}, h.appLogger)
}

func (h *Handler) CreateReview(w http.ResponseWriter, r *http.Request) {
	filmID, ok := pathID(r)
	if !ok {
		h.reject(w, r, idVar, ErrInvalidID)
		return
	}

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, "user_id", reviewsclient.ErrUnauthorized)
		return
	}

	request, err := decodeReview(w, r)
	if err != nil {
		h.reject(w, r, bodyField, err)
		return
	}

	result, err := h.client.CreateReview(r.Context(), userID, filmID, request.reviewData())
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusCreated, createReviewResponse{ID: result.GetId()}, h.appLogger)
}

func (h *Handler) UpdateReview(w http.ResponseWriter, r *http.Request) {
	reviewID, ok := pathID(r)
	if !ok {
		h.reject(w, r, idVar, ErrInvalidID)
		return
	}

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, "user_id", reviewsclient.ErrUnauthorized)
		return
	}

	request, err := decodeReview(w, r)
	if err != nil {
		h.reject(w, r, bodyField, err)
		return
	}

	if request.Version <= 0 {
		h.reject(w, r, "version", ErrInvalidVersion)
		return
	}

	result, err := h.client.UpdateReview(r.Context(), userID, reviewID, request.reviewData(), request.Version)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, reviewResponse{Review: toReviewDTO(result.GetReview())}, h.appLogger)
}

func (h *Handler) DeleteReview(w http.ResponseWriter, r *http.Request) {
	reviewID, ok := pathID(r)
	if !ok {
		h.reject(w, r, idVar, ErrInvalidID)
		return
	}

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, "user_id", reviewsclient.ErrUnauthorized)
		return
	}

	if err := h.client.DeleteReview(r.Context(), userID, reviewID); err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request, field string, err error) {
	httprequest.LogRejected(h.appLogger, r, field, err)
	writeError(r.Context(), w, err, h.appLogger)
}

func decodeReview(w http.ResponseWriter, r *http.Request) (reviewRequest, error) {
	var request reviewRequest
	if err := httprequest.DecodeJSON(w, r, &request); err != nil {
		return reviewRequest{}, err
	}

	return request, nil
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)[idVar], decimalBase, idBitSize)
	return id, err == nil && id > 0
}

func pagination(r *http.Request) (int, int, error) {
	limit, ok := queryInt(r, "limit", defaultLimit)
	if !ok || limit < minLimit || limit > maxLimit {
		return 0, 0, ErrInvalidLimit
	}

	offset, ok := queryInt(r, "offset", defaultOffset)
	if !ok || offset < 0 {
		return 0, 0, ErrInvalidOffset
	}

	return limit, offset, nil
}

func queryInt(r *http.Request, key string, fallback int) (int, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback, true
	}

	value, err := strconv.Atoi(raw)

	return value, err == nil
}

func writeError(ctx context.Context, w http.ResponseWriter, err error, appLogger logger.Logger) {
	switch {
	case errors.Is(err, premiere.ErrUnreleased):
		httpresponse.WriteErrorContext(ctx, w, http.StatusConflict, premiere.ErrUnreleased.Error(), appLogger)
	case errors.Is(err, ErrInvalidID), errors.Is(err, ErrInvalidLimit), errors.Is(err, ErrInvalidOffset), errors.Is(err, ErrInvalidVersion), errors.Is(err, httprequest.ErrInvalidBody):
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, err.Error(), appLogger)
	case errors.Is(err, reviewsclient.ErrInvalidTitle), errors.Is(err, reviewsclient.ErrInvalidContent), errors.Is(err, reviewsclient.ErrInvalidVersion):
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, err.Error(), appLogger)
	case errors.Is(err, reviewsclient.ErrUnauthorized):
		httpresponse.WriteErrorContext(ctx, w, http.StatusUnauthorized, err.Error(), appLogger)
	case errors.Is(err, reviewsclient.ErrForbidden):
		httpresponse.WriteErrorContext(ctx, w, http.StatusForbidden, err.Error(), appLogger)
	case errors.Is(err, reviewsclient.ErrFilmNotFound), errors.Is(err, reviewsclient.ErrReviewNotFound):
		httpresponse.WriteErrorContext(ctx, w, http.StatusNotFound, err.Error(), appLogger)
	case errors.Is(err, reviewsclient.ErrReviewExists), errors.Is(err, reviewsclient.ErrVersionConflict):
		httpresponse.WriteErrorContext(ctx, w, http.StatusConflict, err.Error(), appLogger)
	default:
		appLogger.ErrorContext(ctx, "reviews request failed", map[string]any{"error": fmt.Errorf("reviews operation: %w", err)})
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, httpresponse.InternalErrorMessage, appLogger)
	}
}

func (r reviewRequest) reviewData() *reviewspb.ReviewData {
	return &reviewspb.ReviewData{Title: r.Title, Content: r.Content, ContainsSpoilers: r.ContainsSpoilers}
}
