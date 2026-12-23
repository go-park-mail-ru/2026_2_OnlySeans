package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/user/internal/repository"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pgutil "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/postgres"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

const (
	opAvatarDeleteAvatar = "avatar.delete_avatar"
	opAvatarGetAvatar    = "avatar.get_avatar"
	opAvatarSaveAvatar   = "avatar.save_avatar"
)

const (
	lockAvatarAccountQuery = `
		SELECT id FROM account WHERE id = $1 AND deleted_at IS NULL FOR UPDATE
	`

	insertAvatarFileQuery = `
		INSERT INTO file (storage_key, mime_type, size_bytes, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`

	attachAvatarQuery = `
		UPDATE account SET avatar_file_id = $1 WHERE id = $2
	`

	getAvatarQuery = `
		SELECT f.storage_key, f.mime_type, f.size_bytes, f.external_url
		FROM account AS a
		LEFT JOIN file AS f ON f.id = a.avatar_file_id
		WHERE a.id = $1 AND a.deleted_at IS NULL
	`

	detachAvatarQuery = `
		UPDATE account SET avatar_file_id = NULL
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id
	`
)

type PostgresAvatarRepo struct {
	endpoint   string
	bucket     string
	db         pgutil.DB
	operations storage.OperationRecorder
}

var _ repository.AvatarRepository = (*PostgresAvatarRepo)(nil)

func NewPostgresAvatarRepo(db pgutil.DB, appLogger logger.Logger, bucket, endpoint string, observers ...storage.ExternalObserver) *PostgresAvatarRepo {
	return &PostgresAvatarRepo{
		db:         db,
		bucket:     bucket,
		endpoint:   endpoint,
		operations: storage.NewOperationRecorder(appLogger, observers...),
	}
}

func (r *PostgresAvatarRepo) SaveAvatar(ctx context.Context, userID int64, file domain.AvatarFile) (operationErr error) {
	operation := r.operations.Start(ctx, storage.BackendPostgres, opAvatarSaveAvatar, map[string]any{
		logger.FieldUserID: userID,
	})

	operation.Stage = storage.StageBegin

	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrUserNotFound)
		operation.Finish(operationErr)
	}()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin avatar transaction: %w", err)
	}
	defer pgutil.Rollback(tx, &operationErr)

	var accountID int64

	err = tx.QueryRowContext(ctx, lockAvatarAccountQuery, userID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrUserNotFound
	}

	if err != nil {
		return fmt.Errorf("lock avatar account: %w", err)
	}

	var fileID int64
	query := insertAvatarFileQuery
	args := []any{file.Filename, file.ContentType, file.Size, accountID}

	if r.bucket != "" {
		query = `INSERT INTO file(storage_key,mime_type,size_bytes,created_by,storage_bucket) VALUES($1,$2,$3,$4,$5) RETURNING id`

		args = append(args, r.bucket)

		if r.endpoint != "" {
			query = `INSERT INTO file(storage_key,mime_type,size_bytes,created_by,storage_bucket,storage_endpoint) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`

			args = append(args, r.endpoint)
		}
	}

	err = tx.QueryRowContext(ctx, query, args...).Scan(&fileID)
	if err != nil {
		return fmt.Errorf("insert avatar file: %w", err)
	}

	if _, err := tx.ExecContext(ctx, attachAvatarQuery, fileID, accountID); err != nil {
		return fmt.Errorf("attach avatar to account: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit avatar transaction: %w: %w", domain.ErrCommitUnknown, err)
	}

	return nil
}

func (r *PostgresAvatarRepo) GetAvatar(ctx context.Context, userID int64) (_ *domain.AvatarFile, operationErr error) {
	operation := r.operations.Start(ctx, storage.BackendPostgres, opAvatarGetAvatar, map[string]any{
		logger.FieldUserID: userID,
	})

	operation.Stage = storage.StageQuery

	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrUserNotFound) || errors.Is(operationErr, domain.ErrAvatarNotFound)
		operation.Finish(operationErr)
	}()

	var filename, contentType, externalURL sql.NullString
	var size sql.NullInt64

	err := r.db.QueryRowContext(ctx, getAvatarQuery, userID).Scan(&filename, &contentType, &size, &externalURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get account avatar: %w", err)
	}

	if !filename.Valid && !externalURL.Valid {
		return nil, domain.ErrAvatarNotFound
	}

	return &domain.AvatarFile{
		Filename:    filename.String,
		ExternalURL: externalURL.String,
		ContentType: contentType.String,
		Size:        size.Int64,
	}, nil
}

func (r *PostgresAvatarRepo) DeleteAvatar(ctx context.Context, userID int64) (operationErr error) {
	operation := r.operations.Start(ctx, storage.BackendPostgres, opAvatarDeleteAvatar, map[string]any{
		logger.FieldUserID: userID,
	})

	operation.Stage = storage.StageQuery

	defer func() {
		operation.NotFound = errors.Is(operationErr, domain.ErrUserNotFound)
		operation.Finish(operationErr)
	}()

	var accountID int64

	err := r.db.QueryRowContext(ctx, detachAvatarQuery, userID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrUserNotFound
	}

	if err != nil {
		return fmt.Errorf("detach account avatar: %w", err)
	}

	return nil
}
