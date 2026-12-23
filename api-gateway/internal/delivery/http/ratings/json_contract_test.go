package ratings

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, true,
		collectionRatingsResponse{},
		filmRatingResponseDTO{},
		filmRatingSummaryResponseDTO{},
		ratingResponse{},
		ratingSummaryResponse{},
		setFilmRatingRequestDTO{},
	)
	testutil.CheckJSON(t, false,
		personalRatingResponse{},
		personalScoreDTO{},
	)
}
