package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"

	"google.golang.org/grpc"

	reviewsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/infrastructure/config"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/grpcutil"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

func run(ctx context.Context) error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate reviews config: %w", err)
	}

	appLogger, err := logger.NewLogger(os.Stdout, logger.LogLevelType(cfg.Logger.Level), "json")
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
	}

	appMetrics := metrics.New()
	closeMetrics, metricsErr := appMetrics.Listen(os.Getenv("METRICS_ADDR"))
	if metricsErr != nil {
		return metricsErr
	}
	defer closeMetrics()

	db, err := postgres.Connect(ctx, cfg.Postgres.URL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	defer func() { _ = db.Close() }()

	reviewsRepo := repository.NewPostgresReviewRepo(db, appLogger)
	operations, err := usecase.NewOperations(reviewsRepo, reviewsRepo, appLogger)

	if err != nil {
		return fmt.Errorf("create reviews use cases: %w", err)
	}

	handler, err := reviewsgrpc.NewHandler(operations)
	if err != nil {
		return fmt.Errorf("create reviews handler: %w", err)
	}

	server := grpc.NewServer(grpc.ChainUnaryInterceptor(
		appMetrics.UnaryServerInterceptor(),
		grpcutil.UnaryServerRequestID,
		grpcutil.UnaryServerLogging("reviews", appLogger),
		reviewsgrpc.AuthenticateBackend(cfg.BackendToken),
	))
	reviewspb.RegisterReviewsServiceServer(server, handler)

	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Address(), err)
	}

	defer func() { _ = listener.Close() }()

	stopServer := context.AfterFunc(ctx, server.GracefulStop)
	defer stopServer()

	appLogger.Info("Reviews gRPC server started", map[string]any{"address": listener.Addr().String()})

	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve Reviews gRPC: %w", err)
	}

	return nil
}
