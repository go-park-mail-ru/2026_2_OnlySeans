package domain

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

const (
	MinReviewTitleLen   = 3
	MaxReviewTitleLen   = 255
	MinReviewContentLen = 50
	MaxReviewContentLen = 20000
)

type UserID int64
type FilmID int64
type ReviewID int64

type Film struct {
	ID FilmID
}

type Review struct {
	AuthorUsername   string
	ID               ReviewID
	AuthorID         UserID
	FilmID           FilmID
	Title            string
	Content          string
	ContainsSpoilers bool
	Version          int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type ReviewInput struct {
	Title            string
	Content          string
	ContainsSpoilers bool
}

type ReviewUpdate struct {
	Input   ReviewInput
	Version int
}

func (input ReviewInput) Validate() error {
	titleLen := utf8.RuneCountInString(input.Title)
	if titleLen < MinReviewTitleLen {
		return fmt.Errorf("%w: too short, minimum %d characters", ErrInvalidTitle, MinReviewTitleLen)
	}

	if titleLen > MaxReviewTitleLen {
		return fmt.Errorf("%w: too long, maximum %d characters", ErrInvalidTitle, MaxReviewTitleLen)
	}

	contentLen := utf8.RuneCountInString(input.Content)
	if contentLen < MinReviewContentLen {
		return fmt.Errorf("%w: too short, minimum %d characters", ErrInvalidContent, MinReviewContentLen)
	}

	if contentLen > MaxReviewContentLen {
		return fmt.Errorf("%w: too long, maximum %d characters", ErrInvalidContent, MaxReviewContentLen)
	}

	return nil
}

type ReviewRepository interface {
	Create(context.Context, UserID, FilmID, ReviewInput) (*Review, error)
	GetByID(context.Context, ReviewID) (*Review, error)
	ListByFilm(context.Context, FilmID, int, int) ([]Review, int, error)
	Update(context.Context, ReviewID, ReviewUpdate) (*Review, error)
	Delete(context.Context, ReviewID, UserID) error
}

type FilmRepository interface {
	GetFilmByID(context.Context, FilmID) (Film, error)
}

var (
	ErrReviewNotFound  = errors.New("review not found")
	ErrReviewExists    = errors.New("review already exists")
	ErrFilmNotFound    = errors.New("film not found")
	ErrForbidden       = errors.New("access forbidden")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrInvalidTitle    = errors.New("title is invalid")
	ErrInvalidContent  = errors.New("content is invalid")
	ErrVersionConflict = errors.New("review was changed by someone else")
	ErrInvalidVersion  = errors.New("version is invalid")
	ErrNilReviewsRepo  = errors.New("reviews repository is nil")
	ErrNilFilmsRepo    = errors.New("films repository is nil")
	ErrInvalidLogger   = errors.New("logger is required")
)
