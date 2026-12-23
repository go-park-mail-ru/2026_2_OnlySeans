package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func (h *UserHandler) ChangePassword(ctx context.Context, req *pb.ChangePasswordRequest) (*pb.ChangePasswordResponse, error) {
	if req.GetUserId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid user id")
	}

	err := h.users.ChangePassword(ctx, req.GetUserId(), req.GetCurrentPassword(), req.GetNewPassword())
	switch {
	case errors.Is(err, domain.ErrWrongPassword):
		return nil, status.Error(codes.PermissionDenied, "wrong current password")
	case errors.Is(err, domain.ErrInvalidPassword):
		return nil, status.Error(codes.InvalidArgument, "invalid new password")
	case errors.Is(err, domain.ErrUserNotFound):
		return nil, status.Error(codes.NotFound, "user not found")
	case errors.Is(err, domain.ErrPasswordChanged):
		return nil, status.Error(codes.Aborted, "password changed concurrently")
	case err != nil:
		return nil, status.Error(codes.Internal, "could not change password")
	}

	return &pb.ChangePasswordResponse{}, nil
}
