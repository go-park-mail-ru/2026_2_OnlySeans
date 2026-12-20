package domain

import (
	"errors"
	"time"
)

var ErrProfileClosed = errors.New("profile is private")
var ErrInvalidProfileRequest = errors.New("invalid profile request")

type ProfileIdentity struct {
	ID             int64
	Username       string
	AvatarFilename *string
	IsPrivate      bool
}

type ProfileEntry struct {
	Film             ProfileFilm
	ReviewID         int64
	Title            string
	Content          string
	ContainsSpoilers bool
	Version          int32
	CreatedAt        time.Time
}

type ProfileSection struct {
	Entries []ProfileEntry
	Total   int64
}

type ProfileSectionRequest struct {
	ViewerID int64
	OwnerID  int64
	Section  string
	Limit    int
	Offset   int
}
