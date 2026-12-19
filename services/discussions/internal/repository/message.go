package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

var ErrDiscussionNotFound = errors.New("discussion not found")

const listMessagesQuery = `
	SELECT m.id, m.created_at, m.deleted_at IS NOT NULL,
	       CASE WHEN m.deleted_at IS NULL THEN m.message_text ELSE '' END,
	       author.id, COALESCE(author.username, ''), avatar.storage_key,
	       original.id, original.deleted_at IS NOT NULL,
	       CASE WHEN original.deleted_at IS NULL THEN COALESCE(left(original.message_text, 160), '') ELSE '' END,
	       original_author.id, COALESCE(original_author.username, ''), original_avatar.storage_key
	FROM (
	    SELECT id, created_at, deleted_at, message_text, account_id, reply_to_message_id
	    FROM discussion_message
	    WHERE discussion_id = $1 AND ($2::bigint IS NULL OR id < $2)
	    ORDER BY id DESC
	    LIMIT $3
	) AS m
	LEFT JOIN account AS author ON author.id = m.account_id
	    AND author.deleted_at IS NULL AND m.deleted_at IS NULL
	LEFT JOIN file AS avatar ON avatar.id = author.avatar_file_id
	LEFT JOIN discussion_message AS original ON original.id = m.reply_to_message_id AND m.deleted_at IS NULL
	LEFT JOIN account AS original_author ON original_author.id = original.account_id
	    AND original_author.deleted_at IS NULL AND original.deleted_at IS NULL
	LEFT JOIN file AS original_avatar ON original_avatar.id = original_author.avatar_file_id
	ORDER BY m.id DESC`

const listReactionsQuery = `
	SELECT message_id, emoji, count(*), COALESCE(bool_or(account_id = $2::bigint), false)
	FROM discussion_reaction
	WHERE message_id = ANY($1::bigint[])
	GROUP BY message_id, emoji
	ORDER BY message_id, emoji`

func (r *Repository) ListMessages(
	ctx context.Context,
	discussionID domain.DiscussionID,
	beforeID *domain.MessageID,
	viewerID *domain.UserID,
	limit int,
) (_ []domain.Message, operationErr error) {
	operation := storage.StartOperation(ctx, r.appLogger, "postgres", "discussion.list_messages", map[string]any{
		"discussion_id": discussionID,
		"limit":         limit,
		"has_cursor":    beforeID != nil,
	})

	defer func() { operation.Finish(operationErr) }()

	operation.Stage = "begin"
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, fmt.Errorf("begin message history: %w", err)
	}

	defer func() { _ = tx.Rollback() }()

	operation.Stage = "find_discussion"
	var discussionRowID int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM film_discussion WHERE topic_id = $1", string(discussionID)).Scan(&discussionRowID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDiscussionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find discussion: %w", err)
	}

	operation.Stage = "load_messages"
	messages, err := loadMessages(ctx, tx, discussionRowID, beforeID, limit)
	if err != nil {
		return nil, err
	}

	operation.Stage = "load_reactions"
	if err := loadReactions(ctx, tx, messages, viewerID); err != nil {
		return nil, err
	}

	operation.Stage = "commit"
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("finish message history: %w", err)
	}
	return messages, nil
}

func loadMessages(ctx context.Context, tx *sql.Tx, discussionRowID int64, beforeID *domain.MessageID, limit int) ([]domain.Message, error) {
	rows, err := tx.QueryContext(ctx, listMessagesQuery, discussionRowID, (*int64)(beforeID), limit)
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	messages := make([]domain.Message, 0)
	for rows.Next() {
		var message domain.Message
		var reply domain.ReplyPreview
		var replyID *domain.MessageID
		var author, replyAuthor messageAuthor
		if err := rows.Scan(
			&message.ID, &message.CreatedAt, &message.Deleted, &message.Text,
			&author.id, &author.username, &author.avatar,
			&replyID, &reply.Deleted, &reply.Text,
			&replyAuthor.id, &replyAuthor.username, &replyAuthor.avatar,
		); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		message.Author = author.creator()
		if replyID != nil {
			reply.ID = *replyID
			reply.Author = replyAuthor.creator()
			message.ReplyTo = &reply
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read messages: %w", err)
	}
	return messages, nil
}

type messageAuthor struct {
	id       *domain.UserID
	username string
	avatar   *string
}

func (author messageAuthor) creator() *domain.Creator {
	if author.id == nil {
		return nil
	}
	creator := &domain.Creator{ID: *author.id, Username: author.username}
	if author.avatar != nil {
		filename := strings.TrimPrefix(*author.avatar, "avatars/")
		creator.AvatarFilename = &filename
	}
	return creator
}

func loadReactions(ctx context.Context, tx *sql.Tx, messages []domain.Message, viewerID *domain.UserID) error {
	messageIDs := make([]int64, 0, len(messages))
	byID := make(map[domain.MessageID]*domain.Message, len(messages))
	for i := range messages {
		message := &messages[i]
		if message.Deleted {
			continue
		}
		messageIDs = append(messageIDs, int64(message.ID))
		byID[message.ID] = message
	}
	if len(messageIDs) == 0 {
		return nil
	}

	rows, err := tx.QueryContext(ctx, listReactionsQuery, messageIDs, (*int64)(viewerID))
	if err != nil {
		return fmt.Errorf("query message reactions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var messageID domain.MessageID
		var reaction domain.ReactionSummary
		if err := rows.Scan(&messageID, &reaction.Emoji, &reaction.Count, &reaction.ReactedByViewer); err != nil {
			return fmt.Errorf("scan message reaction: %w", err)
		}
		message := byID[messageID]
		message.Reactions = append(message.Reactions, reaction)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read message reactions: %w", err)
	}
	return nil
}
