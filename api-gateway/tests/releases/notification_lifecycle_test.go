package releases_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/releases"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func TestActiveNotificationsPreserveNullableLifecycle(t *testing.T) {
	client := mocks.NewMockReleaseServiceClient(gomock.NewController(t))
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	client.EXPECT().ListActiveNotifications(gomock.Any(), &pb.ReleaseUserRequest{UserId: 7, Limit: 10}).
		Return(&pb.NotificationList{Total: 1, Items: []*pb.Notification{{Id: 12, CreatedAt: timestamppb.New(now), FirstShownAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(10 * time.Hour))}}}, nil)
	h := releases.NewHandler(client, nil)
	r := httptest.NewRequest("GET", "/api/me/notifications/active?limit=10", nil)
	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
	w := httptest.NewRecorder()
	h.ActiveNotifications(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var response struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	require.Equal(t, "2026-12-10T09:00:00Z", response.Items[0]["first_shown_at"])
	require.Equal(t, "2026-12-10T19:00:00Z", response.Items[0]["expires_at"])
	require.Nil(t, response.Items[0]["dismissed_at"])
}

func TestNotificationLifecycleActionsUseAuthenticatedIdentity(t *testing.T) {
	for _, action := range []string{"shown", "dismiss"} {
		t.Run(action, func(t *testing.T) {
			client := mocks.NewMockReleaseServiceClient(gomock.NewController(t))
			h := releases.NewHandler(client, nil)

			handler := h.ShowNotification
			if action == "dismiss" {
				handler = h.DismissNotification
			}

			request := func(user bool, id string) *http.Request {
				r := mux.SetURLVars(httptest.NewRequest("PUT", "/api/me/notifications/12/"+action, nil), map[string]string{"id": id})
				if user {
					r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
				}

				return r
			}
			for _, tc := range []struct {
				user   bool
				id     string
				status int
			}{{false, "12", 401}, {true, "bad", 400}} {
				w := httptest.NewRecorder()
				handler(w, request(tc.user, tc.id))
				require.Equal(t, tc.status, w.Code)
			}

			req := &pb.ReadNotificationRequest{UserId: 7, NotificationId: 12}

			for _, rpcError := range []error{nil, status.Error(codes.NotFound, "not found")} {
				if action == "shown" {
					client.EXPECT().ShowNotification(gomock.Any(), req).Return(&emptypb.Empty{}, rpcError)
				} else {
					client.EXPECT().DismissNotification(gomock.Any(), req).Return(&emptypb.Empty{}, rpcError)
				}

				w := httptest.NewRecorder()
				handler(w, request(true, "12"))

				want := 204
				if rpcError != nil {
					want = 404
				}

				require.Equal(t, want, w.Code)
			}
		})
	}
}
