package main

import (
	"context"
	"fmt"
	"net"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	cataloggrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/infrastructure/config"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/infrastructure/grpcserver"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/infrastructure/webpush"
	catalogpostgres "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
	catalogs3 "github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/s3"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/filecleanup"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/grpcutil"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/s3"
	pbcatalog "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	pbpersons "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
)

func run(ctx context.Context) error {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate catalog config: %w", err)
	}

	appLogger, err := logger.NewLogger(os.Stdout, logger.LogLevelType(cfg.Logger.Level), "json")
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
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

	defer func() {
		if err := db.Close(); err != nil {
			appLogger.Error("close database failed", map[string]any{
				"error": err,
			})
		}
	}()

	s3Client, err := s3.NewS3Client(s3.ClientConfig{
		Endpoint:  cfg.S3.Endpoint,
		Region:    cfg.S3.Region,
		AccessKey: cfg.S3.AccessKey,
		SecretKey: cfg.S3.SecretKey,
	})
	if err != nil {
		return fmt.Errorf("create S3 client: %w", err)
	}

	storage, err := s3.NewS3Storage(s3Client, cfg.S3.Bucket, cfg.S3.PublicEndpoint, cfg.S3.PosterURLLifetime, appLogger, cfg.S3.Endpoint, appMetrics)
	if err != nil {
		return fmt.Errorf("create S3 storage: %w", err)
	}

	bucketCtx, cancel := context.WithTimeout(ctx, cfg.S3.BucketCheckTimeout)
	_, err = s3Client.HeadBucket(bucketCtx, &awss3.HeadBucketInput{
		Bucket: aws.String(cfg.S3.Bucket),
	})

	cancel()

	if err != nil {
		return fmt.Errorf("check S3 bucket %q: %w", cfg.S3.Bucket, err)
	}

	posterStorage, err := catalogs3.NewPosterStorage(storage)
	if err != nil {
		return fmt.Errorf("create poster storage: %w", err)
	}

	filmsRepo := catalogpostgres.NewFilmRepo(db, appLogger, appMetrics)
	ratingsRepo := catalogpostgres.NewRatingRepo(db, appLogger, appMetrics)
	libraryRepo := catalogpostgres.NewLibraryRepo(db, appLogger, appMetrics)
	preferencesRepo := catalogpostgres.NewPreferencesRepo(db, appLogger, appMetrics)

	analyticsRepo := catalogpostgres.NewAnalyticsRepo(db, appLogger)

	postersRepo, err := catalogpostgres.NewPosterRepo(db, appLogger, cfg.S3.Bucket, cfg.S3.Endpoint, appMetrics)
	if err != nil {
		return fmt.Errorf("create poster repository: %w", err)
	}

	posters, err := usecase.NewPosterUseCase(postersRepo, filmsRepo, posterStorage, usecase.PosterOptions{
		MaxSize:        cfg.S3.MaxPosterSize,
		MaxDimension:   cfg.S3.MaxPosterDimension,
		CleanupTimeout: cfg.S3.PosterCleanupTimeout,
	}, appLogger, appMetrics)
	if err != nil {
		return fmt.Errorf("create poster use case: %w", err)
	}

	handler := cataloggrpc.NewCatalogHandler(
		usecase.NewFilmUseCase(filmsRepo, filmsRepo, filmsRepo, appMetrics),
		usecase.NewCollectionUseCase(filmsRepo, appMetrics),
		usecase.NewRatingUseCase(ratingsRepo, ratingsRepo, filmsRepo, appMetrics),
		usecase.NewLibraryUseCase(libraryRepo, appMetrics),
		usecase.NewPreferencesUseCase(preferencesRepo, appMetrics),
		posters,
		usecase.NewAnalyticsUseCase(analyticsRepo),
		usecase.NewListSimilarFilmsUseCase(filmsRepo, appMetrics, appLogger),
	)

	server, err := cataloggrpc.NewServer(handler, cfg.S3.MaxPosterSize, grpc.ChainUnaryInterceptor(grpcutil.UnaryServerRequestID, grpcutil.UnaryServerLogging("catalog", appLogger)))
	if err != nil {
		return fmt.Errorf("create catalog gRPC server: %w", err)
	}

	locationsRepo, err := catalogpostgres.NewFilmLocationRepo(db, appLogger)
	if err != nil {
		return fmt.Errorf("create film location repository: %w", err)
	}

	locations := usecase.NewFilmLocationUseCase(locationsRepo, appLogger)
	pbcatalog.RegisterFilmLocationServiceServer(server, cataloggrpc.NewFilmLocationHandler(locations))

	releaseRepo := catalogpostgres.NewReleaseRepo(db, appLogger, appMetrics)
	releases := usecase.NewReleaseUseCase(releaseRepo, appLogger, appMetrics)

	pushSender, err := webpush.New(cfg.WebPush)
	if err != nil {
		return fmt.Errorf("configure web push: %w", err)
	}

	pbcatalog.RegisterReleaseServiceServer(server, cataloggrpc.NewReleaseHandler(releases, cataloggrpc.PushOptions{
		Enabled:   cfg.WebPush.Enabled,
		PublicKey: cfg.WebPush.PublicKey,
	}))

	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})

	go func() { defer close(workerDone); releases.RunReminders(workerCtx) }()

	cleanupDone := make(chan struct{})

	go func() { defer close(cleanupDone); filecleanup.New(db, storage).Run(workerCtx, appLogger) }()

	pushDone := make(chan struct{})

	if cfg.WebPush.Enabled {
		go func() {
			defer close(pushDone)

			usecase.NewPushWorker(releaseRepo, pushSender, appLogger, appMetrics).Run(workerCtx)
		}()
	} else {
		close(pushDone)
	}

	defer func() { stopWorker(); <-workerDone; <-cleanupDone; <-pushDone }()
	defer server.Stop()

	personsConn, err := grpc.NewClient(cfg.PersonsServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(grpcutil.UnaryClientRequestID))
	if err != nil {
		return fmt.Errorf("create persons gRPC client: %w", err)
	}

	defer func() { _ = personsConn.Close() }()

	personsConn.Connect()

	searchRepo := catalogpostgres.NewFilmSearchRepo(db, appLogger)
	searchUseCase := usecase.NewFilmSearchUseCase(searchRepo, appLogger, appMetrics)
	searchHandler := cataloggrpc.NewSearchHandler(searchUseCase, pbpersons.NewPersonSearchServiceClient(personsConn))
	pbcatalog.RegisterCatalogSearchServiceServer(server, searchHandler)

	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Address(), err)
	}

	defer func() { _ = listener.Close() }()

	appLogger.Info("Catalog gRPC server started", map[string]any{
		"address": listener.Addr().String(),
	})

	return grpcserver.Serve(ctx, server, listener, cfg.ShutdownTimeout)
}
