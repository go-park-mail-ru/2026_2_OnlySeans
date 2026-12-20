package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/google/uuid"
)

const maxMessageLength = 2048

var (
	ErrInvalidAuthorID    = errors.New("author id must be positive")
	ErrInvalidReplyToID   = errors.New("reply_to_message_id must be positive")
	ErrEmptyMessageText   = errors.New("message text must not be empty")
	ErrInvalidMessageText = errors.New("message text must be valid UTF-8 without null characters")
	ErrMessageTooLong     = fmt.Errorf("message text must not exceed %d characters", maxMessageLength)
)

type CreateMessageInput struct {
	DiscussionID domain.DiscussionID
	AuthorID     domain.UserID
	Text         string
	ReplyToID    *domain.MessageID
}

type CreateMessageUseCase struct {
	repo      repository.MessageRepository
	appLogger logger.Logger
	metrics   BusinessMetrics
}

func NewCreateMessageUseCase(repo repository.MessageRepository, appLogger logger.Logger, metrics BusinessMetrics) *CreateMessageUseCase {
	return &CreateMessageUseCase{repo: repo, appLogger: appLogger, metrics: metrics}
}

func (uc *CreateMessageUseCase) Run(ctx context.Context, input CreateMessageInput) (message domain.Message, operationErr error) {
	var discussionID domain.DiscussionID
	defer func() {
		uc.metrics.RecordBusinessOutcome("discussions.createMessage", operationErr == nil)
		fields := map[string]any{
			"author_id": input.AuthorID,
			"has_reply": input.ReplyToID != nil,
		}
		if discussionID != "" {
			fields["discussion_id"] = discussionID
		}
		if operationErr != nil {
			fields["error"] = operationErr.Error()
			uc.appLogger.DebugContext(ctx, "create discussion message failed", fields)
			return
		}
		fields["message_id"] = message.ID
		uc.appLogger.DebugContext(ctx, "discussion message created", fields)
	}()

	parsedID, err := uuid.Parse(string(input.DiscussionID))
	if err != nil {
		return domain.Message{}, ErrInvalidDiscussionID
	}
	discussionID = domain.DiscussionID(parsedID.String())

	if input.AuthorID <= 0 {
		return domain.Message{}, ErrInvalidAuthorID
	}
	if input.ReplyToID != nil && *input.ReplyToID <= 0 {
		return domain.Message{}, ErrInvalidReplyToID
	}
	if strings.TrimSpace(input.Text) == "" {
		return domain.Message{}, ErrEmptyMessageText
	}
	if !utf8.ValidString(input.Text) || strings.ContainsRune(input.Text, '\x00') {
		return domain.Message{}, ErrInvalidMessageText
	}
	if utf8.RuneCountInString(input.Text) > maxMessageLength {
		return domain.Message{}, ErrMessageTooLong
	}

	return uc.repo.CreateMessage(ctx, discussionID, input.AuthorID, input.Text, input.ReplyToID)
}
