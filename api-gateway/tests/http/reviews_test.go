package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	reviewshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/reviewsclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

func TestReviewRoutesHonorIdentityPaginationAndVersion(t *testing.T) {
	review := &pb.Review{Id: 9, AuthorId: 7, AuthorUsername: "Ada", FilmId: 42, Title: "Title", Content: "Review",
		ContainsSpoilers: true, Version: 3, CreatedAt: &timestamppb.Timestamp{Seconds: 86400}, UpdatedAt: &timestamppb.Timestamp{Seconds: 172800}}
	reviewJSON := `{"id":9,"author_id":7,"author_username":"Ada","film_id":42,"title":"Title","content":"Review",
		"contains_spoilers":true,"version":3,"created_at":"1970-01-02T00:00:00Z","updated_at":"1970-01-03T00:00:00Z"}`
	body := `{"title":"Title","content":"Review","contains_spoilers":true,"version":2}`
	update := &pb.UpdateReviewRequest{ReviewId: 9, UserId: 7, Version: 2,
		Review: &pb.ReviewData{Title: "Title", Content: "Review", ContainsSpoilers: true}}

	for _, tc := range []struct {
		name, method, path, body string
		authenticated            bool
		rpc                      string
		request, result          proto.Message
		err                      error
		status                   int
		response                 string
	}{
		{name: "list", method: "GET", path: "/api/films/42/reviews?limit=2&offset=3", rpc: pb.ReviewsService_ListReviews_FullMethodName,
			request: &pb.ListReviewsRequest{FilmId: 42, Limit: 2, Offset: 3},
			result:  &pb.ListReviewsResponse{Total: 10, Reviews: []*pb.Review{review}},
			status:  http.StatusOK, response: `{"reviews":[` + reviewJSON + `],"total":10,"limit":2,"offset":3}`},
		{name: "bad film id", method: "GET", path: "/api/films/no/reviews", status: http.StatusBadRequest},
		{name: "bad limit", method: "GET", path: "/api/films/42/reviews?limit=101", status: http.StatusBadRequest},
		{name: "bad offset", method: "GET", path: "/api/films/42/reviews?offset=-1", status: http.StatusBadRequest},
		{name: "update", method: "PUT", path: "/api/reviews/9", body: body, authenticated: true,
			rpc: pb.ReviewsService_UpdateReview_FullMethodName, request: update,
			result: &pb.UpdateReviewResponse{Review: review}, status: http.StatusOK, response: `{"review":` + reviewJSON + `}`},
		{name: "stale version", method: "PUT", path: "/api/reviews/9", body: body, authenticated: true,
			rpc: pb.ReviewsService_UpdateReview_FullMethodName, request: update,
			err: status.Error(codes.Aborted, "review was changed by someone else"), status: http.StatusConflict},
		{name: "malformed update", method: "PUT", path: "/api/reviews/9", body: "{", authenticated: true, status: http.StatusBadRequest},
		{name: "missing version", method: "PUT", path: "/api/reviews/9", body: `{"title":"Title"}`, authenticated: true, status: http.StatusBadRequest},
		{name: "delete", method: "DELETE", path: "/api/reviews/9", authenticated: true,
			rpc: pb.ReviewsService_DeleteReview_FullMethodName, request: &pb.DeleteReviewRequest{ReviewId: 9, UserId: 7},
			result: &pb.DeleteReviewResponse{}, status: http.StatusNoContent},
		{name: "foreign review", method: "DELETE", path: "/api/reviews/9", authenticated: true,
			rpc: pb.ReviewsService_DeleteReview_FullMethodName, request: &pb.DeleteReviewRequest{ReviewId: 9, UserId: 7},
			err: status.Error(codes.PermissionDenied, "access forbidden"), status: http.StatusForbidden},
		{name: "anonymous delete", method: "DELETE", path: "/api/reviews/9", status: http.StatusUnauthorized},
		{name: "not yet premiered", method: "POST", path: "/api/films/42/reviews", body: body, authenticated: true,
			rpc: pb.ReviewsService_CreateReview_FullMethodName, request: &pb.CreateReviewRequest{FilmId: 42, UserId: 7, Review: update.Review},
			err: status.Error(codes.FailedPrecondition, "film has not premiered"), status: http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			conn := unaryClientConn{invoke: func(_ context.Context, method string, request proto.Message) (proto.Message, error) {
				calls++
				require.Equal(t, tc.rpc, method)
				require.True(t, proto.Equal(tc.request, request), "unexpected request %v", request)
				return tc.result, tc.err
			}}
			log, err := logger.NewLogger(&strings.Builder{}, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			handler, err := reviewshttp.NewHandler(reviewsclient.New(pb.NewReviewsServiceClient(conn)), log)
			require.NoError(t, err)
			r := mux.NewRouter()
			r.HandleFunc("/api/films/{id}/reviews", handler.ListFilmReviews).Methods("GET")
			r.HandleFunc("/api/films/{id}/reviews", handler.CreateReview).Methods("POST")
			r.HandleFunc("/api/reviews/{id}", handler.UpdateReview).Methods("PUT")
			r.HandleFunc("/api/reviews/{id}", handler.DeleteReview).Methods("DELETE")

			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.authenticated {
				req = req.WithContext(middleware.ContextWithUserID(req.Context(), 7))
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.response != "" {
				require.JSONEq(t, tc.response, w.Body.String())
			}
			if tc.rpc == "" {
				require.Zero(t, calls)
			} else {
				require.Equal(t, 1, calls)
			}
		})
	}
}
