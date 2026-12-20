package user_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/tests/testutil"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	userhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

type privacyClient struct {
	userclient.UserClient
	identity func(*pb.ReadProfileIdentityRequest) (*pb.ReadProfileIdentityResponse, error)
	section  func(*pb.ReadProfileSectionRequest) (*pb.ReadProfileSectionResponse, error)
	update   func(*pb.SetProfilePrivacyRequest) (*pb.SetProfilePrivacyResponse, error)
}

func (c privacyClient) ReadProfileIdentity(_ context.Context, r *pb.ReadProfileIdentityRequest) (*pb.ReadProfileIdentityResponse, error) {
	return c.identity(r)
}
func (c privacyClient) ReadProfileSection(_ context.Context, r *pb.ReadProfileSectionRequest) (*pb.ReadProfileSectionResponse, error) {
	return c.section(r)
}
func (c privacyClient) SetProfilePrivacy(_ context.Context, r *pb.SetProfilePrivacyRequest) (*pb.SetProfilePrivacyResponse, error) {
	return c.update(r)
}

func TestProfileHandlerRequiresLogger(t *testing.T) {
	require.PanicsWithValue(t, "profile handler logger is required", func() {
		userhttp.NewProfileHandler(nil, nil)
	})
}

func TestVisibleProfileHTTPAllowlist(t *testing.T) {
	client := privacyClient{identity: func(r *pb.ReadProfileIdentityRequest) (*pb.ReadProfileIdentityResponse, error) {
		require.EqualValues(t, 8, r.ViewerId)
		require.EqualValues(t, 7, r.UserId)

		return &pb.ReadProfileIdentityResponse{Id: 7, Username: "anna", IsPrivate: true}, nil
	}}
	h := userhttp.NewProfileHandler(client, testutil.DiscardLogger())
	r := httptest.NewRequest("GET", "/users/7/profile?viewer_id=7&owner_id=8", nil)
	r = mux.SetURLVars(r, map[string]string{"id": "7"})
	w := httptest.NewRecorder()
	h.GetVisibleProfile(w, r)
	require.Equal(t, 401, w.Code)

	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 8))
	w = httptest.NewRecorder()
	h.GetVisibleProfile(w, r)
	require.Equal(t, 200, w.Code)
	var data map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &data))
	require.Len(t, data, 3)
	require.Equal(t, true, data["is_private"])
	require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
}

func TestPrivacyHTTPOnlySessionCanUpdate(t *testing.T) {
	calls := 0
	client := privacyClient{update: func(r *pb.SetProfilePrivacyRequest) (*pb.SetProfilePrivacyResponse, error) {
		calls++

		require.EqualValues(t, 8, r.ViewerId)
		require.True(t, r.IsPrivate)

		return &pb.SetProfilePrivacyResponse{}, nil
	}}
	h := userhttp.NewProfileHandler(client, testutil.DiscardLogger())

	for _, body := range []string{`{}`, `{"is_private":null}`, `{"is_private":"true"}`, `{"is_private":true,"viewer_id":7}`} {
		r := httptest.NewRequest(http.MethodPut, "/me/profile/privacy?owner_id=7", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(middleware.ContextWithUserID(r.Context(), 8))
		w := httptest.NewRecorder()
		h.ProfilePrivacy(w, r)

		if strings.Contains(body, `"viewer_id"`) {
			require.Equal(t, 200, w.Code)
		} else {
			require.Equal(t, 400, w.Code)
		}
	}

	require.Equal(t, 1, calls)
}

func TestClosedProfileSectionHTTP(t *testing.T) {
	client := privacyClient{section: func(r *pb.ReadProfileSectionRequest) (*pb.ReadProfileSectionResponse, error) {
		require.EqualValues(t, 8, r.ViewerId)
		return nil, status.Error(codes.PermissionDenied, "profile is private")
	}}
	h := userhttp.NewProfileHandler(client, testutil.DiscardLogger())
	r := httptest.NewRequest("GET", "/users/7/profile/ratings", nil)
	r = mux.SetURLVars(r, map[string]string{"id": "7", "section": "ratings"})
	r = r.WithContext(middleware.ContextWithUserID(r.Context(), 8))
	w := httptest.NewRecorder()
	h.GetProfileSection(w, r)
	require.Equal(t, 403, w.Code)
	require.NotContains(t, w.Body.String(), "total")
	require.NotContains(t, w.Body.String(), "entries")
}
