package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	analyticshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/analytics"
	assetshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/assets"
	authhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	fileshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/files"
	locationshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/filmlocations"
	filmshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/films"
	libraryhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/library"
	personshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/persons"
	ratingshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/ratings"
	releaseshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/releases"
	reviewshttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/reviews"
	searchhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/search"
	userhttp "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/router"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/catalogclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/filmlocationsclient"
	personsclient "github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/personscleint"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/reviewsclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/infrastructure/config"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/grpcutil"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/s3"
	pbauth "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/auth"
	pbcatalog "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
	pbpersons "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/persons"
	reviewspb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
	pbuser "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
)

const catalogResponseMaxBytes = 16 * 1024 * 1024

const (
	authServiceName    = "auth"
	userServiceName    = "user"
	personsServiceName = "persons"
	catalogServiceName = "catalog"
	reviewsServiceName = "reviews"
)

func run(ctx context.Context) error {
	cfg := config.Load()
	if cfg.HTTP.Addr == "" || cfg.AuthServiceAddr == "" || cfg.UserServiceAddr == "" || cfg.PersonsServiceAddr == "" || cfg.CatalogServiceAddr == "" || cfg.ReviewsServiceAddr == "" || cfg.ReviewsToken == "" {
		return errors.New("http and all service addresses and reviews token are required")
	}

	appLogger, err := logger.NewLogger(os.Stdout, logger.LogLevelType(cfg.Logger.Level), logger.FormatJSON)
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
	}

	if strings.TrimSpace(cfg.S3.Bucket) == "" {
		return errors.New("s3.bucket is required")
	}

	s3Client, err := s3.NewS3Client(s3.ClientConfig{
		Endpoint:  cfg.S3.Endpoint,
		Region:    cfg.S3.Region,
		AccessKey: cfg.S3.AccessKey,
		SecretKey: cfg.S3.SecretKey,
	})
	if err != nil {
		return fmt.Errorf("create S3 client: %w", err)
	}

	assetsHandler := assetshttp.NewHandler(s3Client, cfg.S3.Bucket, appLogger)

	closeClient := func(name string, conn *grpc.ClientConn) {
		if err := conn.Close(); err != nil {
			appLogger.ErrorContext(ctx, "close gRPC connection", map[string]any{
				logger.FieldService: name,
				logger.FieldError:   err,
			})
		}
	}
	transport := grpc.WithTransportCredentials(insecure.NewCredentials())
	requestIDs := grpc.WithChainUnaryInterceptor(grpcutil.UnaryClientRequestID)

	authConn, err := grpc.NewClient(cfg.AuthServiceAddr, transport, requestIDs)
	if err != nil {
		return fmt.Errorf("create Auth gRPC client: %w", err)
	}

	defer closeClient(authServiceName, authConn)

	userConn, err := grpc.NewClient(cfg.UserServiceAddr, transport, requestIDs)
	if err != nil {
		return fmt.Errorf("create User gRPC client: %w", err)
	}

	defer closeClient(userServiceName, userConn)

	personsConn, err := grpc.NewClient(cfg.PersonsServiceAddr, transport, requestIDs)
	if err != nil {
		return fmt.Errorf("create Persons gRPC client: %w", err)
	}

	defer closeClient(personsServiceName, personsConn)

	if cfg.HTTP.MaxPosterSize <= 0 || cfg.HTTP.MaxPosterSize > int64(int(^uint(0)>>1))-(1<<20) {
		return errors.New("http.max_poster_size must be positive and leave room for message overhead")
	}

	catalogConn, err := grpc.NewClient(cfg.CatalogServiceAddr, transport, requestIDs,
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(int(cfg.HTTP.MaxPosterSize)+(1<<20)),
			grpc.MaxCallRecvMsgSize(catalogResponseMaxBytes),
		),
	)
	if err != nil {
		return fmt.Errorf("create Catalog gRPC client: %w", err)
	}

	defer closeClient(catalogServiceName, catalogConn)

	reviewsConn, err := grpc.NewClient(
		cfg.ReviewsServiceAddr,
		transport,
		grpc.WithChainUnaryInterceptor(grpcutil.UnaryClientRequestID, reviewsclient.Authorize(cfg.ReviewsToken)),
	)
	if err != nil {
		return fmt.Errorf("create Reviews gRPC client: %w", err)
	}

	defer closeClient(reviewsServiceName, reviewsConn)

	authConn.Connect()
	userConn.Connect()
	personsConn.Connect()
	catalogConn.Connect()

	catalogClient := catalogclient.NewCatalogClient(pbcatalog.NewCatalogServiceClient(catalogConn))
	analyticsHandler := analyticshttp.NewHandler(catalogClient, appLogger)

	filmsHandler, err := filmshttp.NewHandler(catalogClient, appLogger)
	if err != nil {
		return fmt.Errorf("create films handler: %w", err)
	}

	ratingsHandler, err := ratingshttp.NewHandler(catalogClient, appLogger)
	if err != nil {
		return fmt.Errorf("create ratings handler: %w", err)
	}

	releasesHandler := releaseshttp.NewHandler(pbcatalog.NewReleaseServiceClient(catalogConn), appLogger)
	libraryHandler := libraryhttp.NewHandler(catalogClient, appLogger)
	personalRatingHandler := ratingshttp.NewMyRatingHandler(catalogClient, appLogger)

	postersHandler, err := fileshttp.NewPosterHandler(catalogClient, assetsHandler.ServePoster, cfg.HTTP.MaxPosterSize, appLogger)
	if err != nil {
		return fmt.Errorf("create posters handler: %w", err)
	}

	reviewsHandler, err := reviewshttp.NewHandler(reviewsclient.New(reviewspb.NewReviewsServiceClient(reviewsConn)), appLogger)
	if err != nil {
		return fmt.Errorf("create reviews handler: %w", err)
	}

	authClient := authclient.NewAuthClient(pbauth.NewAuthServiceClient(authConn))
	userClient := userclient.NewUserClient(pbuser.NewUserServiceClient(userConn))
	personClient := personsclient.NewPersonClient(pbpersons.NewPersonServiceClient(personsConn))
	catalogSearchClient := pbcatalog.NewCatalogSearchServiceClient(catalogConn)
	personSearchClient := pbpersons.NewPersonSearchServiceClient(personsConn)

	personsHandler, err := personshttp.NewHandler(personClient, appLogger)
	if err != nil {
		return fmt.Errorf("create Persons handler: %w", err)
	}

	personCatalogHandler, err := personshttp.NewCatalogHandler(personClient, filmsHandler, appLogger)
	if err != nil {
		return fmt.Errorf("create Person catalog handler: %w", err)
	}

	authHandler := authhttp.NewAuthHandler(authClient, userClient, appLogger)
	authHandler.CookieSecure = cfg.HTTP.CookieSecure
	profileHandler := userhttp.NewProfileHandler(userClient, appLogger)
	avatarHandler := userhttp.NewAvatarHandler(userClient, appLogger)
	searchHandler := searchhttp.NewHandler(catalogSearchClient, personSearchClient, appLogger)
	authMiddleware := middleware.NewAuthMiddleware(authClient, userClient, appLogger)
	authMiddleware.CookieSecure = cfg.HTTP.CookieSecure

	appMetrics := metrics.New()

	discussionHandler := discussions.NewHandler(reviewspb.NewDiscussionsClient(reviewsConn), appLogger)

	handler, err := router.NewRouter(router.Handlers{
		Metrics:         appMetrics.Handler(),
		MetricsObserver: appMetrics,
		Auth:            authHandler,
		Releases:        releasesHandler,
		Analytics:       analyticsHandler,
		Reviews:         reviewsHandler,
		Discussions:     discussionHandler,
		Search:          searchHandler,
		Assets:          assetsHandler,
		Files:           avatarHandler,
		Profile:         profileHandler,
		Persons:         personsHandler,
		PersonCatalog:   personCatalogHandler,
		Films:           filmsHandler,
		FilmLocations:   locationshttp.NewHandler(filmlocationsclient.New(pbcatalog.NewFilmLocationServiceClient(catalogConn), appLogger), appLogger),
		Ratings:         ratingsHandler,
		PersonalRating:  personalRatingHandler,
		Library:         libraryHandler,
		Posters:         postersHandler,
	}, authMiddleware, cfg.HTTP.AllowedOrigins, appLogger)
	if err != nil {
		return fmt.Errorf("create Gateway router: %w", err)
	}

	server := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)

	go func() {
		appLogger.Info("Gateway HTTP server starting", map[string]any{
			logger.FieldAddress: server.Addr,
		})

		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve Gateway HTTP: %w", err)
		}

		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		discussionHandler.Shutdown(shutdownCtx)

		return server.Shutdown(shutdownCtx)
	}
}
