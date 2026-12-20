package discussions

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, true,
		editRequest{},
		postRequest{},
		reactionRequest{},
	)
	testutil.CheckJSON(t, false,
		createdResponse{},
		reactionOptions{},
	)
}
