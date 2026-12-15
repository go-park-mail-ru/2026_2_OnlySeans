package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

type FilmLocationHandler struct {
	pb.UnimplementedFilmLocationServiceServer
	locations *usecase.FilmLocationUseCase
}

func NewFilmLocationHandler(locations *usecase.FilmLocationUseCase) *FilmLocationHandler {
	return &FilmLocationHandler{
		locations: locations,
	}
}

func (h *FilmLocationHandler) ListFilmLocations(ctx context.Context, req *pb.ListFilmLocationsRequest) (*pb.ListFilmLocationsResponse, error) {
	if req == nil {
		return nil, missingRequest()
	}

	locations, err := h.locations.ListFilmLocations(ctx, domain.FilmID(req.FilmId))
	if err != nil {
		return nil, filmLocationError(err)
	}

	return &pb.ListFilmLocationsResponse{
		Locations: protoFilmLocations(locations),
	}, nil
}

func (h *FilmLocationHandler) ListMapAllLocations(ctx context.Context, req *pb.ListMapAllLocationsRequest) (*pb.ListMapAllLocationsResponse, error) {
	if req == nil {
		return nil, missingRequest()
	}

	locations, hasMore, err := h.locations.ListMapAllLocations(ctx, req.GetLimit(), req.GetOffset())
	if err != nil {
		return nil, filmLocationError(err)
	}

	return &pb.ListMapAllLocationsResponse{
		Locations: protoFilmLocations(locations),
		HasMore:   hasMore,
	}, nil
}

func protoFilmLocations(locations []domain.FilmLocation) []*pb.FilmLocation {
	result := make([]*pb.FilmLocation, 0, len(locations))
	for i := range locations {
		result = append(result, protoFilmLocation(&locations[i]))
	}

	return result
}

func (h *FilmLocationHandler) CreateFilmLocation(ctx context.Context, req *pb.CreateFilmLocationRequest) (*pb.CreateFilmLocationResponse, error) {
	if req == nil || req.Location == nil {
		return nil, missingRequest()
	}

	input := req.Location
	if input.GetClearCoordinates() {
		return nil, status.Error(codes.InvalidArgument, "clear_coordinates is only supported on update")
	}

	coordinates, err := filmLocationCoordinates(input.Coordinates)
	if err != nil {
		return nil, err
	}

	var photos []string
	if input.Photos != nil {
		photos = append([]string{}, input.Photos.Urls...)
	}

	location, err := h.locations.CreateFilmLocation(ctx, domain.FilmLocation{
		FilmID:      domain.FilmID(req.FilmId),
		Name:        input.GetName(),
		Kind:        domain.FilmLocationKind(input.GetKind()),
		Description: input.GetDescription(),
		Address:     input.GetAddress(),
		Category:    input.GetCategory(),
		Visitable:   input.GetVisitable(),
		Country:     input.GetCountry(),
		PhotoURL:    input.GetPhotoUrl(),
		PhotoURLs:   photos,
		Coordinates: coordinates,
		SortOrder:   input.GetSortOrder(),
	})
	if err != nil {
		return nil, filmLocationError(err)
	}

	return &pb.CreateFilmLocationResponse{
		Location: protoFilmLocation(location),
	}, nil
}

func (h *FilmLocationHandler) UpdateFilmLocation(ctx context.Context, req *pb.UpdateFilmLocationRequest) (*pb.UpdateFilmLocationResponse, error) {
	if req == nil || req.Location == nil {
		return nil, missingRequest()
	}

	input := req.Location

	coordinates, err := filmLocationCoordinates(input.Coordinates)
	if err != nil {
		return nil, err
	}

	var photos *[]string
	if input.Photos != nil {
		photos = &input.Photos.Urls
	}

	location, err := h.locations.UpdateFilmLocation(ctx, domain.FilmID(req.FilmId), req.LocationId, domain.FilmLocationPatch{
		Name:             input.Name,
		Kind:             (*domain.FilmLocationKind)(input.Kind),
		Description:      input.Description,
		Address:          input.Address,
		Category:         input.Category,
		Visitable:        input.Visitable,
		Country:          input.Country,
		PhotoURL:         input.PhotoUrl,
		PhotoURLs:        photos,
		Coordinates:      coordinates,
		ClearCoordinates: input.ClearCoordinates,
		SortOrder:        input.SortOrder,
	})
	if err != nil {
		return nil, filmLocationError(err)
	}

	return &pb.UpdateFilmLocationResponse{
		Location: protoFilmLocation(location),
	}, nil
}

func (h *FilmLocationHandler) DeleteFilmLocation(ctx context.Context, req *pb.DeleteFilmLocationRequest) (*pb.DeleteFilmLocationResponse, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.locations.DeleteFilmLocation(ctx, domain.FilmID(req.FilmId), req.LocationId); err != nil {
		return nil, filmLocationError(err)
	}

	return &pb.DeleteFilmLocationResponse{
		Result: &emptypb.Empty{},
	}, nil
}

func filmLocationError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidFilmLocation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrFilmLocationNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return toGRPCError(err)
	}
}

func filmLocationCoordinates(point *pb.FilmLocationCoordinates) (*domain.Coordinates, error) {
	if point == nil {
		return nil, nil
	}

	if point.Latitude == nil || point.Longitude == nil {
		return nil, status.Error(codes.InvalidArgument, "latitude and longitude must be provided together")
	}

	return &domain.Coordinates{
		Latitude:  *point.Latitude,
		Longitude: *point.Longitude,
	}, nil
}

func protoFilmLocation(location *domain.FilmLocation) *pb.FilmLocation {
	result := &pb.FilmLocation{
		Id:          location.ID,
		FilmId:      int64(location.FilmID),
		FilmTitle:   location.FilmTitle,
		FilmYear:    location.FilmYear,
		FilmGenres:  location.FilmGenres,
		Category:    location.Category,
		Visitable:   location.Visitable,
		Country:     location.Country,
		Name:        location.Name,
		Kind:        string(location.Kind),
		Description: location.Description,
		Address:     location.Address,
		PhotoUrl:    location.PhotoURL,
		Photos:      location.PhotoURLs,
		SortOrder:   location.SortOrder,
	}
	if point := location.Coordinates; point != nil {
		result.Coordinates = &pb.FilmLocationCoordinates{
			Latitude:  &point.Latitude,
			Longitude: &point.Longitude,
		}
	}

	return result
}
