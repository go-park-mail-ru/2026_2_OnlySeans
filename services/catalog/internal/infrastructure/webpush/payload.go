package webpush

import "time"

//go:generate go run github.com/mailru/easyjson/easyjson -all payload.go

type pushPayload struct {
	NotificationID int64     `json:"notification_id"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	URL            string    `json:"url"`
	Tag            string    `json:"tag"`
	ValidUntil     time.Time `json:"valid_until"`
}
