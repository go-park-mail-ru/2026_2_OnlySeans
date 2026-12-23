package ratings

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields dto.go

import "time"

//easyjson:json
type setFilmRatingRequestDTO struct {
	Score *int `json:"score"`
}

//easyjson:json
type filmRatingResponseDTO struct {
	FilmID    int64     `json:"film_id"`
	Score     int32     `json:"score"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

//easyjson:json
type filmRatingSummaryResponseDTO struct {
	FilmID       int64   `json:"film_id"`
	AverageScore float64 `json:"average_score"`
	Votes        int64   `json:"votes"`
}

//easyjson:json
type ratingResponse struct {
	Rating filmRatingResponseDTO `json:"rating"`
}

//easyjson:json
type ratingSummaryResponse struct {
	Rating filmRatingSummaryResponseDTO `json:"rating"`
}

//easyjson:json
type collectionRatingsResponse struct {
	Ratings []filmRatingSummaryResponseDTO `json:"ratings"`
	Total   int64                          `json:"total"`
	Limit   int                            `json:"limit"`
	Offset  int                            `json:"offset"`
}
