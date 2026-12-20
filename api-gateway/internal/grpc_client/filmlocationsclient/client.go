package filmlocationsclient

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

var (
	ErrInvalidLocation  = errors.New("invalid film location")
	ErrFilmNotFound     = errors.New("film not found")
	ErrLocationNotFound = errors.New("film location not found")
	errMissingLocation  = errors.New("film location missing from catalog response")
)

type ClientLocation interface {
	ListMapAllLocations(context.Context, int32, int64) (*pb.ListMapAllLocationsResponse, error)
	ListFilmLocations(context.Context, int64) (*pb.ListFilmLocationsResponse, error)
	CreateFilmLocation(context.Context, int64, *pb.FilmLocationInput) (*pb.FilmLocation, error)
	UpdateFilmLocation(context.Context, int64, int64, *pb.FilmLocationInput) (*pb.FilmLocation, error)
	DeleteFilmLocation(context.Context, int64, int64) error
}

type client struct {
	grpc   pb.FilmLocationServiceClient
	logger logger.Logger
}

func New(grpcClient pb.FilmLocationServiceClient, appLogger logger.Logger) ClientLocation {
	return &client{
		grpc:   grpcClient,
		logger: appLogger,
	}
}

func (c *client) ListMapAllLocations(ctx context.Context, limit int32, offset int64) (*pb.ListMapAllLocationsResponse, error) {
	result, err := c.grpc.ListMapAllLocations(ctx, &pb.ListMapAllLocationsRequest{
		Limit:  limit,
		Offset: offset,
	})

	return result, c.fromGRPCError(ctx, pb.FilmLocationService_ListMapAllLocations_FullMethodName, err, ErrLocationNotFound)
}

func (c *client) ListFilmLocations(ctx context.Context, filmID int64) (*pb.ListFilmLocationsResponse, error) {
	result, err := c.grpc.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{
		FilmId: filmID,
	})

	return result, c.fromGRPCError(ctx, pb.FilmLocationService_ListFilmLocations_FullMethodName, err, ErrFilmNotFound)
}

func (c *client) CreateFilmLocation(ctx context.Context, filmID int64, input *pb.FilmLocationInput) (*pb.FilmLocation, error) {
	response, err := c.grpc.CreateFilmLocation(ctx, &pb.CreateFilmLocationRequest{
		FilmId:   filmID,
		Location: input,
	})

	if err := c.fromGRPCError(ctx, pb.FilmLocationService_CreateFilmLocation_FullMethodName, err, ErrFilmNotFound); err != nil {
		return nil, err
	}

	location := response.GetLocation()
	if location == nil {
		c.logger.ErrorContext(ctx, errMissingLocation.Error(), map[string]any{
			"method":  pb.FilmLocationService_CreateFilmLocation_FullMethodName,
			"film_id": filmID,
		})

		return nil, errMissingLocation
	}

	return location, nil
}

func (c *client) UpdateFilmLocation(ctx context.Context, filmID, locationID int64, input *pb.FilmLocationInput) (*pb.FilmLocation, error) {
	response, err := c.grpc.UpdateFilmLocation(ctx, &pb.UpdateFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
		Location:   input,
	})

	if err := c.fromGRPCError(ctx, pb.FilmLocationService_UpdateFilmLocation_FullMethodName, err, ErrLocationNotFound); err != nil {
		return nil, err
	}

	location := response.GetLocation()
	if location == nil {
		c.logger.ErrorContext(ctx, errMissingLocation.Error(), map[string]any{
			"method":      pb.FilmLocationService_UpdateFilmLocation_FullMethodName,
			"film_id":     filmID,
			"location_id": locationID,
		})

		return nil, errMissingLocation
	}

	return location, nil
}

func (c *client) DeleteFilmLocation(ctx context.Context, filmID, locationID int64) error {
	_, err := c.grpc.DeleteFilmLocation(ctx, &pb.DeleteFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
	})

	return c.fromGRPCError(ctx, pb.FilmLocationService_DeleteFilmLocation_FullMethodName, err, ErrLocationNotFound)
}

func (c *client) fromGRPCError(ctx context.Context, method string, err, notFound error) error {
	code := status.Code(err)
	fields := map[string]any{
		"method":    method,
		"grpc_code": code.String(),
	}

	switch code {
	case codes.OK, codes.NotFound, codes.Canceled:
		c.logger.InfoContext(ctx, "film location RPC completed", fields)
	case codes.InvalidArgument:
		c.logger.WarnContext(ctx, "film location RPC rejected", fields)
	default:
		c.logger.ErrorContext(ctx, "film location RPC failed", fields)
	}

	switch code {
	case codes.InvalidArgument:
		return ErrInvalidLocation
	case codes.NotFound:
		return notFound
	default:
		return err
	}
}
