package grpc_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/coverage-tests/mocks"
	cataloggrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func TestReleaseRPCPreservesAccountAndNullableDates(t *testing.T) {
	repo := mocks.NewMockReleaseRepository(gomock.NewController(t))
	h := cataloggrpc.NewReleaseHandler(usecase.NewReleaseUseCase(repo))
	ctx := t.Context()
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	filmID, accountID := int64(42), int64(7)
	kind := "release_reminder"
	film := domain.Film{ID: domain.FilmID(filmID), Title: "Film", FilmType: domain.FilmTypeMovie, ReleaseYear: 2026}

	repo.EXPECT().List(gomock.Any(), domain.ReleaseFilter{Limit: 2, Offset: 1}, accountID).
		Return([]domain.Release{{Film: film, RussiaPremiereDate: &now}}, int64(4), nil)
	subs, err := h.ListReleaseSubscriptions(ctx, &pb.ReleaseUserRequest{UserId: accountID, Limit: 2, Offset: 1})
	require.NoError(t, err)
	require.EqualValues(t, 4, subs.GetTotal())
	require.Len(t, subs.GetItems(), 1)
	require.Nil(t, subs.GetItems()[0].WorldPremiereDate)
	require.Equal(t, "2026-12-20", subs.GetItems()[0].GetRussiaPremiereDate())

	date := "2026-12-22"
	repo.EXPECT().Update(gomock.Any(), filmID, domain.ReleaseInput{
		WorldPremiereDateSet: true, WorldPremiereDate: &date, RussiaPremiereDateSet: true,
	}).Return(nil)
	_, err = h.UpdateRelease(ctx, &pb.UpdateReleaseRequest{FilmId: filmID, Input: &pb.ReleaseInput{
		WorldPremiereDateSet: true, WorldPremiereDate: proto.String(date), RussiaPremiereDateSet: true,
	}})
	require.NoError(t, err)

	repo.EXPECT().SetSubscription(gomock.Any(), accountID, filmID, true).Return(domain.ErrReleaseUnavailable)
	_, err = h.SetReleaseSubscription(ctx, &pb.SetReleaseSubscriptionRequest{UserId: accountID, FilmId: filmID, Subscribed: true})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	repo.EXPECT().SetSubscription(gomock.Any(), accountID, filmID, false).Return(nil)
	_, err = h.SetReleaseSubscription(ctx, &pb.SetReleaseSubscriptionRequest{UserId: accountID, FilmId: filmID})
	require.NoError(t, err)

	repo.EXPECT().Notifications(gomock.Any(), accountID, 2, 1).
		Return([]domain.Notification{{ID: 9, FilmID: &filmID, Type: &kind, CreatedAt: now, Message: "Premiere"}}, int64(3), nil)
	inbox, err := h.ListNotifications(ctx, &pb.ReleaseUserRequest{UserId: accountID, Limit: 2, Offset: 1})
	require.NoError(t, err)
	require.EqualValues(t, 3, inbox.GetTotal())
	require.Len(t, inbox.GetItems(), 1)
	item := inbox.GetItems()[0]
	require.EqualValues(t, filmID, item.GetFilmId())
	require.Equal(t, kind, item.GetNotificationType())
	require.Equal(t, now, item.GetCreatedAt().AsTime())

	repo.EXPECT().ReadNotification(gomock.Any(), accountID, int64(9)).Return(nil)
	_, err = h.ReadNotification(ctx, &pb.ReadNotificationRequest{UserId: accountID, NotificationId: 9})
	require.NoError(t, err)
	repo.EXPECT().ReadNotification(gomock.Any(), accountID, int64(10)).Return(domain.ErrNotificationNotFound)
	_, err = h.ReadNotification(ctx, &pb.ReadNotificationRequest{UserId: accountID, NotificationId: 10})
	require.Equal(t, codes.NotFound, status.Code(err))
}
