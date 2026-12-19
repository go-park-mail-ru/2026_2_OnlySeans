package usecase

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/google/uuid"
)

const defaultMessageLimit = 30

var (
	ErrInvalidDiscussionID = errors.New("invalid discussion id")
	ErrInvalidBeforeID     = errors.New("before_id must be positive")
)

type ListMessagesInput struct {
	DiscussionID domain.DiscussionID
	BeforeID     *domain.MessageID
	ViewerID     *domain.UserID
	Limit        *int32
}

type ListMessagesOutput struct {
	Messages     []domain.Message
	NextBeforeID *domain.MessageID
}

type ListMessagesUseCase struct {
	repo      repository.MessageRepository
	appLogger logger.Logger
	metrics   BusinessMetrics
}

func NewListMessagesUseCase(repo repository.MessageRepository, appLogger logger.Logger, metrics BusinessMetrics) *ListMessagesUseCase {
	return &ListMessagesUseCase{repo: repo, appLogger: appLogger, metrics: metrics}
}

func (uc *ListMessagesUseCase) Run(ctx context.Context, input ListMessagesInput) (output ListMessagesOutput, operationErr error) {
	limit := defaultMessageLimit
	if input.Limit != nil {
		limit = int(*input.Limit)
	}
	var discussionID domain.DiscussionID
	defer func() {
		uc.metrics.RecordBusinessOutcome("discussions.listMessages", operationErr == nil)
		fields := map[string]any{
			"limit": limit, "has_cursor": input.BeforeID != nil,
			"returned": len(output.Messages), "has_next_page": output.NextBeforeID != nil,
		}
		if discussionID != "" {
			fields["discussion_id"] = discussionID
		}
		if operationErr != nil {
			fields["error"] = operationErr.Error()
			uc.appLogger.DebugContext(ctx, "list discussion messages failed", fields)
			return
		}
		uc.appLogger.DebugContext(ctx, "discussion messages listed", fields)
	}()

	parsedID, err := uuid.Parse(string(input.DiscussionID))
	if err != nil {
		return ListMessagesOutput{}, ErrInvalidDiscussionID
	}
	discussionID = domain.DiscussionID(parsedID.String())
	if input.BeforeID != nil && *input.BeforeID <= 0 {
		return ListMessagesOutput{}, ErrInvalidBeforeID
	}

	if limit < 1 || limit > maxLimit {
		return ListMessagesOutput{}, ErrInvalidLimit
	}

	messages, err := uc.repo.ListMessages(ctx, discussionID, input.BeforeID, input.ViewerID, limit+1)
	if err != nil {
		return ListMessagesOutput{}, err
	}

	if len(messages) > limit {
		messages = messages[:limit]
		oldestID := messages[len(messages)-1].ID
		output.NextBeforeID = &oldestID
	}

	output.Messages = make([]domain.Message, len(messages))
	for i, message := range messages {
		output.Messages[len(messages)-1-i] = message
	}
	return output, nil
}
