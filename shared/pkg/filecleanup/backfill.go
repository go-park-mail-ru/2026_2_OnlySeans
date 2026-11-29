package filecleanup

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
)

type Location struct {
	Endpoint string
	Bucket   string
	Exists   func(context.Context, string) (bool, error)
}

func ValidateLocations(locations []Location) error {
	if len(locations) == 0 {
		return fmt.Errorf("at least one storage location is required")
	}

	for i, location := range locations {
		if strings.TrimSpace(location.Endpoint) == "" || strings.TrimSpace(location.Endpoint) != location.Endpoint {
			return fmt.Errorf("storage location %d: endpoint is required and must not contain surrounding whitespace", i+1)
		}

		endpoint, err := url.Parse(location.Endpoint)
		if err != nil || endpoint == nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") ||
			endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || endpoint.Opaque != "" {
			return fmt.Errorf("storage location %d: endpoint must be an absolute HTTP or HTTPS URL without credentials, query or fragment", i+1)
		}

		if strings.TrimSpace(location.Bucket) == "" || strings.TrimSpace(location.Bucket) != location.Bucket {
			return fmt.Errorf("storage location %d: bucket is required and must not contain surrounding whitespace", i+1)
		}
	}

	return nil
}

func ResolveLegacy(ctx context.Context, db *sql.DB, locations []Location) (resolved, unresolved int, err error) {
	if err = ValidateLocations(locations); err != nil {
		return 0, 0, err
	}

	rows, err := db.QueryContext(ctx, `SELECT storage_key,storage_bucket,storage_endpoint FROM file WHERE storage_key IS NOT NULL AND (storage_bucket IS NULL OR NULLIF(btrim(storage_endpoint),'') IS NULL) UNION SELECT storage_key,bucket,storage_endpoint FROM object_deletion_queue WHERE bucket IS NULL OR NULLIF(btrim(storage_endpoint),'') IS NULL`)
	if err != nil {
		return 0, 0, err
	}

	type legacyObject struct {
		key      string
		bucket   sql.NullString
		endpoint sql.NullString
	}

	objects := []legacyObject{}

	for rows.Next() {
		var object legacyObject
		if err = rows.Scan(&object.key, &object.bucket, &object.endpoint); err != nil {
			break
		}

		objects = append(objects, object)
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

	for _, object := range objects {
		found := []Location{}
		seen := map[string]bool{}

		for _, location := range locations {
			if (object.bucket.Valid && location.Bucket != object.bucket.String) ||
				(object.endpoint.Valid && strings.TrimSpace(object.endpoint.String) != "" && location.Endpoint != object.endpoint.String) {
				continue
			}

			identity := location.Endpoint + "\n" + location.Bucket
			if seen[identity] {
				continue
			}

			seen[identity] = true

			exists, probeErr := location.Exists(ctx, object.key)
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

		_, updateErr := tx.ExecContext(ctx, `UPDATE file SET storage_bucket=COALESCE(storage_bucket,$2),storage_endpoint=CASE WHEN NULLIF(btrim(storage_endpoint),'') IS NULL THEN $3 ELSE storage_endpoint END WHERE storage_key=$1 AND storage_bucket IS NOT DISTINCT FROM $4 AND storage_endpoint IS NOT DISTINCT FROM $5 AND (storage_bucket IS NULL OR NULLIF(btrim(storage_endpoint),'') IS NULL)`, object.key, found[0].Bucket, found[0].Endpoint, object.bucket, object.endpoint)
		if updateErr == nil {
			_, updateErr = tx.ExecContext(ctx, `UPDATE object_deletion_queue SET bucket=COALESCE(bucket,$2),storage_endpoint=CASE WHEN NULLIF(btrim(storage_endpoint),'') IS NULL THEN $3 ELSE storage_endpoint END,next_attempt_at=now() WHERE storage_key=$1 AND bucket IS NOT DISTINCT FROM $4 AND storage_endpoint IS NOT DISTINCT FROM $5 AND (bucket IS NULL OR NULLIF(btrim(storage_endpoint),'') IS NULL)`, object.key, found[0].Bucket, found[0].Endpoint, object.bucket, object.endpoint)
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
