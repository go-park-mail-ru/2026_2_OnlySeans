package filecleanup

import (
	"context"
	"database/sql"
	"fmt"
)

type Location struct {
	Endpoint string
	Bucket   string
	Exists   func(context.Context, string) (bool, error)
}

func ResolveLegacy(ctx context.Context, db *sql.DB, locations []Location) (resolved, unresolved int, err error) {
	rows, err := db.QueryContext(ctx, `SELECT storage_key FROM file WHERE storage_key IS NOT NULL AND (storage_bucket IS NULL OR storage_endpoint IS NULL) UNION SELECT storage_key FROM object_deletion_queue WHERE bucket IS NULL OR storage_endpoint IS NULL`)
	if err != nil {
		return 0, 0, err
	}

	keys := []string{}

	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			break
		}

		keys = append(keys, key)
	}

	scanErr := rows.Err()
	closeErr := rows.Close()

	if err != nil {
		return 0, 0, err
	}

	if scanErr != nil {
		return 0, 0, scanErr
	}

	if closeErr != nil {
		return 0, 0, closeErr
	}

	for _, key := range keys {
		found := []Location{}
		seen := map[string]bool{}

		for _, location := range locations {
			identity := location.Endpoint + "\n" + location.Bucket
			if seen[identity] {
				continue
			}

			seen[identity] = true

			exists, probeErr := location.Exists(ctx, key)
			if probeErr != nil {
				return resolved, unresolved, fmt.Errorf("inspect legacy storage: %w", probeErr)
			}

			if exists {
				found = append(found, location)
			}
		}

		if len(found) != 1 {
			unresolved++
			continue
		}

		tx, beginErr := db.BeginTx(ctx, nil)
		if beginErr != nil {
			return resolved, unresolved, beginErr
		}

		_, updateErr := tx.ExecContext(ctx, `UPDATE file SET storage_bucket=$2,storage_endpoint=$3 WHERE storage_key=$1 AND (storage_bucket IS NULL OR storage_endpoint IS NULL)`, key, found[0].Bucket, found[0].Endpoint)
		if updateErr == nil {
			_, updateErr = tx.ExecContext(ctx, `UPDATE object_deletion_queue SET bucket=$2,storage_endpoint=$3,next_attempt_at=now() WHERE storage_key=$1 AND (bucket IS NULL OR storage_endpoint IS NULL)`, key, found[0].Bucket, found[0].Endpoint)
		}

		if updateErr != nil {
			rollbackErr := tx.Rollback()
			return resolved, unresolved, fmt.Errorf("backfill metadata: %w; rollback: %v", updateErr, rollbackErr)
		}

		if err = tx.Commit(); err != nil {
			return resolved, unresolved, err
		}

		resolved++
	}

	return resolved, unresolved, nil
}
