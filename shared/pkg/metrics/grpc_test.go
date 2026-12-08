package metrics

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRPCMetricsRecordFailuresAndKeepEarlierDeadline(t *testing.T) {
	m := New()
	interceptor := m.UnaryServerInterceptor()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	expected, _ := ctx.Deadline()
	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/reviews.ReviewsService/ListReviews"},
		func(ctx context.Context, _ any) (any, error) {
			actual, ok := ctx.Deadline()
			if !ok || !actual.Equal(expected) {
				t.Fatal("earlier client deadline was lost")
			}
			return nil, status.Error(codes.NotFound, "missing")
		})
	if status.Code(err) != codes.NotFound {
		t.Fatal("handler error changed")
	}
	recorder := httptest.NewRecorder()
	m.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(recorder.Body.String(), "grpc_requests_total{code=\"NotFound\",method=\"/reviews.ReviewsService/ListReviews\"} 1") {
		t.Fatal("failed RPC was not counted with its method and status")
	}
}
