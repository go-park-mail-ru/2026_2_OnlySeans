package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type listDiscussionsFunc func(usecase.ListDiscussionsInput) (usecase.ListDiscussionsOutput, error)

func (f listDiscussionsFunc) Run(_ context.Context, input usecase.ListDiscussionsInput) (usecase.ListDiscussionsOutput, error) {
	return f(input)
}

type listMessagesFunc func(usecase.ListMessagesInput) (usecase.ListMessagesOutput, error)

func (f listMessagesFunc) Run(_ context.Context, input usecase.ListMessagesInput) (usecase.ListMessagesOutput, error) {
	return f(input)
}

type createMessageFunc func(usecase.CreateMessageInput) (domain.Message, error)

func (f createMessageFunc) Run(_ context.Context, input usecase.CreateMessageInput) (domain.Message, error) {
	return f(input)
}

func TestListDiscussionsMapsProtoFields(t *testing.T) {
	created := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	filmID := domain.FilmID(7)
	handler := NewHandler(listDiscussionsFunc(func(input usecase.ListDiscussionsInput) (usecase.ListDiscussionsOutput, error) {
		require.Equal(t, &filmID, input.FilmID)
		require.Equal(t, proto.Int32(2), input.Limit)
		require.Equal(t, proto.String("cursor"), input.Cursor)
		return usecase.ListDiscussionsOutput{
			Discussions: []domain.Discussion{
				{ID: "film-topic", Title: "Film topic", CreatedAt: created, FilmID: &filmID,
					Creator: &domain.Creator{ID: 42, Username: "reader", AvatarFilename: proto.String("avatar.png")}},
				{ID: "general", Title: "General", CreatedAt: created},
			},
			NextCursor: proto.String("next"),
		}, nil
	}), nil, nil)

	response, err := handler.ListDiscussions(t.Context(), &pb.ListDiscussionsRequest{
		FilmId: proto.Int64(7), Limit: proto.Int32(2), Cursor: proto.String("cursor"),
	})
	require.NoError(t, err)
	require.Equal(t, proto.String("next"), response.NextCursor)
	require.Len(t, response.Discussions, 2)
	item := response.Discussions[0]
	require.Equal(t, "film-topic", item.DiscussionId)
	require.Equal(t, "Film topic", item.Title)
	require.Equal(t, created, item.CreatedAt.AsTime())
	require.Equal(t, proto.Int64(7), item.FilmId)
	require.Equal(t, int64(42), item.Creator.GetId())
	require.Equal(t, "reader", item.Creator.GetUsername())
	require.Equal(t, proto.String("avatar.png"), item.Creator.AvatarFilename)
	require.Nil(t, response.Discussions[1].FilmId)
	require.Nil(t, response.Discussions[1].Creator)
}

func TestListMessagesMapsHistoryAndRedactsDeletedContent(t *testing.T) {
	created := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	author := &domain.Creator{ID: 42, Username: "reader"}
	before, viewer, next := domain.MessageID(12), domain.UserID(42), domain.MessageID(10)
	handler := NewHandler(nil, listMessagesFunc(func(input usecase.ListMessagesInput) (usecase.ListMessagesOutput, error) {
		require.Equal(t, domain.DiscussionID("topic"), input.DiscussionID)
		require.Equal(t, &before, input.BeforeID)
		require.Equal(t, &viewer, input.ViewerID)
		require.Equal(t, proto.Int32(2), input.Limit)
		return usecase.ListMessagesOutput{
			NextBeforeID: &next,
			Messages: []domain.Message{
				{ID: 10, Author: author, Text: "hidden", CreatedAt: created, Deleted: true,
					ReplyTo: &domain.ReplyPreview{ID: 8}, Reactions: []domain.ReactionSummary{{Emoji: "like", Count: 1}}},
				{ID: 11, Author: author, Text: "reply", CreatedAt: created,
					ReplyTo:   &domain.ReplyPreview{ID: 10, Author: author, Text: "hidden", Deleted: true},
					Reactions: []domain.ReactionSummary{{Emoji: "like", Count: 2, ReactedByViewer: true}}},
			},
		}, nil
	}), nil)

	response, err := handler.ListMessages(t.Context(), &pb.ListMessagesRequest{
		DiscussionId: "topic", BeforeId: proto.Int64(12), ViewerId: proto.Int64(42), Limit: proto.Int32(2),
	})
	require.NoError(t, err)
	require.Equal(t, proto.Int64(10), response.NextBeforeId)
	require.Len(t, response.Messages, 2)
	deleted, reply := response.Messages[0], response.Messages[1]
	require.Equal(t, int64(10), deleted.Id)
	require.True(t, deleted.Deleted)
	require.Nil(t, deleted.Author)
	require.Nil(t, deleted.Text)
	require.Nil(t, deleted.ReplyTo)
	require.Empty(t, deleted.Reactions)
	require.Equal(t, int64(11), reply.Id)
	require.Equal(t, created, reply.CreatedAt.AsTime())
	require.Equal(t, "reply", reply.GetText())
	require.Equal(t, int64(42), reply.Author.GetId())
	require.Equal(t, int64(10), reply.ReplyTo.Id)
	require.True(t, reply.ReplyTo.Deleted)
	require.Nil(t, reply.ReplyTo.Author)
	require.Nil(t, reply.ReplyTo.Text)
	require.Len(t, reply.Reactions, 1)
	require.Equal(t, "like", reply.Reactions[0].Emoji)
	require.Equal(t, int64(2), reply.Reactions[0].Count)
	require.True(t, reply.Reactions[0].ReactedByViewer)
}

func TestDiscussionRPCStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{usecase.ErrInvalidLimit, codes.InvalidArgument},
		{usecase.ErrInvalidCursor, codes.InvalidArgument},
		{usecase.ErrInvalidDiscussionID, codes.InvalidArgument},
		{usecase.ErrInvalidBeforeID, codes.InvalidArgument},
		{domain.ErrInvalidFilmID, codes.InvalidArgument},
		{domain.ErrFilmNotFound, codes.NotFound},
		{repository.ErrDiscussionNotFound, codes.NotFound},
		{context.Canceled, codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{errors.New("private failure"), codes.Internal},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			var err error
			switch tc.err {
			case usecase.ErrInvalidDiscussionID, usecase.ErrInvalidBeforeID, repository.ErrDiscussionNotFound:
				handler := NewHandler(nil, listMessagesFunc(func(usecase.ListMessagesInput) (usecase.ListMessagesOutput, error) {
					return usecase.ListMessagesOutput{}, tc.err
				}), nil)
				_, err = handler.ListMessages(t.Context(), &pb.ListMessagesRequest{})
			default:
				handler := NewHandler(listDiscussionsFunc(func(usecase.ListDiscussionsInput) (usecase.ListDiscussionsOutput, error) {
					return usecase.ListDiscussionsOutput{}, tc.err
				}), nil, nil)
				_, err = handler.ListDiscussions(t.Context(), &pb.ListDiscussionsRequest{})
			}
			require.Equal(t, tc.code, status.Code(err))
			if tc.code == codes.Internal {
				require.NotContains(t, status.Convert(err).Message(), tc.err.Error())
			}
		})
	}
}

func TestCreateMessageMapsRequestAndReturnsSavedMessage(t *testing.T) {
	created := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	replyID := domain.MessageID(10)
	handler := NewHandler(nil, nil, createMessageFunc(func(input usecase.CreateMessageInput) (domain.Message, error) {
		require.Equal(t, usecase.CreateMessageInput{
			DiscussionID: "topic",
			AuthorID:     42,
			Text:         "Reply",
			ReplyToID:    &replyID,
		}, input)
		return domain.Message{
			ID: 11, Text: "Reply", CreatedAt: created,
			Author:  &domain.Creator{ID: 42, Username: "reader"},
			ReplyTo: &domain.ReplyPreview{ID: replyID, Deleted: true},
		}, nil
	}))

	response, err := handler.CreateMessage(t.Context(), &pb.CreateMessageRequest{
		DiscussionId: "topic", AuthorId: 42, Text: "Reply", ReplyToMessageId: proto.Int64(10),
	})
	require.NoError(t, err)
	saved := response.GetMessage()
	require.Equal(t, int64(11), saved.GetId())
	require.Equal(t, "Reply", saved.GetText())
	require.Equal(t, created, saved.GetCreatedAt().AsTime())
	require.Equal(t, int64(42), saved.GetAuthor().GetId())
	require.Equal(t, int64(10), saved.GetReplyTo().GetId())
	require.True(t, saved.GetReplyTo().GetDeleted())
}

func TestCreateMessageRPCStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{usecase.ErrInvalidDiscussionID, codes.InvalidArgument},
		{usecase.ErrInvalidAuthorID, codes.InvalidArgument},
		{usecase.ErrInvalidReplyToID, codes.InvalidArgument},
		{usecase.ErrEmptyMessageText, codes.InvalidArgument},
		{usecase.ErrInvalidMessageText, codes.InvalidArgument},
		{usecase.ErrMessageTooLong, codes.InvalidArgument},
		{repository.ErrDiscussionNotFound, codes.NotFound},
		{repository.ErrReplyMessageNotFound, codes.NotFound},
		{context.DeadlineExceeded, codes.DeadlineExceeded},
		{errors.New("private failure"), codes.Internal},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			handler := NewHandler(nil, nil, createMessageFunc(func(input usecase.CreateMessageInput) (domain.Message, error) {
				require.Nil(t, input.ReplyToID)
				return domain.Message{}, tc.err
			}))

			response, err := handler.CreateMessage(t.Context(), &pb.CreateMessageRequest{})
			require.Nil(t, response)
			require.Equal(t, tc.code, status.Code(err))
			if tc.code == codes.Internal {
				require.NotContains(t, status.Convert(err).Message(), tc.err.Error())
			}
		})
	}
}
