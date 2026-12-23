package releases

import (
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

const maxPushSubscriptionBodyBytes = 8192

func (h *Handler) PushConfiguration(w http.ResponseWriter, r *http.Request) {
	configuration, err := h.client.GetPushConfiguration(r.Context(), &emptypb.Empty{})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, pushConfigurationResponse{
		Enabled: configuration.GetEnabled(), PublicKey: configuration.GetPublicKey(),
	}, h.appLogger)
}

func (h *Handler) UnreadNotifications(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserIDFromContext(r.Context())
	if !ok || user <= 0 {
		h.fail(w, r, status.Error(codes.Unauthenticated, middleware.ErrUnauthorized.Error()))
		return
	}

	response, err := h.client.CountUnreadNotifications(r.Context(), &pb.ReleaseUserRequest{UserId: user})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, unreadNotificationCountResponse{
		UnreadCount: response.GetUnreadCount(),
	}, h.appLogger)
}

func (h *Handler) SavePushSubscription(w http.ResponseWriter, r *http.Request) {
	h.pushSubscription(w, r, true)
}

func (h *Handler) DeletePushSubscription(w http.ResponseWriter, r *http.Request) {
	h.pushSubscription(w, r, false)
}

func (h *Handler) pushSubscription(w http.ResponseWriter, r *http.Request, save bool) {
	user, ok := middleware.UserIDFromContext(r.Context())
	if !ok || user <= 0 {
		h.fail(w, r, status.Error(codes.Unauthenticated, middleware.ErrUnauthorized.Error()))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPushSubscriptionBodyBytes)

	var input pushSubscriptionRequest
	if err := httprequest.DecodeJSON(w, r, &input); err != nil || input.Endpoint == "" {
		h.fail(w, r, status.Error(codes.InvalidArgument, "invalid push subscription"))
		return
	}

	req := &pb.PushSubscriptionRequest{UserId: user, Endpoint: input.Endpoint, P256Dh: input.Keys.P256DH, Auth: input.Keys.Auth}

	var err error
	if save {
		_, err = h.client.SavePushSubscription(r.Context(), req)
	} else {
		_, err = h.client.DeletePushSubscription(r.Context(), req)
	}

	if err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
