package analytics

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, false,
		ageGroupOpenStatResponse{},
		genreAgeResponse{},
		genreOpenStatResponse{},
		topGenresResponse{},
	)
}
