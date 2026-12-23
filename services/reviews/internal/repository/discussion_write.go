package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
)

type DiscussionRepo struct {
	db *sql.DB
}

func NewDiscussionRepo(db *sql.DB) *DiscussionRepo {
	return &DiscussionRepo{
		db: db,
	}
}

func (s *DiscussionRepo) withTransaction(ctx context.Context, run func(*sql.Tx) (int64, error)) (id int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin discussion transaction: %w", err)
	}
	defer pgutil.Rollback(tx, &err)

	id, err = run(tx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrDiscussionMissing
		}

		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit discussion transaction: %w", err)
	}

	return id, nil
}

func (s *DiscussionRepo) CreateThread(ctx context.Context, p domain.DiscussionPost) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var id int64

		err := tx.QueryRowContext(ctx, createDiscussionThreadQuery, p.FilmID, p.Topic).Scan(&id)
		if err != nil {
			return 0, err
		}

		_, err = insertDiscussionMessage(ctx, tx, id, p)

		return id, err
	})
}

func (s *DiscussionRepo) Reply(ctx context.Context, p domain.DiscussionPost) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var locked bool
		if err := tx.QueryRowContext(ctx, lockThreadForWriteQuery, p.ThreadID).Scan(&locked); err != nil {
			return 0, err
		}

		if locked {
			return 0, domain.ErrDiscussionClosed
		}

		return insertDiscussionMessage(ctx, tx, p.ThreadID, p)
	})
}

func insertDiscussionMessage(ctx context.Context, tx *sql.Tx, thread int64, p domain.DiscussionPost) (int64, error) {
	if p.QuoteID != 0 {
		var id int64
		if err := tx.QueryRowContext(ctx, lockQuotedMessageQuery, p.QuoteID, thread).Scan(&id); err != nil {
			return 0, err
		}
	}
	var id int64

	err := tx.QueryRowContext(ctx, createDiscussionMessageQuery, thread, p.UserID, p.Text, p.QuoteID).Scan(&id)
	if err != nil {
		return 0, err
	}

	for i, image := range p.Images {
		if _, err = tx.ExecContext(ctx, addDiscussionPhotoQuery, id, i, image); err != nil {
			return 0, err
		}
	}

	return id, nil
}

func (s *DiscussionRepo) ToggleLike(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var locked bool
		if err := tx.QueryRowContext(ctx, lockThreadForWriteQuery, p.ID).Scan(&locked); err != nil {
			return 0, err
		}

		if locked {
			return 0, domain.ErrDiscussionClosed
		}

		_, err := tx.ExecContext(ctx, toggleDiscussionLikeQuery, p.ID, p.UserID)

		return p.ID, err
	})
}

func (s *DiscussionRepo) ToggleReaction(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var locked bool
		var threadID int64

		err := tx.QueryRowContext(ctx, lockMessageForReactionQuery, p.ID).Scan(&locked, &threadID)
		if err != nil {
			return 0, err
		}

		if locked {
			return 0, domain.ErrDiscussionClosed
		}
		var removed int

		err = tx.QueryRowContext(ctx, removeDiscussionReactionQuery, p.ID, p.UserID, p.Emoji).Scan(&removed)
		if !errors.Is(err, sql.ErrNoRows) {
			return threadID, err
		}

		var count int
		if err = tx.QueryRowContext(ctx, countDiscussionReactionsQuery, p.ID, p.UserID).Scan(&count); err != nil {
			return 0, err
		}

		if count >= discussion.ReactionLimit {
			return 0, domain.ErrReactionLimit
		}

		_, err = tx.ExecContext(ctx, addDiscussionReactionQuery, p.ID, p.UserID, p.Emoji)

		return threadID, err
	})
}

func (s *DiscussionRepo) DeleteMessage(ctx context.Context, p domain.DiscussionTarget) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var author, threadID int64

		err := tx.QueryRowContext(ctx, lockMessageForDeletionQuery, p.ID).Scan(&author, &threadID)
		if err != nil {
			return 0, err
		}

		if author != p.UserID {
			return 0, domain.ErrMessageOwner
		}

		if _, err = tx.ExecContext(ctx, softDeleteMessageQuery, p.ID, p.UserID); err != nil {
			return 0, err
		}

		if _, err = tx.ExecContext(ctx, deleteMessageReactionsQuery, p.ID); err != nil {
			return 0, err
		}

		_, err = tx.ExecContext(ctx, deleteMessagePhotosQuery, p.ID)

		return threadID, err
	})
}

func (s *DiscussionRepo) EditMessage(ctx context.Context, p domain.DiscussionEdit) (int64, error) {
	return s.withTransaction(ctx, func(tx *sql.Tx) (int64, error) {
		var author, threadID int64
		var locked, hasPhoto bool

		err := tx.QueryRowContext(ctx, lockMessageForEditQuery, p.ID).Scan(&author, &locked, &hasPhoto, &threadID)
		if err != nil {
			return 0, err
		}

		if author != p.UserID {
			return 0, domain.ErrMessageOwner
		}

		if locked {
			return 0, domain.ErrDiscussionClosed
		}

		if p.Text == "" && !hasPhoto {
			return 0, domain.ErrEmptyMessage
		}

		_, err = tx.ExecContext(ctx, editDiscussionMessageQuery, p.ID, p.Text)

		return threadID, err
	})
}
