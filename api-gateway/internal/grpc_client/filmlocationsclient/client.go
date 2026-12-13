package filmlocationsclient

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

var (
	ErrInvalidLocation  = errors.New("invalid film location")
	ErrFilmNotFound     = errors.New("film not found")
	ErrLocationNotFound = errors.New("film location not found")
)

type Client interface {
	ListPublishedLocations(context.Context, int64) (*pb.ListFilmLocationsResponse, error)
	ListFilmLocations(context.Context, int64, bool) (*pb.ListFilmLocationsResponse, error)
	CreateFilmLocation(context.Context, int64, *pb.FilmLocationInput) (*pb.FilmLocation, error)
	UpdateFilmLocation(context.Context, int64, int64, *pb.FilmLocationInput) (*pb.FilmLocation, error)
	DeleteFilmLocation(context.Context, int64, int64) error
}

type client struct {
	grpc pb.FilmLocationServiceClient
}

func New(grpcClient pb.FilmLocationServiceClient) Client {
	return &client{grpc: grpcClient}
}

func (c *client) ListPublishedLocations(ctx context.Context, afterID int64) (*pb.ListFilmLocationsResponse, error) {
	result, err := c.grpc.ListPublishedLocations(ctx, &pb.ListPublishedLocationsRequest{AfterId: afterID})

	return result, fromGRPCError(err, ErrLocationNotFound)
}

func (c *client) ListFilmLocations(ctx context.Context, filmID int64, includeDrafts bool) (*pb.ListFilmLocationsResponse, error) {
	result, err := c.grpc.ListFilmLocations(ctx, &pb.ListFilmLocationsRequest{
		FilmId:        filmID,
		IncludeDrafts: includeDrafts,
	})

	return result, fromGRPCError(err, ErrFilmNotFound)
}

func (c *client) CreateFilmLocation(ctx context.Context, filmID int64, input *pb.FilmLocationInput) (*pb.FilmLocation, error) {
	result, err := c.grpc.CreateFilmLocation(ctx, &pb.CreateFilmLocationRequest{
		FilmId:   filmID,
		Location: input,
	})

	return result, fromGRPCError(err, ErrFilmNotFound)
}

func (c *client) UpdateFilmLocation(ctx context.Context, filmID, locationID int64, input *pb.FilmLocationInput) (*pb.FilmLocation, error) {
	result, err := c.grpc.UpdateFilmLocation(ctx, &pb.UpdateFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
		Location:   input,
	})

	return result, fromGRPCError(err, ErrLocationNotFound)
}

func (c *client) DeleteFilmLocation(ctx context.Context, filmID, locationID int64) error {
	_, err := c.grpc.DeleteFilmLocation(ctx, &pb.DeleteFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
	})

	return fromGRPCError(err, ErrLocationNotFound)
}

func fromGRPCError(err, notFound error) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return ErrInvalidLocation
	case codes.NotFound:
		return notFound
	default:
		return err
	}
}
