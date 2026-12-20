package repository

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
)

type MessageRepository interface {
	ListMessages(
		ctx context.Context,
		discussionID domain.DiscussionID,
		beforeID *domain.MessageID,
		viewerID *domain.UserID,
		limit int,
	) ([]domain.Message, error)
	CreateMessage(
		ctx context.Context,
		discussionID domain.DiscussionID,
		authorID domain.UserID,
		text string,
		replyToID *domain.MessageID,
	) (domain.Message, error)
}
