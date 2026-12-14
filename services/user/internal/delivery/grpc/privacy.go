package grpc

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

func privacyError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrProfileClosed):
		return status.Error(codes.PermissionDenied, "profile is private")
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, "user not found")
	case errors.Is(err, domain.ErrInvalidProfileRequest):
		return status.Error(codes.InvalidArgument, "invalid profile request")
	default:
		return status.Error(codes.Internal, "could not access profile")
	}
}

func (h *UserHandler) ReadProfileIdentity(ctx context.Context, req *pb.ReadProfileIdentityRequest) (*pb.ReadProfileIdentityResponse, error) {
	identity, err := h.privacy.Identity(ctx, req.GetViewerId(), req.GetUserId())
	if err != nil {
		return nil, privacyError(err)
	}

	avatar := identity.AvatarFilename
	if avatar != nil {
		filename := strings.TrimPrefix(*avatar, "avatars/")
		avatar = &filename
	}

	return &pb.ReadProfileIdentityResponse{Id: identity.ID, Username: identity.Username, AvatarFilename: avatar, IsPrivate: identity.IsPrivate}, nil
}

func (h *UserHandler) ReadProfileSection(ctx context.Context, req *pb.ReadProfileSectionRequest) (*pb.ReadProfileSectionResponse, error) {
	section, err := h.privacy.Section(ctx, req.GetViewerId(), req.GetUserId(), req.GetSection(), int(req.GetLimit()), int(req.GetOffset()))
	if err != nil {
		return nil, privacyError(err)
	}

	result := &pb.ReadProfileSectionResponse{Total: section.Total}
	for _, entry := range section.Entries {
		item := &pb.ProfileSectionEntry{Film: toProtoProfileFilms([]domain.ProfileFilm{entry.Film})[0]}
		if entry.ReviewID != 0 {
			item.ReviewId = entry.ReviewID
			item.Title = entry.Title
			item.Content = entry.Content
			item.ContainsSpoilers = entry.ContainsSpoilers
			item.Version = entry.Version
			item.CreatedAt = timestamppb.New(entry.CreatedAt)
		}

		result.Entries = append(result.Entries, item)
	}

	return result, nil
}

func (h *UserHandler) SetProfilePrivacy(ctx context.Context, req *pb.SetProfilePrivacyRequest) (*pb.SetProfilePrivacyResponse, error) {
	if err := h.privacy.SetPrivacy(ctx, req.GetViewerId(), req.GetIsPrivate()); err != nil {
		return nil, privacyError(err)
	}

	return &pb.SetProfilePrivacyResponse{}, nil
}
