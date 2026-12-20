package filmlocations

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields handler.go

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/filmlocationsclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

var (
	errInvalidLimit  = errors.New("invalid limit")
	errInvalidOffset = errors.New("invalid offset")
)

type Handler struct {
	client filmlocationsclient.ClientLocation
	logger logger.Logger
}

func NewHandler(client filmlocationsclient.ClientLocation, appLogger logger.Logger) *Handler {
	return &Handler{
		client: client,
		logger: appLogger,
	}
}

//easyjson:json
type locationResponse struct {
	ID          int64                `json:"id"`
	FilmID      int64                `json:"film_id"`
	FilmTitle   string               `json:"film_title,omitempty"`
	FilmYear    int32                `json:"film_year,omitempty"`
	FilmGenres  []string             `json:"film_genres,omitempty"`
	Category    string               `json:"category,omitempty"`
	Visitable   bool                 `json:"visitable,omitempty"`
	Country     string               `json:"country,omitempty"`
	Name        string               `json:"name"`
	Kind        string               `json:"kind"`
	Description string               `json:"description"`
	Address     string               `json:"address,omitempty"`
	PhotoURL    string               `json:"photo_url,omitempty"`
	Photos      []string             `json:"photos,omitempty"`
	Coordinates *locationCoordinates `json:"coordinates,omitempty"`
	SortOrder   int32                `json:"sort_order"`
}

//easyjson:json
type mapLocationsResponse struct {
	Locations []locationResponse `json:"locations"`
	HasMore   bool               `json:"has_more"`
}

//easyjson:json
type filmLocationsResponse struct {
	Locations []locationResponse `json:"locations"`
}

//easyjson:json
type filmLocationInput struct {
	Name             *string              `json:"name,omitempty"`
	Kind             *string              `json:"kind,omitempty"`
	Description      *string              `json:"description,omitempty"`
	Address          *string              `json:"address,omitempty"`
	PhotoURL         *string              `json:"photo_url,omitempty"`
	Coordinates      *locationCoordinates `json:"coordinates,omitempty"`
	SortOrder        *int32               `json:"sort_order,omitempty"`
	ClearCoordinates *bool                `json:"clear_coordinates,omitempty"`
	Photos           *[]string            `json:"photos"`
	Category         *string              `json:"category,omitempty"`
	Visitable        *bool                `json:"visitable,omitempty"`
	Country          *string              `json:"country,omitempty"`
}

//easyjson:json
type locationCoordinates struct {
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

func toFilmLocationResponse(location *pb.FilmLocation) locationResponse {
	var coordinates *locationCoordinates
	if location.Coordinates != nil {
		coordinates = &locationCoordinates{
			Latitude:  location.Coordinates.Latitude,
			Longitude: location.Coordinates.Longitude,
		}
	}

	return locationResponse{
		ID:          location.Id,
		FilmID:      location.FilmId,
		FilmTitle:   location.FilmTitle,
		FilmYear:    location.FilmYear,
		FilmGenres:  location.FilmGenres,
		Category:    location.Category,
		Visitable:   location.Visitable,
		Country:     location.Country,
		Name:        location.Name,
		Kind:        location.Kind,
		Description: location.Description,
		Address:     location.Address,
		PhotoURL:    location.PhotoUrl,
		Photos:      location.Photos,
		Coordinates: coordinates,
		SortOrder:   location.SortOrder,
	}
}

func (h *Handler) ListMapAllLocations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := r.URL.Query()

	var limit int32

	if query.Has("limit") {
		value, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || value < 1 {
			httprequest.LogRejected(h.logger, r, "limit", errInvalidLimit)
			httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, errInvalidLimit.Error(), h.logger)

			return
		}

		limit = int32(value)
	}

	var offset int64

	if query.Has("offset") {
		value, err := strconv.ParseInt(query.Get("offset"), 10, 64)
		if err != nil || value < 0 {
			httprequest.LogRejected(h.logger, r, "offset", errInvalidOffset)
			httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, errInvalidOffset.Error(), h.logger)

			return
		}

		offset = value
	}

	result, err := h.client.ListMapAllLocations(ctx, limit, offset)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, mapLocationsResponse{
		Locations: toFilmLocationResponses(result.Locations),
		HasMore:   result.HasMore,
	}, h.logger)
}

func (h *Handler) ListFilmLocations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "film_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)

		return
	}

	result, err := h.client.ListFilmLocations(ctx, filmID)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, filmLocationsResponse{
		Locations: toFilmLocationResponses(result.Locations),
	}, h.logger)
}

func toFilmLocationResponses(locations []*pb.FilmLocation) []locationResponse {
	result := make([]locationResponse, 0, len(locations))
	for _, location := range locations {
		result = append(result, toFilmLocationResponse(location))
	}

	return result
}

func (h *Handler) CreateFilmLocation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "film_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)

		return
	}

	input, ok := h.decodeFilmLocationInput(ctx, w, r)
	if !ok {
		return
	}

	location, err := h.client.CreateFilmLocation(ctx, filmID, input)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusCreated, toFilmLocationResponse(location), h.logger)
}

func (h *Handler) UpdateFilmLocation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "film_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)

		return
	}

	locationID, err := parsePathID(mux.Vars(r)["locationId"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "location_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "location "+err.Error(), h.logger)

		return
	}

	input, ok := h.decodeFilmLocationInput(ctx, w, r)
	if !ok {
		return
	}

	location, err := h.client.UpdateFilmLocation(ctx, filmID, locationID, input)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, toFilmLocationResponse(location), h.logger)
}

func (h *Handler) DeleteFilmLocation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "film_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)

		return
	}

	locationID, err := parsePathID(mux.Vars(r)["locationId"])
	if err != nil {
		httprequest.LogRejected(h.logger, r, "location_id", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "location "+err.Error(), h.logger)

		return
	}

	if err := h.client.DeleteFilmLocation(ctx, filmID, locationID); err != nil {
		h.writeError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parsePathID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("id must be a positive integer")
	}

	return id, nil
}

func (h *Handler) decodeFilmLocationInput(ctx context.Context, w http.ResponseWriter, r *http.Request) (*pb.FilmLocationInput, bool) {
	var input filmLocationInput
	if err := httprequest.DecodeJSON(w, r, &input); err != nil {
		httprequest.LogRejected(h.logger, r, "body", err)
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, httprequest.ErrInvalidBody.Error(), h.logger)

		return nil, false
	}

	result := &pb.FilmLocationInput{
		Name:             input.Name,
		Kind:             input.Kind,
		Description:      input.Description,
		Address:          input.Address,
		PhotoUrl:         input.PhotoURL,
		SortOrder:        input.SortOrder,
		ClearCoordinates: input.ClearCoordinates,
		Category:         input.Category,
		Visitable:        input.Visitable,
		Country:          input.Country,
	}
	if input.Coordinates != nil {
		result.Coordinates = &pb.FilmLocationCoordinates{
			Latitude:  input.Coordinates.Latitude,
			Longitude: input.Coordinates.Longitude,
		}
	}

	if input.Photos != nil {
		result.Photos = &pb.FilmLocationPhotos{Urls: *input.Photos}
	}

	return result, true
}

func (h *Handler) writeError(ctx context.Context, w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, filmlocationsclient.ErrInvalidLocation):
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, filmlocationsclient.ErrInvalidLocation.Error(), h.logger)
	case errors.Is(err, filmlocationsclient.ErrFilmNotFound):
		httpresponse.WriteErrorContext(ctx, w, http.StatusNotFound, filmlocationsclient.ErrFilmNotFound.Error(), h.logger)
	case errors.Is(err, filmlocationsclient.ErrLocationNotFound):
		httpresponse.WriteErrorContext(ctx, w, http.StatusNotFound, filmlocationsclient.ErrLocationNotFound.Error(), h.logger)
	default:
		h.logger.ErrorContext(ctx, "film location request failed", map[string]any{
			"error": err,
		})
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, httpresponse.InternalErrorMessage, h.logger)
	}
}
