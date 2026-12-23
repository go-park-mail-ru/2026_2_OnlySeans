package reviewsclient

import (
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/premiere"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrInvalidTitle    = errors.New("title is invalid")
	ErrInvalidContent  = errors.New("content is invalid")
	ErrInvalidVersion  = errors.New("version is invalid")
	ErrFilmNotFound    = errors.New("film not found")
	ErrReviewNotFound  = errors.New("review not found")
	ErrReviewExists    = errors.New("review already exists")
	ErrVersionConflict = errors.New("review was changed by someone else")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("access forbidden")
)

var mappedErrors = []struct {
	cause error
	code  codes.Code
}{
	{premiere.ErrUnreleased, codes.FailedPrecondition},
	{ErrInvalidTitle, codes.InvalidArgument},
	{ErrInvalidContent, codes.InvalidArgument},
	{ErrInvalidVersion, codes.InvalidArgument},
	{ErrFilmNotFound, codes.NotFound},
	{ErrReviewNotFound, codes.NotFound},
	{ErrReviewExists, codes.AlreadyExists},
	{ErrVersionConflict, codes.Aborted},
	{ErrUnauthorized, codes.Unauthenticated},
	{ErrForbidden, codes.PermissionDenied},
}

func fromGRPCError(err error) error {
	if err == nil {
		return nil
	}

	rpcStatus, ok := status.FromError(err)
	if !ok {
		return err
	}

	for _, mapped := range mappedErrors {
		if rpcStatus.Code() == mapped.code && rpcStatus.Message() == mapped.cause.Error() {
			return mapped.cause
		}
	}

	return err
}
