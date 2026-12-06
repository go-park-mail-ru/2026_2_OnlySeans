package reviews_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

func TestGRPCHandlerCreateAndList(t *testing.T) {
	operations, err := usecase.NewOperations(repository.NewInMemoryReviewRepo(), filmRepository{}, newReviewsTestLogger())
	require.NoError(t, err)

	handler, err := reviewsgrpc.NewHandler(operations)
	require.NoError(t, err)

	created, err := handler.CreateReview(t.Context(), &reviewspb.CreateReviewRequest{
		FilmId: 1,
		UserId: 7,
		Review: &reviewspb.ReviewData{Title: validTitle, Content: validContent},
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, created.GetId())

	page, err := handler.ListReviews(t.Context(), &reviewspb.ListReviewsRequest{FilmId: 1})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.GetTotal())
	require.Len(t, page.GetReviews(), 1)
}

func TestGRPCHandlerRejectsInvalidFilmID(t *testing.T) {
	operations, err := usecase.NewOperations(repository.NewInMemoryReviewRepo(), filmRepository{}, newReviewsTestLogger())
	require.NoError(t, err)
	handler, err := reviewsgrpc.NewHandler(operations)
	require.NoError(t, err)

	_, err = handler.ListReviews(t.Context(), &reviewspb.ListReviewsRequest{FilmId: 0})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
