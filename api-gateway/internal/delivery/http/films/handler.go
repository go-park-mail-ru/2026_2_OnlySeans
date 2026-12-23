package films

//go:generate go run github.com/mailru/easyjson/easyjson handler.go

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/catalogclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/jsoncodec"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	defaultLimit       = 20
	minLimit           = 1
	maxLimit           = 100
	defaultOffset      = 0
	visitorCookieTTL   = 365 * 24 * time.Hour
	minVisitorIDLength = 16
	maxVisitorIDLength = 64
)

const VisitorCookieName = "visitor_id"

const (
	limitParam          = "limit"
	offsetParam         = "offset"
	idVar               = "id"
	detailsEnabledValue = "true"
	decimalBase         = 10
	idBitSize           = 64
	paginationField     = "pagination"
	bodyField           = "body"
)

var (
	ErrInvalidLimit        = errors.New("invalid limit")
	ErrInvalidOffset       = errors.New("offset must be a non-negative integer")
	ErrInvalidFilmID       = errors.New("film id must be a positive integer")
	ErrInvalidCollectionID = errors.New("collection id must be a positive integer")
)

var clientErrors = []struct {
	err    error
	status int
}{
	{
		err:    ErrInvalidLimit,
		status: http.StatusBadRequest,
	},
	{
		err:    ErrInvalidOffset,
		status: http.StatusBadRequest,
	},
	{
		err:    ErrInvalidFilmID,
		status: http.StatusBadRequest,
	},
	{
		err:    ErrInvalidCollectionID,
		status: http.StatusBadRequest,
	},
	{
		err:    catalogclient.ErrFilmNotFound,
		status: http.StatusNotFound,
	},
	{
		err:    catalogclient.ErrCollectionNotFound,
		status: http.StatusNotFound,
	},
	{
		err:    catalogclient.ErrInvalidFilmInput,
		status: http.StatusBadRequest,
	},
}

type Handler struct {
	client    catalogclient.CatalogClient
	appLogger logger.Logger
}

func NewHandler(client catalogclient.CatalogClient, appLogger logger.Logger) (*Handler, error) {
	if client == nil || appLogger == nil {
		return nil, errors.New("catalog client and logger are required")
	}

	return &Handler{
		client:    client,
		appLogger: appLogger,
	}, nil
}

//easyjson:json
type filmsPage struct {
	Films  []filmCardResponseDTO `json:"films"`
	Total  int64                 `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

//easyjson:json
type detailedFilmsPage struct {
	Films  []filmResponseDTO `json:"films"`
	Total  int64             `json:"total"`
	Limit  int               `json:"limit"`
	Offset int               `json:"offset"`
}

//easyjson:json
type filmResponse struct {
	Film filmResponseDTO `json:"film"`
}

//easyjson:json
type collectionsPage struct {
	Collections []collectionResponseDTO `json:"collections"`
	Total       int64                   `json:"total"`
	Limit       int                     `json:"limit"`
	Offset      int                     `json:"offset"`
}

//easyjson:json
type collectionPage struct {
	Collection collectionWithFilmsResponseDTO `json:"collection"`
	Total      int64                          `json:"total"`
	Limit      int                            `json:"limit"`
	Offset     int                            `json:"offset"`
}

func (h *Handler) ListFilms(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r)
	if err != nil {
		httprequest.LogRejected(h.appLogger, r, paginationField, err)
		writeError(r.Context(), w, err, h.appLogger)

		return
	}

	result, err := h.client.ListFilms(r.Context(), r.URL.Query().Get("genre"), limit, offset)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	if r.URL.Query().Get("details") == detailsEnabledValue {
		films := make([]filmResponseDTO, len(result.Films))
		for i, film := range result.Films {
			films[i] = toFilmResponseDTO(film)
		}

		httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, detailedFilmsPage{
			Films:  films,
			Total:  result.Total,
			Limit:  limit,
			Offset: offset,
		}, h.appLogger)

		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, filmsPage{
		Films:  toFilmCardResponseDTOs(result.Films),
		Total:  result.Total,
		Limit:  limit,
		Offset: offset,
	}, h.appLogger)
}

func (h *Handler) GetFilm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		httprequest.LogRejected(h.appLogger, r, idVar, ErrInvalidFilmID)
		writeError(r.Context(), w, ErrInvalidFilmID, h.appLogger)

		return
	}

	result, err := h.client.GetFilm(r.Context(), id)
	if err != nil {
		writeError(r.Context(), w, fmt.Errorf("get film %d: %w", id, err), h.appLogger)
		return
	}

	visitorID := ensureVisitorCookie(w, r)
	var accountID *int64

	if id, ok := middleware.UserIDFromContext(r.Context()); ok {
		accountID = &id
	}

	if err := h.client.RecordFilmOpen(r.Context(), visitorID, accountID, result.GetFilm().GetId()); err != nil {
		h.appLogger.WarnContext(r.Context(), "film open analytics skipped", map[string]any{"error": err, "film_id": id})
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, filmResponse{
		Film: toFilmResponseDTO(result.Film),
	}, h.appLogger)
}

func ensureVisitorCookie(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(VisitorCookieName); err == nil && len(cookie.Value) >= minVisitorIDLength && len(cookie.Value) <= maxVisitorIDLength {
		return cookie.Value
	}

	visitorID := rand.Text()
	http.SetCookie(w, &http.Cookie{
		Name:     VisitorCookieName,
		Value:    visitorID,
		Path:     "/",
		Expires:  time.Now().Add(visitorCookieTTL),
		MaxAge:   int(visitorCookieTTL / time.Second),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	return visitorID
}

func (h *Handler) CreateFilm(w http.ResponseWriter, r *http.Request) {
	input, err := decodeCreateFilm(w, r)
	if err != nil {
		httprequest.LogRejected(h.appLogger, r, bodyField, err)
		writeError(r.Context(), w, err, h.appLogger)

		return
	}

	created, err := h.client.CreateFilm(r.Context(), input)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusCreated, createFilmResponse{
		ID: created.GetFilmId(),
	}, h.appLogger)
}

func (h *Handler) UpdateFilm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		httprequest.LogRejected(h.appLogger, r, idVar, ErrInvalidFilmID)
		writeError(r.Context(), w, ErrInvalidFilmID, h.appLogger)

		return
	}

	input, err := decodeCreateFilm(w, r)
	if err != nil {
		httprequest.LogRejected(h.appLogger, r, bodyField, err)
		writeError(r.Context(), w, err, h.appLogger)

		return
	}

	if _, err := h.client.UpdateFilm(r.Context(), id, input); err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteFilm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		httprequest.LogRejected(h.appLogger, r, idVar, ErrInvalidFilmID)
		writeError(r.Context(), w, ErrInvalidFilmID, h.appLogger)

		return
	}

	if _, err := h.client.DeleteFilm(r.Context(), id); err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListCollections(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pagination(r)
	if err != nil {
		httprequest.LogRejected(h.appLogger, r, paginationField, err)
		writeError(r.Context(), w, err, h.appLogger)

		return
	}

	result, err := h.client.ListCollections(r.Context(), limit, offset)
	if err != nil {
		writeError(r.Context(), w, fmt.Errorf("list collections: %w", err), h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, collectionsPage{
		Collections: toCollectionResponseDTOs(result.Collections),
		Total:       result.Total,
		Limit:       limit,
		Offset:      offset,
	}, h.appLogger)
}

func (h *Handler) GetCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		httprequest.LogRejected(h.appLogger, r, idVar, ErrInvalidCollectionID)
		writeError(r.Context(), w, ErrInvalidCollectionID, h.appLogger)

		return
	}

	limit, offset, err := pagination(r)
	if err != nil {
		httprequest.LogRejected(h.appLogger, r, paginationField, err)
		writeError(r.Context(), w, err, h.appLogger)

		return
	}

	result, err := h.client.GetCollection(r.Context(), id, limit, offset)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, collectionPage{
		Collection: toCollectionWithFilmsResponseDTO(result.Collection, result.Films),
		Total:      result.Total,
		Limit:      limit,
		Offset:     offset,
	}, h.appLogger)
}

func (h *Handler) ListSimilarFilms(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		httprequest.LogRejected(h.appLogger, r, idVar, ErrInvalidFilmID)
		writeError(r.Context(), w, ErrInvalidFilmID, h.appLogger)

		return
	}

	result, err := h.client.ListSimilarFilms(r.Context(), id)
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	Films := make([]filmResponseDTO, len(result.Films))

	for i, film := range result.Films {
		Films[i] = toFilmResponseDTO(film)
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, similarFilmsResponse{
		Films: Films,
	}, h.appLogger)
}

func pagination(r *http.Request) (limit, offset int, err error) {
	limit, ok := queryInt(r, limitParam, defaultLimit)
	if !ok || limit < minLimit || limit > maxLimit {
		return 0, 0, fmt.Errorf("%w: must be an integer from %d to %d", ErrInvalidLimit, minLimit, maxLimit)
	}

	offset, ok = queryInt(r, offsetParam, defaultOffset)
	if !ok || offset < 0 {
		return 0, 0, ErrInvalidOffset
	}

	return limit, offset, nil
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)[idVar], decimalBase, idBitSize)
	return id, err == nil && id > 0
}

func queryInt(r *http.Request, key string, fallback int) (int, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback, true
	}

	value, err := strconv.Atoi(raw)

	return value, err == nil
}

func writeError(ctx context.Context, w http.ResponseWriter, err error, appLogger logger.Logger) {
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		httpresponse.WriteErrorContext(ctx, w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB", appLogger)
		return
	}

	for _, known := range clientErrors {
		if errors.Is(err, known.err) {
			msg := known.err.Error()
			if known.status == http.StatusBadRequest {
				msg = err.Error()
			}

			httpresponse.WriteErrorContext(ctx, w, known.status, msg, appLogger)

			return
		}
	}

	if errors.Is(err, catalogclient.ErrInvalidArgument) {
		httpresponse.WriteErrorContext(ctx, w, http.StatusBadRequest, err.Error(), appLogger)
		return
	}

	httpresponse.WriteErrorContext(ctx, w, http.StatusInternalServerError, "internal server error", appLogger)
}

func (h *Handler) GetFilmJSON(ctx context.Context, filmID int64) (json.RawMessage, error) {
	result, err := h.client.GetFilm(ctx, filmID)
	if err != nil {
		return nil, err
	}

	return jsoncodec.Marshal(toFilmResponseDTO(result.GetFilm()))
}
