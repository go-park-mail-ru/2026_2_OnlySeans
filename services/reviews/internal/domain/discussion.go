package domain

import "errors"

const (
	MaxTopicRunes       = 120
	MaxMessageRunes     = 2000
	MaxPhotosPerMessage = 10
	MaxPhotoTotalMiB    = 3
	MaxPhotoTotalBytes  = MaxPhotoTotalMiB << 20
)

var (
	ErrDiscussionMissing = errors.New("discussion or message not found")
	ErrDiscussionClosed  = errors.New("discussion closed")
	ErrMessageOwner      = errors.New("message author required")
	ErrReactionLimit     = errors.New("message reaction limit reached")
	ErrEmptyMessage      = errors.New("empty discussion message")
	ErrDiscussionInvalid = errors.New("invalid discussion data")
	ErrDiscussionPhoto   = errors.New("invalid discussion photos")
)

type DiscussionPost struct {
	UserID   int64
	FilmID   int64
	ThreadID int64
	Topic    string
	Text     string
	QuoteID  int64
	Images   [][]byte
}

type DiscussionTarget struct {
	ID     int64
	UserID int64
	Emoji  string
}

type DiscussionEdit struct {
	ID     int64
	UserID int64
	Text   string
}

type MessagePage struct {
	ThreadID, After, Before, Limit, MessageID int64
}
