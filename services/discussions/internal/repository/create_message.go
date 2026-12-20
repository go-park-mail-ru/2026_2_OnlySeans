package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

var ErrReplyMessageNotFound = errors.New("reply message not found in discussion")

const findMessageDiscussionQuery = `
	SELECT id FROM film_discussion WHERE topic_id = $1 FOR KEY SHARE`

const findReplyPreviewQuery = `
	SELECT original.id, original.deleted_at IS NOT NULL,
	       CASE WHEN original.deleted_at IS NULL THEN left(original.message_text, 160) ELSE '' END,
	       author.id, COALESCE(author.username, ''), avatar.storage_key
	FROM discussion_message AS original
	LEFT JOIN account AS author ON author.id = original.account_id
	    AND author.deleted_at IS NULL AND original.deleted_at IS NULL
	LEFT JOIN file AS avatar ON avatar.id = author.avatar_file_id
	WHERE original.discussion_id = $1 AND original.id = $2
	FOR SHARE OF original`

const createMessageQuery = `
	WITH inserted AS (
	    INSERT INTO discussion_message (discussion_id, account_id, message_text, reply_to_message_id)
	    VALUES ($1, $2, $3, $4)
	    RETURNING id, created_at, message_text, account_id
	)
	SELECT inserted.id, inserted.created_at, inserted.message_text,
	       author.id, COALESCE(author.username, ''), avatar.storage_key
	FROM inserted
	LEFT JOIN account AS author ON author.id = inserted.account_id AND author.deleted_at IS NULL
	LEFT JOIN file AS avatar ON avatar.id = author.avatar_file_id`

func (r *Repository) CreateMessage(
	ctx context.Context,
	discussionID domain.DiscussionID,
	authorID domain.UserID,
	text string,
	replyToID *domain.MessageID,
) (_ domain.Message, operationErr error) {
	operation := storage.StartOperation(ctx, r.appLogger, "postgres", "discussion.create_message", map[string]any{
		"discussion_id": discussionID,
		"author_id":     authorID,
		"has_reply":     replyToID != nil,
	})
	defer func() { operation.Finish(operationErr) }()

	operation.Stage = "begin"
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Message{}, fmt.Errorf("begin message creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	operation.Stage = "find_discussion"
	var discussionRowID int64
	err = tx.QueryRowContext(ctx, findMessageDiscussionQuery, string(discussionID)).Scan(&discussionRowID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Message{}, ErrDiscussionNotFound
	}
	if err != nil {
		return domain.Message{}, fmt.Errorf("find discussion for message: %w", err)
	}

	var message domain.Message
	if replyToID != nil {
		operation.Stage = "find_reply"
		var reply domain.ReplyPreview
		var author messageAuthor
		err = tx.QueryRowContext(ctx, findReplyPreviewQuery, discussionRowID, int64(*replyToID)).
			Scan(&reply.ID, &reply.Deleted, &reply.Text, &author.id, &author.username, &author.avatar)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Message{}, ErrReplyMessageNotFound
		}
		if err != nil {
			return domain.Message{}, fmt.Errorf("find reply preview: %w", err)
		}
		reply.Author = author.creator()
		message.ReplyTo = &reply
	}

	operation.Stage = "insert"
	var author messageAuthor
	err = tx.QueryRowContext(ctx, createMessageQuery, discussionRowID, int64(authorID), text, (*int64)(replyToID)).
		Scan(&message.ID, &message.CreatedAt, &message.Text, &author.id, &author.username, &author.avatar)
	if err != nil {
		return domain.Message{}, fmt.Errorf("insert discussion message: %w", err)
	}
	message.Author = author.creator()

	operation.Stage = "commit"
	if err := tx.Commit(); err != nil {
		return domain.Message{}, fmt.Errorf("commit discussion message: %w", err)
	}
	return message, nil
}
