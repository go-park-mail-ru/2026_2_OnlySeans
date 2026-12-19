package discussions

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Handler struct {
	client pb.DiscussionsServiceClient
	logger logger.Logger
}

func NewHandler(client pb.DiscussionsServiceClient, appLogger logger.Logger) *Handler {
	return &Handler{
		client: client,
		logger: appLogger,
	}
}

func (h *Handler) ListDiscussions(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, nil)
}

func (h *Handler) ListFilmDiscussions(w http.ResponseWriter, r *http.Request) {
	filmID, err := strconv.ParseInt(mux.Vars(r)["film_id"], 10, 64)
	if err != nil || filmID <= 0 {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "invalid film id", h.logger)
		return
	}
	h.list(w, r, &filmID)
}

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	req := &pb.ListMessagesRequest{
		DiscussionId: mux.Vars(r)["discussion_id"],
	}

	query := r.URL.Query()

	if query.Has("before_id") {
		beforeID, err := strconv.ParseInt(query.Get("before_id"), 10, 64)
		if err != nil || beforeID <= 0 {
			httpresponse.WriteErrorContext(r.Context(),
				w, http.StatusBadRequest,
				"before_id must be a positive integer", h.logger)
			return
		}
		req.BeforeId = &beforeID
	}

	if query.Has("limit") {
		value, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || value < 1 || value > 100 {
			httpresponse.WriteErrorContext(r.Context(),
				w, http.StatusBadRequest,
				"limit must be between 1 and 100", h.logger)
			return
		}
		limit := int32(value)
		req.Limit = &limit
	}

	if viewerID, ok := middleware.UserIDFromContext(r.Context()); ok {
		req.ViewerId = &viewerID
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	response, err := h.client.ListMessages(ctx, req)
	if err != nil {
		h.writeRPCError(w, r, err, "discussion not found")
		return
	}
	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, toMessagesPage(response), h.logger)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, filmID *int64) {
	query := r.URL.Query()
	request := &pb.ListDiscussionsRequest{FilmId: filmID}
	if query.Has("limit") {
		limit, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 || limit > 100 {
			httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "limit must be between 1 and 100", h.logger)
			return
		}
		value := int32(limit)
		request.Limit = &value
	}
	if query.Has("cursor") {
		cursor := query.Get("cursor")
		request.Cursor = &cursor
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := h.client.ListDiscussions(ctx, request)
	if err != nil {
		h.writeRPCError(w, r, err, "film not found")
		return
	}
	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, toPage(page), h.logger)
}

func (h *Handler) writeRPCError(w http.ResponseWriter, r *http.Request, err error, notFoundMessage string) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, status.Convert(err).Message(), h.logger)
	case codes.NotFound:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusNotFound, notFoundMessage, h.logger)
	case codes.DeadlineExceeded:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusGatewayTimeout, "", h.logger)
	case codes.Unavailable:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusServiceUnavailable, "", h.logger)
	default:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusInternalServerError, "", h.logger)
	}
}
