package discussions_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

type stub struct {
	pb.DiscussionsClient
}

func (stub) CreateThread(_ context.Context, p *pb.DiscussionPost, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.UserId != 7 || p.FilmId != 42 || p.Topic != "Тема" || p.Text != "Текст" {
		return nil, status.Error(codes.InvalidArgument, "unexpected request")
	}

	return &pb.DiscussionID{
		Id: 99,
	}, nil
}

func (stub) ToggleReaction(_ context.Context, p *pb.DiscussionTarget, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.Id != 33 || p.UserId != 7 || p.Emoji != "👍" {
		return nil, status.Error(codes.InvalidArgument, "unexpected request")
	}

	return &pb.DiscussionID{
		ThreadId: 9,
		Id:       33,
	}, nil
}

func (stub) DeleteMessage(context.Context, *pb.DiscussionTarget, ...grpc.CallOption) (*pb.DiscussionID, error) {
	return nil, status.Error(codes.PermissionDenied, "message author required")
}

func TestHTTP(t *testing.T) {
	h := discussions.NewHandler(stub{}, testutil.DiscardLogger())
	for _, tc := range []struct {
		handler http.HandlerFunc
		body    string
		want    int
	}{
		{
			handler: h.CreateThread,
			body:    `{"filmId":42,"topic":"Тема","text":"Текст"}`,
			want:    201,
		},
		{
			handler: h.CreateThread,
			body:    `{"filmId":42,"topic":"Тема","text":"Текст","userId":1}`,
			want:    400,
		},
		{
			handler: h.ToggleMessageReaction,
			body:    `{"emoji":"👍"}`,
			want:    204,
		},
		{
			handler: h.ToggleMessageReaction,
			body:    `{"emoji":"👍","userId":1}`,
			want:    http.StatusBadRequest,
		},
		{
			handler: h.ToggleMessageReaction,
			body:    `{"emoji":"` + strings.Repeat("a", 1024) + `"}`,
			want:    http.StatusRequestEntityTooLarge,
		},
		{
			handler: h.ToggleMessageReaction,
			body:    `{"emoji":"👍"}{}`,
			want:    400,
		},
		{
			handler: h.EditMessage,
			body:    `{"text":"Новый текст"}`,
			want:    204,
		},
		{
			handler: h.EditMessage,
			body:    `{}`,
			want:    400,
		},
		{
			handler: h.EditMessage,
			body:    `{"text":"Новый текст","userId":1}`,
			want:    400,
		},
		{
			handler: h.DeleteMessage,
			body:    "",
			want:    403,
		},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		r = mux.SetURLVars(r, map[string]string{
			"message": "33",
		})
		w := httptest.NewRecorder()
		tc.handler(w, r.WithContext(middleware.ContextWithUserID(r.Context(), 7)))

		if tc.want == http.StatusCreated {
			require.JSONEq(t, `{"id":"99"}`, w.Body.String())
		}

		if w.Code != tc.want {
			t.Fatalf("%s: %d %s", tc.body, w.Code, w.Body.String())
		}
	}
}

func newDiscussionRouter(t *testing.T, client pb.DiscussionsClient) http.Handler {
	t.Helper()

	appLogger := testutil.DiscardLogger()
	handlers := router.Handlers{
		Auth:        auth.NewAuthHandler(nil, nil, appLogger),
		Discussions: discussions.NewHandler(client, appLogger),
	}
	authMiddleware := middleware.NewAuthMiddleware(nil, nil, appLogger)
	handler, err := router.NewRouter(handlers, authMiddleware, nil, appLogger)
	require.NoError(t, err)

	return handler
}

func TestUnauthenticatedWrites(t *testing.T) {
	r := newDiscussionRouter(t, nil)

	paths := []string{
		"/discussions",
		"/discussions/1/messages",
		"/discussions/1/like",
		"/discussion-messages/1/reactions",
		"/discussion-messages/1",
	}
	for _, path := range paths {
		method := "POST"
		if path == "/discussion-messages/1" {
			method = "DELETE"
		}

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, nil))

		if w.Code != 401 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}

func (stub) EditMessage(_ context.Context, p *pb.DiscussionEdit, _ ...grpc.CallOption) (*pb.DiscussionID, error) {
	if p.Id != 33 || p.UserId != 7 || p.Text != "Новый текст" {
		return nil, status.Error(codes.InvalidArgument, "unexpected request")
	}

	return &pb.DiscussionID{
		ThreadId: 9,
		Id:       p.Id,
	}, nil
}

func TestEditNeedsSession(t *testing.T) {
	r := newDiscussionRouter(t, nil)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("PATCH", "/discussion-messages/33", nil))

	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}

func TestWritesRequireValidContextUser(t *testing.T) {
	var logs strings.Builder
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelDebug, "json")
	require.NoError(t, err)

	handler := discussions.NewHandler(nil, appLogger)
	writes := []http.HandlerFunc{
		handler.CreateThread,
		handler.ReplyToThread,
		handler.EditMessage,
		handler.DeleteMessage,
		handler.ToggleMessageReaction,
		handler.ToggleThreadLike,
	}

	invalidContexts := []context.Context{
		context.Background(),
		middleware.ContextWithUserID(context.Background(), 0),
		middleware.ContextWithUserID(context.Background(), -1),
	}
	for _, write := range writes {
		for _, ctx := range invalidContexts {
			request := httptest.NewRequest(http.MethodPost, "/discussions", strings.NewReader("{}"))
			request = request.WithContext(ctx)
			w := httptest.NewRecorder()
			write(w, request)
			require.Equal(t, http.StatusUnauthorized, w.Code)
		}
	}

	require.Contains(t, logs.String(), "missing discussion user")
}

type pageClient struct {
	pb.DiscussionsClient
	viewer  int64
	failure error
}

func (c *pageClient) ListThreads(_ context.Context, p *pb.DiscussionPage, _ ...grpc.CallOption) (*pb.DiscussionRows, error) {
	c.viewer = p.ViewerId
	return &pb.DiscussionRows{}, c.failure
}

func TestPublicListAndErrors(t *testing.T) {
	client := &pageClient{}
	var logs strings.Builder
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelDebug, "json")
	require.NoError(t, err)

	h := discussions.NewHandler(client, appLogger)
	r := httptest.NewRequest(http.MethodGet, "/discussions", nil)
	w := httptest.NewRecorder()
	h.ListThreads(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	require.Zero(t, client.viewer)

	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
	h.ListThreads(httptest.NewRecorder(), r)
	require.EqualValues(t, 7, client.viewer)

	client.failure = status.Error(codes.PermissionDenied, "discussion closed")
	w = httptest.NewRecorder()
	h.ListThreads(w, r)
	require.Equal(t, http.StatusForbidden, w.Code)
	require.JSONEq(t, `{"error":"discussion closed"}`, w.Body.String())

	client.failure = status.Error(codes.Unavailable, "internal detail")
	w = httptest.NewRecorder()
	h.ListThreads(w, r)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "internal detail")
	require.Contains(t, logs.String(), "discussion RPC failed")
}

func TestReactionOptions(t *testing.T) {
	r := newDiscussionRouter(t, nil)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/discussions/reactions", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var options struct {
		Emojis []string
		Limit  int
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &options))
	require.Equal(t, discussion.Emojis(), options.Emojis)
	require.Equal(t, discussion.ReactionLimit, options.Limit)
}

type brokenWriter struct {
	*httptest.ResponseRecorder
}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestWriteFailureLogged(t *testing.T) {
	var logs strings.Builder
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelDebug, "json")
	require.NoError(t, err)

	h := discussions.NewHandler(nil, appLogger)
	h.GetReactionOptions(brokenWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}, httptest.NewRequest(http.MethodGet, "/discussions/reactions", nil))
	require.Contains(t, logs.String(), "write response failed")
}

func (c *pageClient) ListMessages(_ context.Context, page *pb.DiscussionPage, _ ...grpc.CallOption) (*pb.DiscussionRows, error) {
	if page.ThreadId != 42 || page.After != 7 {
		return nil, status.Error(codes.InvalidArgument, "unexpected message page")
	}

	return &pb.DiscussionRows{}, nil
}

func (c *pageClient) Photos(_ context.Context, target *pb.DiscussionTarget, _ ...grpc.CallOption) (*pb.DiscussionPhotos, error) {
	if target.Id != 33 {
		return nil, status.Error(codes.InvalidArgument, "unexpected message ID")
	}

	return &pb.DiscussionPhotos{}, nil
}

func TestPublicDiscussionRoutes(t *testing.T) {
	handler := newDiscussionRouter(t, &pageClient{})

	paths := []string{
		"/discussions",
		"/discussions/42/messages?after=7",
		"/discussion-messages/33/photos",
	}
	for _, path := range paths {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, response.Code, path)
	}
}
