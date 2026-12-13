package filmlocations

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

type Handler struct {
	client filmlocationsclient.Client
	logger logger.Logger
}

func NewHandler(client filmlocationsclient.Client, appLogger logger.Logger) *Handler {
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
	ctx := r.Context()

	var afterID int64

	if r.URL.Query().Has("after_id") {
		id, err := parsePathID(r.URL.Query().Get("after_id"))
		if err != nil {
			httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "invalid after_id", h.logger)
			return
		}

		afterID = id
	}

	result, err := h.client.ListPublishedLocations(ctx, afterID)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	h.writeFilmLocations(ctx, w, result)
}

func (h *Handler) listFilmLocations(w http.ResponseWriter, r *http.Request, includeDrafts bool) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)
		return
	}

	result, err := h.client.ListFilmLocations(ctx, filmID, includeDrafts)
	if err != nil {
		h.writeError(ctx, w, err)
		return
	}

	h.writeFilmLocations(ctx, w, result)
}

func (h *Handler) writeFilmLocations(ctx context.Context, w http.ResponseWriter, result *pb.ListFilmLocationsResponse) {
	locations := make([]locationResponse, 0, len(result.Locations))
	for _, location := range result.Locations {
		locations = append(locations, toFilmLocationResponse(location))
	}

	httpresponse.WriteJSONContext(ctx, w, http.StatusOK, struct {
		Locations   []locationResponse `json:"locations"`
		NextAfterID int64              `json:"next_after_id,omitempty"`
	}{Locations: locations, NextAfterID: result.NextAfterId}, h.logger)
}

func (h *Handler) CreateFilmLocation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filmID, err := parsePathID(mux.Vars(r)["id"])
	if err != nil {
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
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)
		return
	}

	locationID, err := parsePathID(mux.Vars(r)["locationId"])
	if err != nil {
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
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, "film "+err.Error(), h.logger)
		return
	}

	locationID, err := parsePathID(mux.Vars(r)["locationId"])
	if err != nil {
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
	var input struct {
		pb.FilmLocationInput
		Photos *[]string `json:"photos"`
	}
	if err := httprequest.DecodeJSON(w, r, &input); err != nil {
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, httprequest.ErrInvalidBody.Error(), h.logger)
		return nil, false
	}

	if input.Photos != nil {
		input.FilmLocationInput.Photos = &pb.FilmLocationPhotos{Urls: *input.Photos}
	}

	return &input.FilmLocationInput, true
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
		h.logger.ErrorContext(ctx, "film location request failed", map[string]any{"error": err})
		httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, httpresponse.InternalErrorMessage, h.logger)
	}
}
