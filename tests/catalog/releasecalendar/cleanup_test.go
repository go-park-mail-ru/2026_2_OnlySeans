package releasecalendar_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/filecleanup"
)

type cleanupStorage struct {
	keys []string
	err  error
}

func (s *cleanupStorage) DeleteFile(_ context.Context, key string) error {
	s.keys = append(s.keys, key)
	return s.err
}

func cleanupDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("RELEASE_CALENDAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set RELEASE_CALENDAR_TEST_DSN for PostgreSQL integration")
	}

	db := isolatedCalendarDatabase(t, dsn)
	execCleanup(t, db, `
		INSERT INTO film (title, film_type, production_year, age_limit)
		VALUES ('Cleanup fixture', 'movie', 2024, 0), ('Release fixture', 'movie', 2024, 0);
		INSERT INTO person (first_name, last_name) VALUES ('Cleanup', 'Fixture');
		INSERT INTO account (role_id, email, username, password_hash)
		SELECT id, 'fixture@example.test', 'cleanup-fixture', repeat('x',60) FROM role WHERE code='reader';
	`)

	return db
}
func cleanupFile(t *testing.T, db *sql.DB, key string) int64 {
	t.Helper()
	var id int64
	require.NoError(t, db.QueryRow(`INSERT INTO file(storage_key,mime_type,size_bytes) VALUES($1,'image/png',10) RETURNING id`, key).Scan(&id))

	return id
}
func execCleanup(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()

	_, err := db.Exec(q, args...)
	require.NoError(t, err)
}

func TestFileCleanupPreservesSharedFileAndRetriesStorageFailure(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "shared-avatar.png")
	execCleanup(t, db, `UPDATE account SET avatar_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE person SET photo_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=NULL WHERE id=1`)

	storage := &cleanupStorage{}
	worker := filecleanup.New(db, storage)
	done, err := worker.ProcessOne(t.Context())
	require.True(t, done)
	require.NoError(t, err)
	require.Empty(t, storage.keys)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Equal(t, 1, count)
	execCleanup(t, db, `UPDATE person SET photo_file_id=NULL WHERE id=1`)

	storage.err = errors.New("S3 temporarily unavailable")
	done, err = worker.ProcessOne(t.Context())
	require.True(t, done)
	require.ErrorIs(t, err, storage.err)
	var attempts int
	require.NoError(t, db.QueryRow(`SELECT attempts FROM object_deletion_queue WHERE storage_key=$1`, "shared-avatar.png").Scan(&attempts))
	require.Equal(t, 1, attempts)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Zero(t, count)

	storage.err = nil

	execCleanup(t, db, `UPDATE object_deletion_queue SET next_attempt_at=now() WHERE storage_key=$1`, "shared-avatar.png")
	done, err = worker.ProcessOne(t.Context())
	require.True(t, done)
	require.NoError(t, err)
	require.Equal(t, []string{"shared-avatar.png", "shared-avatar.png"}, storage.keys)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file_cleanup_queue WHERE file_id=$1`, id).Scan(&count))
	require.Zero(t, count)
}

func TestPosterReplacementQueuesOnlyDetachedFilesAndRollbackKeepsBinding(t *testing.T) {
	db := cleanupDB(t)
	first := cleanupFile(t, db, "first.png")
	second := cleanupFile(t, db, "second.png")
	execCleanup(t, db, `DELETE FROM film_file WHERE film_id=1 AND file_role='poster'`)
	execCleanup(t, db, `DELETE FROM file_cleanup_queue`)
	execCleanup(t, db, `INSERT INTO film_file(film_id,file_id,file_role,sort_order) VALUES(1,$1,'poster',1)`, first)
	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.Exec(`UPDATE film_file SET file_id=$1 WHERE film_id=1 AND file_role='poster'`, second)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file_cleanup_queue`).Scan(&count))
	require.Zero(t, count)
	execCleanup(t, db, `UPDATE film_file SET file_id=$1 WHERE film_id=1 AND file_role='poster'`, second)

	storage := &cleanupStorage{}
	worker := filecleanup.New(db, storage)
	done, err := worker.ProcessOne(t.Context())
	require.True(t, done)
	require.NoError(t, err)
	require.Equal(t, []string{"first.png"}, storage.keys)
	execCleanup(t, db, `DELETE FROM film_file WHERE film_id=1 AND file_role='poster'`)
	done, err = worker.ProcessOne(t.Context())
	require.True(t, done)
	require.NoError(t, err)
	require.Equal(t, []string{"first.png", "second.png"}, storage.keys)
}

func TestReleaseArchiveRestoresLatestSnapshot(t *testing.T) {
	db := cleanupDB(t)
	runCatalogMigrations(t, db, "000026_drop_film_release.down.sql")
	execCleanup(t, db, `
		INSERT INTO country (name, iso_code) VALUES ('United States', 'US'), ('Russia', 'RU');
		INSERT INTO film_release (film_id, country_id, release_type, release_date, created_at, updated_at)
		SELECT v.film_id, c.id, v.release_type, v.release_date::date, '2020-01-01 UTC', '2020-01-02 UTC'
		FROM (VALUES (1, 'US', 'world_premiere', '2020-01-01'),
			(1, 'RU', 'cinema', '2020-02-01'), (1, 'RU', 'cinema', '2025-02-01'),
			(1, 'US', 'digital', '2022-09-01'), (2, 'US', 'tv', '2020-01-01'),
			(2, 'RU', 'tv', '2021-01-01'), (2, 'RU', 'digital', '2022-01-01')) v(film_id, iso_code, release_type, release_date)
		JOIN country c USING (iso_code);
		CREATE TABLE expected_release_history AS TABLE film_release;
	`)

	runCatalogMigrations(t, db, "000026_drop_film_release.up.sql")
	execCleanup(t, db, `UPDATE film SET world_premiere_date='2027-01-01',russia_premiere_date=NULL WHERE id=1`)
	runCatalogMigrations(t, db, "000026_drop_film_release.down.sql")

	var same bool
	require.NoError(t, db.QueryRow(`
		SELECT NOT EXISTS (TABLE film_release EXCEPT TABLE expected_release_history)
		   AND NOT EXISTS (TABLE expected_release_history EXCEPT TABLE film_release)
	`).Scan(&same))
	require.True(t, same)

	execCleanup(t, db, `DELETE FROM film_release WHERE film_id=2 AND release_type='digital'`)
	runCatalogMigrations(t, db, "000026_drop_film_release.up.sql")
	execCleanup(t, db, `DELETE FROM film WHERE id=1; DELETE FROM country WHERE iso_code='US'`)
	runCatalogMigrations(t, db, "000026_drop_film_release.down.sql")

	require.NoError(t, db.QueryRow(`
		WITH archived AS (
			SELECT film_id, country_id, release_type, release_date, created_at, updated_at
			FROM film_release_archive
		)
		SELECT NOT EXISTS (TABLE archived EXCEPT TABLE expected_release_history)
		   AND NOT EXISTS (TABLE expected_release_history EXCEPT TABLE archived)
		   AND (SELECT count(*) FROM film_release) = 1
		   AND EXISTS (SELECT 1 FROM film_release AS r JOIN country AS c ON c.id = r.country_id
		               WHERE r.film_id = 2 AND c.iso_code = 'RU' AND r.release_date = '2021-01-01')
	`).Scan(&same))
	require.True(t, same)
}

func runCatalogMigrations(t *testing.T, db *sql.DB, names ...string) {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	root := filepath.Join(filepath.Dir(file), "../../../services/catalog/db/migrations")
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		execCleanup(t, db, string(data))
	}
}

type blockingCleanupStorage struct{ started, proceed chan struct{} }

func (s blockingCleanupStorage) DeleteFile(ctx context.Context, _ string) error {
	close(s.started)
	select {
	case <-s.proceed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestCleanupLocksOutConcurrentAttachment(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "racing.png")
	execCleanup(t, db, `UPDATE account SET avatar_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=NULL WHERE id=1`)

	storage := blockingCleanupStorage{
		started: make(chan struct{}),
		proceed: make(chan struct{}),
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	cleanDone := make(chan error, 1)

	go func() { _, err := filecleanup.New(db, storage).ProcessOne(ctx); cleanDone <- err }()
	select {
	case <-storage.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	attached := make(chan error, 1)

	go func() {
		_, err := db.ExecContext(ctx, `UPDATE person SET photo_file_id=$1 WHERE id=1`, id)
		attached <- err
	}()

	err := <-attached

	close(storage.proceed)
	require.NoError(t, <-cleanDone)

	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23503", pgErr.Code, "concurrent attachment must fail its FK rather than create a broken reference")
}

type bucketCleanupStorage struct {
	bucket string
	keys   []string
	cancel context.CancelFunc
}

func (s *bucketCleanupStorage) DeleteFile(context.Context, string) error {
	return errors.New("bucket was lost")
}
func (s *bucketCleanupStorage) DeleteFromBucket(_ context.Context, bucket, key string) error {
	s.bucket = bucket
	s.keys = append(s.keys, key)

	if s.cancel != nil {
		s.cancel()
	}

	return nil
}
func TestObjectDeletionSurvivesCancellationAndCannotBeReattached(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "cancelled.png")
	execCleanup(t, db, `UPDATE file SET storage_bucket='user-bucket' WHERE id=$1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=NULL WHERE id=1`)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	storage := &bucketCleanupStorage{cancel: cancel}
	_, err := filecleanup.New(db, storage).ProcessOne(ctx)
	require.Error(t, err)
	require.Equal(t, "user-bucket", storage.bucket)

	_, err = db.Exec(`UPDATE person SET photo_file_id=$1 WHERE id=1`, id)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "23503", pgErr.Code)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue WHERE storage_key='cancelled.png'`).Scan(&count))
	require.Equal(t, 1, count)

	storage.cancel = nil

	execCleanup(t, db, `UPDATE object_deletion_queue SET next_attempt_at=now()`)
	_, err = filecleanup.New(db, storage).ProcessOne(t.Context())
	require.NoError(t, err)
	require.Len(t, storage.keys, 2)
}
func TestDirectFileDeletionSupportsSetNull(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "direct.png")
	execCleanup(t, db, `UPDATE account SET avatar_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE person SET photo_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `DELETE FROM file WHERE id=$1`, id)
	var avatar, photo sql.NullInt64
	require.NoError(t, db.QueryRow(`SELECT avatar_file_id FROM account WHERE id=1`).Scan(&avatar))
	require.NoError(t, db.QueryRow(`SELECT photo_file_id FROM person WHERE id=1`).Scan(&photo))
	require.False(t, avatar.Valid)
	require.False(t, photo.Valid)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue WHERE storage_key='direct.png'`).Scan(&count))
	require.Equal(t, 1, count)
}

type routedStorage struct {
	bucketCleanupStorage
	location string
}

func (s *routedStorage) Endpoint() string { return s.location }

func TestCleanupUsesOwnerEndpoint(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "owner.png")
	execCleanup(t, db, `UPDATE file SET storage_bucket='avatars',storage_endpoint='http://user-storage' WHERE id=$1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=NULL WHERE id=1`)

	wrong := &routedStorage{location: "http://catalog-storage"}
	done, err := filecleanup.New(db, wrong).ProcessOne(t.Context())
	require.NoError(t, err)
	require.False(t, done)
	require.Empty(t, wrong.keys)

	owner := &routedStorage{location: "http://user-storage"}
	done, err = filecleanup.New(db, owner).ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, done)
	require.Equal(t, []string{"owner.png"}, owner.keys)
}

func TestLegacyLocationsAreResolvedBeforeDeletingMetadata(t *testing.T) {
	db := cleanupDB(t)
	id := cleanupFile(t, db, "legacy.png")
	execCleanup(t, db, `INSERT INTO file_cleanup_queue(file_id) VALUES($1)`, id)

	owner := &routedStorage{location: "http://user-storage"}
	done, err := filecleanup.New(db, owner).ProcessOne(t.Context())
	require.NoError(t, err)
	require.False(t, done)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Equal(t, 1, count)

	locations := []filecleanup.Location{
		{
			Endpoint: "http://catalog-storage",
			Bucket:   "covers",
			Exists:   func(context.Context, string) (bool, error) { return false, nil },
		},
		{
			Endpoint: "http://user-storage",
			Bucket:   "avatars",
			Exists:   func(context.Context, string) (bool, error) { return true, nil },
		},
	}
	resolved, _, err := filecleanup.ResolveLegacy(t.Context(), db, locations)
	require.NoError(t, err)
	require.Positive(t, resolved)
	done, err = filecleanup.New(db, owner).ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, done)
	require.Equal(t, []string{"legacy.png"}, owner.keys)
}

type poisonStorage struct{ good chan struct{} }

func (s poisonStorage) DeleteFile(_ context.Context, key string) error {
	if key == "good.png" {
		select {
		case s.good <- struct{}{}:
		default:
		}

		return nil
	}

	return errors.New("unavailable object")
}
func TestFailingObjectsDoNotBlockOtherDeletions(t *testing.T) {
	db := cleanupDB(t)
	for i := 0; i < 13; i++ {
		execCleanup(t, db, `INSERT INTO object_deletion_queue(storage_key) VALUES($1)`, fmt.Sprintf("bad-%d.png", i))
	}

	execCleanup(t, db, `INSERT INTO object_deletion_queue(storage_key) VALUES('good.png')`)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	storage := poisonStorage{good: make(chan struct{}, 1)}
	done := make(chan struct{})

	go func() { defer close(done); filecleanup.New(db, storage).Run(ctx, nil) }()
	select {
	case <-storage.good:
	case <-time.After(3 * time.Second):
		cancel()
		<-done
		t.Fatal("poison jobs blocked the healthy deletion")
	}
	cancel()
	<-done
}

func TestBackfillPreservesKnownLocation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		bucket        any
		endpoint      any
		foundBucket   string
		foundEndpoint string
		resolved      bool
	}{
		{name: "object only in another bucket", bucket: "catalog", foundBucket: "avatars", foundEndpoint: "http://storage"},
		{name: "object in recorded bucket", bucket: "catalog", foundBucket: "catalog", foundEndpoint: "http://storage", resolved: true},
		{name: "object only at another endpoint", endpoint: "http://catalog-storage", foundBucket: "catalog", foundEndpoint: "http://user-storage"},
		{name: "object at recorded endpoint", endpoint: "http://catalog-storage", foundBucket: "catalog", foundEndpoint: "http://catalog-storage", resolved: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := cleanupDB(t)
			execCleanup(t, db, `UPDATE file SET storage_bucket='seed',storage_endpoint='http://seed-storage' WHERE storage_key IS NOT NULL`)
			execCleanup(t, db, `DELETE FROM object_deletion_queue`)
			id := cleanupFile(t, db, "same-key.png")
			execCleanup(t, db, `UPDATE file SET storage_bucket=$2,storage_endpoint=$3 WHERE id=$1`, id, tc.bucket, tc.endpoint)
			execCleanup(t, db, `INSERT INTO object_deletion_queue(storage_key,bucket,storage_endpoint) VALUES('same-key.png',$1,$2)`, tc.bucket, tc.endpoint)
			execCleanup(t, db, `INSERT INTO object_deletion_queue(storage_key,bucket,storage_endpoint) VALUES('same-key.png','other-bucket','http://other-storage')`)

			locations := []filecleanup.Location{}

			for _, endpoint := range []string{"http://storage", "http://catalog-storage", "http://user-storage"} {
				for _, bucket := range []string{"catalog", "avatars"} {
					locations = append(locations, filecleanup.Location{Endpoint: endpoint, Bucket: bucket, Exists: func(_ context.Context, key string) (bool, error) {
						require.Equal(t, "same-key.png", key)
						if tc.bucket != nil {
							require.Equal(t, tc.bucket, bucket)
						}
						if tc.endpoint != nil {
							require.Equal(t, tc.endpoint, endpoint)
						}
						return bucket == tc.foundBucket && endpoint == tc.foundEndpoint, nil
					}})
				}
			}

			resolved, unresolved, err := filecleanup.ResolveLegacy(t.Context(), db, locations)
			require.NoError(t, err)

			if tc.resolved {
				require.Equal(t, 1, resolved)
				require.Zero(t, unresolved)
			} else {
				require.Zero(t, resolved)
				require.Equal(t, 1, unresolved)
			}
			var bucket, endpoint sql.NullString
			require.NoError(t, db.QueryRow(`SELECT storage_bucket,storage_endpoint FROM file WHERE id=$1`, id).Scan(&bucket, &endpoint))

			if tc.resolved {
				require.Equal(t, tc.foundBucket, bucket.String)
				require.Equal(t, tc.foundEndpoint, endpoint.String)
			} else {
				require.Equal(t, tc.bucket != nil, bucket.Valid)
				require.Equal(t, tc.endpoint != nil, endpoint.Valid)

				if tc.bucket != nil {
					require.Equal(t, tc.bucket, bucket.String)
				}

				if tc.endpoint != nil {
					require.Equal(t, tc.endpoint, endpoint.String)
				}
			}
			var queueBucket, queueEndpoint sql.NullString
			require.NoError(t, db.QueryRow(`SELECT bucket,storage_endpoint FROM object_deletion_queue WHERE storage_key='same-key.png' AND bucket IS NOT DISTINCT FROM $1`, bucket).Scan(&queueBucket, &queueEndpoint))
			require.Equal(t, bucket, queueBucket)
			require.Equal(t, endpoint, queueEndpoint)
			var count int
			require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue WHERE bucket='other-bucket' AND storage_endpoint='http://other-storage'`).Scan(&count))
			require.Equal(t, 1, count)
		})
	}
}

func TestBackfillDoesNotMergeLocationsForSameKey(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `UPDATE file SET storage_bucket='seed',storage_endpoint='http://seed-storage' WHERE storage_key IS NOT NULL`)
	execCleanup(t, db, `DELETE FROM object_deletion_queue`)

	for _, bucket := range []string{"catalog", "avatars"} {
		execCleanup(t, db, `INSERT INTO object_deletion_queue(storage_key,bucket) VALUES('shared-key.png',$1)`, bucket)
	}

	resolved, unresolved, err := filecleanup.ResolveLegacy(t.Context(), db, []filecleanup.Location{
		{Bucket: "catalog", Endpoint: "http://catalog-storage", Exists: func(context.Context, string) (bool, error) { return true, nil }},
		{Bucket: "avatars", Endpoint: "http://user-storage", Exists: func(context.Context, string) (bool, error) { return true, nil }},
	})
	require.NoError(t, err)
	require.Equal(t, 2, resolved)
	require.Zero(t, unresolved)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue WHERE (bucket='catalog' AND storage_endpoint='http://catalog-storage') OR (bucket='avatars' AND storage_endpoint='http://user-storage')`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestCleanupExternalPosterChecksReferencesWithoutS3(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `
		WITH poster AS (
			INSERT INTO file (external_url, mime_type) VALUES ('https://example.test/poster.png', 'image/png')
			RETURNING id
		)
		INSERT INTO film_file (film_id, file_id, file_role) SELECT 1, id, 'poster' FROM poster;
	`)
	var id int64
	require.NoError(t, db.QueryRow(`SELECT file_id FROM film_file JOIN file ON file.id=film_file.file_id WHERE file_role='poster' AND external_url IS NOT NULL AND storage_key IS NULL LIMIT 1`).Scan(&id))
	execCleanup(t, db, `UPDATE person SET photo_file_id=NULL WHERE id=1 OR photo_file_id=$1`, id)
	execCleanup(t, db, `UPDATE account SET avatar_file_id=NULL WHERE avatar_file_id=$1`, id)
	execCleanup(t, db, `UPDATE collection SET cover_file_id=NULL WHERE cover_file_id=$1`, id)
	execCleanup(t, db, `DELETE FROM file_cleanup_queue`)
	execCleanup(t, db, `UPDATE person SET photo_file_id=$1 WHERE id=1`, id)
	execCleanup(t, db, `DELETE FROM film_file WHERE file_id=$1`, id)

	storage := &routedStorage{location: "http://catalog-storage"}
	worker := filecleanup.New(db, storage)
	done, err := worker.ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, done)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Equal(t, 1, count)
	execCleanup(t, db, `UPDATE person SET photo_file_id=NULL WHERE id=1`)
	done, err = worker.ProcessOne(t.Context())
	require.NoError(t, err)
	require.True(t, done)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE id=$1`, id).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file_cleanup_queue WHERE file_id=$1`, id).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue`).Scan(&count))
	require.Zero(t, count)
	require.Empty(t, storage.keys)
}

func TestBackfillRepairsBlankStoredEndpoints(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `UPDATE file SET storage_bucket='seed',storage_endpoint='http://seed-storage' WHERE storage_key IS NOT NULL`)
	execCleanup(t, db, `DELETE FROM object_deletion_queue`)

	for _, endpoint := range []string{"", "   "} {
		key := "blank-" + fmt.Sprint(len(endpoint)) + ".png"
		id := cleanupFile(t, db, key)
		execCleanup(t, db, `UPDATE file SET storage_bucket='catalog',storage_endpoint=$2 WHERE id=$1`, id, endpoint)
		execCleanup(t, db, `INSERT INTO object_deletion_queue(bucket,storage_key,storage_endpoint) VALUES('catalog',$1,$2)`, key, endpoint)
	}

	resolved, unresolved, err := filecleanup.ResolveLegacy(t.Context(), db, []filecleanup.Location{{
		Endpoint: "http://storage", Bucket: "catalog", Exists: func(context.Context, string) (bool, error) { return true, nil },
	}})
	require.NoError(t, err)
	require.Equal(t, 2, resolved)
	require.Zero(t, unresolved)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM file WHERE storage_bucket='catalog' AND storage_endpoint='http://storage'`).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM object_deletion_queue WHERE bucket='catalog' AND storage_endpoint='http://storage'`).Scan(&count))
	require.Equal(t, 2, count)
}
