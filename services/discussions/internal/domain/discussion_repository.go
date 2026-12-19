package domain

import (
	"context"
	"time"
)

type ListPosition struct {
	CreatedAt time.Time
	RowID     int64
}

type ListEntry struct {
	Discussion Discussion
	Position   ListPosition
}

type DiscussionRepository interface {
	FilmExists(ctx context.Context, id FilmID) (bool, error)
	List(ctx context.Context, filmID *FilmID, after *ListPosition, limit int) ([]ListEntry, error)
}
