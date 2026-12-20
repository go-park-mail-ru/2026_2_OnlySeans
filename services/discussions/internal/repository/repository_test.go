package repository

import (
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

// sqlmock uses database/sql's default conversion, while pgx also accepts slices for PostgreSQL arrays.
type postgresMockConverter struct{}

func (postgresMockConverter) ConvertValue(value any) (driver.Value, error) {
	if ids, ok := value.([]int64); ok {
		encoded, err := pgtype.NewMap().Encode(pgtype.Int8ArrayOID, pgtype.TextFormatCode, ids, nil)
		return string(encoded), err
	}
	return driver.DefaultParameterConverter.ConvertValue(value)
}

func newMockRepository(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(
		sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual),
		sqlmock.ValueConverterOption(postgresMockConverter{}),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	t.Cleanup(func() { require.NoError(t, mock.ExpectationsWereMet()) })
	return New(db, testutil.DiscardLogger()), mock
}

func TestFilmExists(t *testing.T) {
	repo, mock := newMockRepository(t)
	query := "SELECT EXISTS (SELECT 1 FROM film WHERE id = $1)"
	mock.ExpectQuery(query).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(query).WithArgs(int64(8)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	dbErr := errors.New("database unavailable")
	mock.ExpectQuery(query).WithArgs(int64(9)).WillReturnError(dbErr)

	exists, err := repo.FilmExists(t.Context(), 7)
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = repo.FilmExists(t.Context(), 8)
	require.NoError(t, err)
	require.False(t, exists)
	_, err = repo.FilmExists(t.Context(), 9)
	require.ErrorIs(t, err, dbErr)
}

func TestListDiscussions(t *testing.T) {
	const selectDiscussions = `SELECT d.id, d.topic_id::text, d.title, d.created_at, d.film_id,
		a.id, COALESCE(a.username, ''), f.storage_key
		FROM film_discussion AS d
		LEFT JOIN account AS a ON a.id = d.creator_id AND a.deleted_at IS NULL
		LEFT JOIN file AS f ON f.id = a.avatar_file_id`
	const order = " ORDER BY d.created_at DESC, d.id DESC"
	filmID := domain.FilmID(7)
	createdAt := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	after := domain.ListPosition{CreatedAt: createdAt, RowID: 3}
	for _, tc := range []struct {
		name   string
		film   *domain.FilmID
		after  *domain.ListPosition
		suffix string
		args   []driver.Value
	}{
		{"all topics", nil, nil, order + " LIMIT $1", []driver.Value{2}},
		{"all topics with cursor", nil, &after, " WHERE (d.created_at, d.id) < ($1, $2)" + order + " LIMIT $3", []driver.Value{createdAt, int64(3), 2}},
		{"film topics", &filmID, nil, " WHERE d.film_id = $1" + order + " LIMIT $2", []driver.Value{int64(7), 2}},
		{"film topics with cursor", &filmID, &after, " WHERE d.film_id = $1 AND (d.created_at, d.id) < ($2, $3)" + order + " LIMIT $4", []driver.Value{int64(7), createdAt, int64(3), 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newMockRepository(t)
			rows := sqlmock.NewRows([]string{"id", "topic_id", "title", "created_at", "film_id", "creator_id", "username", "storage_key"}).
				AddRow(2, "topic", "Topic", createdAt, 7, 42, "reader", "avatars/reader.png")
			if tc.film == nil {
				rows.AddRow(1, "general", "General", createdAt, nil, nil, "", nil)
			}
			mock.ExpectQuery(selectDiscussions + tc.suffix).WithArgs(tc.args...).WillReturnRows(rows).RowsWillBeClosed()

			page, err := repo.List(t.Context(), tc.film, tc.after, 2)
			require.NoError(t, err)
			require.NotEmpty(t, page)
			require.Equal(t, domain.ListPosition{CreatedAt: createdAt, RowID: 2}, page[0].Position)
			require.Equal(t, domain.DiscussionID("topic"), page[0].Discussion.ID)
			require.Equal(t, "Topic", page[0].Discussion.Title)
			require.Equal(t, &filmID, page[0].Discussion.FilmID)
			require.Equal(t, domain.UserID(42), page[0].Discussion.Creator.ID)
			require.Equal(t, "reader", page[0].Discussion.Creator.Username)
			require.Equal(t, "reader.png", *page[0].Discussion.Creator.AvatarFilename)
			if tc.film == nil {
				require.Len(t, page, 2)
				require.Nil(t, page[1].Discussion.Creator)
				require.Nil(t, page[1].Discussion.FilmID)
			} else {
				require.Len(t, page, 1)
			}
		})
	}
}

const (
	findDiscussionSQL                     = "SELECT id FROM film_discussion WHERE topic_id = $1"
	messageTopicID    domain.DiscussionID = "efd61648-2431-4949-9b88-311fd1592edc"
)

func newMessageRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "created_at", "deleted", "text", "author_id", "author_username", "author_avatar",
		"reply_id", "reply_deleted", "reply_text", "reply_author_id", "reply_author_username", "reply_author_avatar",
	})
}

func expectExistingTopic(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery(findDiscussionSQL).WithArgs(string(messageTopicID)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
}

func TestListMessagesMapsRepliesAndAggregatedReactions(t *testing.T) {
	repo, mock := newMockRepository(t)
	createdAt := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	viewer := domain.UserID(42)
	before := domain.MessageID(15)
	expectExistingTopic(mock)
	rows := newMessageRows().
		AddRow(13, createdAt, false, "Latest reply", 43, "other", nil, 11, true, "", nil, "", nil).
		AddRow(12, createdAt, false, "Earlier reply", 42, "reader", "avatars/reader.png", 10, false, "Original", 43, "other", nil).
		AddRow(11, createdAt, true, "", nil, "", nil, nil, false, "", nil, "", nil)
	mock.ExpectQuery(listMessagesQuery).WithArgs(int64(7), int64(15), 3).
		WillReturnRows(rows).RowsWillBeClosed()
	mock.ExpectQuery(listReactionsQuery).WithArgs("{13,12}", int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"message_id", "emoji", "count", "reacted_by_viewer"}).
			AddRow(12, "like", 2, true).AddRow(13, "like", 1, false)).RowsWillBeClosed()
	mock.ExpectCommit()

	messages, err := repo.ListMessages(t.Context(), messageTopicID, &before, &viewer, 3)
	require.NoError(t, err)
	avatar := "reader.png"
	other := &domain.Creator{ID: 43, Username: "other"}
	require.Equal(t, []domain.Message{
		{ID: 13, CreatedAt: createdAt, Text: "Latest reply", Author: other,
			ReplyTo:   &domain.ReplyPreview{ID: 11, Deleted: true},
			Reactions: []domain.ReactionSummary{{Emoji: "like", Count: 1}}},
		{ID: 12, CreatedAt: createdAt, Text: "Earlier reply",
			Author:    &domain.Creator{ID: 42, Username: "reader", AvatarFilename: &avatar},
			ReplyTo:   &domain.ReplyPreview{ID: 10, Text: "Original", Author: other},
			Reactions: []domain.ReactionSummary{{Emoji: "like", Count: 2, ReactedByViewer: true}}},
		{ID: 11, CreatedAt: createdAt, Deleted: true},
	}, messages)
}

func TestListMessagesCommitsEmptyHistory(t *testing.T) {
	repo, mock := newMockRepository(t)
	expectExistingTopic(mock)
	mock.ExpectQuery(listMessagesQuery).WithArgs(int64(7), nil, 30).WillReturnRows(newMessageRows()).RowsWillBeClosed()
	mock.ExpectCommit()

	messages, err := repo.ListMessages(t.Context(), messageTopicID, nil, nil, 30)
	require.NoError(t, err)
	require.Empty(t, messages)
}

func TestListMessagesRollsBackWhenTopicIsMissing(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(findDiscussionSQL).WithArgs(string(messageTopicID)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectRollback()

	messages, err := repo.ListMessages(t.Context(), messageTopicID, nil, nil, 30)
	require.ErrorIs(t, err, ErrDiscussionNotFound)
	require.Nil(t, messages)
}

func TestListMessagesRollsBackOnQueryFailures(t *testing.T) {
	dbErr := errors.New("query failed")
	t.Run("history", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		expectExistingTopic(mock)
		mock.ExpectQuery(listMessagesQuery).WithArgs(int64(7), nil, 30).WillReturnError(dbErr)
		mock.ExpectRollback()

		messages, err := repo.ListMessages(t.Context(), messageTopicID, nil, nil, 30)
		require.ErrorIs(t, err, dbErr)
		require.Nil(t, messages)
	})
	t.Run("reactions", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		expectExistingTopic(mock)
		mock.ExpectQuery(listMessagesQuery).WithArgs(int64(7), nil, 30).
			WillReturnRows(newMessageRows().AddRow(10, time.Now(), false, "Message", nil, "", nil, nil, false, "", nil, "", nil)).
			RowsWillBeClosed()
		mock.ExpectQuery(listReactionsQuery).WithArgs("{10}", nil).WillReturnError(dbErr)
		mock.ExpectRollback()

		messages, err := repo.ListMessages(t.Context(), messageTopicID, nil, nil, 30)
		require.ErrorIs(t, err, dbErr)
		require.Nil(t, messages)
	})
}
