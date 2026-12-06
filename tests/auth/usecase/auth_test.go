package usecase_test

import (
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/coverage-tests/mocks"
	usecase "github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/usecase"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

func TestLoginTrimsEmailBeforeLookup(t *testing.T) {
	tests := []struct {
		name        string
		email       string
		lookupEmail string
	}{
		{
			name:        "mixed case",
			email:       "Mixed@example.test",
			lookupEmail: "Mixed@example.test",
		},
		{
			name:        "lower case",
			email:       "reader@example.test",
			lookupEmail: "reader@example.test",
		},
		{
			name:        "upper case",
			email:       "READER@EXAMPLE.TEST",
			lookupEmail: "READER@EXAMPLE.TEST",
		},
		{
			name:        "surrounding whitespace",
			email:       "  Mixed@example.test\t",
			lookupEmail: "Mixed@example.test",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			users := mocks.NewMockUserClient(ctrl)
			verifier := mocks.NewMockPasswordVerifier(ctrl)
			sessions := mocks.NewMockSessionUseCase(ctrl)
			user := domain.User{
				ID:           7,
				Role:         accountrole.Reader,
				PasswordHash: "stored hash",
			}
			session := domain.Session{
				ID:     uuid.New(),
				UserID: user.ID,
				Role:   user.Role,
			}

			gomock.InOrder(
				users.EXPECT().GetUserByEmail(t.Context(), tt.lookupEmail).Return(user, nil),
				verifier.EXPECT().Verify("Password1", "stored hash").Return(nil),
				sessions.EXPECT().Create(t.Context(), user.ID, user.Role).Return(session, nil),
			)

			uc := usecase.NewAuthUseCase(users, sessions, verifier, metrics.New())

			got, err := uc.Login(t.Context(), tt.email, "Password1")
			require.NoError(t, err)
			require.Equal(t, &session, got)
		})
	}
}
