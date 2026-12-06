package http_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	userhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func TestFullProfileIncludesLibraryAndLatestReview(t *testing.T) {
	conn := unaryClientConn{invoke: func(_ context.Context, method string, request proto.Message) (proto.Message, error) {
		require.Equal(t, pb.UserService_GetProfile_FullMethodName, method)
		require.True(t, proto.Equal(&pb.GetProfileRequest{UserId: 7}, request))
		return &pb.GetProfileResponse{
			User:      &pb.User{Id: 7, Username: "Ada", Email: "ada@example.test", Role: "reader", AvatarFilename: proto.String("avatar.png")},
			CreatedAt: &timestamppb.Timestamp{Seconds: 86400},
			Favorites: []*pb.ProfileFilm{{Id: 42, Title: "Film", Year: 2026, Type: "movie", AgeLimit: 12, Genres: "Drama", Average: 8.5}},
			Ratings:   []*pb.ProfileFilm{{Id: 42, Title: "Film", Year: 2026, Type: "movie", AgeLimit: 12, Genres: "Drama", Average: 8.5, Poster: proto.String("/static/poster.png"), Score: proto.Int32(9)}},
			Reviews:   1, LatestReview: &pb.ProfileReview{FilmId: 42, FilmTitle: "Film", Title: "Title", Content: "Review", Score: 9},
		}, nil
	}}
	log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
	require.NoError(t, err)
	h := userhttp.NewProfileHandler(userclient.NewUserClient(pb.NewUserServiceClient(conn)), log)
	r := httptest.NewRequest(http.MethodGet, "/api/me/profile?user_id=99", nil)
	w := httptest.NewRecorder()
	h.GetProfile(w, r.WithContext(middleware.ContextWithUserID(r.Context(), 7)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.JSONEq(t, `{
	  "user":{"id":7,"username":"Ada","email":"ada@example.test","avatar_filename":"avatar.png","created_at":"1970-01-02T00:00:00Z"},
	  "favorites":[{"id":42,"title":"Film","year":2026,"type":"movie","age_limit":12,"genres":"Drama","poster":null,"average":8.5}],
	  "ratings":[{"id":42,"title":"Film","year":2026,"type":"movie","age_limit":12,"genres":"Drama","poster":"/static/poster.png","average":8.5,"score":9}],
	  "reviews":1,"latest_review":{"film_id":42,"film_title":"Film","title":"Title","content":"Review","score":9}
	}`, w.Body.String())
}

func TestPasswordChangeForwardsAccountAndMapsFailures(t *testing.T) {
	const validBody = `{"current_password":"OldPassword1","new_password":"NewPassword2"}`
	for _, tc := range []struct {
		name, body string
		account    int64
		rpcCode    codes.Code
		want       int
		message    string
	}{
		{name: "changed", body: validBody, account: 7, want: http.StatusNoContent},
		{name: "anonymous", body: validBody, want: http.StatusUnauthorized, message: "unauthorized"},
		{name: "broken body", body: "{", account: 7, want: http.StatusBadRequest, message: "invalid request body"},
		{name: "wrong current password", body: validBody, account: 7, rpcCode: codes.PermissionDenied, want: http.StatusBadRequest, message: "wrong current password"},
		{name: "invalid new password", body: validBody, account: 7, rpcCode: codes.InvalidArgument, want: http.StatusBadRequest, message: "invalid new password"},
		{name: "deleted account", body: validBody, account: 7, rpcCode: codes.NotFound, want: http.StatusUnauthorized, message: "unauthorized"},
		{name: "concurrent change", body: validBody, account: 7, rpcCode: codes.Aborted, want: http.StatusConflict, message: "password changed concurrently"},
		{name: "timeout", body: validBody, account: 7, rpcCode: codes.DeadlineExceeded, want: http.StatusGatewayTimeout, message: "internal server error"},
		{name: "unavailable", body: validBody, account: 7, rpcCode: codes.Unavailable, want: http.StatusServiceUnavailable, message: "internal server error"},
		{name: "internal failure", body: validBody, account: 7, rpcCode: codes.Internal, want: http.StatusInternalServerError, message: "internal server error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			conn := unaryClientConn{invoke: func(ctx context.Context, method string, request proto.Message) (proto.Message, error) {
				calls++
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline)
				require.Equal(t, pb.UserService_ChangePassword_FullMethodName, method)
				require.True(t, proto.Equal(&pb.ChangePasswordRequest{UserId: 7, CurrentPassword: "OldPassword1", NewPassword: "NewPassword2"}, request))
				return &pb.ChangePasswordResponse{}, status.Error(tc.rpcCode, "private service details")
			}}
			log, err := logger.NewLogger(io.Discard, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			h := userhttp.NewProfileHandler(userclient.NewUserClient(pb.NewUserServiceClient(conn)), log)
			r := httptest.NewRequest(http.MethodPut, "/api/me/password", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			if tc.account != 0 {
				r = r.WithContext(middleware.ContextWithUserID(r.Context(), tc.account))
			}
			w := httptest.NewRecorder()
			h.ChangePassword(w, r)
			require.Equal(t, tc.want, w.Code, w.Body.String())
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
			require.Contains(t, w.Body.String(), tc.message)
			require.NotContains(t, w.Body.String(), "private service details")
			if tc.account == 0 || tc.body != validBody {
				require.Zero(t, calls)
			} else {
				require.Equal(t, 1, calls)
			}
		})
	}
}
