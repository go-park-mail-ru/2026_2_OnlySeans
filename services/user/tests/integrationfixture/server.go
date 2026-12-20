//go:build integration

package integrationfixture

import (
	"database/sql"
	"testing"

	"google.golang.org/grpc"

	delivery "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/delivery/grpc"
	postgres "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository/postgres"
	users3 "github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository/s3"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/metrics"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/password"
	shareds3 "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/s3"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func New(t *testing.T, db *sql.DB, storage *shareds3.S3Storage, bucket ...string) *grpc.ClientConn {
	t.Helper()

	var storageBucket, endpoint string
	if len(bucket) > 0 {
		storageBucket = bucket[0]
		endpoint = storage.Endpoint()
	}
	if len(bucket) > 1 {
		endpoint = bucket[1]
	}
	log := testutil.DiscardLogger()
	appMetrics := metrics.New()
	files := users3.NewFileStorage(storage)
	users := usecase.NewUserUseCase(postgres.NewPostgresUserRepo(db, log, appMetrics), postgres.NewPostgresAvatarRepo(db, log, storageBucket, endpoint, appMetrics), files, &password.BcryptPasswordService{}, log, appMetrics)
	server := grpc.NewServer(grpc.MaxRecvMsgSize(6 << 20))
	pb.RegisterUserServiceServer(server, delivery.NewUserHandler(users, nil, nil, nil, nil))

	return testutil.IntegrationGRPC(t, server)
}
