package domain

import "errors"

var (
	ErrFilmLocationNotFound = errors.New("film location not found")
	ErrInvalidFilmLocation  = errors.New("invalid film location")
)

type FilmLocationKind string

const (
	FilmLocationFilming FilmLocationKind = "filming"
	FilmLocationStory   FilmLocationKind = "story"
	FilmLocationBoth    FilmLocationKind = "both"
)

type Coordinates struct {
	Latitude  float64
	Longitude float64
}

type FilmLocation struct {
	ID          int64
	FilmID      FilmID
	FilmTitle   string
	FilmYear    int32
	FilmGenres  []string
	Category    string
	Visitable   bool
	Country     string
	Name        string
	Kind        FilmLocationKind
	Description string
	Address     string
	PhotoURL    string
	PhotoURLs   []string
	Coordinates *Coordinates
	SortOrder   int32
}

type FilmLocationPatch struct {
	Name             *string
	Kind             *FilmLocationKind
	Description      *string
	Address          *string
	PhotoURL         *string
	PhotoURLs        *[]string
	Coordinates      *Coordinates
	ClearCoordinates *bool
	SortOrder        *int32
	Category         *string
	Visitable        *bool
	Country          *string
}

func (patch FilmLocationPatch) ShouldClearCoordinates() bool {
	return patch.ClearCoordinates != nil && *patch.ClearCoordinates
}
