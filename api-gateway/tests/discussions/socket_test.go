package discussions_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
	"google.golang.org/grpc"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

type socketAuth struct {
	authclient.AuthClient
	revoked atomic.Bool
}

func (a *socketAuth) CheckSession(_ context.Context, id string) (authclient.SessionInfo, error) {
	if id != "test" || a.revoked.Load() {
		return authclient.SessionInfo{}, authclient.ErrSessionNotFound
	}

	return authclient.SessionInfo{UserID: 7}, nil
}

type socketStub struct{ stub }

func (socketStub) Reply(_ context.Context, p *pb.DiscussionPost, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.ThreadId != 9 || p.UserId != 7 || p.QuoteId != 33 || p.Text != "Ответ" || len(p.Images) != 1 || !bytes.Equal(p.Images[0], bytes.Repeat([]byte{1}, 128<<10)) {
		return nil, status.Error(codes.InvalidArgument, "unexpected reply")
	}

	return &pb.DiscussionID{Id: 34}, nil
}

func (s socketStub) DeleteMessage(ctx context.Context, p *pb.DiscussionTarget, opts ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.Id == 33 && p.UserId == 7 {
		return &pb.DiscussionID{Id: p.Id}, nil
	}

	return s.stub.DeleteMessage(ctx, p, opts...)
}

func socketServer(t *testing.T, sessions *socketAuth) *httptest.Server {
	t.Helper()

	l := testutil.DiscardLogger()
	handler, err := router.NewRouter(router.Handlers{
		Auth:        auth.NewAuthHandler(nil, nil, l),
		Discussions: discussions.NewHandler(socketStub{}, l),
	}, middleware.NewAuthMiddleware(sessions, nil, l), nil, l)
	require.NoError(t, err)

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server
}

func TestDiscussionSocket(t *testing.T) {
	sessions := &socketAuth{}
	server := socketServer(t, sessions)
	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/discussions/ws"
	_, err := websocket.Dial(endpoint, "", "https://other.invalid")
	require.Error(t, err)

	dial := func(authenticated bool) *websocket.Conn {
		cfg, err := websocket.NewConfig(endpoint, server.URL)
		require.NoError(t, err)

		if authenticated {
			cfg.Header = http.Header{"Cookie": {"session_id=test"}}
		}

		c, err := websocket.DialConfig(cfg)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })
		require.NoError(t, c.SetDeadline(time.Now().Add(5*time.Second)))

		return c
	}
	guest, author := dial(false), dial(true)
	receive := func(c *websocket.Conn, expected string) {
		t.Helper()
		var got string
		require.NoError(t, websocket.Message.Receive(c, &got))
		require.JSONEq(t, expected, got)
	}
	send := func(c *websocket.Conn, data, want string) {
		t.Helper()
		require.NoError(t, websocket.Message.Send(c, data))
		receive(c, want)
	}
	const del = `{"type":"delete","messageId":"33","requestId":"x"}`
	const denied = `{"type":"result","status":401,"requestId":"x"}`
	const ok = `{"type":"result","status":204,"requestId":"x"}`

	send(guest, del, denied)

	image := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 128<<10))
	const begin = `{"type":"reply","requestId":"x","threadId":"9","quoteId":"33","text":"Ответ","images":["`

	send(guest, `{"type":"reply","threadId":"9","text":"Ответ","requestId":"x"}`, denied)
	send(author, `{"type":"reply","threadId":"0","requestId":"x"}`, `{"type":"result","status":400,"requestId":"x"}`)
	send(author, begin+image+`"]}`, `{"type":"result","status":201,"requestId":"x","messageId":"34"}`)
	receive(guest, `{"type":"reply","threadId":"9","messageId":"34"}`)
	send(author, `{"type":"delete","messageId":"34","requestId":"x"}`, `{"type":"result","status":403,"requestId":"x"}`)
	send(author, `{"type":"edit","messageId":"33","requestId":"x"}`, `{"type":"result","status":400,"requestId":"x"}`)
	send(author, `{"type":"edit","messageId":"33","text":"Новый текст","requestId":"x"}`, ok)
	receive(guest, `{"type":"edit","messageId":"33"}`)
	send(author, `{"type":"reaction","messageId":"33","emoji":"👍","requestId":"x"}`, ok)
	receive(guest, `{"type":"reaction","messageId":"33"}`)
	send(author, del, ok)
	receive(guest, `{"type":"delete","messageId":"33"}`)
	sessions.revoked.Store(true)
	send(author, del, denied)
	send(guest, `{"type":"ping"}`, `{"type":"pong"}`)
}
