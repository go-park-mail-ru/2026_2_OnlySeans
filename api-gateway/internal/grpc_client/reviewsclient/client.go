package reviewsclient

import (
	"context"

	"google.golang.org/grpc"

	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

type Client interface {
	ListReviews(context.Context, int64, int, int) (*reviewspb.ListReviewsResponse, error)
	CreateReview(context.Context, int64, int64, *reviewspb.ReviewData) (*reviewspb.CreateReviewResponse, error)
	UpdateReview(context.Context, int64, int64, *reviewspb.ReviewData, int) (*reviewspb.UpdateReviewResponse, error)
	DeleteReview(context.Context, int64, int64) error
}

type client struct {
	grpc reviewspb.ReviewsServiceClient
}

func New(grpcClient reviewspb.ReviewsServiceClient) Client {
	return &client{grpc: grpcClient}
}

func (c *client) ListReviews(ctx context.Context, filmID int64, limit, offset int) (*reviewspb.ListReviewsResponse, error) {
	const maxReceiveMessageSize = 10 << 20

	response, err := c.grpc.ListReviews(ctx, &reviewspb.ListReviewsRequest{
		FilmId: filmID,
		Limit:  int32(limit),
		Offset: int64(offset),
	}, grpc.MaxCallRecvMsgSize(maxReceiveMessageSize))
	if err != nil {
		return nil, fromGRPCError(err)
	}

	return response, nil
}

func (c *client) CreateReview(ctx context.Context, userID, filmID int64, review *reviewspb.ReviewData) (*reviewspb.CreateReviewResponse, error) {
	response, err := c.grpc.CreateReview(ctx, &reviewspb.CreateReviewRequest{
		FilmId: filmID,
		UserId: userID,
		Review: review,
	})
	if err != nil {
		return nil, fromGRPCError(err)
	}

	return response, nil
}

func (c *client) UpdateReview(ctx context.Context, userID, reviewID int64, review *reviewspb.ReviewData, version int) (*reviewspb.UpdateReviewResponse, error) {
	response, err := c.grpc.UpdateReview(ctx, &reviewspb.UpdateReviewRequest{
		ReviewId: reviewID,
		UserId:   userID,
		Review:   review,
		Version:  int64(version),
	})
	if err != nil {
		return nil, fromGRPCError(err)
	}

	return response, nil
}

func (c *client) DeleteReview(ctx context.Context, userID, reviewID int64) error {
	_, err := c.grpc.DeleteReview(ctx, &reviewspb.DeleteReviewRequest{ReviewId: reviewID, UserId: userID})
	return fromGRPCError(err)
}
