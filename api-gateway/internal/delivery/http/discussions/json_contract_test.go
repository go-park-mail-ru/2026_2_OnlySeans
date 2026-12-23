package discussions

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, true,
		socketCommand{},
		editRequest{},
		postRequest{},
		reactionRequest{},
	)
	testutil.CheckJSON(t, false,
		socketHeader{},
		socketImages{},
		socketEvent{},
		createdResponse{},
		reactionOptions{},
	)
}
