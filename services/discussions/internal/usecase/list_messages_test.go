package usecase

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/stretchr/testify/require"
)

type messageRepositoryStub func(context.Context, domain.DiscussionID, *domain.MessageID, *domain.UserID, int) ([]domain.Message, error)

func (f messageRepositoryStub) ListMessages(ctx context.Context, id domain.DiscussionID, before *domain.MessageID, viewer *domain.UserID, limit int) ([]domain.Message, error) {
	return f(ctx, id, before, viewer, limit)
}

func (messageRepositoryStub) CreateMessage(context.Context, domain.DiscussionID, domain.UserID, string, *domain.MessageID) (domain.Message, error) {
	panic("unexpected CreateMessage call in ListMessages test")
}

const testTopicID domain.DiscussionID = "efd61648-2431-4949-9b88-311fd1592edc"

func TestListMessagesPagesNewestFirstAndReturnsChronologicalOrder(t *testing.T) {
	viewer := domain.UserID(42)
	limit := int32(2)
	dbMessages := []domain.Message{{ID: 14, Text: "latest"}, {ID: 12, Deleted: true}, {ID: 8, Text: "earliest"}}
	uc := NewListMessagesUseCase(messageRepositoryStub(func(_ context.Context, id domain.DiscussionID, before *domain.MessageID, viewerID *domain.UserID, fetchLimit int) ([]domain.Message, error) {
		require.Equal(t, testTopicID, id)
		require.Equal(t, &viewer, viewerID)
		require.Equal(t, 3, fetchLimit)
		if before == nil {
			return dbMessages, nil
		}
		require.Equal(t, domain.MessageID(12), *before)
		return dbMessages[2:], nil
	}), testutil.DiscardLogger(), metrics.New())

	input := ListMessagesInput{DiscussionID: "EFD61648-2431-4949-9B88-311FD1592EDC", Limit: &limit, ViewerID: &viewer}
	first, err := uc.Run(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, []domain.Message{dbMessages[1], dbMessages[0]}, first.Messages)
	require.NotNil(t, first.NextBeforeID)
	require.Equal(t, domain.MessageID(12), *first.NextBeforeID)

	input.BeforeID = first.NextBeforeID
	second, err := uc.Run(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, dbMessages[2:], second.Messages)
	require.Nil(t, second.NextBeforeID)
}

func TestListMessagesValidatesInputsAndRecordsOutcomes(t *testing.T) {
	appMetrics := metrics.New()
	repoErr := errors.New("repository failed")
	repoCalls := 0
	uc := NewListMessagesUseCase(messageRepositoryStub(func(_ context.Context, id domain.DiscussionID, before *domain.MessageID, viewer *domain.UserID, fetchLimit int) ([]domain.Message, error) {
		repoCalls++
		require.Equal(t, testTopicID, id)
		require.Nil(t, before)
		require.Nil(t, viewer)
		require.Equal(t, 31, fetchLimit)
		if repoCalls == 1 {
			return nil, nil
		}
		return nil, repoErr
	}), testutil.DiscardLogger(), appMetrics)

	invalidBefore := domain.MessageID(0)
	lowLimit, highLimit := int32(0), int32(101)
	for _, tc := range []struct {
		input ListMessagesInput
		err   error
	}{
		{ListMessagesInput{DiscussionID: "invalid"}, ErrInvalidDiscussionID},
		{ListMessagesInput{DiscussionID: testTopicID, BeforeID: &invalidBefore}, ErrInvalidBeforeID},
		{ListMessagesInput{DiscussionID: testTopicID, Limit: &lowLimit}, ErrInvalidLimit},
		{ListMessagesInput{DiscussionID: testTopicID, Limit: &highLimit}, ErrInvalidLimit},
	} {
		_, err := uc.Run(t.Context(), tc.input)
		require.ErrorIs(t, err, tc.err)
	}
	require.Zero(t, repoCalls)

	output, err := uc.Run(t.Context(), ListMessagesInput{DiscussionID: testTopicID})
	require.NoError(t, err)
	require.Equal(t, []domain.Message{}, output.Messages)
	require.Nil(t, output.NextBeforeID)
	_, err = uc.Run(t.Context(), ListMessagesInput{DiscussionID: testTopicID})
	require.ErrorIs(t, err, repoErr)

	response := httptest.NewRecorder()
	appMetrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Contains(t, response.Body.String(), `business_operations_total{operation="discussions.listMessages",outcome="success"} 1`)
	require.Contains(t, response.Body.String(), `business_operations_total{operation="discussions.listMessages",outcome="failure"} 5`)
}
