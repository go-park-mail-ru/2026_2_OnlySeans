package usecase

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
	"github.com/stretchr/testify/require"
)

type createMessageRepositoryStub struct {
	repository.MessageRepository
	create func(context.Context, domain.DiscussionID, domain.UserID, string, *domain.MessageID) (domain.Message, error)
}

func (s createMessageRepositoryStub) CreateMessage(ctx context.Context, id domain.DiscussionID, author domain.UserID, text string, replyTo *domain.MessageID) (domain.Message, error) {
	return s.create(ctx, id, author, text, replyTo)
}

func TestCreateMessageAccepts2048UnicodeCharacters(t *testing.T) {
	text := " " + strings.Repeat("я", 2046) + "\n"
	replyID := domain.MessageID(12)
	expected := domain.Message{ID: 13, Text: text, ReplyTo: &domain.ReplyPreview{ID: replyID}}
	uc := NewCreateMessageUseCase(createMessageRepositoryStub{
		create: func(_ context.Context, id domain.DiscussionID, author domain.UserID, actualText string, replyTo *domain.MessageID) (domain.Message, error) {
			require.Equal(t, testTopicID, id)
			require.Equal(t, domain.UserID(42), author)
			require.Equal(t, text, actualText)
			require.Equal(t, &replyID, replyTo)
			return expected, nil
		},
	}, testutil.DiscardLogger(), metrics.New())

	message, err := uc.Run(t.Context(), CreateMessageInput{
		DiscussionID: "EFD61648-2431-4949-9B88-311FD1592EDC",
		AuthorID:     42,
		Text:         text,
		ReplyToID:    &replyID,
	})
	require.NoError(t, err)
	require.Equal(t, expected, message)
}

func TestCreateMessageRejectsInvalidInputBeforeWriting(t *testing.T) {
	zeroReply := domain.MessageID(0)
	uc := NewCreateMessageUseCase(nil, testutil.DiscardLogger(), metrics.New())
	for _, tc := range []struct {
		name  string
		input CreateMessageInput
		err   error
	}{
		{"invalid UUID", CreateMessageInput{DiscussionID: "invalid", AuthorID: 42, Text: "hello"}, ErrInvalidDiscussionID},
		{"invalid author", CreateMessageInput{DiscussionID: testTopicID, Text: "hello"}, ErrInvalidAuthorID},
		{"invalid reply", CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: "hello", ReplyToID: &zeroReply}, ErrInvalidReplyToID},
		{"whitespace", CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: " \n\t\u2003"}, ErrEmptyMessageText},
		{"invalid UTF-8", CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: "\xff"}, ErrInvalidMessageText},
		{"null character", CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: "hello\x00"}, ErrInvalidMessageText},
		{"2049 Unicode characters", CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: strings.Repeat("я", 2049)}, ErrMessageTooLong},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message, err := uc.Run(t.Context(), tc.input)
			require.ErrorIs(t, err, tc.err)
			require.Zero(t, message)
		})
	}
}

func TestCreateMessagePropagatesRepositoryErrorsAndRecordsOutcomes(t *testing.T) {
	appMetrics := metrics.New()
	repositoryErrors := []error{repository.ErrDiscussionNotFound, repository.ErrReplyMessageNotFound, errors.New("database unavailable")}
	calls := 0
	uc := NewCreateMessageUseCase(createMessageRepositoryStub{
		create: func(_ context.Context, _ domain.DiscussionID, _ domain.UserID, text string, replyTo *domain.MessageID) (domain.Message, error) {
			calls++
			require.Nil(t, replyTo)
			if calls <= len(repositoryErrors) {
				return domain.Message{}, repositoryErrors[calls-1]
			}
			return domain.Message{ID: 15, Text: text}, nil
		},
	}, testutil.DiscardLogger(), appMetrics)
	input := CreateMessageInput{DiscussionID: testTopicID, AuthorID: 42, Text: "Hello"}

	for _, expectedErr := range repositoryErrors {
		message, err := uc.Run(t.Context(), input)
		require.ErrorIs(t, err, expectedErr)
		require.Zero(t, message)
	}
	message, err := uc.Run(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, domain.MessageID(15), message.ID)
	require.Equal(t, len(repositoryErrors)+1, calls)

	response := httptest.NewRecorder()
	appMetrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Contains(t, response.Body.String(), `business_operations_total{operation="discussions.createMessage",outcome="success"} 1`)
	require.Contains(t, response.Body.String(), `business_operations_total{operation="discussions.createMessage",outcome="failure"} 3`)
}
