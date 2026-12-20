package library

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields handler.go

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/catalogclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/premiere"
)

const (
	listPathParam   = "list"
	filmPathParam   = "film"
	filmIDBase      = 10
	filmIDBits      = 64
	LibraryPath     = "/me/library"
	LibraryFilmPath = LibraryPath + "/lists/{" + listPathParam + "}/{" + filmPathParam + "}"
	PreferencesPath = "/me/preferences"
)

type Handler struct {
	client    catalogclient.CatalogClient
	appLogger logger.Logger
}

func NewHandler(client catalogclient.CatalogClient, appLogger logger.Logger) *Handler {
	return &Handler{
		client:    client,
		appLogger: appLogger,
	}
}

func (h *Handler) requireUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := middleware.UserIDFromContext(r.Context())
	if !ok || id <= 0 {
		h.writeLibraryError(r.Context(), w, catalogclient.ErrUnauthorized)
		return 0, false
	}

	return id, true
}

func (h *Handler) writeLibraryError(ctx context.Context, w http.ResponseWriter, err error) {
	status, message := http.StatusInternalServerError, httpresponse.InternalErrorMessage

	switch {
	case errors.Is(err, premiere.ErrUnreleased):
		status, message = http.StatusConflict, premiere.ErrUnreleased.Error()
	case errors.Is(err, catalogclient.ErrInvalidLibraryData),
		errors.Is(err, catalogclient.ErrInvalidPreferences),
		errors.Is(err, catalogclient.ErrInvalidArgument),
		errors.Is(err, httprequest.ErrInvalidBody):
		status, message = http.StatusBadRequest, "invalid request data"
	case errors.Is(err, catalogclient.ErrUnauthorized):
		status, message = http.StatusUnauthorized, catalogclient.ErrUnauthorized.Error()
	case errors.Is(err, catalogclient.ErrFilmNotFound):
		status, message = http.StatusNotFound, "film not found"
	default:
		h.appLogger.ErrorContext(ctx, "library request failed", map[string]any{
			logger.FieldError: err.Error(),
		})
	}

	httpresponse.WriteErrorContext(ctx, w, status, message, h.appLogger)
}

func (h *Handler) GetLibrary(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	h.writeLibrary(w, r, userID)
}

func (h *Handler) writeLibrary(w http.ResponseWriter, r *http.Request, userID int64) {
	data, err := h.client.GetLibrary(r.Context(), userID)
	if err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, libraryResponse{
		Favorite:   nonNilIDs(data.GetLibrary().GetFavorite()),
		WatchLater: nonNilIDs(data.GetLibrary().GetWatchlater()),
		Watched:    nonNilIDs(data.GetLibrary().GetWatched()),
	}, h.appLogger)
}

func (h *Handler) SetLibraryFilmSaved(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	params := mux.Vars(r)
	listName := params[listPathParam]
	filmParam := params[filmPathParam]
	h.appLogger.DebugContext(r.Context(), "library mutation requested", map[string]any{
		logger.FieldList:   listName,
		logger.FieldFilmID: filmParam,
	})
	var body saveFilmRequest

	if err := httprequest.DecodeJSON(w, r, &body); err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	filmID, err := strconv.ParseInt(filmParam, filmIDBase, filmIDBits)
	if err != nil || body.Saved == nil {
		h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
		return
	}

	if _, err = h.client.SetSaved(r.Context(), userID, listName, filmID, *body.Saved); err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	h.appLogger.InfoContext(r.Context(), "library mutation completed", map[string]any{
		logger.FieldList:   listName,
		logger.FieldFilmID: filmID,
		logger.FieldSaved:  *body.Saved,
	})
	h.writeLibrary(w, r, userID)
}

//easyjson:json
type saveFilmRequest struct {
	Saved *bool `json:"saved"`
}

//easyjson:json
type libraryResponse struct {
	Favorite   []int64 `json:"favorite"`
	WatchLater []int64 `json:"watchlater"`
	Watched    []int64 `json:"watched"`
}

func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}

	return ids
}
