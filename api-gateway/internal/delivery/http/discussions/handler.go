package discussions

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxWebSocketCommandBytes = 32 * 1024

type discussionWSCommand struct {
	Type             string `json:"type"`
	Text             string `json:"text"`
	ReplyToMessageID *int64 `json:"reply_to_message_id"`
}

type Handler struct {
	client pb.DiscussionsServiceClient
	hub    *Hub
	logger logger.Logger
}

func NewHandler(client pb.DiscussionsServiceClient, appLogger logger.Logger) *Handler {
	return &Handler{
		client: client,
		hub:    NewHub(),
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

func (h *Handler) Connect(w http.ResponseWriter, r *http.Request) {
	discussionID := mux.Vars(r)["discussion_id"]

	discussionUUID, err := uuid.Parse(discussionID)
	if err != nil {
		http.Error(w, "invalid discussion id", http.StatusBadRequest)
		return
	}

	authorID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxWebSocketCommandBytes)

	clientCtx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()

	c := NewClient(cancel)

	h.hub.joinDiscussion(discussionUUID, c)
	defer h.hub.leaveDiscussion(discussionUUID, c)

	event := struct {
		Type string `json:"type"`
	}{Type: "connected"}

	writeCtx, cancelWrite := context.WithTimeout(clientCtx, 5*time.Second)
	err = wsjson.Write(writeCtx, conn, event)
	cancelWrite()
	if err != nil {
		return
	}

	go func() {
		defer cancel()
		h.readWebSocketCommands(clientCtx, conn, c, discussionUUID, authorID)
	}()

	for {
		select {
		case <-clientCtx.Done():
			return

		case msg := <-c.outgoing:
			writeCtx, cancelWrite := context.WithTimeout(clientCtx, 5*time.Second)
			err := conn.Write(writeCtx, websocket.MessageText, msg)
			cancelWrite()

			if err != nil {
				return
			}
		}
	}
}

func (h *Handler) readWebSocketCommands(ctx context.Context, conn *websocket.Conn, c *client, discussionID uuid.UUID, authorID int64) {
	for ctx.Err() == nil {
		kind, payload, err := conn.Read(ctx)
		if err != nil {
			return
		}

		var command discussionWSCommand
		if kind != websocket.MessageText || json.Unmarshal(payload, &command) != nil {
			enqueueWebSocketError(c, codes.InvalidArgument, "expected a text frame with a JSON command")
			continue
		}
		if command.Type != "message.create" {
			enqueueWebSocketError(c, codes.InvalidArgument, "unknown command type")
			continue
		}

		if err := h.createWebSocketMessage(ctx, discussionID, authorID, command); err != nil {
			code := status.Code(err)
			message := "could not create message"
			if code == codes.InvalidArgument || code == codes.NotFound {
				message = status.Convert(err).Message()
			}
			enqueueWebSocketError(c, code, message)
		}
	}
}

func (h *Handler) createWebSocketMessage(ctx context.Context, discussionID uuid.UUID, authorID int64, command discussionWSCommand) error {
	rpcCtx, cancelRPC := context.WithTimeout(ctx, 5*time.Second)
	response, err := h.client.CreateMessage(rpcCtx, &pb.CreateMessageRequest{
		DiscussionId:     discussionID.String(),
		AuthorId:         authorID,
		Text:             command.Text,
		ReplyToMessageId: command.ReplyToMessageID,
	})
	cancelRPC()
	if err != nil {
		return err
	}
	saved := response.GetMessage()
	if saved == nil {
		return status.Error(codes.Internal, "discussions service returned no saved message")
	}

	page := toMessagesPage(&pb.ListMessagesResponse{Messages: []*pb.DiscussionMessage{saved}})
	payload, err := json.Marshal(struct {
		Type    string      `json:"type"`
		Message messageItem `json:"message"`
	}{Type: "message.created", Message: page.Messages[0]})
	if err != nil {
		return status.Error(codes.Internal, "could not encode saved message")
	}
	h.hub.broadcastMessage(discussionID, payload)
	return nil
}

func enqueueWebSocketError(c *client, code codes.Code, message string) {
	payload, _ := json.Marshal(struct {
		Type    string `json:"type"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Type: "error", Code: code.String(), Message: message})

	select {
	case c.outgoing <- payload:
	default:
		c.cancel()
	}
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
