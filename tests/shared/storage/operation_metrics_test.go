package storage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestDatabaseOperationLogsIncludeRequestID(t *testing.T) {
	for _, tc := range []struct {
		name, backend, outcome, level string
		err                           error
	}{
		{"success", "postgres", "ok", "INFO", nil},
		{"not found", "postgres", "not_found", "INFO", fmt.Errorf("user not found")},
		{"conflict", "postgres", "rejected", "WARN", fmt.Errorf("username taken")},
		{"canceled", "postgres", "error", "ERROR", context.Canceled},
		{"deadline", "redis", "error", "ERROR", context.DeadlineExceeded},
		{"expired session", "redis", "not_found", "INFO", fmt.Errorf("session not found")},
		{"postgres diagnostic", "postgres", "error", "ERROR", fmt.Errorf("query: %w", &pgconn.PgError{Code: "23505", Message: "secret-password", Detail: "secret-token"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buffer bytes.Buffer
			appLogger, err := logger.NewLogger(&buffer, logger.LogLevelInfo, "json")
			require.NoError(t, err)
			fields := map[string]any{"user_id": 7}
			op := storage.StartOperation(logger.ContextWithRequestID(context.Background(), "request-123"), appLogger, tc.backend, "account.get_by_id", fields)
			op.Stage = "query"
			op.NotFound = tc.outcome == "not_found"
			op.Rejected = tc.outcome == "rejected"
			op.Finish(tc.err)
			var record map[string]any
			require.NoError(t, json.Unmarshal(buffer.Bytes(), &record))
			require.Equal(t, tc.backend, record["backend"])
			require.Equal(t, tc.outcome, record["outcome"])
			require.Equal(t, tc.level, record["level"])
			require.Equal(t, "request-123", record["request_id"])
			require.Equal(t, "account.get_by_id", record["operation"])
			require.Equal(t, "query", record["stage"])
			require.Contains(t, record, "duration_ms")
			require.Equal(t, map[string]any{"user_id": 7}, fields)
			require.NotContains(t, buffer.String(), "secret-password")
			require.NotContains(t, buffer.String(), "secret-token")
			if tc.name == "postgres diagnostic" {
				require.Equal(t, "23505", record["sqlstate"])
			}
		})
	}
}

func TestExternalMetricsWithoutLogger(t *testing.T) {
	appMetrics := metrics.New()
	recorder := storage.NewOperationRecorder(nil, appMetrics)
	for _, tc := range []struct {
		system, operation, outcome string
		err                        error
	}{
		{"postgres", "library.get", "ok", nil},
		{"postgres", "library.set_saved", "error", fmt.Errorf("connection lost")},
		{"s3", "object.upload", "timeout", fmt.Errorf("upload: %w", context.DeadlineExceeded)},
		{"s3", "object.delete", "canceled", context.Canceled},
		{"redis", "session.get", "not_found", fmt.Errorf("session not found")},
		{"postgres", "account.create", "rejected", fmt.Errorf("user already exists")},
	} {
		op := recorder.Start(t.Context(), tc.system, tc.operation, map[string]any{"user_id": 7})
		op.NotFound = tc.outcome == "not_found"
		op.Rejected = tc.outcome == "rejected"
		op.Finish(tc.err)

		response := httptest.NewRecorder()
		appMetrics.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		require.Equal(t, http.StatusOK, response.Code)
		require.Contains(t, response.Body.String(), fmt.Sprintf(
			`external_operations_total{operation=%q,outcome=%q,system=%q} 1`, tc.operation, tc.outcome, tc.system,
		))
		require.Contains(t, response.Body.String(), fmt.Sprintf(
			`external_operation_duration_seconds_count{operation=%q,system=%q} 1`, tc.operation, tc.system,
		))
		require.NotContains(t, response.Body.String(), "user_id=")
	}
}
