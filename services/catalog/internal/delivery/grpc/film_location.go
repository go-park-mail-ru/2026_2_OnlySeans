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
	return &FilmLocationHandler{locations: locations}
}

func (h *FilmLocationHandler) ListFilmLocations(ctx context.Context, req *pb.ListFilmLocationsRequest) (*pb.ListFilmLocationsResponse, error) {
	if req == nil {
		return nil, missingRequest()
	}

	locations, err := h.locations.ListFilmLocations(ctx, domain.FilmID(req.FilmId), req.IncludeDrafts)
	if err != nil {
		return nil, filmLocationError(err)
	}

	return protoFilmLocations(locations), nil
}

func (h *FilmLocationHandler) ListPublishedLocations(ctx context.Context, req *pb.ListPublishedLocationsRequest) (*pb.ListFilmLocationsResponse, error) {
	locations, err := h.locations.ListPublishedLocations(ctx, req.GetAfterId())
	if err != nil {
		return nil, filmLocationError(err)
	}

	if len(locations) <= usecase.PublishedLocationsPageSize {
		return protoFilmLocations(locations), nil
	}

	page := protoFilmLocations(locations[:usecase.PublishedLocationsPageSize])
	page.NextAfterId = page.Locations[len(page.Locations)-1].Id

	return page, nil
}

func protoFilmLocations(locations []domain.FilmLocation) *pb.ListFilmLocationsResponse {
	response := &pb.ListFilmLocationsResponse{Locations: make([]*pb.FilmLocation, 0, len(locations))}
	for _, location := range locations {
		response.Locations = append(response.Locations, protoFilmLocation(location))
	}

	return response
}

func (h *FilmLocationHandler) CreateFilmLocation(ctx context.Context, req *pb.CreateFilmLocationRequest) (*pb.FilmLocation, error) {
	if req == nil || req.Location == nil {
		return nil, missingRequest()
	}

	input := req.Location
	if input.ClearCoordinates {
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
		Published:   input.GetPublished(),
	})
	if err != nil {
		return nil, filmLocationError(err)
	}

	return protoFilmLocation(location), nil
}

func (h *FilmLocationHandler) UpdateFilmLocation(ctx context.Context, req *pb.UpdateFilmLocationRequest) (*pb.FilmLocation, error) {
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
		Published:        input.Published,
	})
	if err != nil {
		return nil, filmLocationError(err)
	}

	return protoFilmLocation(location), nil
}

func (h *FilmLocationHandler) DeleteFilmLocation(ctx context.Context, req *pb.DeleteFilmLocationRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, missingRequest()
	}

	if err := h.locations.DeleteFilmLocation(ctx, domain.FilmID(req.FilmId), req.LocationId); err != nil {
		return nil, filmLocationError(err)
	}

	return &emptypb.Empty{}, nil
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

func protoFilmLocation(location domain.FilmLocation) *pb.FilmLocation {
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
		Published:   location.Published,
	}
	if point := location.Coordinates; point != nil {
		result.Coordinates = &pb.FilmLocationCoordinates{
			Latitude:  &point.Latitude,
			Longitude: &point.Longitude,
		}
	}

	return result
}
