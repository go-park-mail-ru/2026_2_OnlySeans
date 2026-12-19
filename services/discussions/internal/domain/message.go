package domain

import "time"

type MessageID int64

type Message struct {
	ID        MessageID
	Author    *Creator
	Text      string
	CreatedAt time.Time
	Deleted   bool
	ReplyTo   *ReplyPreview
	Reactions []ReactionSummary
}

type ReplyPreview struct {
	ID      MessageID
	Author  *Creator
	Text    string
	Deleted bool
}

type ReactionSummary struct {
	Emoji           string
	Count           int64
	ReactedByViewer bool
}
