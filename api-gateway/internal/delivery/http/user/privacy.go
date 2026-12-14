package user

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

//easyjson:json
type privacyResponse struct {
	IsPrivate bool `json:"is_private"`
}

//easyjson:json
type privacyRequest struct {
	IsPrivate *bool `json:"is_private"`
}

//easyjson:json
type visibleProfileResponse struct {
	ID             int64   `json:"id"`
	Username       string  `json:"username"`
	AvatarFilename *string `json:"avatar_filename,omitempty"`
	IsPrivate      bool    `json:"is_private"`
}

//easyjson:json
type sectionReviewResponse struct {
	ID               int64     `json:"id"`
	Title            string    `json:"title"`
	Content          string    `json:"content"`
	ContainsSpoilers bool      `json:"contains_spoilers"`
	Version          int32     `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
}

//easyjson:json
type sectionEntryResponse struct {
	Film   profileFilmResponse    `json:"film"`
	Review *sectionReviewResponse `json:"review,omitempty"`
}

//easyjson:json
type sectionResponse struct {
	Entries []sectionEntryResponse `json:"entries"`
	Total   int64                  `json:"total"`
}

func (h *ProfileHandler) privacyFailure(w http.ResponseWriter, r *http.Request, err error) {
	code, message := http.StatusInternalServerError, "internal server error"

	switch status.Code(err) {
	case codes.NotFound:
		code, message = http.StatusNotFound, "user not found"
	case codes.PermissionDenied:
		code, message = http.StatusForbidden, "profile is private"
	case codes.InvalidArgument:
		code, message = http.StatusBadRequest, "invalid profile request"
	}

	fields := map[string]any{"status": code, "grpc_code": status.Code(err).String()}
	if h.appLogger != nil && code >= 500 {
		h.appLogger.ErrorContext(r.Context(), "profile request failed", fields)
	} else if h.appLogger != nil {
		h.appLogger.InfoContext(r.Context(), "profile request rejected", fields)
	}

	httpresponse.WriteErrorContext(r.Context(), w, code, message, h.appLogger)
}

func (h *ProfileHandler) profileViewer(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if h.appLogger != nil {
		h.appLogger.DebugContext(r.Context(), "profile request received", map[string]any{"method": r.Method})
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Add("Vary", "Cookie")

	id, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusUnauthorized, "unauthorized", h.appLogger)
	}

	return id, ok
}

func (h *ProfileHandler) GetVisibleProfile(w http.ResponseWriter, r *http.Request) {
	viewer, ok := h.profileViewer(w, r)
	if !ok {
		return
	}

	owner, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil || owner <= 0 {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "invalid user id", h.appLogger)
		return
	}

	identity, err := h.userClient.ReadProfileIdentity(r.Context(), &pb.ReadProfileIdentityRequest{ViewerId: viewer, UserId: owner})
	if err != nil {
		h.privacyFailure(w, r, err)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, visibleProfileResponse{ID: identity.Id, Username: identity.Username, AvatarFilename: identity.AvatarFilename, IsPrivate: identity.IsPrivate}, h.appLogger)
}

func (h *ProfileHandler) ProfilePrivacy(w http.ResponseWriter, r *http.Request) {
	viewer, ok := h.profileViewer(w, r)
	if !ok {
		return
	}

	if r.Method == http.MethodPut {
		var body privacyRequest
		if err := httprequest.DecodeJSON(w, r, &body); err != nil || body.IsPrivate == nil {
			httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "is_private boolean is required", h.appLogger)
			return
		}

		_, err := h.userClient.SetProfilePrivacy(r.Context(), &pb.SetProfilePrivacyRequest{ViewerId: viewer, IsPrivate: *body.IsPrivate})
		if err != nil {
			h.privacyFailure(w, r, err)
			return
		}

		if h.appLogger != nil {
			h.appLogger.InfoContext(r.Context(), "profile privacy updated", map[string]any{"viewer_id": viewer, "is_private": *body.IsPrivate})
		}

		httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, privacyResponse{IsPrivate: *body.IsPrivate}, h.appLogger)

		return
	}

	identity, err := h.userClient.ReadProfileIdentity(r.Context(), &pb.ReadProfileIdentityRequest{ViewerId: viewer, UserId: viewer})
	if err != nil {
		h.privacyFailure(w, r, err)
		return
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, privacyResponse{IsPrivate: identity.IsPrivate}, h.appLogger)
}

func (h *ProfileHandler) GetProfileSection(w http.ResponseWriter, r *http.Request) {
	viewer, ok := h.profileViewer(w, r)
	if !ok {
		return
	}

	owner, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	limit, offset := 20, 0

	if err != nil {
		owner = 0
	}

	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil {
			limit = 0
		}
	}

	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil {
			offset = -1
		}
	}

	if owner <= 0 || limit < 1 || limit > 100 || offset < 0 || offset > 2147483647 {
		httpresponse.WriteErrorContext(r.Context(), w, http.StatusBadRequest, "invalid profile request", h.appLogger)
		return
	}

	data, err := h.userClient.ReadProfileSection(r.Context(), &pb.ReadProfileSectionRequest{ViewerId: viewer, UserId: owner, Section: mux.Vars(r)["section"], Limit: int32(limit), Offset: int32(offset)})
	if err != nil {
		h.privacyFailure(w, r, err)
		return
	}

	result := sectionResponse{Entries: make([]sectionEntryResponse, 0, len(data.Entries)), Total: data.Total}
	for _, entry := range data.Entries {
		item := sectionEntryResponse{Film: toProfileFilms([]*pb.ProfileFilm{entry.Film})[0]}
		if entry.ReviewId != 0 {
			item.Review = &sectionReviewResponse{ID: entry.ReviewId, Title: entry.Title, Content: entry.Content, ContainsSpoilers: entry.ContainsSpoilers, Version: entry.Version, CreatedAt: entry.CreatedAt.AsTime()}
		}

		result.Entries = append(result.Entries, item)
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, result, h.appLogger)
}
