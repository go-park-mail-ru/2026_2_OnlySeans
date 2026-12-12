package filmlocations

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

type Handler struct {
	client pb.FilmLocationServiceClient
	logger logger.Logger
}

func NewHandler(client pb.FilmLocationServiceClient, appLogger logger.Logger) *Handler {
	return &Handler{
		client: client,
		logger: appLogger,
	}
}

type locationResponse struct {
	ID          int64                       `json:"id"`
	FilmID      int64                       `json:"film_id"`
	FilmTitle   string                      `json:"film_title,omitempty"`
	FilmYear    int32                       `json:"film_year,omitempty"`
	FilmGenres  []string                    `json:"film_genres,omitempty"`
	Category    string                      `json:"category,omitempty"`
	Visitable   bool                        `json:"visitable,omitempty"`
	Country     string                      `json:"country,omitempty"`
	Name        string                      `json:"name"`
	Kind        string                      `json:"kind"`
	Description string                      `json:"description"`
	Address     string                      `json:"address,omitempty"`
	PhotoURL    string                      `json:"photo_url,omitempty"`
	Photos      []string                    `json:"photos,omitempty"`
	Coordinates *pb.FilmLocationCoordinates `json:"coordinates,omitempty"`
	SortOrder   int32                       `json:"sort_order"`
	Published   bool                        `json:"published"`
}

func toFilmLocationResponse(location *pb.FilmLocation) locationResponse {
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
		Coordinates: location.Coordinates,
		SortOrder:   location.SortOrder,
		Published:   location.Published,
	}
}

func (h *Handler) ListFilmLocations(w http.ResponseWriter, r *http.Request) {
	h.listFilmLocations(w, r, false)
}

func (h *Handler) ListFilmLocationsForAdmin(w http.ResponseWriter, r *http.Request) {
	h.listFilmLocations(w, r, true)
}

func (h *Handler) ListPublishedLocations(w http.ResponseWriter, r *http.Request) {
	result, err := h.client.ListPublishedLocations(r.Context(), &emptypb.Empty{})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeFilmLocations(w, r, result)
}

func (h *Handler) listFilmLocations(w http.ResponseWriter, r *http.Request, includeDrafts bool) {
	filmID, ok := h.readPathID(w, r, "id", "film")
	if !ok {
		return
	}

	result, err := h.client.ListFilmLocations(r.Context(), &pb.ListFilmLocationsRequest{
		FilmId:        filmID,
		IncludeDrafts: includeDrafts,
	})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	h.writeFilmLocations(w, r, result)
}

func (h *Handler) writeFilmLocations(w http.ResponseWriter, r *http.Request, result *pb.ListFilmLocationsResponse) {
	locations := make([]locationResponse, 0, len(result.Locations))
	for _, location := range result.Locations {
		locations = append(locations, toFilmLocationResponse(location))
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, struct {
		Locations []locationResponse `json:"locations"`
	}{Locations: locations}, h.logger)
}

func (h *Handler) CreateFilmLocation(w http.ResponseWriter, r *http.Request) {
	filmID, ok := h.readPathID(w, r, "id", "film")
	if !ok {
		return
	}

	input, ok := h.decodeFilmLocationInput(w, r)
	if !ok {
		return
	}

	location, err := h.client.CreateFilmLocation(r.Context(), &pb.CreateFilmLocationRequest{
		FilmId:   filmID,
		Location: input,
	})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusCreated, toFilmLocationResponse(location), h.logger)
}

func (h *Handler) UpdateFilmLocation(w http.ResponseWriter, r *http.Request) {
	filmID, ok := h.readPathID(w, r, "id", "film")
	if !ok {
		return
	}

	locationID, ok := h.readPathID(w, r, "locationId", "location")
	if !ok {
		return
	}

	input, ok := h.decodeFilmLocationInput(w, r)
	if !ok {
		return
	}

	location, err := h.client.UpdateFilmLocation(r.Context(), &pb.UpdateFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
		Location:   input,
	})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, toFilmLocationResponse(location), h.logger)
}

func (h *Handler) DeleteFilmLocation(w http.ResponseWriter, r *http.Request) {
	filmID, ok := h.readPathID(w, r, "id", "film")
	if !ok {
		return
	}

	locationID, ok := h.readPathID(w, r, "locationId", "location")
	if !ok {
		return
	}

	_, err := h.client.DeleteFilmLocation(r.Context(), &pb.DeleteFilmLocationRequest{
		FilmId:     filmID,
		LocationId: locationID,
	})
	if err != nil {
		h.writeRPCError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) readPathID(w http.ResponseWriter, r *http.Request, variable, entity string) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)[variable], 10, 64)
	if err != nil || id <= 0 {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, entity+" id must be a positive integer", h.logger)
		return 0, false
	}

	return id, true
}

func (h *Handler) decodeFilmLocationInput(w http.ResponseWriter, r *http.Request) (*pb.FilmLocationInput, bool) {
	var input struct {
		pb.FilmLocationInput
		Photos *[]string `json:"photos"`
	}
	if err := httprequest.DecodeJSON(w, r, &input); err != nil {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, httprequest.ErrInvalidBody.Error(), h.logger)
		return nil, false
	}

	if input.Photos != nil {
		input.FilmLocationInput.Photos = &pb.FilmLocationPhotos{Urls: *input.Photos}
	}

	return &input.FilmLocationInput, true
}

func (h *Handler) writeRPCError(w http.ResponseWriter, r *http.Request, err error) {
	rpc := status.Convert(err)
	switch rpc.Code() {
	case codes.InvalidArgument:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, rpc.Message(), h.logger)
	case codes.NotFound:
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusNotFound, rpc.Message(), h.logger)
	default:
		h.logger.ErrorContext(r.Context(), "film location RPC failed", map[string]any{"error": err})
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusInternalServerError, httpresponse.InternalErrorMessage, h.logger)
	}
}
