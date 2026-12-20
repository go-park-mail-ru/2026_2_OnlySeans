package discussions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
)

func TestWebSocketBroadcastAndDisconnect(t *testing.T) {
	handler := NewHandler(nil, testutil.DiscardLogger())
	router := mux.NewRouter()
	router.HandleFunc("/discussions/{discussion_id}/ws", func(w http.ResponseWriter, r *http.Request) {
		ctx := middleware.ContextWithUserID(r.Context(), 42)
		handler.Connect(w, r.WithContext(ctx))
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	firstRoom, secondRoom := uuid.New(), uuid.New()
	connect := func(roomID uuid.UUID) *websocket.Conn {
		t.Helper()
		address := "ws" + strings.TrimPrefix(server.URL, "http") + "/discussions/" + roomID.String() + "/ws"
		conn, response, err := websocket.Dial(ctx, address, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.CloseNow() })
		require.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)
		require.JSONEq(t, `{"type":"connected"}`, readTextFrame(t, ctx, conn))
		return conn
	}
	first, second, other := connect(firstRoom), connect(firstRoom), connect(secondRoom)

	message := `{"type":"message","id":17}`
	reaction := `{"type":"reaction","id":17}`
	handler.hub.broadcastMessage(firstRoom, []byte(message))
	handler.hub.broadcastMessage(firstRoom, []byte(reaction))
	handler.hub.broadcastMessage(secondRoom, []byte(`{"type":"other-room"}`))
	for _, conn := range []*websocket.Conn{first, second} {
		require.Equal(t, message, readTextFrame(t, ctx, conn))
		require.Equal(t, reaction, readTextFrame(t, ctx, conn))
	}
	require.Equal(t, `{"type":"other-room"}`, readTextFrame(t, ctx, other))

	require.NoError(t, first.Close(websocket.StatusNormalClosure, ""))
	require.NoError(t, second.Close(websocket.StatusNormalClosure, ""))
	require.Eventually(t, func() bool {
		handler.hub.mu.Lock()
		defer handler.hub.mu.Unlock()
		_, exists := handler.hub.rooms[firstRoom]
		return !exists && len(handler.hub.rooms[secondRoom]) == 1
	}, time.Second, 10*time.Millisecond)
}

func readTextFrame(t *testing.T, ctx context.Context, conn *websocket.Conn) string {
	t.Helper()
	kind, data, err := conn.Read(ctx)
	require.NoError(t, err)
	require.Equal(t, websocket.MessageText, kind)
	return string(data)
}

func TestHubDisconnectsClientWithFullQueue(t *testing.T) {
	hub := NewHub()
	roomID := uuid.New()
	slowCtx, cancelSlow := context.WithCancel(t.Context())
	defer cancelSlow()
	fastCtx, cancelFast := context.WithCancel(t.Context())
	defer cancelFast()
	slow, fast := NewClient(cancelSlow), NewClient(cancelFast)
	hub.joinDiscussion(roomID, slow)
	hub.joinDiscussion(roomID, fast)

	message := []byte(`{"type":"test"}`)
	for range cap(slow.outgoing) {
		slow.outgoing <- message
	}
	hub.broadcastMessage(roomID, message)
	require.ErrorIs(t, slowCtx.Err(), context.Canceled)
	require.NoError(t, fastCtx.Err())
	require.Len(t, fast.outgoing, 1)
	require.Equal(t, message, <-fast.outgoing)

	hub.leaveDiscussion(roomID, slow)
	hub.broadcastMessage(roomID, message)
	require.Len(t, fast.outgoing, 1)
	hub.leaveDiscussion(roomID, fast)
	hub.leaveDiscussion(roomID, fast)
	hub.broadcastMessage(roomID, message)
	require.Empty(t, hub.rooms)
	require.Len(t, fast.outgoing, 1)
}
