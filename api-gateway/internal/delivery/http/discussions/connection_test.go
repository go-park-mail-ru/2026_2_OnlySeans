package discussions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSlowSubscriberAndThreadIsolation(t *testing.T) {
	var s subscriptions

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	slow := &subscriber{
		out:  make(chan socketEvent),
		stop: cancel,
	}
	fast := &subscriber{
		out:  make(chan socketEvent, 1),
		stop: cancel,
	}
	other := &subscriber{
		out:  make(chan socketEvent, 1),
		stop: cancel,
	}

	defer s.subscribe("9", slow)()
	defer s.subscribe("9", fast)()
	defer s.subscribe("8", other)()

	event := socketEvent{
		Type:      cmdEdit,
		ThreadID:  "9",
		MessageID: "1",
	}
	s.publish(nil, event)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.Empty(t, other.out)
	require.Len(t, fast.out, 1)
	require.Equal(t, event, <-fast.out)
}

func TestConcurrentPublishAndDisconnect(t *testing.T) {
	var s subscriptions
	var wg sync.WaitGroup
	const count = 64

	reader := &subscriber{
		out:  make(chan socketEvent, count),
		stop: func() {},
	}
	defer s.subscribe("7", reader)()

	for range count {
		wg.Go(func() {
			p := &subscriber{
				out:  make(chan socketEvent, 1),
				stop: func() {},
			}
			defer s.subscribe("7", p)()

			s.publish(p, socketEvent{
				ThreadID: "7",
			})
		})
	}

	wg.Wait()
	require.Len(t, reader.out, count)
}

func TestAuthUnavailable(t *testing.T) {
	h := &Handler{}

	for err, want := range map[error]int{status.Error(codes.Unavailable, "auth"): 503, context.DeadlineExceeded: 504, status.Error(codes.DeadlineExceeded, "auth"): 504} {
		user := func(*http.Request) (int64, error) { return 0, err }
		result := h.handleCommand(t.Context(), httptest.NewRequest("GET", "/", nil), user, nil, []byte(`{"type":"delete","requestId":"x","messageId":"1"}`))
		require.Equal(t, want, result.Status)
		require.Equal(t, want, rpcStatus(err))
	}
}

func TestIdleConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	serverDone := make(chan error, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{}

		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			serverDone <- err
			return
		}

		readDone := make(chan error, 1)

		go func() {
			readDone <- readCommands(ctx, c, make(chan []byte), 250*time.Millisecond)

			cancel()
		}()

		writeErr := writeEvents(ctx, c, nil, 40*time.Millisecond)

		readErr := <-readDone
		if websocket.IsCloseError(readErr, websocket.CloseGoingAway) {
			readErr = nil
		}

		serverDone <- errors.Join(writeErr, readErr, c.Close())
	}))
	defer server.Close()

	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)

	require.NoError(t, err)

	defer func() { require.NoError(t, c.Close()) }()

	require.NoError(t, c.SetReadDeadline(time.Now().Add(3*time.Second)))
	ping := c.PingHandler()
	start := time.Now()
	var alive bool

	c.SetPingHandler(func(data string) error {
		if err := ping(data); err != nil {
			return err
		}

		if time.Since(start) > 500*time.Millisecond {
			alive = true

			cancel()
		}

		return nil
	})
	_, _, err = c.ReadMessage()
	require.True(t, websocket.IsCloseError(err, websocket.CloseGoingAway), "%v", err)
	require.True(t, alive)
	require.NoError(t, <-serverDone)
}

func TestOversizedCommandsBeforeAuthentication(t *testing.T) {
	h := &Handler{}

	for _, kind := range []string{cmdPing, cmdMessage, cmdEdit, cmdReply} {
		raw := []byte(`{"type":"` + kind + `","requestId":"x","text":"` + strings.Repeat("x", maxCommandBytes) + `"}`)
		got := h.handleCommand(t.Context(), nil, nil, nil, raw)
		require.Equal(t, http.StatusRequestEntityTooLarge, got.Status)
	}
}
