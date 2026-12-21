package reviewsgrpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

const (
	opListThreads             = "list_threads"
	opListMessages            = "list_messages"
	opPhotos                  = "photos"
	opCreateThread            = "create_thread"
	opReply                   = "reply"
	opToggleLike              = "toggle_like"
	opToggleReaction          = "toggle_reaction"
	opEditMessage             = "edit_message"
	opDeleteMessage           = "delete_message"
	discussionOperationFailed = "discussion operation failed"
)

type DiscussionHandler struct {
	pb.UnimplementedDiscussionsServer
	operations *usecase.Discussions
	appLogger  logger.Logger
}

func NewDiscussionHandler(operations *usecase.Discussions, appLogger logger.Logger) *DiscussionHandler {
	return &DiscussionHandler{
		operations: operations,
		appLogger:  appLogger,
	}
}

var discussionErrorCodes = map[error]codes.Code{
	domain.ErrDiscussionInvalid: codes.InvalidArgument,
	domain.ErrDiscussionPhoto:   codes.InvalidArgument,
	domain.ErrEmptyMessage:      codes.InvalidArgument,
	domain.ErrDiscussionMissing: codes.NotFound,
	domain.ErrReactionLimit:     codes.FailedPrecondition,
	domain.ErrMessageOwner:      codes.PermissionDenied,
	domain.ErrDiscussionClosed:  codes.PermissionDenied,
	domain.ErrUnauthorized:      codes.Unauthenticated,
}

func (h *DiscussionHandler) discussionRPCError(ctx context.Context, operation string, err error) error {
	var cleanup *pgutil.CleanupError
	if errors.As(err, &cleanup) {
		h.appLogger.ErrorContext(ctx, "discussion cleanup failed", map[string]any{
			logger.FieldOperation: operation,
			logger.FieldError:     err,
		})

		return status.Error(codes.Internal, discussionOperationFailed)
	}

	for cause, code := range discussionErrorCodes {
		if errors.Is(err, cause) {
			return status.Error(code, cause.Error())
		}
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}

	h.appLogger.ErrorContext(ctx, discussionOperationFailed, map[string]any{
		logger.FieldOperation: operation,
		logger.FieldError:     err,
	})

	return status.Error(codes.Internal, discussionOperationFailed)
}

func (h *DiscussionHandler) ListThreads(ctx context.Context, p *pb.DiscussionPage) (*pb.DiscussionRows, error) {
	rows, err := h.operations.ListThreads(ctx, p.After, p.FilmId, p.ViewerId)
	if err != nil {
		return nil, h.discussionRPCError(ctx, opListThreads, err)
	}

	return &pb.DiscussionRows{
		JsonRows: rows,
	}, nil
}

func (h *DiscussionHandler) ListMessages(ctx context.Context, p *pb.DiscussionPage) (*pb.DiscussionRows, error) {
	rows, err := h.operations.ListMessages(ctx, domain.MessagePage{
		ThreadID:  p.ThreadId,
		After:     p.After,
		Before:    p.Before,
		Limit:     p.Limit,
		MessageID: p.MessageId,
	})
	if err != nil {
		return nil, h.discussionRPCError(ctx, opListMessages, err)
	}

	return &pb.DiscussionRows{
		JsonRows: rows,
	}, nil
}

func (h *DiscussionHandler) Photos(ctx context.Context, p *pb.DiscussionTarget) (*pb.DiscussionPhotos, error) {
	images, err := h.operations.Photos(ctx, p.Id)
	if err != nil {
		return nil, h.discussionRPCError(ctx, opPhotos, err)
	}

	return &pb.DiscussionPhotos{
		Images: images,
	}, nil
}

func discussionPost(p *pb.DiscussionPost) domain.DiscussionPost {
	return domain.DiscussionPost{
		UserID:   p.UserId,
		ThreadID: p.ThreadId,
		FilmID:   p.FilmId,
		QuoteID:  p.QuoteId,
		Text:     p.Text,
		Topic:    p.Topic,
		Images:   p.Images,
	}
}

func discussionTarget(p *pb.DiscussionTarget) domain.DiscussionTarget {
	return domain.DiscussionTarget{
		ID:     p.Id,
		UserID: p.UserId,
		Emoji:  p.Emoji,
	}
}

func (h *DiscussionHandler) mutationResponse(ctx context.Context, operation string, id, threadID int64, err error) (*pb.DiscussionID, error) {
	if err != nil {
		return nil, h.discussionRPCError(ctx, operation, err)
	}

	return &pb.DiscussionID{
		Id:       id,
		ThreadId: threadID,
	}, nil
}

func (h *DiscussionHandler) CreateThread(ctx context.Context, p *pb.DiscussionPost) (*pb.DiscussionID, error) {
	id, err := h.operations.CreateThread(ctx, discussionPost(p))
	return h.mutationResponse(ctx, opCreateThread, id, id, err)
}

func (h *DiscussionHandler) Reply(ctx context.Context, p *pb.DiscussionPost) (*pb.DiscussionID, error) {
	id, err := h.operations.Reply(ctx, discussionPost(p))
	return h.mutationResponse(ctx, opReply, id, p.GetThreadId(), err)
}

func (h *DiscussionHandler) ToggleLike(ctx context.Context, p *pb.DiscussionTarget) (*pb.DiscussionID, error) {
	id, err := h.operations.ToggleLike(ctx, discussionTarget(p))
	return h.mutationResponse(ctx, opToggleLike, id, id, err)
}

func (h *DiscussionHandler) ToggleReaction(ctx context.Context, p *pb.DiscussionTarget) (*pb.DiscussionID, error) {
	threadID, err := h.operations.ToggleReaction(ctx, discussionTarget(p))
	return h.mutationResponse(ctx, opToggleReaction, p.GetId(), threadID, err)
}

func (h *DiscussionHandler) EditMessage(ctx context.Context, p *pb.DiscussionEdit) (*pb.DiscussionID, error) {
	threadID, err := h.operations.EditMessage(ctx, domain.DiscussionEdit{
		ID:     p.Id,
		UserID: p.UserId,
		Text:   p.Text,
	})

	return h.mutationResponse(ctx, opEditMessage, p.GetId(), threadID, err)
}

func (h *DiscussionHandler) DeleteMessage(ctx context.Context, p *pb.DiscussionTarget) (*pb.DiscussionID, error) {
	threadID, err := h.operations.DeleteMessage(ctx, discussionTarget(p))
	return h.mutationResponse(ctx, opDeleteMessage, p.GetId(), threadID, err)
}
