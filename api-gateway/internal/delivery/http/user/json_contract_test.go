package user

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, false,
		avatarURLResponse{},
		privacyRequest{},
		privacyResponse{},
		profileFilmResponse{},
		profileResponse{},
		profileReviewResponse{},
		profileUpdateResponse{},
		sectionEntryResponse{},
		sectionResponse{},
		sectionReviewResponse{},
		uploadAvatarResponse{},
		userResponse{},
		visibleProfileResponse{},
	)
	testutil.CheckJSON(t, true,
		changePasswordRequest{},
		updateProfileRequest{},
	)
}

// The embedded user fields must stay flat alongside created_at.
func TestProfileUserJSON(t *testing.T) {
	const payload = `{"id":7,"email":"user@example.com","username":"user","avatar_filename":"a.png","created_at":"2026-01-01T00:00:00Z"}`
	var user profileUserResponse
	require.NoError(t, json.Unmarshal([]byte(payload), &user))
	require.Equal(t, int64(7), user.ID)
	require.Equal(t, 2026, user.CreatedAt.Year())
	got, err := json.Marshal(user)
	require.NoError(t, err)
	require.JSONEq(t, payload, string(got))
}
