package library

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields preferences.go

import (
	"encoding/json"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/catalogclient"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

const (
	preferenceTrue   = "true"
	preferenceFalse  = "false"
	catalogGridValue = `"grid"`
	catalogListValue = `"list"`

	sidebarCollapsedPreferenceKey = "frame:sidebar-collapsed"
	catalogViewPreferenceKey      = "frame:catalog-view"
	hideAdultSearchPreferenceKey  = "frame:hide-adult-search"
)

//easyjson:json
type preferencesResponse struct {
	SidebarCollapsed *bool   `json:"frame:sidebar-collapsed,omitempty"`
	CatalogView      *string `json:"frame:catalog-view,omitempty"`
	HideAdultSearch  *bool   `json:"frame:hide-adult-search,omitempty"`
}

//easyjson:json
type savePreferenceRequest struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

func (h *Handler) GetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	result, err := h.client.GetPreferences(r.Context(), userID)
	if err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	preferences := result.GetPreferences()
	data := preferencesResponse{
		SidebarCollapsed: preferences.SidebarCollapsed,
		CatalogView:      preferences.CatalogView,
		HideAdultSearch:  preferences.HideAdultSearch,
	}
	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, data, h.appLogger)
}

func (h *Handler) SavePreference(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	var body savePreferenceRequest

	if err := httprequest.DecodeJSON(w, r, &body); err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	request := &pb.SavePreferenceRequest{
		UserId: userID,
	}

	value := string(body.Value)
	switch body.Key {
	case sidebarCollapsedPreferenceKey:
		if value != preferenceTrue && value != preferenceFalse {
			h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
			return
		}

		request.Update = &pb.SavePreferenceRequest_SidebarCollapsed{
			SidebarCollapsed: value == preferenceTrue,
		}
	case hideAdultSearchPreferenceKey:
		if value != preferenceTrue && value != preferenceFalse {
			h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
			return
		}

		request.Update = &pb.SavePreferenceRequest_HideAdultSearch{
			HideAdultSearch: value == preferenceTrue,
		}
	case catalogViewPreferenceKey:
		if value != catalogGridValue && value != catalogListValue {
			h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
			return
		}

		var view string
		if err := json.Unmarshal(body.Value, &view); err != nil {
			h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
			return
		}

		request.Update = &pb.SavePreferenceRequest_CatalogView{
			CatalogView: view,
		}
	default:
		h.writeLibraryError(r.Context(), w, catalogclient.ErrInvalidLibraryData)
		return
	}

	if _, err := h.client.SavePreference(r.Context(), request); err != nil {
		h.writeLibraryError(r.Context(), w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
