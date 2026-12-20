package repository

import (
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/stretchr/testify/require"
)

const (
	createTopicRowID int64         = 7
	createAuthorID   domain.UserID = 42
	createText                     = "New message"
)

func expectCreateInExistingDiscussion(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery(findMessageDiscussionQuery).WithArgs(string(messageTopicID)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(createTopicRowID))
}

func expectMessageInsert(mock sqlmock.Sqlmock, replyTo driver.Value) *sqlmock.ExpectedQuery {
	return mock.ExpectQuery(createMessageQuery).WithArgs(createTopicRowID, int64(createAuthorID), createText, replyTo)
}

func insertedMessageRows(createdAt time.Time) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "created_at", "message_text", "author_id", "username", "storage_key"}).
		AddRow(12, createdAt, createText, int64(createAuthorID), "reader", "avatars/reader.png")
}

func replyPreviewRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "deleted", "text", "author_id", "username", "storage_key"})
}

func TestCreateMessageReturnsCommittedMessage(t *testing.T) {
	createdAt := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	replyID := domain.MessageID(10)
	avatar := "reader.png"

	for _, tc := range []struct {
		name      string
		reply     *domain.ReplyPreview
		replyRows *sqlmock.Rows
	}{
		{name: "without reply"},
		{
			name: "with reply",
			reply: &domain.ReplyPreview{
				ID: replyID, Text: "Original",
				Author: &domain.Creator{ID: 43, Username: "other"},
			},
			replyRows: replyPreviewRows().AddRow(int64(replyID), false, "Original", 43, "other", nil),
		},
		{
			name:      "with deleted original",
			reply:     &domain.ReplyPreview{ID: replyID, Deleted: true},
			replyRows: replyPreviewRows().AddRow(int64(replyID), true, "", nil, "", nil),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newMockRepository(t)
			expectCreateInExistingDiscussion(mock)

			var replyTo *domain.MessageID
			var replyArg driver.Value
			if tc.reply != nil {
				replyTo = &replyID
				replyArg = int64(replyID)
				mock.ExpectQuery(findReplyPreviewQuery).WithArgs(createTopicRowID, replyArg).
					WillReturnRows(tc.replyRows).RowsWillBeClosed()
			}
			expectMessageInsert(mock, replyArg).WillReturnRows(insertedMessageRows(createdAt)).RowsWillBeClosed()
			mock.ExpectCommit()

			message, err := repo.CreateMessage(t.Context(), messageTopicID, createAuthorID, createText, replyTo)
			require.NoError(t, err)
			require.Equal(t, domain.Message{
				ID: 12, CreatedAt: createdAt, Text: createText, ReplyTo: tc.reply,
				Author: &domain.Creator{ID: createAuthorID, Username: "reader", AvatarFilename: &avatar},
			}, message)
		})
	}
}

func TestCreateMessageRollsBackWhenDiscussionIsMissing(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(findMessageDiscussionQuery).WithArgs(string(messageTopicID)).
		WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
	mock.ExpectRollback()

	message, err := repo.CreateMessage(t.Context(), messageTopicID, createAuthorID, createText, nil)
	require.ErrorIs(t, err, ErrDiscussionNotFound)
	require.Zero(t, message)
}

func TestCreateMessageRollsBackWhenReplyIsMissingFromDiscussion(t *testing.T) {
	repo, mock := newMockRepository(t)
	expectCreateInExistingDiscussion(mock)
	replyID := domain.MessageID(10)
	mock.ExpectQuery(findReplyPreviewQuery).WithArgs(createTopicRowID, int64(replyID)).
		WillReturnRows(replyPreviewRows()).RowsWillBeClosed()
	mock.ExpectRollback()

	message, err := repo.CreateMessage(t.Context(), messageTopicID, createAuthorID, createText, &replyID)
	require.ErrorIs(t, err, ErrReplyMessageNotFound)
	require.Zero(t, message)
}

func TestCreateMessageHandlesTransactionErrors(t *testing.T) {
	dbErr := errors.New("database operation failed")
	createdAt := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		expect func(sqlmock.Sqlmock)
	}{
		{
			name: "begin",
			expect: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin().WillReturnError(dbErr)
			},
		},
		{
			name: "insert",
			expect: func(mock sqlmock.Sqlmock) {
				expectCreateInExistingDiscussion(mock)
				expectMessageInsert(mock, nil).WillReturnError(dbErr)
				mock.ExpectRollback()
			},
		},
		{
			name: "commit",
			expect: func(mock sqlmock.Sqlmock) {
				expectCreateInExistingDiscussion(mock)
				expectMessageInsert(mock, nil).WillReturnRows(insertedMessageRows(createdAt)).RowsWillBeClosed()
				mock.ExpectCommit().WillReturnError(dbErr)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newMockRepository(t)
			tc.expect(mock)

			message, err := repo.CreateMessage(t.Context(), messageTopicID, createAuthorID, createText, nil)
			require.ErrorIs(t, err, dbErr)
			require.Zero(t, message)
		})
	}
}
