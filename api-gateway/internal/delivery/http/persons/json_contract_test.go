package persons

import (
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestJSONContracts(t *testing.T) {
	testutil.CheckJSON(t, false,
		catalogFilmDTO{},
		catalogPersonDTO{},
		createPersonResponse{},
		filmPersonsResponse{},
		personCatalogResponse{},
		personCreditDTO{},
		personResponse{},
		personResponseDTO{},
		personsPage{},
	)
	testutil.CheckJSON(t, true,
		personRequest{},
	)
}
