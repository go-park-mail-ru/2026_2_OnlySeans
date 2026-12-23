package reviewsgrpc

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/premiere"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
)

var reviewErrors = []struct {
	cause error
	code  codes.Code
}{
	{domain.ErrInvalidTitle, codes.InvalidArgument},
	{domain.ErrInvalidContent, codes.InvalidArgument},
	{domain.ErrInvalidVersion, codes.InvalidArgument},
	{domain.ErrFilmNotFound, codes.NotFound},
	{domain.ErrReviewNotFound, codes.NotFound},
	{domain.ErrReviewExists, codes.AlreadyExists},
	{domain.ErrVersionConflict, codes.Aborted},
	{domain.ErrUnauthorized, codes.Unauthenticated},
	{domain.ErrForbidden, codes.PermissionDenied},
}

func rpcError(err error) error {
	if premiere.IsConstraint(err) {
		return status.Error(codes.FailedPrecondition, premiere.ErrUnreleased.Error())
	}

	for _, mapped := range reviewErrors {
		if errors.Is(err, mapped.cause) {
			return status.Error(mapped.code, mapped.cause.Error())
		}
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}

	return status.Error(codes.Internal, "reviews operation failed")
}
