package grpc

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func rpcError(err error) error {
	switch {
	case errors.Is(err, usecase.ErrInvalidLimit), errors.Is(err, usecase.ErrInvalidCursor), errors.Is(err, domain.ErrInvalidFilmID):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrFilmNotFound):
		return status.Error(codes.NotFound, domain.ErrFilmNotFound.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "discussions operation failed")
	}
}
