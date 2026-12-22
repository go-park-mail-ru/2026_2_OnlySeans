package discussions

//go:generate go run github.com/mailru/easyjson/easyjson socket.go

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/jsoncodec"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

//easyjson:json
type socketHeader struct {
	Type      string `json:"type"`
	RequestID string `json:"requestId"`
}

//easyjson:json
type socketImages struct {
	Images json.RawMessage `json:"images"`
}

//easyjson:json
type socketEvent struct {
	Message   json.RawMessage `json:"message,omitempty"`
	ThreadID  string          `json:"threadId,omitempty"`
	Type      string          `json:"type"`
	RequestID string          `json:"requestId,omitempty"`
	MessageID string          `json:"messageId,omitempty"`
	Status    int             `json:"status,omitempty"`
}

const (
	cmdReply           = "reply"
	cmdEdit            = "edit"
	cmdDelete          = "delete"
	cmdReaction        = "reaction"
	cmdMessage         = "message"
	cmdPing            = "ping"
	maxRequestIDLength = 64
	maxCommandBytes    = 32 << 10
	commandTimeout     = 8 * time.Second
)

func messageEvent(kind string, result *pb.DiscussionID) socketEvent {
	return socketEvent{
		Type:      kind,
		ThreadID:  strconv.FormatInt(result.GetThreadId(), decimalBase),
		MessageID: strconv.FormatInt(result.GetId(), decimalBase),
	}
}

func (h *Handler) handleCommand(ctx context.Context, r *http.Request, user func(*http.Request) (int64, error), p *subscriber, raw []byte) socketEvent {
	response := socketEvent{
		Type:   "result",
		Status: http.StatusBadRequest,
	}

	var header socketHeader
	if err := jsoncodec.Unmarshal(raw, &header); err != nil || len(header.RequestID) > maxRequestIDLength {
		return response
	}

	response.RequestID = header.RequestID
	if len(raw) > maxCommandBytes && !largeImageReply(header.Type, raw) {
		response.Status = http.StatusRequestEntityTooLarge
		return response
	}

	if header.Type == cmdPing {
		return socketEvent{
			Type: "pong",
		}
	}

	if header.RequestID == "" {
		return response
	}

	var cmd socketCommand
	if err := jsoncodec.Unmarshal(raw, &cmd); err != nil {
		return response
	}

	call, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	switch cmd.Type {
	case cmdMessage:
		response.Status, response.Message = h.readSocketMessage(call, cmd)
		return response
	case cmdReply, cmdEdit, cmdDelete, cmdReaction:
	default:
		return response
	}

	uid, err := user(r.WithContext(call))
	if err != nil {
		response.Status = http.StatusServiceUnavailable
		if rpcStatus(err) == http.StatusGatewayTimeout || errors.Is(call.Err(), context.DeadlineExceeded) {
			response.Status = http.StatusGatewayTimeout
		}

		return response
	}

	if uid <= 0 {
		response.Status = http.StatusUnauthorized
		return response
	}

	result, code := h.mutate(call, uid, cmd)

	response.Status = code
	if code == http.StatusCreated || code == http.StatusNoContent {
		event := messageEvent(cmd.Type, result)
		if code == http.StatusCreated {
			response.MessageID = event.MessageID
		}

		h.events.publish(p, event)
	}

	return response
}

func (h *Handler) mutate(ctx context.Context, userID int64, cmd socketCommand) (*pb.DiscussionID, int) {
	var result *pb.DiscussionID
	var err error
	code := http.StatusNoContent

	id := parseOptionalID(cmd.MessageID)
	if cmd.Type != cmdReply && id <= 0 {
		return nil, http.StatusBadRequest
	}

	target := &pb.DiscussionTarget{
		Id:     id,
		UserId: userID,
	}

	switch cmd.Type {
	case cmdReply:
		thread, quote := parseOptionalID(cmd.ThreadID), parseOptionalID(cmd.QuoteID)
		if thread <= 0 || quote < 0 {
			return nil, http.StatusBadRequest
		}

		post := &pb.DiscussionPost{
			UserId:   userID,
			ThreadId: thread,
			QuoteId:  quote,
			Images:   cmd.Images,
		}
		if cmd.Text != nil {
			post.Text = *cmd.Text
		}

		result, err = h.client.Reply(ctx, post)
		code = http.StatusCreated
	case cmdEdit:
		if cmd.Text == nil {
			return nil, http.StatusBadRequest
		}

		result, err = h.client.EditMessage(ctx, &pb.DiscussionEdit{
			Id:     id,
			UserId: userID,
			Text:   *cmd.Text,
		})
	case cmdDelete:
		result, err = h.client.DeleteMessage(ctx, target)
	case cmdReaction:
		target.Emoji = cmd.Emoji
		result, err = h.client.ToggleReaction(ctx, target)
	default:
		return nil, http.StatusBadRequest
	}

	if err != nil {
		return nil, rpcStatus(err)
	}

	return result, code
}

func (h *Handler) readSocketMessage(ctx context.Context, cmd socketCommand) (int, json.RawMessage) {
	page := &pb.DiscussionPage{
		ThreadId:  parseOptionalID(cmd.ThreadID),
		MessageId: parseOptionalID(cmd.MessageID),
	}
	if page.ThreadId <= 0 || page.MessageId <= 0 {
		return http.StatusBadRequest, nil
	}

	rows, err := h.client.ListMessages(ctx, page)
	if err != nil {
		return rpcStatus(err), nil
	}

	if len(rows.GetJsonRows()) != 1 {
		return http.StatusNotFound, nil
	}

	return http.StatusOK, rows.JsonRows[0]
}

func largeImageReply(kind string, raw []byte) bool {
	if kind != cmdReply {
		return false
	}

	var payload socketImages
	if err := jsoncodec.Unmarshal(raw, &payload); err != nil {
		return false
	}

	return len(payload.Images) > 2 && payload.Images[0] == '[' && len(raw)-len(payload.Images) <= maxCommandBytes
}
