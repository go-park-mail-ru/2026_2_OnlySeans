package grpc_test

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	cataloggrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func TestPushConfigurationOnlyExposesEnabledPublicKey(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		handler := cataloggrpc.NewReleaseHandler(nil, cataloggrpc.PushOptions{
			Enabled:   enabled,
			PublicKey: "public-test-key",
		})

		configuration, err := handler.GetPushConfiguration(t.Context(), &emptypb.Empty{})
		require.NoError(t, err)
		require.Equal(t, enabled, configuration.Enabled)

		if enabled {
			require.Equal(t, "public-test-key", configuration.PublicKey)
		} else {
			require.Empty(t, configuration.PublicKey)
		}
	}
}

func TestUnreadNotificationCountGRPCMapping(t *testing.T) {
	repo := mocks.NewMockReleaseRepository(gomock.NewController(t))
	handler := cataloggrpc.NewReleaseHandler(usecase.NewReleaseUseCase(repo, testutil.DiscardLogger()))
	repo.EXPECT().UnreadNotifications(gomock.Any(), int64(7), gomock.Any()).Return(int64(3), nil)

	response, err := handler.CountUnreadNotifications(t.Context(), &pb.ReleaseUserRequest{UserId: 7})
	require.NoError(t, err)
	require.EqualValues(t, 3, response.UnreadCount)
	_, err = handler.CountUnreadNotifications(t.Context(), &pb.ReleaseUserRequest{})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = handler.CountUnreadNotifications(t.Context(), nil)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
