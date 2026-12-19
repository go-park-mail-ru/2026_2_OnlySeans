package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

var (
	ErrInvalidLimit  = errors.New("limit must be between 1 and 100")
	ErrInvalidCursor = errors.New("invalid cursor")
)

type ListDiscussionsInput struct {
	FilmID *domain.FilmID
	Limit  *int32
	Cursor *string
}

type ListDiscussionsOutput struct {
	Discussions []domain.Discussion
	NextCursor  *string
}

type BusinessMetrics interface {
	RecordBusinessOutcome(operation string, success bool)
}

type ListDiscussionsUseCase struct {
	repo      domain.DiscussionRepository
	appLogger logger.Logger
	metrics   BusinessMetrics
}

func NewListDiscussionsUseCase(repo domain.DiscussionRepository, appLogger logger.Logger, metrics BusinessMetrics) *ListDiscussionsUseCase {
	return &ListDiscussionsUseCase{repo: repo, appLogger: appLogger, metrics: metrics}
}

type cursor struct {
	CreatedAt time.Time     `json:"created_at"`
	RowID     int64         `json:"id"`
	FilmID    domain.FilmID `json:"film_id,omitempty"`
}

func (uc *ListDiscussionsUseCase) Run(ctx context.Context, input ListDiscussionsInput) (output ListDiscussionsOutput, operationErr error) {
	limit := defaultLimit
	if input.Limit != nil {
		limit = int(*input.Limit)
	}
	defer func() {
		uc.metrics.RecordBusinessOutcome("discussions.listDiscussions", operationErr == nil)
		fields := map[string]any{
			"limit": limit, "has_cursor": input.Cursor != nil,
			"returned": len(output.Discussions), "has_next_page": output.NextCursor != nil,
		}
		if input.FilmID != nil {
			fields["film_id"] = *input.FilmID
		}
		if operationErr != nil {
			fields["error"] = operationErr.Error()
			uc.appLogger.DebugContext(ctx, "list discussions failed", fields)
			return
		}
		uc.appLogger.DebugContext(ctx, "discussions listed", fields)
	}()

	if limit < 1 || limit > maxLimit {
		return ListDiscussionsOutput{}, ErrInvalidLimit
	}

	var filmID domain.FilmID
	if input.FilmID != nil {
		filmID = *input.FilmID
		if filmID <= 0 {
			return ListDiscussionsOutput{}, domain.ErrInvalidFilmID
		}
	}
	after, err := decodeCursor(input.Cursor, filmID)
	if err != nil {
		return ListDiscussionsOutput{}, err
	}

	if input.FilmID != nil {
		exists, err := uc.repo.FilmExists(ctx, filmID)
		if err != nil {
			return ListDiscussionsOutput{}, err
		}
		if !exists {
			return ListDiscussionsOutput{}, domain.ErrFilmNotFound
		}
	}
	entries, err := uc.repo.List(ctx, input.FilmID, after, limit+1)
	if err != nil {
		return ListDiscussionsOutput{}, err
	}

	if len(entries) > limit {
		entries = entries[:limit]
		last := entries[len(entries)-1].Position
		data, err := json.Marshal(cursor{CreatedAt: last.CreatedAt.UTC(), RowID: last.RowID, FilmID: filmID})
		if err != nil {
			return ListDiscussionsOutput{}, err
		}
		token := base64.RawURLEncoding.EncodeToString(data)
		output.NextCursor = &token
	}
	output.Discussions = make([]domain.Discussion, 0, len(entries))
	for _, entry := range entries {
		output.Discussions = append(output.Discussions, entry.Discussion)
	}
	return output, nil
}

func decodeCursor(token *string, filmID domain.FilmID) (*domain.ListPosition, error) {
	if token == nil {
		return nil, nil
	}
	if len(*token) > 256 {
		return nil, ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.DecodeString(*token)
	var position cursor
	if err != nil || json.Unmarshal(data, &position) != nil || position.CreatedAt.IsZero() ||
		position.RowID <= 0 || position.FilmID != filmID {
		return nil, ErrInvalidCursor
	}
	return &domain.ListPosition{CreatedAt: position.CreatedAt, RowID: position.RowID}, nil
}
