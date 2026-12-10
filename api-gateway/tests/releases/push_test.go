package releases_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/releases"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func TestUnreadNotificationCountIsPersonal(t *testing.T) {
	client := mocks.NewMockReleaseServiceClient(gomock.NewController(t))
	handler := releases.NewHandler(client, nil)
	w := httptest.NewRecorder()
	handler.UnreadNotifications(w, httptest.NewRequest("GET", "/api/me/notifications/unread-count", nil))
	require.Equal(t, 401, w.Code)

	client.EXPECT().CountUnreadNotifications(gomock.Any(), &pb.ReleaseUserRequest{UserId: 7}).
		Return(&pb.UnreadNotificationCount{UnreadCount: 3}, nil)

	r := httptest.NewRequest("GET", "/api/me/notifications/unread-count", nil)
	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
	w = httptest.NewRecorder()
	handler.UnreadNotifications(w, r)
	require.Equal(t, 200, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"unread_count":3}`, w.Body.String())
}

func TestPushConfigurationHTTPResponse(t *testing.T) {
	client := mocks.NewMockReleaseServiceClient(gomock.NewController(t))
	client.EXPECT().GetPushConfiguration(gomock.Any(), &emptypb.Empty{}).
		Return(&pb.PushConfiguration{Enabled: true, PublicKey: "public-test-key"}, nil)
	handler := releases.NewHandler(client, nil)
	w := httptest.NewRecorder()

	handler.PushConfiguration(w, httptest.NewRequest("GET", "/api/push/config", nil))
	require.Equal(t, 200, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"enabled":true,"public_key":"public-test-key"}`, w.Body.String())
}

func TestPushSubscriptionHTTPMappingAndValidation(t *testing.T) {
	client := mocks.NewMockReleaseServiceClient(gomock.NewController(t))
	h := releases.NewHandler(client, nil)

	for _, body := range []string{`null`, `{}`, `{"endpoint":3}`, `{"endpoint":"https://fcm.googleapis.com/token","unexpected":true}`, `{} {}`, strings.Repeat("x", 8193)} {
		r := httptest.NewRequest("PUT", "/api/me/push-subscriptions", strings.NewReader(body))
		r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
		w := httptest.NewRecorder()
		h.SavePushSubscription(w, r)
		require.Equal(t, 400, w.Code)
	}

	w := httptest.NewRecorder()
	h.SavePushSubscription(w, httptest.NewRequest("PUT", "/api/me/push-subscriptions", strings.NewReader(`{}`)))
	require.Equal(t, 401, w.Code)
	client.EXPECT().SavePushSubscription(gomock.Any(), &pb.PushSubscriptionRequest{UserId: 7, Endpoint: "https://fcm.googleapis.com/token", P256Dh: "public", Auth: "secret"}).Return(&emptypb.Empty{}, nil)

	r := httptest.NewRequest("PUT", "/api/me/push-subscriptions", strings.NewReader(`{"endpoint":"https://fcm.googleapis.com/token","expirationTime":null,"keys":{"p256dh":"public","auth":"secret"}}`))
	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
	w = httptest.NewRecorder()
	h.SavePushSubscription(w, r)
	require.Equal(t, 204, w.Code)
	client.EXPECT().DeletePushSubscription(gomock.Any(), &pb.PushSubscriptionRequest{UserId: 7, Endpoint: "https://fcm.googleapis.com/token"}).Return(&emptypb.Empty{}, nil)

	r = httptest.NewRequest("DELETE", "/api/me/push-subscriptions", strings.NewReader(`{"endpoint":"https://fcm.googleapis.com/token"}`))
	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 7))
	w = httptest.NewRecorder()
	h.DeletePushSubscription(w, r)
	require.Equal(t, 204, w.Code)
}
