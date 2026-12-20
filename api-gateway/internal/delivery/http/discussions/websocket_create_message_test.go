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
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type createMessageRPCStub struct {
	pb.DiscussionsServiceClient
	calls chan *pb.CreateMessageRequest
}

func (s createMessageRPCStub) CreateMessage(ctx context.Context, req *pb.CreateMessageRequest, _ ...grpc.CallOption) (*pb.CreateMessageResponse, error) {
	select {
	case s.calls <- req:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if req.GetText() == "" {
		return nil, status.Error(codes.InvalidArgument, "message text must not be empty")
	}
	return &pb.CreateMessageResponse{Message: &pb.DiscussionMessage{
		Id:        12,
		Text:      proto.String("Saved reply"),
		Author:    &pb.DiscussionCreator{Id: 42, Username: "reader"},
		CreatedAt: timestamppb.New(time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)),
		ReplyTo:   &pb.ReplyPreview{Id: 10, Deleted: true},
	}}, nil
}

func TestWebSocketCreatesMessageAndBroadcastsOnlyOnSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	rpc := createMessageRPCStub{calls: make(chan *pb.CreateMessageRequest, 2)}
	handler := NewHandler(rpc, testutil.DiscardLogger())
	router := mux.NewRouter()
	router.HandleFunc("/discussions/{discussion_id}/ws", func(w http.ResponseWriter, r *http.Request) {
		handler.Connect(w, r.WithContext(middleware.ContextWithUserID(r.Context(), 42)))
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	discussionID := uuid.NewString()
	address := "ws" + strings.TrimPrefix(server.URL, "http") + "/discussions/" + discussionID + "/ws"
	connect := func() *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, address, nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.CloseNow() })
		require.JSONEq(t, `{"type":"connected"}`, readTextFrame(t, ctx, conn))
		return conn
	}
	sender, recipient := connect(), connect()
	nextCall := func() *pb.CreateMessageRequest {
		t.Helper()
		select {
		case request := <-rpc.calls:
			return request
		case <-ctx.Done():
			t.Fatal("CreateMessage RPC was not called")
			return nil
		}
	}

	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte(`{"type":"message.create","text":""}`)))
	require.JSONEq(t, `{"type":"error","code":"InvalidArgument","message":"message text must not be empty"}`, readTextFrame(t, ctx, sender))
	invalidRequest := nextCall()
	require.Equal(t, discussionID, invalidRequest.GetDiscussionId())
	require.Equal(t, int64(42), invalidRequest.GetAuthorId())
	require.Nil(t, invalidRequest.ReplyToMessageId)

	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte(`{
		"type":"message.create","text":"Reply","reply_to_message_id":10,"author_id":999,"discussion_id":"different"
	}`)))
	const want = `{"type":"message.created","message":{"id":12,"author":{"id":42,"username":"reader"},
		"text":"Saved reply","created_at":"2026-05-01T12:00:00Z","deleted":false,
		"reply_to":{"id":10,"deleted":true},"reactions":[]}}`
	require.JSONEq(t, want, readTextFrame(t, ctx, sender))
	require.JSONEq(t, want, readTextFrame(t, ctx, recipient))
	request := nextCall()
	require.Equal(t, discussionID, request.GetDiscussionId())
	require.Equal(t, int64(42), request.GetAuthorId())
	require.Equal(t, "Reply", request.GetText())
	require.Equal(t, proto.Int64(10), request.ReplyToMessageId)
}
