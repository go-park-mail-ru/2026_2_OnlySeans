package domain

import "time"

type DiscussionID string

type FilmID int64

type UserID int64

type Discussion struct {
	ID        DiscussionID
	Title     string
	CreatedAt time.Time
	FilmID    *FilmID
	Creator   *Creator
}

type Creator struct {
	ID             UserID
	Username       string
	AvatarFilename *string
}
