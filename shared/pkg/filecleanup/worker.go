package filecleanup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

type Storage interface {
	DeleteFile(context.Context, string) error
}

type Worker struct {
	db      *sql.DB
	storage Storage
}

func New(db *sql.DB, storage Storage) *Worker {
	return &Worker{
		db:      db,
		storage: storage,
	}
}

func (w *Worker) endpoint() string {
	if storage, ok := w.storage.(interface{ Endpoint() string }); ok {
		return storage.Endpoint()
	}

	return ""
}

func (w *Worker) prepareOne(ctx context.Context) (prepared bool, operationErr error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			operationErr = errors.Join(operationErr, rollbackErr)
		}
	}()
	var id int64

	err = tx.QueryRowContext(ctx, `SELECT file_id FROM file_cleanup_queue q WHERE ($1='' OR EXISTS(SELECT 1 FROM file f WHERE f.id=q.file_id AND ((f.storage_key IS NULL AND f.external_url IS NOT NULL) OR (f.storage_endpoint=$1 AND f.storage_bucket IS NOT NULL)))) ORDER BY queued_at,file_id LIMIT 1 FOR UPDATE SKIP LOCKED`, w.endpoint()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	var locked int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM file WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		return false, err
	}

	var referenced bool
	if err = tx.QueryRowContext(ctx, `SELECT file_has_references($1)`, id).Scan(&referenced); err != nil {
		return false, err
	}

	if referenced {
		_, err = tx.ExecContext(ctx, `DELETE FROM file_cleanup_queue WHERE file_id=$1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM file WHERE id=$1`, id)
	}

	if err != nil {
		return false, err
	}

	return true, tx.Commit()
}

func (w *Worker) ProcessOne(ctx context.Context) (processed bool, operationErr error) {
	prepared, err := w.prepareOne(ctx)
	if err != nil {
		return false, err
	}

	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return prepared, err
	}
	var id int64

	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			operationErr = errors.Join(operationErr, fmt.Errorf("rollback file cleanup: %w", rollbackErr))
		}

		if operationErr != nil && id != 0 {
			retryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer cancel()

			if _, retryErr := w.db.ExecContext(retryCtx, `UPDATE object_deletion_queue SET attempts=attempts+1,next_attempt_at=now()+interval '1 minute' WHERE id=$1`, id); retryErr != nil {
				operationErr = errors.Join(operationErr, fmt.Errorf("schedule cleanup retry for file %d: %w", id, retryErr))
			}
		}
	}()
	var bucket sql.NullString
	var key string

	err = tx.QueryRowContext(ctx, `SELECT id,bucket,storage_key FROM object_deletion_queue WHERE next_attempt_at<=now() AND ($1='' OR storage_endpoint=$1) ORDER BY queued_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, w.endpoint()).Scan(&id, &bucket, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return prepared, nil
	}

	if err != nil {
		return prepared, err
	}

	if bucket.Valid && bucket.String != "" {
		storage, ok := w.storage.(interface {
			DeleteFromBucket(context.Context, string, string) error
		})
		if !ok {
			return true, errors.New("storage cannot delete from the recorded bucket")
		}

		err = storage.DeleteFromBucket(ctx, bucket.String, key)
	} else {
		if _, configured := w.storage.(interface {
			DeleteFromBucket(context.Context, string, string) error
		}); configured {
			return true, errors.New("legacy object has no recorded bucket")
		}

		err = w.storage.DeleteFile(ctx, key)
	}

	if err != nil {
		return true, fmt.Errorf("delete detached object: %w", err)
	}

	if _, err = tx.ExecContext(ctx, `DELETE FROM object_deletion_queue WHERE id=$1`, id); err != nil {
		return true, err
	}

	return true, tx.Commit()
}

func (w *Worker) Run(ctx context.Context, log logger.Logger) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()

	for {
		for range 100 {
			if ctx.Err() != nil {
				return
			}

			batchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			processed, err := w.ProcessOne(batchCtx)

			cancel()

			if err != nil && ctx.Err() == nil && log != nil {
				log.ErrorContext(ctx, "file cleanup failed", map[string]any{"error": err.Error()})
			}

			if !processed {
				break
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
