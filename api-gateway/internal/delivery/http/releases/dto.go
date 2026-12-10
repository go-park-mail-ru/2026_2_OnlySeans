package releases

import "time"

//go:generate go run github.com/mailru/easyjson/easyjson -all -disallow_unknown_fields dto.go

//easyjson:json
type subscriptionRequest struct {
	RemindBeforeDays []int32 `json:"remind_before_days"`
}

type pushKeys struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type pushSubscriptionRequest struct {
	Endpoint       string   `json:"endpoint"`
	ExpirationTime *int64   `json:"expirationTime"`
	Keys           pushKeys `json:"keys"`
}

type pushConfigurationResponse struct {
	Enabled   bool   `json:"enabled"`
	PublicKey string `json:"public_key"`
}

type unreadNotificationCountResponse struct {
	UnreadCount int64 `json:"unread_count"`
}

type notificationDTO struct {
	ID               int64      `json:"id"`
	Message          string     `json:"message"`
	IsRead           bool       `json:"is_read"`
	CreatedAt        time.Time  `json:"created_at"`
	FilmID           *int64     `json:"film_id"`
	Type             *string    `json:"notification_type"`
	ReleaseRevision  *int64     `json:"release_revision"`
	RemindBeforeDays *int32     `json:"remind_before_days"`
	SupersededAt     *time.Time `json:"superseded_at"`
	FirstShownAt     *time.Time `json:"first_shown_at"`
	ExpiresAt        *time.Time `json:"expires_at"`
	DismissedAt      *time.Time `json:"dismissed_at"`
}

type notificationPageResponse struct {
	Items  []notificationDTO `json:"items"`
	Total  int64             `json:"total"`
	Limit  int32             `json:"limit"`
	Offset int32             `json:"offset"`
}
