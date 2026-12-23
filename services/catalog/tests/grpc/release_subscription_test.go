package grpc_test

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cataloggrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func TestReleaseSubscriptionReminderMapping(t *testing.T) {
	tests := []struct {
		name    string
		options *pb.ReleaseReminderOptions
		want    []int
	}{
		{name: "absent uses defaults", want: []int{7, 3}},
		{name: "present empty is invalid", options: &pb.ReleaseReminderOptions{}},
		{name: "converts days preserving order", options: &pb.ReleaseReminderOptions{RemindBeforeDays: []int32{30, 0, 7}}, want: []int{30, 0, 7}},
		{name: "negative is invalid", options: &pb.ReleaseReminderOptions{RemindBeforeDays: []int32{-1}}},
		{name: "duplicate is invalid", options: &pb.ReleaseReminderOptions{RemindBeforeDays: []int32{3, 3}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockReleaseRepository(gomock.NewController(t))

			handler := cataloggrpc.NewReleaseHandler(usecase.NewReleaseUseCase(repo, testutil.DiscardLogger()))
			if tt.want != nil {
				repo.EXPECT().SetSubscription(gomock.Any(), int64(7), int64(42), true, tt.want, tt.options != nil).Return(nil)
			}

			_, err := handler.SetReleaseSubscription(t.Context(), &pb.SetReleaseSubscriptionRequest{
				UserId: 7, FilmId: 42, Subscribed: true, Reminders: tt.options,
			})
			if tt.want == nil {
				require.Equal(t, codes.InvalidArgument, status.Code(err))
				return
			}

			require.NoError(t, err)
		})
	}
}
