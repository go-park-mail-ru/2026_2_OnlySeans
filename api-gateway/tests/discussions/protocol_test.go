package discussions_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestSocketRecoversAfterRejectedCommands(t *testing.T) {
	server := socketServer(t, &socketAuth{})
	cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(server.URL, "http")+"/discussions/ws", server.URL)
	require.NoError(t, err)
	cfg.Header.Set("Cookie", "session_id=test")
	c, err := websocket.DialConfig(cfg)
	require.NoError(t, err)

	defer func() { require.NoError(t, c.Close()) }()

	require.NoError(t, c.SetDeadline(time.Now().Add(5*time.Second)))

	for _, tc := range []struct {
		payload, expected string
	}{
		{`{`, `{"type":"result","status":400}`},
		{`{"type":"delete","messageId":"33","threadId":"9"}`, `{"type":"result","status":400}`},
		{`{"type":"delete","messageId":"-2","requestId":"a"}`, `{"type":"result","requestId":"a","status":400}`},
		{`{"type":"unknown","messageId":"33","requestId":"b"}`, `{"type":"result","requestId":"b","status":400}`},
		{`{"type":"reply","threadId":"9","requestId":"c","quoteId":"bad"}`, `{"type":"result","requestId":"c","status":400}`},
		{`{"type":"reply","threadId":"9","requestId":"d","text":"bad"}`, `{"type":"result","requestId":"d","status":400}`},
		{`{"type":"edit","messageId":"33","requestId":"e","text":"` + strings.Repeat("x", 32<<10) + `"}`, `{"type":"result","requestId":"e","status":413}`},
		{`{"type":"ping"}`, `{"type":"pong"}`},
	} {
		require.NoError(t, websocket.Message.Send(c, tc.payload))
		var response string
		require.NoError(t, websocket.Message.Receive(c, &response))
		require.JSONEq(t, tc.expected, response)
	}
}

func TestPublicRouteErrors(t *testing.T) {
	handler := newDiscussionRouter(t, &pageClient{})

	for path, code := range map[string]int{
		"/discussions/ws":                  http.StatusUpgradeRequired,
		"/discussions?filmId=-1":           http.StatusBadRequest,
		"/discussions/0/messages":          http.StatusBadRequest,
		"/discussions/42/messages?after=8": http.StatusBadRequest,
		"/discussion-messages/0/photos":    http.StatusBadRequest,
		"/discussion-messages/31/photos":   http.StatusBadRequest,
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, code, w.Code, path)
	}
}

type bridgeClient struct {
	socketStub
}

func (bridgeClient) Reply(_ context.Context, p *pb.DiscussionPost, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.ThreadId != 9 || p.UserId != 7 || p.Text != "Ответ" || p.QuoteId != 33 {
		return nil, status.Error(codes.NotFound, "quote not found")
	}

	return &pb.DiscussionID{
		Id:       34,
		ThreadId: 9,
	}, nil
}

func (bridgeClient) ToggleLike(_ context.Context, p *pb.DiscussionTarget, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.Id != 9 || p.UserId != 7 {
		return nil, status.Error(codes.PermissionDenied, "forbidden")
	}

	return &pb.DiscussionID{
		Id: 9,
	}, nil
}

func TestHTTPWritesNotifySocket(t *testing.T) {
	h := discussions.NewHandler(bridgeClient{}, testutil.DiscardLogger())
	l := testutil.DiscardLogger()
	handler, err := router.NewRouter(router.Handlers{
		Auth:        auth.NewAuthHandler(nil, nil, l),
		Discussions: h,
	}, middleware.NewAuthMiddleware(&socketAuth{}, nil, l), nil, l)
	require.NoError(t, err)

	server := httptest.NewServer(handler)
	defer server.Close()

	guest, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/discussions/ws?threadId=9", "", server.URL)
	require.NoError(t, err)

	defer func() { require.NoError(t, guest.Close()) }()

	require.NoError(t, guest.SetDeadline(time.Now().Add(5*time.Second)))
	// The pong confirms that the subscriber is registered before the HTTP request.
	require.NoError(t, websocket.Message.Send(guest, `{"type":"ping"}`))
	var got string
	require.NoError(t, websocket.Message.Receive(guest, &got))
	require.JSONEq(t, `{"type":"pong"}`, got)

	for _, tc := range []struct {
		method, path, body string
		code               int
		event              string
	}{
		{"POST", "/discussions/9/like", "", 204, ""},
		{"POST", "/discussions/0/like", "", 400, ""},
		{"POST", "/discussions/9/messages", `{"quoteId":"-1"}`, 400, ""},
		{"POST", "/discussions/9/messages", `{"quoteId":"1","text":"Ответ"}`, 404, ""},
		{"POST", "/discussions/9/messages", `{"quoteId":"33","text":"Ответ"}`, 201, `{"type":"reply","threadId":"9","messageId":"34"}`},
		{"PATCH", "/discussion-messages/33", `{"text":"Новый текст"}`, 204, `{"type":"edit","messageId":"33","threadId":"9"}`},
		{"POST", "/discussion-messages/33/reactions", `{"emoji":"👍"}`, 204, `{"type":"reaction","messageId":"33","threadId":"9"}`},
		{"DELETE", "/discussion-messages/33", "", 204, `{"type":"delete","messageId":"33","threadId":"9"}`},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", "session_id=test")

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		require.Equal(t, tc.code, w.Code, tc.path)

		if tc.code == 201 {
			require.JSONEq(t, `{"id":"34"}`, w.Body.String())
		}

		if tc.event != "" {
			require.NoError(t, websocket.Message.Receive(guest, &got))
			require.JSONEq(t, tc.event, got)
		}
	}
}
