package reviews

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields response.go

import (
	"time"

	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

//easyjson:json
type reviewRequest struct {
	Title            string `json:"title"`
	Content          string `json:"content"`
	ContainsSpoilers bool   `json:"contains_spoilers"`
	Version          int    `json:"version"`
}

//easyjson:json
type reviewDTO struct {
	AuthorUsername   string    `json:"author_username"`
	AuthorIsPrivate  bool      `json:"author_is_private"`
	ID               int64     `json:"id"`
	AuthorID         int64     `json:"author_id"`
	FilmID           int64     `json:"film_id"`
	Title            string    `json:"title"`
	Content          string    `json:"content"`
	ContainsSpoilers bool      `json:"contains_spoilers"`
	Version          int32     `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

//easyjson:json
type reviewResponse struct {
	Review reviewDTO `json:"review"`
}

//easyjson:json
type reviewsPage struct {
	Reviews []reviewDTO `json:"reviews"`
	Total   int64       `json:"total"`
	Limit   int         `json:"limit"`
	Offset  int         `json:"offset"`
}

//easyjson:json
type createReviewResponse struct {
	ID int64 `json:"id"`
}

func toReviewDTO(review *reviewspb.Review) reviewDTO {
	if review == nil {
		return reviewDTO{}
	}

	result := reviewDTO{
		ID: review.GetId(), AuthorUsername: review.GetAuthorUsername(),
		AuthorID:         review.GetAuthorId(),
		AuthorIsPrivate:  review.GetAuthorId() == 0,
		FilmID:           review.GetFilmId(),
		Title:            review.GetTitle(),
		Content:          review.GetContent(),
		ContainsSpoilers: review.GetContainsSpoilers(),
		Version:          review.GetVersion(),
	}
	if review.GetCreatedAt() != nil {
		result.CreatedAt = review.GetCreatedAt().AsTime()
	}

	if review.GetUpdatedAt() != nil {
		result.UpdatedAt = review.GetUpdatedAt().AsTime()
	}

	return result
}

func toReviewDTOs(reviews []*reviewspb.Review) []reviewDTO {
	result := make([]reviewDTO, 0, len(reviews))
	for _, review := range reviews {
		result = append(result, toReviewDTO(review))
	}

	return result
}
