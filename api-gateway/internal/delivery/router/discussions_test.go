package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const testDiscussionPath = "/discussions/efd61648-2431-4949-9b88-311fd1592edc"

type discussionSessionStub struct{ authclient.AuthClient }

func (discussionSessionStub) CheckSession(_ context.Context, id string) (authclient.SessionInfo, error) {
	if id != "discussion-test" {
		return authclient.SessionInfo{}, authclient.ErrSessionNotFound
	}
	return authclient.SessionInfo{UserID: 42}, nil
}

type discussionRPCStub struct {
	list     func(*pb.ListDiscussionsRequest) (*pb.ListDiscussionsResponse, error)
	messages func(*pb.ListMessagesRequest) (*pb.ListMessagesResponse, error)
}

func (s discussionRPCStub) ListDiscussions(_ context.Context, req *pb.ListDiscussionsRequest, _ ...grpc.CallOption) (*pb.ListDiscussionsResponse, error) {
	return s.list(req)
}

func (s discussionRPCStub) ListMessages(_ context.Context, req *pb.ListMessagesRequest, _ ...grpc.CallOption) (*pb.ListMessagesResponse, error) {
	return s.messages(req)
}

func (discussionRPCStub) CreateMessage(context.Context, *pb.CreateMessageRequest, ...grpc.CallOption) (*pb.CreateMessageResponse, error) {
	return nil, status.Error(codes.Unimplemented, "CreateMessage is not configured")
}

func newDiscussionRouter(t *testing.T, client pb.DiscussionsServiceClient) http.Handler {
	t.Helper()
	appLogger := testutil.DiscardLogger()
	router, err := NewRouter(Handlers{
		Auth:        auth.NewAuthHandler(nil, nil, appLogger),
		Discussions: discussions.NewHandler(client, appLogger),
	}, middleware.NewAuthMiddleware(discussionSessionStub{}, nil, appLogger), nil, appLogger)
	require.NoError(t, err)
	return router
}

func discussionGET(router http.Handler, path string, authenticated bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authenticated {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: "discussion-test"})
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func TestDiscussionRoutesRequireSession(t *testing.T) {
	router := newDiscussionRouter(t, nil)
	for _, path := range []string{"/discussions", "/films/7/discussions", testDiscussionPath + "/messages", testDiscussionPath + "/ws"} {
		require.Equal(t, http.StatusUnauthorized, discussionGET(router, path, false).Code, path)
	}
}

func TestDiscussionWebSocketUpgrade(t *testing.T) {
	server := httptest.NewServer(newDiscussionRouter(t, nil))
	defer server.Close()
	for _, tc := range []struct {
		name, path, cookie, origin string
		status                     int
	}{
		{"guest", testDiscussionPath, "", server.URL, http.StatusUnauthorized},
		{"invalid session", testDiscussionPath, "expired", server.URL, http.StatusUnauthorized},
		{"invalid UUID", "/discussions/invalid", "discussion-test", server.URL, http.StatusBadRequest},
		{"foreign origin", testDiscussionPath, "discussion-test", "https://example.invalid", http.StatusForbidden},
		{"authenticated", testDiscussionPath, "discussion-test", server.URL, http.StatusSwitchingProtocols},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			address := "ws" + strings.TrimPrefix(server.URL, "http") + tc.path + "/ws"
			headers := http.Header{"Origin": {tc.origin}}
			if tc.cookie != "" {
				headers.Set("Cookie", "session_id="+tc.cookie)
			}
			conn, response, err := websocket.Dial(ctx, address, &websocket.DialOptions{HTTPHeader: headers})
			if conn != nil {
				defer conn.CloseNow()
			}
			require.NotNil(t, response, "%v", err)
			require.Equal(t, tc.status, response.StatusCode, "%v", err)
			if tc.status != http.StatusSwitchingProtocols {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			kind, payload, err := conn.Read(ctx)
			require.NoError(t, err)
			require.Equal(t, websocket.MessageText, kind)
			require.JSONEq(t, `{"type":"connected"}`, string(payload))
		})
	}
}

func TestListDiscussionRoutesForwardFiltersAndSerializePages(t *testing.T) {
	created := timestamppb.New(time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		path   string
		filmID *int64
	}{
		{"/discussions", nil},
		{"/films/7/discussions", proto.Int64(7)},
	} {
		t.Run(tc.path, func(t *testing.T) {
			router := newDiscussionRouter(t, discussionRPCStub{list: func(req *pb.ListDiscussionsRequest) (*pb.ListDiscussionsResponse, error) {
				require.Equal(t, tc.filmID, req.FilmId)
				require.Equal(t, proto.Int32(2), req.Limit)
				require.Equal(t, proto.String("cursor"), req.Cursor)
				return &pb.ListDiscussionsResponse{
					Discussions: []*pb.Discussion{{DiscussionId: "topic", Title: "Topic", CreatedAt: created, FilmId: req.FilmId,
						Creator: &pb.DiscussionCreator{Id: 42, Username: "reader", AvatarFilename: proto.String("avatar.png")}}},
					NextCursor: proto.String("next"),
				}, nil
			}})
			response := discussionGET(router, tc.path+"?limit=2&cursor=cursor", true)
			require.Equal(t, http.StatusOK, response.Code)
			film := "null"
			if tc.filmID != nil {
				film = "7"
			}
			require.JSONEq(t, `{"discussions":[{"discussion_id":"topic","title":"Topic","film_id":`+film+`,
				"created_at":"2026-05-01T12:00:00Z","creator":{"id":42,"username":"reader","avatar_filename":"avatar.png"}}],
				"next_cursor":"next"}`, response.Body.String())
		})
	}
}

func TestListMessagesForwardsSessionAndSerializesHistory(t *testing.T) {
	created := timestamppb.New(time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC))
	router := newDiscussionRouter(t, discussionRPCStub{messages: func(req *pb.ListMessagesRequest) (*pb.ListMessagesResponse, error) {
		require.Equal(t, strings.TrimPrefix(testDiscussionPath, "/discussions/"), req.GetDiscussionId())
		require.Equal(t, proto.Int64(12), req.BeforeId)
		require.Equal(t, proto.Int32(2), req.Limit)
		require.Equal(t, proto.Int64(42), req.ViewerId)
		return &pb.ListMessagesResponse{
			NextBeforeId: proto.Int64(10),
			Messages: []*pb.DiscussionMessage{
				{Id: 10, CreatedAt: created, Deleted: true},
				{Id: 11, CreatedAt: created, Text: proto.String("Reply"),
					Author:    &pb.DiscussionCreator{Id: 42, Username: "reader", AvatarFilename: proto.String("avatar.png")},
					ReplyTo:   &pb.ReplyPreview{Id: 10, Deleted: true},
					Reactions: []*pb.ReactionSummary{{Emoji: "like", Count: 2, ReactedByViewer: true}}},
			},
		}, nil
	}})
	response := discussionGET(router, testDiscussionPath+"/messages?before_id=12&limit=2&viewer_id=999", true)
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"messages":[
		{"id":10,"created_at":"2026-05-01T12:00:00Z","deleted":true,"reactions":[]},
		{"id":11,"created_at":"2026-05-01T12:00:00Z","deleted":false,"text":"Reply",
			"author":{"id":42,"username":"reader","avatar_filename":"avatar.png"},
			"reply_to":{"id":10,"deleted":true},"reactions":[{"emoji":"like","count":2,"reacted_by_viewer":true}]}],
		"next_before_id":10}`, response.Body.String())
}

func TestDiscussionsRejectInvalidQueryBeforeRPC(t *testing.T) {
	router := newDiscussionRouter(t, nil)
	for _, path := range []string{
		"/films/0/discussions", "/films/x/discussions", "/discussions?limit=101",
		testDiscussionPath + "/messages?before_id=0", testDiscussionPath + "/messages?before_id=",
		testDiscussionPath + "/messages?limit=0", testDiscussionPath + "/messages?limit=101",
		testDiscussionPath + "/messages?limit=2147483648",
	} {
		require.Equal(t, http.StatusBadRequest, discussionGET(router, path, true).Code, path)
	}
}

func TestDiscussionRPCErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		code       codes.Code
		httpStatus int
	}{
		{codes.InvalidArgument, http.StatusBadRequest},
		{codes.NotFound, http.StatusNotFound},
		{codes.DeadlineExceeded, http.StatusGatewayTimeout},
		{codes.Unavailable, http.StatusServiceUnavailable},
		{codes.Internal, http.StatusInternalServerError},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			router := newDiscussionRouter(t, discussionRPCStub{messages: func(req *pb.ListMessagesRequest) (*pb.ListMessagesResponse, error) {
				require.Nil(t, req.BeforeId)
				require.Nil(t, req.Limit)
				return nil, status.Error(tc.code, "rpc error")
			}})
			response := discussionGET(router, testDiscussionPath+"/messages", true)
			require.Equal(t, tc.httpStatus, response.Code)
		})
	}
}
