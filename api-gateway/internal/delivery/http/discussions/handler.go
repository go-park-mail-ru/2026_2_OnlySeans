package discussions

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

type Handler struct {
	events    subscriptions
	client    pb.DiscussionsClient
	appLogger logger.Logger
}

func NewHandler(client pb.DiscussionsClient, appLogger logger.Logger) *Handler {
	return &Handler{
		client:    client,
		appLogger: appLogger,
	}
}

func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
	page := h.parseDiscussionPage(w, r)
	if page == nil {
		return
	}

	result, err := h.client.ListThreads(r.Context(), page)
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeDiscussionRows(w, r, result.GetJsonRows())
}

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	page := h.parseDiscussionPage(w, r)
	if page == nil {
		return
	}

	if page.ThreadId == 0 {
		h.rejectRequest(w, r, ThreadPathParam, errInvalidID)
		return
	}

	result, err := h.client.ListMessages(r.Context(), page)
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeDiscussionRows(w, r, result.GetJsonRows())
}

func (h *Handler) GetMessagePhotos(w http.ResponseWriter, r *http.Request) {
	id := parseOptionalID(mux.Vars(r)[MessagePathParam])
	if id <= 0 {
		h.rejectRequest(w, r, MessagePathParam, errInvalidID)
		return
	}

	photos, err := h.client.Photos(r.Context(), &pb.DiscussionTarget{
		Id: id,
	})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeJSON(w, r, http.StatusOK, photos.GetImages())
}

func (h *Handler) CreateThread(w http.ResponseWriter, r *http.Request) {
	post := h.parseDiscussionPost(w, r)
	if post == nil {
		return
	}

	result, err := h.client.CreateThread(r.Context(), post)
	h.writeCreatedID(w, r, result, err)
}

func (h *Handler) ReplyToThread(w http.ResponseWriter, r *http.Request) {
	post := h.parseDiscussionPost(w, r)
	if post == nil {
		return
	}

	if post.ThreadId == 0 {
		h.rejectRequest(w, r, ThreadPathParam, errInvalidID)
		return
	}

	result, err := h.client.Reply(r.Context(), post)
	if err == nil {
		h.events.publish(nil, socketEvent{Type: "reply", ThreadID: strconv.FormatInt(post.ThreadId, decimalBase), MessageID: strconv.FormatInt(result.GetId(), decimalBase)})
	}

	h.writeCreatedID(w, r, result, err)
}

func (h *Handler) ToggleThreadLike(w http.ResponseWriter, r *http.Request) {
	target := h.requireDiscussionTarget(w, r, ThreadPathParam)
	if target == nil {
		return
	}

	_, err := h.client.ToggleLike(r.Context(), target)
	h.writeMutationResult(w, r, err)
}

func (h *Handler) ToggleMessageReaction(w http.ResponseWriter, r *http.Request) {
	target := h.requireDiscussionTarget(w, r, MessagePathParam)
	if target == nil {
		return
	}

	var body reactionRequest
	if !h.decodeRequestBody(w, r, &body, maxReactionBytes) {
		return
	}

	target.Emoji = body.Emoji

	_, err := h.client.ToggleReaction(r.Context(), target)
	if err == nil {
		h.events.publish(nil, socketEvent{Type: "reaction", MessageID: mux.Vars(r)[MessagePathParam]})
	}

	h.writeMutationResult(w, r, err)
}

func (h *Handler) DeleteMessage(w http.ResponseWriter, r *http.Request) {
	target := h.requireDiscussionTarget(w, r, MessagePathParam)
	if target == nil {
		return
	}

	_, err := h.client.DeleteMessage(r.Context(), target)
	if err == nil {
		h.events.publish(nil, socketEvent{Type: "delete", MessageID: mux.Vars(r)[MessagePathParam]})
	}

	h.writeMutationResult(w, r, err)
}

func (h *Handler) EditMessage(w http.ResponseWriter, r *http.Request) {
	target := h.requireDiscussionTarget(w, r, MessagePathParam)
	if target == nil {
		return
	}

	var body editRequest
	if !h.decodeRequestBody(w, r, &body, maxEditBytes) {
		return
	}

	if body.Text == nil {
		h.rejectRequest(w, r, textField, httprequest.ErrInvalidBody)
		return
	}

	_, err := h.client.EditMessage(r.Context(), &pb.DiscussionEdit{
		Id:     target.Id,
		UserId: target.UserId,
		Text:   *body.Text,
	})
	if err == nil {
		h.events.publish(nil, socketEvent{Type: "edit", MessageID: mux.Vars(r)[MessagePathParam]})
	}

	h.writeMutationResult(w, r, err)
}

func (h *Handler) GetReactionOptions(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, reactionOptions{
		Emojis: discussion.Emojis(),
		Limit:  discussion.ReactionLimit,
	})
}
