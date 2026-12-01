package reviews_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	reviewshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/reviews"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

type reviewsClient struct {
	created *reviewspb.CreateReviewRequest
}

func (client *reviewsClient) ListReviews(context.Context, int64, int, int) (*reviewspb.ListReviewsResponse, error) {
	return &reviewspb.ListReviewsResponse{Reviews: []*reviewspb.Review{}, Total: 0}, nil
}

func (client *reviewsClient) CreateReview(_ context.Context, userID, filmID int64, review *reviewspb.ReviewData) (*reviewspb.CreateReviewResponse, error) {
	client.created = &reviewspb.CreateReviewRequest{UserId: userID, FilmId: filmID, Review: review}
	return &reviewspb.CreateReviewResponse{Id: 12}, nil
}

func (client *reviewsClient) UpdateReview(context.Context, int64, int64, *reviewspb.ReviewData, int) (*reviewspb.UpdateReviewResponse, error) {
	return &reviewspb.UpdateReviewResponse{}, nil
}

func (client *reviewsClient) DeleteReview(context.Context, int64, int64) error {
	return nil
}

func TestCreateReviewUsesAuthenticatedUser(t *testing.T) {
	client := &reviewsClient{}
	handler, err := reviewshttp.NewHandler(client, testLogger(t))
	require.NoError(t, err)

	router := mux.NewRouter()
	router.HandleFunc("/api/films/{id}/reviews", handler.CreateReview).Methods(http.MethodPost)

	request := httptest.NewRequest(http.MethodPost, "/api/films/42/reviews", strings.NewReader(`{
		"title":"Обзор",
		"content":"Текст отзыва с достаточным количеством символов для проверки"
	}`))
	request = request.WithContext(middleware.ContextWithUserID(request.Context(), 7))
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusCreated, response.Code)
	require.JSONEq(t, `{"id":12}`, response.Body.String())
	require.EqualValues(t, 7, client.created.GetUserId())
	require.EqualValues(t, 42, client.created.GetFilmId())
}

func testLogger(t *testing.T) logger.Logger {
	t.Helper()
	appLogger, err := logger.NewLogger(&strings.Builder{}, logger.LogLevelDebug, "json")
	require.NoError(t, err)
	return appLogger
}
