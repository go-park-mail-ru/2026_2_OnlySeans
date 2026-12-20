package grpc

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type listDiscussionsUseCase interface {
	Run(context.Context, usecase.ListDiscussionsInput) (usecase.ListDiscussionsOutput, error)
}

type listMessagesUseCase interface {
	Run(context.Context, usecase.ListMessagesInput) (usecase.ListMessagesOutput, error)
}

type createMessageUseCase interface {
	Run(context.Context, usecase.CreateMessageInput) (domain.Message, error)
}

type Handler struct {
	pb.UnimplementedDiscussionsServiceServer
	listDiscussions listDiscussionsUseCase
	listMessages    listMessagesUseCase
	createMessage   createMessageUseCase
}

func NewHandler(listDiscussions listDiscussionsUseCase, listMessages listMessagesUseCase, createMessage createMessageUseCase) *Handler {
	return &Handler{
		listDiscussions: listDiscussions,
		listMessages:    listMessages,
		createMessage:   createMessage,
	}
}

func (h *Handler) ListDiscussions(ctx context.Context, req *pb.ListDiscussionsRequest) (*pb.ListDiscussionsResponse, error) {
	output, err := h.listDiscussions.Run(ctx, usecase.ListDiscussionsInput{
		FilmID: (*domain.FilmID)(req.FilmId),
		Limit:  req.Limit,
		Cursor: req.Cursor,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	response := &pb.ListDiscussionsResponse{
		Discussions: make([]*pb.Discussion, 0, len(output.Discussions)),
		NextCursor:  output.NextCursor,
	}
	for _, discussion := range output.Discussions {
		item := &pb.Discussion{
			DiscussionId: string(discussion.ID),
			Title:        discussion.Title,
			CreatedAt:    timestamppb.New(discussion.CreatedAt),
			FilmId:       (*int64)(discussion.FilmID),
		}
		item.Creator = toProtoCreator(discussion.Creator)
		response.Discussions = append(response.Discussions, item)
	}
	return response, nil
}

func (h *Handler) ListMessages(ctx context.Context, req *pb.ListMessagesRequest) (*pb.ListMessagesResponse, error) {
	output, err := h.listMessages.Run(ctx, usecase.ListMessagesInput{
		DiscussionID: domain.DiscussionID(req.GetDiscussionId()),
		BeforeID:     (*domain.MessageID)(req.BeforeId),
		Limit:        req.Limit,
		ViewerID:     (*domain.UserID)(req.ViewerId),
	})
	switch {
	case errors.Is(err, usecase.ErrInvalidDiscussionID), errors.Is(err, usecase.ErrInvalidBeforeID):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, repository.ErrDiscussionNotFound):
		return nil, status.Error(codes.NotFound, repository.ErrDiscussionNotFound.Error())
	case err != nil:
		return nil, rpcError(err)
	}

	response := &pb.ListMessagesResponse{
		Messages:     make([]*pb.DiscussionMessage, 0, len(output.Messages)),
		NextBeforeId: (*int64)(output.NextBeforeID),
	}
	for _, message := range output.Messages {
		response.Messages = append(response.Messages, toProtoMessage(message))
	}
	return response, nil
}

func (h *Handler) CreateMessage(ctx context.Context, req *pb.CreateMessageRequest) (*pb.CreateMessageResponse, error) {
	message, err := h.createMessage.Run(ctx, usecase.CreateMessageInput{
		DiscussionID: domain.DiscussionID(req.GetDiscussionId()),
		AuthorID:     domain.UserID(req.GetAuthorId()),
		Text:         req.GetText(),
		ReplyToID:    (*domain.MessageID)(req.ReplyToMessageId),
	})
	if err != nil {
		return nil, createMessageRPCError(err)
	}
	return &pb.CreateMessageResponse{Message: toProtoMessage(message)}, nil
}

func createMessageRPCError(err error) error {
	switch {
	case errors.Is(err, usecase.ErrInvalidDiscussionID),
		errors.Is(err, usecase.ErrInvalidAuthorID),
		errors.Is(err, usecase.ErrInvalidReplyToID),
		errors.Is(err, usecase.ErrEmptyMessageText),
		errors.Is(err, usecase.ErrInvalidMessageText),
		errors.Is(err, usecase.ErrMessageTooLong):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, repository.ErrDiscussionNotFound):
		return status.Error(codes.NotFound, repository.ErrDiscussionNotFound.Error())
	case errors.Is(err, repository.ErrReplyMessageNotFound):
		return status.Error(codes.NotFound, repository.ErrReplyMessageNotFound.Error())
	default:
		return rpcError(err)
	}
}

func toProtoMessage(message domain.Message) *pb.DiscussionMessage {
	item := &pb.DiscussionMessage{
		Id:        int64(message.ID),
		CreatedAt: timestamppb.New(message.CreatedAt),
		Deleted:   message.Deleted,
	}
	if message.Deleted {
		return item
	}
	item.Author = toProtoCreator(message.Author)
	item.Text = &message.Text
	if original := message.ReplyTo; original != nil {
		item.ReplyTo = &pb.ReplyPreview{Id: int64(original.ID), Deleted: original.Deleted}
		if !original.Deleted {
			item.ReplyTo.Author = toProtoCreator(original.Author)
			item.ReplyTo.Text = &original.Text
		}
	}
	for _, reaction := range message.Reactions {
		item.Reactions = append(item.Reactions, &pb.ReactionSummary{
			Emoji: reaction.Emoji, Count: reaction.Count, ReactedByViewer: reaction.ReactedByViewer,
		})
	}
	return item
}

func toProtoCreator(creator *domain.Creator) *pb.DiscussionCreator {
	if creator == nil {
		return nil
	}
	return &pb.DiscussionCreator{
		Id:             int64(creator.ID),
		Username:       creator.Username,
		AvatarFilename: creator.AvatarFilename,
	}
}
