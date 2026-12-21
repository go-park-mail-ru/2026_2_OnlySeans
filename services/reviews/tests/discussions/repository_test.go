package discussions_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/discussion"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func discussionServer(t *testing.T) (*reviewsgrpc.DiscussionHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, m, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		m.ExpectClose()
		require.NoError(t, db.Close())
		require.NoError(t, m.ExpectationsWereMet())
	})

	repo := repository.NewDiscussionRepo(db)

	return reviewsgrpc.NewDiscussionHandler(usecase.NewDiscussions(repo), testutil.DiscardLogger()), m
}

func TestDiscussionReads(t *testing.T) {
	s, m := discussionServer(t)
	ctx := context.Background()
	page := &pb.DiscussionPage{
		After:    2,
		FilmId:   3,
		ViewerId: 4,
		ThreadId: 7,
	}

	m.ExpectQuery("FROM film_discussion d").WithArgs(2, 3, 4, 100).WillReturnRows(
		sqlmock.NewRows([]string{"thread"}).AddRow(`{"id":"7"}`)).RowsWillBeClosed()

	threads, err := s.ListThreads(ctx, page)
	require.NoError(t, err)
	require.Equal(t, [][]byte{[]byte(`{"id":"7"}`)}, threads.JsonRows)

	m.ExpectQuery("WHERE m.id >").WithArgs(2, 7, 100).WillReturnRows(
		sqlmock.NewRows([]string{"message"}).AddRow("first").AddRow("second")).RowsWillBeClosed()

	messages, err := s.ListMessages(ctx, page)
	require.NoError(t, err)
	require.Equal(t, [][]byte{[]byte("first"), []byte("second")}, messages.JsonRows)

	target := &pb.DiscussionTarget{
		Id: 9,
	}

	m.ExpectQuery("SELECT p.content").WithArgs(9).WillReturnRows(
		sqlmock.NewRows([]string{"photo"}).AddRow([]byte{1, 2}).AddRow([]byte{3}))

	photos, err := s.Photos(ctx, target)
	require.NoError(t, err)
	require.Equal(t, [][]byte{{1, 2}, {3}}, photos.Images)
	m.ExpectQuery("SELECT p.content").WithArgs(9).WillReturnRows(sqlmock.NewRows([]string{"photo"}))

	_, err = s.Photos(ctx, target)
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestDiscussionReadErrors(t *testing.T) {
	s, m := discussionServer(t)
	ctx := context.Background()
	_, err := s.ListThreads(ctx, &pb.DiscussionPage{
		After: -1,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.ListMessages(ctx, &pb.DiscussionPage{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.Photos(ctx, &pb.DiscussionTarget{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	m.ExpectQuery("FROM film_discussion d").WillReturnError(context.DeadlineExceeded)

	_, err = s.ListThreads(ctx, &pb.DiscussionPage{})
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	m.ExpectQuery("WHERE m.id >").WillReturnRows(sqlmock.NewRows([]string{"message"}).AddRow("partial").RowError(0, errors.New("private db failure")))

	rows, err := s.ListMessages(ctx, &pb.DiscussionPage{
		ThreadId: 1,
	})
	require.Nil(t, rows)
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "private db failure")
	m.ExpectQuery("SELECT p.content").WillReturnRows(sqlmock.NewRows([]string{"a", "b"}).AddRow(1, 2))

	_, err = s.Photos(ctx, &pb.DiscussionTarget{
		Id: 1,
	})
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestThreadAndQuotedReply(t *testing.T) {
	s, m := discussionServer(t)
	ctx := context.Background()

	m.ExpectBegin()
	m.ExpectQuery("INSERT INTO film_discussion").WithArgs(3, "Тема").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	m.ExpectQuery("INSERT INTO discussion_message").WithArgs(7, 4, "Начало", 0).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	m.ExpectCommit()

	thread, err := s.CreateThread(ctx, &pb.DiscussionPost{
		FilmId: 3,
		UserId: 4,
		Topic:  " Тема ",
		Text:   " Начало ",
	})
	require.NoError(t, err)
	require.Equal(t, int64(7), thread.Id)

	image := []byte("\x89PNG\r\n\x1a\n")

	m.ExpectBegin()
	m.ExpectQuery("SELECT is_closed").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"closed"}).AddRow(false))
	m.ExpectQuery("SELECT id FROM discussion_message").WithArgs(9, 7).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
	m.ExpectQuery("INSERT INTO discussion_message").WithArgs(7, 5, "Ответ", 9).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
	m.ExpectExec("INSERT INTO discussion_photo").WithArgs(10, 0, image).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectCommit()

	reply, err := s.Reply(ctx, &pb.DiscussionPost{
		ThreadId: 7,
		UserId:   5,
		QuoteId:  9,
		Text:     " Ответ ",
		Images:   [][]byte{image},
	})
	require.NoError(t, err)
	require.Equal(t, int64(10), reply.Id)
}

func TestReplyRollback(t *testing.T) {
	s, m := discussionServer(t)
	ctx := context.Background()
	post := &pb.DiscussionPost{
		UserId:   4,
		ThreadId: 7,
		Text:     "Привет",
		QuoteId:  9,
	}

	m.ExpectBegin()
	m.ExpectQuery("SELECT is_closed").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"closed"}).AddRow(true))
	m.ExpectRollback()

	_, err := s.Reply(ctx, post)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	m.ExpectBegin()
	m.ExpectQuery("SELECT is_closed").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"closed"}).AddRow(false))
	m.ExpectQuery("SELECT id FROM discussion_message").WithArgs(9, 7).WillReturnError(sql.ErrNoRows)
	m.ExpectRollback()

	_, err = s.Reply(ctx, post)
	require.Equal(t, codes.NotFound, status.Code(err))

	m.ExpectBegin()
	m.ExpectQuery("SELECT is_closed").WillReturnRows(sqlmock.NewRows([]string{"closed"}).AddRow(false))
	m.ExpectQuery("INSERT INTO discussion_message").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(12))
	m.ExpectExec("INSERT INTO discussion_photo").WillReturnError(errors.New("disk full"))
	m.ExpectRollback()

	result, err := s.Reply(ctx, &pb.DiscussionPost{
		ThreadId: 7,
		UserId:   4,
		Images:   [][]byte{[]byte("GIF89a")},
	})
	require.Nil(t, result)
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestThreadLike(t *testing.T) {
	s, m := discussionServer(t)
	target := &pb.DiscussionTarget{
		Id:     7,
		UserId: 4,
	}

	for _, locked := range []bool{false, true} {
		m.ExpectBegin()
		m.ExpectQuery("SELECT is_closed").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"closed"}).AddRow(locked))

		if locked {
			m.ExpectRollback()
		} else {
			m.ExpectExec("INSERT INTO discussion_like").WithArgs(7, 4).WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectCommit()
		}

		id, err := s.ToggleLike(context.Background(), target)
		if locked {
			require.Equal(t, codes.PermissionDenied, status.Code(err))
		} else {
			require.NoError(t, err)
			require.Equal(t, target.Id, id.Id)
		}
	}
}

func TestReactionAtLimit(t *testing.T) {
	s, m := discussionServer(t)
	target := &pb.DiscussionTarget{
		Id:     8,
		UserId: 4,
		Emoji:  "👍",
	}

	for _, tc := range []struct {
		name   string
		remove bool
		count  int
		code   codes.Code
	}{
		{"add last allowed", false, discussion.ReactionLimit - 1, codes.OK},
		{"reject extra", false, discussion.ReactionLimit, codes.FailedPrecondition},
		{"allow removal even at limit", true, discussion.ReactionLimit, codes.OK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m.ExpectBegin()
			m.ExpectQuery("SELECT d.is_closed").WithArgs(8).WillReturnRows(sqlmock.NewRows([]string{"closed", "thread"}).AddRow(false, 7))

			rows := sqlmock.NewRows([]string{"removed"})
			if tc.remove {
				rows.AddRow(1)
			}

			m.ExpectQuery("DELETE FROM discussion_reaction").WithArgs(8, 4, "👍").WillReturnRows(rows)

			if !tc.remove {
				m.ExpectQuery("SELECT count").WithArgs(8, 4).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.count))

				if tc.code == codes.OK {
					m.ExpectExec("INSERT INTO discussion_reaction").WithArgs(8, 4, "👍").WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}

			if tc.code == codes.OK {
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}

			id, err := s.ToggleReaction(context.Background(), target)
			require.Equal(t, tc.code, status.Code(err))

			if err == nil {
				require.Equal(t, target.Id, id.Id)
				require.Equal(t, int64(7), id.ThreadId)
			}
		})
	}
}

func TestEditPermissionsAndCaption(t *testing.T) {
	for _, tc := range []struct {
		name          string
		owner         int
		closed, photo bool
		text          string
		code          codes.Code
	}{
		{"foreign message", 5, false, false, "edit", codes.PermissionDenied},
		{"closed", 4, true, false, "edit", codes.PermissionDenied},
		{"empty", 4, false, false, "", codes.InvalidArgument},
		{"clear caption", 4, false, true, "", codes.OK},
		{"trim text", 4, false, false, "новый текст", codes.OK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, m := discussionServer(t)
			m.ExpectBegin()
			m.ExpectQuery("SELECT m.account_id, d.is_closed").WithArgs(8).WillReturnRows(sqlmock.NewRows([]string{"author", "closed", "photo", "thread"}).AddRow(tc.owner, tc.closed, tc.photo, 7))

			if tc.code == codes.OK {
				m.ExpectExec("UPDATE discussion_message SET message_text").WithArgs(8, tc.text).WillReturnResult(sqlmock.NewResult(0, 1))
				m.ExpectCommit()
			} else {
				m.ExpectRollback()
			}

			id, err := s.EditMessage(context.Background(), &pb.DiscussionEdit{
				Id:     8,
				UserId: 4,
				Text:   " " + tc.text + " ",
			})
			require.Equal(t, tc.code, status.Code(err))

			if err == nil {
				require.Equal(t, int64(8), id.Id)
				require.Equal(t, int64(7), id.ThreadId)
			}
		})
	}
}

func TestDeleteMessageCleansAttachmentsAtomically(t *testing.T) {
	s, m := discussionServer(t)
	ctx := context.Background()
	target := &pb.DiscussionTarget{
		Id:     8,
		UserId: 4,
	}

	m.ExpectBegin()
	m.ExpectQuery("SELECT account_id").WithArgs(8).WillReturnRows(sqlmock.NewRows([]string{"owner", "thread"}).AddRow(5, 7))
	m.ExpectRollback()

	_, err := s.DeleteMessage(ctx, target)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	m.ExpectBegin()
	m.ExpectQuery("SELECT account_id").WithArgs(8).WillReturnRows(sqlmock.NewRows([]string{"owner", "thread"}).AddRow(4, 7))
	m.ExpectExec("UPDATE discussion_message SET deleted_at").WithArgs(8, 4).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec("DELETE FROM discussion_reaction").WithArgs(8).WillReturnResult(sqlmock.NewResult(0, 2))
	m.ExpectExec("DELETE FROM discussion_photo").WithArgs(8).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectCommit()

	id, err := s.DeleteMessage(ctx, target)
	require.NoError(t, err)
	require.Equal(t, target.Id, id.Id)
	require.Equal(t, int64(7), id.ThreadId)
}
