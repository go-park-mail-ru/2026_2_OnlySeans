package discussions_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	reviewsgrpc "github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/delivery/grpc"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/reviews/internal/usecase"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

func TestRollbackFailureLoggedAndHidden(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT account_id, discussion_id FROM discussion_message").WithArgs(int64(1)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback().WillReturnError(errors.New("rollback failure details"))
	mock.ExpectClose()
	var logs strings.Builder
	appLogger, err := logger.NewLogger(&logs, logger.LogLevelDebug, "json")
	require.NoError(t, err)

	repo := repository.NewDiscussionRepo(db)
	h := reviewsgrpc.NewDiscussionHandler(usecase.NewDiscussions(repo), appLogger)
	_, err = h.DeleteMessage(context.Background(), &pb.DiscussionTarget{
		Id:     1,
		UserId: 2,
	})
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "rollback failure details")
	require.Contains(t, logs.String(), "rollback failure details")
	require.NoError(t, db.Close())
	require.NoError(t, mock.ExpectationsWereMet())
}
