package auth

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, false,
		authResponse{},
		loginRequest{},
		registerRequest{},
		registrationRequiresLoginResponse{},
		userResponse{},
	)
}
