package grpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	usergrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/tests/mocks"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func TestPrivacyGRPC(t *testing.T) {
	ctx := context.Background()
	privacy := mocks.NewMockPrivacyUseCase(gomock.NewController(t))
	h := usergrpc.NewUserHandler(nil, nil, privacy)
	avatar := "avatars/anna.png"
	privacy.EXPECT().Identity(ctx, int64(8), int64(7)).Return(domain.ProfileIdentity{ID: 7, Username: "anna", AvatarFilename: &avatar, IsPrivate: true}, nil)
	identity, err := h.ReadProfileIdentity(ctx, &pb.ReadProfileIdentityRequest{ViewerId: 8, UserId: 7})
	require.NoError(t, err)
	require.Equal(t, "anna.png", identity.GetAvatarFilename())
	require.True(t, identity.IsPrivate)

	for _, tc := range []struct {
		err  error
		code codes.Code
	}{{domain.ErrProfileClosed, codes.PermissionDenied}, {domain.ErrUserNotFound, codes.NotFound}, {domain.ErrInvalidProfileRequest, codes.InvalidArgument}} {
		privacy.EXPECT().Section(ctx, int64(8), int64(7), "ratings", 20, 0).Return(domain.ProfileSection{}, tc.err)
		_, err = h.ReadProfileSection(ctx, &pb.ReadProfileSectionRequest{ViewerId: 8, UserId: 7, Section: "ratings", Limit: 20})
		require.Equal(t, tc.code, status.Code(err))
	}

	privacy.EXPECT().SetPrivacy(ctx, int64(7), true).Return(nil)
	_, err = h.SetProfilePrivacy(ctx, &pb.SetProfilePrivacyRequest{ViewerId: 7, IsPrivate: true})
	require.NoError(t, err)
}
