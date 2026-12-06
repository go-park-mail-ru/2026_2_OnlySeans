package usecase_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/coverage-tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/auth/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/accountrole"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
)

func TestAuthBusinessMetrics(t *testing.T) {
	ctx := t.Context()
	ctrl := gomock.NewController(t)
	users := mocks.NewMockUserClient(ctrl)
	sessions := mocks.NewMockSessionUseCase(ctrl)
	verifier := mocks.NewMockPasswordVerifier(ctrl)
	recorder := metrics.New()
	uc := usecase.NewAuthUseCase(users, sessions, verifier, recorder)
	session := domain.Session{ID: uuid.New(), UserID: 7, Role: accountrole.Reader}
	backendErr := errors.New("backend unavailable")

	users.EXPECT().GetUserByEmail(ctx, "reader@example.com").Return(domain.User{
		ID: session.UserID, Role: accountrole.Reader, PasswordHash: "hash",
	}, nil)
	verifier.EXPECT().Verify("Password1", "hash").Return(nil)
	sessions.EXPECT().Create(ctx, session.UserID, session.Role).Return(session, nil).Times(2)

	_, err := uc.Login(ctx, "reader@example.com", "Password1")
	require.NoError(t, err)
	_, err = uc.Login(ctx, "invalid-email", "Password1")
	require.Error(t, err)
	_, err = uc.IssueSession(ctx, int64(session.UserID), session.Role)
	require.NoError(t, err)
	sessions.EXPECT().Create(ctx, session.UserID, session.Role).Return(domain.Session{}, backendErr)
	_, err = uc.IssueSession(ctx, int64(session.UserID), session.Role)
	require.ErrorIs(t, err, backendErr)

	gomock.InOrder(
		sessions.EXPECT().Check(ctx, session.ID).Return(session, nil),
		sessions.EXPECT().Check(ctx, session.ID).Return(domain.Session{}, backendErr),
		sessions.EXPECT().Delete(ctx, session.ID).Return(nil),
		sessions.EXPECT().Delete(ctx, session.ID).Return(backendErr),
	)
	_, err = uc.CheckSession(ctx, session.ID)
	require.NoError(t, err)
	_, err = uc.CheckSession(ctx, session.ID)
	require.ErrorIs(t, err, backendErr)
	require.NoError(t, uc.Logout(ctx, session.ID))
	require.ErrorIs(t, uc.Logout(ctx, session.ID), backendErr)

	response := httptest.NewRecorder()
	recorder.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, response.Code)
	lines := strings.Split(response.Body.String(), "\n")
	for _, operation := range []string{"auth.login", "auth.issueSession", "auth.checkSession", "auth.logout"} {
		for _, outcome := range []string{"success", "failure"} {
			line := `business_operations_total{operation="` + operation + `",outcome="` + outcome + `"} 1`
			require.Contains(t, lines, line)
		}
	}
}
