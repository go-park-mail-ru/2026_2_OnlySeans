package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

func (m *Metrics) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_requests_total", Help: "Completed unary RPCs.",
	}, []string{"method", "code"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "grpc_request_duration_seconds", Help: "Unary RPC duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method"})
	m.registry.MustRegister(requests, duration)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		started := time.Now()
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		response, err := next(bounded, req)
		requests.WithLabelValues(info.FullMethod, status.Code(err).String()).Inc()
		duration.WithLabelValues(info.FullMethod).Observe(time.Since(started).Seconds())
		return response, err
	}
}
