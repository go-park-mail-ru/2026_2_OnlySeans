package discussions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/jsoncodec"
)

var errQueueFull = errors.New("discussion command queue full")

const (
	socketQueueSize    = 32
	commandQueueSize   = 8
	socketReadTimeout  = 75 * time.Second
	socketPingInterval = 25 * time.Second
	socketWriteTimeout = 5 * time.Second
)

func validOrigin(r *http.Request, allowed []string) bool {
	origin := r.Header.Get("Origin")

	u, err := url.Parse(origin)
	if err != nil || len(r.Header.Values("Origin")) != 1 || u.Host == "" || u.User != nil || origin != u.Scheme+"://"+u.Host {
		return false
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}

	return slices.Contains(allowed, origin) || (u.Host == r.Host && (u.Scheme == "https") == (r.TLS != nil))
}

func (h *Handler) Socket(user func(*http.Request) (int64, error), allowed []string) http.HandlerFunc {
	upgrader := websocket.Upgrader{
		HandshakeTimeout: socketWriteTimeout,
		CheckOrigin:      func(r *http.Request) bool { return validOrigin(r, allowed) },
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			http.Error(w, "websocket required", http.StatusUpgradeRequired)
			return
		}

		thread := parseOptionalID(r.URL.Query().Get("threadId"))
		if thread < 0 {
			http.Error(w, "invalid threadId", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		p := &subscriber{
			out:  make(chan socketEvent, socketQueueSize),
			stop: cancel,
		}

		unsubscribe := h.events.subscribe(strconv.FormatInt(thread, decimalBase), p)
		if unsubscribe == nil {
			http.Error(w, "shutting down", http.StatusServiceUnavailable)
			return
		}
		defer unsubscribe()

		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			h.appLogger.ErrorContext(ctx, "discussion socket upgrade failed", map[string]any{"errorType": fmt.Sprintf("%T", err)})
			return
		}

		h.serveSocket(ctx, c, r, user, p)

		if p.overflow.Load() {
			h.appLogger.ErrorContext(ctx, "discussion socket outbound queue full", map[string]any{"threadId": thread})
		}
	}
}

func (h *Handler) serveSocket(ctx context.Context, c *websocket.Conn, r *http.Request, user func(*http.Request) (int64, error), p *subscriber) {
	finished := make(chan struct{})

	go func() {
		defer close(finished)
		defer p.stop()
		defer func() {
			if err := c.Close(); err != nil {
				h.appLogger.ErrorContext(ctx, "discussion socket close failed", map[string]any{"error": err})
			}
		}()

		if err := writeEvents(ctx, c, p.out, socketPingInterval); err != nil && ctx.Err() == nil {
			h.appLogger.ErrorContext(ctx, "discussion socket write failed", map[string]any{"error": err})
		}
	}()

	defer func() { p.stop(); <-finished }()

	commands := make(chan []byte, commandQueueSize)
	readerDone := make(chan struct{})

	defer func() { p.stop(); <-readerDone }()

	go func() {
		defer close(readerDone)
		defer close(commands)
		defer p.stop()

		if err := readCommands(ctx, c, commands, socketReadTimeout); err != nil && ctx.Err() == nil && !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
			h.appLogger.ErrorContext(ctx, "discussion socket read failed", map[string]any{"errorType": fmt.Sprintf("%T", err), "limitExceeded": errors.Is(err, websocket.ErrReadLimit), "queueFull": errors.Is(err, errQueueFull)})
		}
	}()

	for raw := range commands {
		if ctx.Err() != nil {
			return
		}

		reply := h.handleCommand(ctx, r, user, p, raw)
		if reply.Status >= http.StatusInternalServerError {
			h.appLogger.ErrorContext(ctx, "discussion command failed", map[string]any{"status": reply.Status})
		}

		select {
		case p.out <- reply:
		case <-ctx.Done():
			return
		}
	}
}

func readCommands(ctx context.Context, c *websocket.Conn, commands chan<- []byte, timeout time.Duration) error {
	c.SetReadLimit(maxPostBytes)

	extend := func(string) error { return c.SetReadDeadline(time.Now().Add(timeout)) }
	c.SetPongHandler(extend)

	for {
		if err := extend(""); err != nil {
			return err
		}

		_, raw, err := c.ReadMessage()
		if err != nil {
			return err
		}

		select {
		case commands <- raw:
		case <-ctx.Done():
			return nil
		default:
			return errQueueFull
		}
	}
}

func writeEvents(ctx context.Context, c *websocket.Conn, out <-chan socketEvent, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, ""), time.Now().Add(socketWriteTimeout))
		case <-ticker.C:
			if err := c.WriteControl(websocket.PingMessage, nil, time.Now().Add(socketWriteTimeout)); err != nil {
				return err
			}
		case event := <-out:
			if err := c.SetWriteDeadline(time.Now().Add(socketWriteTimeout)); err != nil {
				return err
			}

			payload, err := jsoncodec.Marshal(event)
			if err != nil {
				return fmt.Errorf("encode socket event: %w", err)
			}

			if err := c.WriteMessage(websocket.TextMessage, payload); err != nil {
				return err
			}
		}
	}
}
