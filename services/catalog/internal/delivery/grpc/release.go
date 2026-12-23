package grpc

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

type ReleaseHandler struct {
	pb.UnimplementedReleaseServiceServer
	releases *usecase.ReleaseUseCase
	push     PushOptions
}

type PushOptions struct {
	Enabled   bool
	PublicKey string
}

func NewReleaseHandler(releases *usecase.ReleaseUseCase, push ...PushOptions) *ReleaseHandler {
	handler := &ReleaseHandler{releases: releases}
	if len(push) > 0 {
		handler.push = push[0]
	}

	return handler
}

func (h *ReleaseHandler) GetPushConfiguration(_ context.Context, req *emptypb.Empty) (*pb.PushConfiguration, error) {
	if req == nil {
		return nil, missingRequest()
	}

	result := &pb.PushConfiguration{Enabled: h.push.Enabled}
	if h.push.Enabled {
		result.PublicKey = h.push.PublicKey
	}

	return result, nil
}

func (h *ReleaseHandler) CountUnreadNotifications(ctx context.Context, req *pb.ReleaseUserRequest) (*pb.UnreadNotificationCount, error) {
	if req == nil {
		return nil, missingRequest()
	}

	count, err := h.releases.UnreadNotifications(ctx, req.UserId)
	if err != nil {
		return nil, releaseError(err)
	}

	return &pb.UnreadNotificationCount{UnreadCount: count}, nil
}

func releaseError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidRelease):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrNotificationNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrReleaseUnavailable):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return toGRPCError(err)
	}
}

func (h *ReleaseHandler) ListReleases(ctx context.Context, req *pb.ListReleasesRequest) (*pb.ReleaseList, error) {
	if req == nil {
		return nil, missingRequest()
	}

	f := domain.ReleaseFilter{
		Region:   req.Region,
		FilmID:   domain.FilmID(req.FilmId),
		GenreID:  domain.GenreID(req.GenreId),
		Limit:    int(req.Limit),
		Offset:   int(req.Offset),
		Featured: req.Featured,
	}
	var err error

	if req.From != "" {
		f.From, err = domain.ParseReleaseDate(req.From)
		if err != nil {
			return nil, releaseError(err)
		}
	}

	if req.To != "" {
		f.To, err = domain.ParseReleaseRangeEnd(req.To)
		if err != nil {
			return nil, releaseError(err)
		}
	}

	items, total, err := h.releases.List(ctx, f, 0)
	if err != nil {
		return nil, releaseError(err)
	}

	return protoReleases(items, total), nil
}

func (h *ReleaseHandler) UpdateRelease(ctx context.Context, req *pb.UpdateReleaseRequest) (*emptypb.Empty, error) {
	if req == nil || req.Input == nil {
		return nil, missingRequest()
	}

	if err := h.releases.Update(ctx, req.FilmId, releaseInput(req.Input)); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) SetReleaseSubscription(ctx context.Context, req *pb.SetReleaseSubscriptionRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	var requestedDays []int

	options := req.GetReminders()
	if options != nil {
		requestedDays = make([]int, len(options.RemindBeforeDays))
		for i, day := range options.GetRemindBeforeDays() {
			requestedDays[i] = int(day)
		}
	}

	if err := h.releases.SetSubscription(ctx, req.UserId, req.FilmId, req.Subscribed, requestedDays); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) ListReleaseSubscriptions(ctx context.Context, req *pb.ReleaseUserRequest) (*pb.ReleaseList, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if req.UserId <= 0 {
		return nil, releaseError(domain.ErrUnauthorized)
	}

	items, total, err := h.releases.List(ctx, domain.ReleaseFilter{
		Limit:  int(req.Limit),
		Offset: int(req.Offset),
	}, req.UserId)
	if err != nil {
		return nil, releaseError(err)
	}

	return protoReleases(items, total), nil
}

func (h *ReleaseHandler) ListNotifications(ctx context.Context, req *pb.ReleaseUserRequest) (*pb.NotificationList, error) {
	if req == nil {
		return nil, missingRequest()
	}

	items, total, err := h.releases.Notifications(ctx, req.UserId, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, releaseError(err)
	}

	return protoNotifications(items, total), nil
}

func protoNotifications(items []domain.Notification, total int64) *pb.NotificationList {
	result := &pb.NotificationList{
		Total: total,
		Items: make([]*pb.Notification, len(items)),
	}
	for i, n := range items {
		result.Items[i] = &pb.Notification{
			Id:               n.ID,
			Message:          n.Message,
			IsRead:           n.IsRead,
			CreatedAt:        timestamppb.New(n.CreatedAt),
			FilmId:           n.FilmID,
			NotificationType: n.Type,
			ReleaseRevision:  n.ReleaseRevision,
			SupersededAt:     optionalNotificationTime(n.SupersededAt),
			FirstShownAt:     optionalNotificationTime(n.FirstShownAt),
			ExpiresAt:        optionalNotificationTime(n.ExpiresAt),
			DismissedAt:      optionalNotificationTime(n.DismissedAt),
		}
		if n.RemindBeforeDays != nil {
			day := int32(*n.RemindBeforeDays)
			result.Items[i].RemindBeforeDays = &day
		}
	}

	return result
}

func optionalNotificationTime(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}

	return timestamppb.New(*value)
}

func (h *ReleaseHandler) SavePushSubscription(ctx context.Context, req *pb.PushSubscriptionRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.releases.SavePushSubscription(ctx, req.UserId, domain.PushSubscription{Endpoint: req.Endpoint, P256DH: req.P256Dh, Auth: req.Auth}); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) DeletePushSubscription(ctx context.Context, req *pb.PushSubscriptionRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.releases.DeletePushSubscription(ctx, req.UserId, req.Endpoint); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) ListActiveNotifications(ctx context.Context, req *pb.ReleaseUserRequest) (*pb.NotificationList, error) {
	if req == nil {
		return nil, missingRequest()
	}

	items, total, err := h.releases.ActiveNotifications(ctx, req.UserId, int(req.Limit), int(req.Offset))
	if err != nil {
		return nil, releaseError(err)
	}

	return protoNotifications(items, total), nil
}

func (h *ReleaseHandler) ShowNotification(ctx context.Context, req *pb.ReadNotificationRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.releases.ShowNotification(ctx, req.UserId, req.NotificationId); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) DismissNotification(ctx context.Context, req *pb.ReadNotificationRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.releases.DismissNotification(ctx, req.UserId, req.NotificationId); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *ReleaseHandler) ReadNotification(ctx context.Context, req *pb.ReadNotificationRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.releases.ReadNotification(ctx, req.UserId, req.NotificationId); err != nil {
		return nil, releaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func releaseInput(in *pb.ReleaseInput) domain.ReleaseInput {
	return domain.ReleaseInput{
		WorldPremiereDate:     in.WorldPremiereDate,
		RussiaPremiereDate:    in.RussiaPremiereDate,
		WorldPremiereDateSet:  in.WorldPremiereDateSet,
		RussiaPremiereDateSet: in.RussiaPremiereDateSet,
	}
}

func premiereDate(date *time.Time) *string {
	if date == nil {
		return nil
	}

	value := date.Format(time.DateOnly)

	return &value
}

func protoReleases(items []domain.Release, total int64) *pb.ReleaseList {
	result := &pb.ReleaseList{
		Total: total,
		Items: make([]*pb.Release, len(items)),
	}

	for i, event := range items {
		film := toProtoFilm(event.Film)
		film.Description = nil
		result.Items[i] = &pb.Release{
			Film:               film,
			WorldPremiereDate:  premiereDate(event.WorldPremiereDate),
			RussiaPremiereDate: premiereDate(event.RussiaPremiereDate),
		}
	}

	return result
}
