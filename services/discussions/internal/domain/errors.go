package domain

import "errors"

var (
	ErrInvalidFilmID = errors.New("invalid film id")
	ErrFilmNotFound  = errors.New("film not found")
)
