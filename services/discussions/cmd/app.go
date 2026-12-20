package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"

	discussiongrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/infrastructure/config"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/discussions/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/grpcutil"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/discussions"
	"google.golang.org/grpc"
)

func run(ctx context.Context) error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate discussions config: %w", err)
	}
	appLogger, err := logger.NewLogger(os.Stdout, logger.LogLevelType(cfg.Logger.Level), "json")
	if err != nil {
		return fmt.Errorf("create discussions logger: %w", err)
	}

	appMetrics := metrics.New()
	closeMetrics, err := appMetrics.Listen(os.Getenv("METRICS_ADDR"))
	if err != nil {
		return err
	}
	defer closeMetrics()

	db, err := postgres.Connect(ctx, cfg.Postgres.URL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer func() { _ = db.Close() }()

	discussionsRepo := repository.New(db, appLogger)
	listDiscussionsUseCase := usecase.NewListDiscussionsUseCase(discussionsRepo, appLogger, appMetrics)
	listMessagesUseCase := usecase.NewListMessagesUseCase(discussionsRepo, appLogger, appMetrics)
	createMessageUseCase := usecase.NewCreateMessageUseCase(discussionsRepo, appLogger, appMetrics)
	handler := discussiongrpc.NewHandler(listDiscussionsUseCase, listMessagesUseCase, createMessageUseCase)

	server := grpc.NewServer(grpc.ChainUnaryInterceptor(
		grpcutil.UnaryServerRequestID,
		grpcutil.UnaryServerLogging("discussions", appLogger),
	))
	pb.RegisterDiscussionsServiceServer(server, handler)

	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return fmt.Errorf("listen for discussions gRPC: %w", err)
	}
	defer func() { _ = listener.Close() }()

	stopServer := context.AfterFunc(ctx, server.GracefulStop)
	defer stopServer()

	appLogger.Info("Discussions gRPC server started", map[string]any{"address": listener.Addr().String()})
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve discussions gRPC: %w", err)
	}
	return nil
}
