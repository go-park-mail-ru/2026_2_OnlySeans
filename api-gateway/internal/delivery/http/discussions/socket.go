package discussions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc/status"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

type socketCommand struct {
	ThreadID  string   `json:"threadId"`
	QuoteID   string   `json:"quoteId"`
	Images    [][]byte `json:"images"`
	Type      string   `json:"type"`
	RequestID string   `json:"requestId"`
	MessageID string   `json:"messageId"`
	Text      *string  `json:"text"`
	Emoji     string   `json:"emoji"`
}

type socketEvent struct {
	Message   json.RawMessage `json:"message,omitempty"`
	ThreadID  string          `json:"threadId,omitempty"`
	Type      string          `json:"type"`
	RequestID string          `json:"requestId,omitempty"`
	MessageID string          `json:"messageId,omitempty"`
	Status    int             `json:"status,omitempty"`
}

type subscriber struct {
	out  chan socketEvent
	done chan struct{}
}

type subscriptions struct {
	mu    sync.Mutex
	peers map[*subscriber]struct{}
}

func (s *subscriptions) subscribe(p *subscriber) func() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.peers == nil {
		s.peers = make(map[*subscriber]struct{})
	}

	s.peers[p] = struct{}{}

	return func() { s.mu.Lock(); delete(s.peers, p); s.mu.Unlock() }
}

// Send only public IDs. A slow reader reconnects and reloads the current snapshot.
func (s *subscriptions) publish(sender *subscriber, event socketEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for p := range s.peers {
		if p == sender {
			continue
		}

		select {
		case p.out <- event:
		default:
			delete(s.peers, p)
			close(p.done)
		}
	}
}

func (h *Handler) Socket(user func(*http.Request) int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			http.Error(w, "websocket required", http.StatusUpgradeRequired)
			return
		}

		upgrader := websocket.Upgrader{CheckOrigin: func(req *http.Request) bool {
			origin := req.Header.Get("Origin")
			u, err := url.Parse(origin)

			return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Host != "" &&
				(u.Host == req.Host || origin == w.Header().Get("Access-Control-Allow-Origin"))
		}}

		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()

		h.serveSocket(c, r, user)
	}
}

func (h *Handler) serveSocket(c *websocket.Conn, r *http.Request, user func(*http.Request) int64) {
	c.SetReadLimit(maxPostBytes)

	p := &subscriber{out: make(chan socketEvent, 32), done: make(chan struct{})}
	defer h.events.subscribe(p)()

	ctx, cancel := context.WithCancel(r.Context())

	defer cancel()
	go func() {
		defer cancel()
		defer func() { _ = c.Close() }()

		for {
			select {
			case <-ctx.Done():
				return
			case <-p.done:
				return
			case event := <-p.out:
				if c.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil || c.WriteJSON(event) != nil {
					return
				}
			}
		}
	}()

	for {
		if c.SetReadDeadline(time.Now().Add(75*time.Second)) != nil {
			return
		}

		_, raw, err := c.ReadMessage()
		if err != nil {
			return
		}
		var cmd socketCommand

		reply := socketEvent{Type: "result", Status: http.StatusBadRequest}
		if json.Unmarshal(raw, &cmd) == nil {
			if cmd.Type == "ping" {
				reply = socketEvent{Type: "pong"}
			} else if cmd.Type == "message" && cmd.RequestID != "" && len(cmd.RequestID) <= 64 {
				call, stop := context.WithTimeout(ctx, 8*time.Second)
				reply.RequestID = cmd.RequestID
				reply.Status, reply.Message = h.readSocketMessage(call, cmd)

				stop()
			} else if cmd.RequestID != "" && len(cmd.RequestID) <= 64 {
				reply.RequestID = cmd.RequestID
				call, stop := context.WithTimeout(ctx, 8*time.Second)

				userID := user(r.WithContext(call))
				if cmd.Type == "reply" {
					reply.Status, reply.MessageID = h.replySocket(call, userID, cmd)
					if reply.Status == http.StatusCreated {
						h.events.publish(p, socketEvent{Type: cmd.Type, ThreadID: cmd.ThreadID, MessageID: reply.MessageID})
					}
				} else if len(raw) <= 32<<10 {
					reply.Status = h.applyCommand(call, userID, cmd)
				} else {
					reply.Status = http.StatusRequestEntityTooLarge
				}

				stop()

				if reply.Status == http.StatusNoContent {
					h.events.publish(p, socketEvent{Type: cmd.Type, MessageID: cmd.MessageID})
				}
			}
		}

		select {
		case p.out <- reply:
		case <-ctx.Done():
			return
		}
	}
}

func (h *Handler) applyCommand(ctx context.Context, userID int64, cmd socketCommand) int {
	if userID <= 0 {
		return http.StatusUnauthorized
	}

	id := parseOptionalID(cmd.MessageID)
	if id <= 0 {
		return http.StatusBadRequest
	}

	target := &pb.DiscussionTarget{Id: id, UserId: userID}
	var err error

	switch cmd.Type {
	case "edit":
		if cmd.Text == nil {
			return http.StatusBadRequest
		}

		_, err = h.client.EditMessage(ctx, &pb.DiscussionEdit{Id: id, UserId: userID, Text: *cmd.Text})
	case "delete":
		_, err = h.client.DeleteMessage(ctx, target)
	case "reaction":
		target.Emoji = cmd.Emoji
		_, err = h.client.ToggleReaction(ctx, target)
	default:
		return http.StatusBadRequest
	}

	if err == nil {
		return http.StatusNoContent
	}

	return socketError(err)
}

func socketError(err error) int {
	if code, ok := clientErrors[status.Code(err)]; ok {
		return code
	}

	return http.StatusInternalServerError
}

func (h *Handler) replySocket(ctx context.Context, userID int64, cmd socketCommand) (int, string) {
	if userID <= 0 {
		return http.StatusUnauthorized, ""
	}

	threadID, quoteID := parseOptionalID(cmd.ThreadID), parseOptionalID(cmd.QuoteID)
	if threadID <= 0 || quoteID < 0 {
		return http.StatusBadRequest, ""
	}

	post := &pb.DiscussionPost{UserId: userID, ThreadId: threadID, QuoteId: quoteID, Images: cmd.Images}
	if cmd.Text != nil {
		post.Text = *cmd.Text
	}

	result, err := h.client.Reply(ctx, post)
	if err != nil {
		return socketError(err), ""
	}

	return http.StatusCreated, strconv.FormatInt(result.GetId(), decimalBase)
}

// Fetch a single public message for the active thread without broadcasting its contents to unrelated chats.
func (h *Handler) readSocketMessage(ctx context.Context, cmd socketCommand) (int, json.RawMessage) {
	page := &pb.DiscussionPage{ThreadId: parseOptionalID(cmd.ThreadID), MessageId: parseOptionalID(cmd.MessageID)}
	if page.ThreadId <= 0 || page.MessageId <= 0 {
		return http.StatusBadRequest, nil
	}

	rows, err := h.client.ListMessages(ctx, page)
	if err != nil {
		return socketError(err), nil
	}

	if len(rows.GetJsonRows()) != 1 {
		return http.StatusNotFound, nil
	}

	return http.StatusOK, rows.JsonRows[0]
}
