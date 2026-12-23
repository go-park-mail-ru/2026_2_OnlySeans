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
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

const (
	reviewsServiceName = "reviews"
	grpcNetwork        = "tcp"
)

func run(ctx context.Context) error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate reviews config: %w", err)
	}

	appLogger, err := logger.NewLogger(os.Stdout, logger.LogLevelType(cfg.Logger.Level), logger.FormatJSON)
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
	}

	db, err := postgres.Connect(ctx, cfg.Postgres.URL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}

	defer func() {
		if err := db.Close(); err != nil {
			appLogger.ErrorContext(ctx, "close reviews database", map[string]any{
				logger.FieldError: err,
			})
		}
	}()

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
		grpcutil.UnaryServerRequestID,
		grpcutil.UnaryServerLogging(reviewsServiceName, appLogger),
		reviewsgrpc.AuthenticateBackend(cfg.BackendToken),
	))
	reviewspb.RegisterReviewsServiceServer(server, handler)

	discussionRepo := repository.NewDiscussionRepo(db)
	discussionOperations := usecase.NewDiscussions(discussionRepo)
	reviewspb.RegisterDiscussionsServer(server, reviewsgrpc.NewDiscussionHandler(discussionOperations, appLogger))

	listener, err := net.Listen(grpcNetwork, cfg.Address())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Address(), err)
	}

	defer func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			appLogger.ErrorContext(ctx, "close reviews listener", map[string]any{
				logger.FieldError: err,
			})
		}
	}()

	stopServer := context.AfterFunc(ctx, server.GracefulStop)
	defer stopServer()

	appLogger.Info("Reviews gRPC server started", map[string]any{
		logger.FieldAddress: listener.Addr().String(),
	})

	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve Reviews gRPC: %w", err)
	}

	return nil
}
