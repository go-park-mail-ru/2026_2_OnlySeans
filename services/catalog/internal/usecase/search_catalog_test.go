package usecase

import (
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/searchquery"
)

func TestCatalogueQueryValidation(t *testing.T) {
	for _, query := range []string{"", "  ", "ан"} {
		if err := (SearchFilmsInput{Criteria: FilmSearchCriteria{Query: query}, Limit: 20}).Validate(); err != nil {
			t.Errorf("catalogue query %q: %v", query, err)
		}
	}

	for _, query := range []string{"а", strings.Repeat("а", 201)} {
		if err := (SearchFilmsInput{Criteria: FilmSearchCriteria{Query: query}, Limit: 20}).Validate(); err == nil {
			t.Errorf("invalid query %q was accepted", query)
		}
	}

	if err := (SuggestFilmsInput{Query: "", Limit: 3}).Validate(); err == nil {
		t.Error("empty suggestions must still be rejected")
	}

	bad := FilmSearchCriteria{Countries: searchquery.Filter[string]{Include: []string{"invalid"}}}
	if err := bad.Validate(); err == nil {
		t.Error("catalogue facets must still be validated")
	}

	if err := (SearchFilmsInput{Limit: 101}).Validate(); err == nil {
		t.Error("catalogue limit must remain bounded")
	}
}
