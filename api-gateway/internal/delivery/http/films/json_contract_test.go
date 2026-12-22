package films

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, true,
		createFilmRequest{},
	)
	testutil.CheckJSON(t, false,
		collectionPage{},
		collectionResponseDTO{},
		collectionWithFilmsResponseDTO{},
		collectionsPage{},
		createFilmResponse{},
		detailedFilmsPage{},
		filmCardResponseDTO{},
		filmResponse{},
		filmsPage{},
		genreResponse{},
		genresResponse{},
		similarFilmsResponse{},
	)
}
