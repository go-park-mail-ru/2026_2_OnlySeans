package usecase_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/tests/mocks"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

func TestNotificationConstructorsRequireLogger(t *testing.T) {
	require.PanicsWithValue(t, "release usecase logger is required", func() {
		usecase.NewReleaseUseCase(nil, nil)
	})
	require.PanicsWithValue(t, "push worker logger is required", func() {
		usecase.NewPushWorker(nil, nil, nil)
	})
}

func TestNotificationLoggingLevelsAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		level string
	}{
		{"success", nil, "INFO"},
		{"missing", domain.ErrNotificationNotFound, "INFO"},
		{"failure", errors.New("secret push endpoint and keys"), "ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			log, err := logger.NewLogger(&output, logger.LogLevelDebug, "json")
			require.NoError(t, err)
			repo := mocks.NewMockReleaseRepository(gomock.NewController(t))
			repo.EXPECT().ReadNotification(gomock.Any(), int64(7), int64(42)).Return(tc.err)
			err = usecase.NewReleaseUseCase(repo, log).ReadNotification(t.Context(), 7, 42)
			require.ErrorIs(t, err, tc.err)
			require.Contains(t, output.String(), `"level":"DEBUG"`)
			require.Contains(t, output.String(), `"level":"`+tc.level+`"`)
			require.NotContains(t, output.String(), "secret push")
		})
	}
}
