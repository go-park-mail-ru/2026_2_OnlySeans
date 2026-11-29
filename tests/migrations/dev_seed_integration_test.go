//go:build integration

package migrations_test

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func TestDevSeedPreservesExistingDataAndCanBeReapplied(t *testing.T) {
	db, runScript := seedTestDatabase(t)
	seedTestExec(t, db, `
		INSERT INTO film (title, original_title, film_type, production_year, age_limit)
		VALUES ('Начало', 'Other Inception', 'movie', 2008, 0),
		       ('Existing Shawshank', 'The Shawshank Redemption', 'movie', 1994, 0),
		       ('Unrelated film', NULL, 'movie', 2000, 0);
		INSERT INTO person (first_name, last_name) VALUES ('Тест', 'Фриман');
		INSERT INTO file (storage_key, mime_type, size_bytes)
		VALUES ('posters/own-file.jpg', 'image/jpeg', 10);
		INSERT INTO film_file (film_id, file_id, file_role, sort_order)
		SELECT film.id, file.id, 'poster', 1 FROM film CROSS JOIN file
		WHERE film.title = 'Unrelated film';
		INSERT INTO file (storage_key, mime_type, size_bytes)
		VALUES ('avatars/own-avatar.jpg', 'image/jpeg', 10);
		INSERT INTO account (role_id, email, username, password_hash, avatar_file_id)
		SELECT role.id, 'outside@example.test', 'outside-seed', repeat('x', 60), file.id
		FROM role CROSS JOIN file WHERE role.code = 'reader' AND storage_key = 'avatars/own-avatar.jpg';
		INSERT INTO page (path, title) VALUES ('/', 'Existing page');
		INSERT INTO event_type (code, title) VALUES ('page_view', 'Existing event type');
		INSERT INTO visitor (public_id) VALUES ('visitor-outside-seed');
		INSERT INTO visit (visitor_id) SELECT id FROM visitor;
		INSERT INTO search_query (visit_id, query_text, result_count) SELECT id, 'existing search', 4 FROM visit;
		INSERT INTO analytic_event (visit_id, event_type_id, page_id, film_id, occurred_at)
		SELECT visit.id, event_type.id, page.id, film.id, now()
		FROM visit CROSS JOIN event_type CROSS JOIN page CROSS JOIN film
		WHERE event_type.code = 'page_view' AND film.title = 'Existing Shawshank';
		INSERT INTO film_rating_daily (film_id, stat_date, rating_count, rating_sum, average_score)
		SELECT id, '2024-01-01', 1, 7, 7 FROM film WHERE title = 'Existing Shawshank';
	`)

	runScript(t, "seed/apply_seed.sql", "")
	runScript(t, "seed/apply_seed.sql", "")

	assertDemoSeed := func() {
		t.Helper()
		seedTestCount(t, db, 1, `SELECT count(*) FROM dev_seed_versions`)
		seedTestCount(t, db, 2, `SELECT count(*) FROM film WHERE title = 'Начало'`)
		seedTestCount(t, db, 0, `SELECT count(*) FROM collection_film JOIN film ON film.id = film_id
			WHERE film.original_title = 'Other Inception'`)
		seedTestCount(t, db, 3, `SELECT count(*) FROM analytic_event JOIN film ON film.id = film_id
			WHERE film.title = 'Побег из Шоушенка'`)
		seedTestCount(t, db, 2, `SELECT count(*) FROM film_rating_daily JOIN film ON film.id = film_id
			WHERE film.title = 'Побег из Шоушенка'`)
		seedTestCount(t, db, 0, `SELECT count(*) FROM film_person JOIN person ON person.id = person_id
			WHERE person.first_name = 'Тест'`)
		seedTestCount(t, db, 0, `SELECT count(*) FROM folder_item JOIN person ON person.id = person_id
			WHERE person.first_name = 'Тест'`)
		seedTestCount(t, db, 0, `SELECT count(*) FROM person WHERE last_name = 'Фриман' AND photo_file_id IS NOT NULL`)
		seedTestCount(t, db, 1, `SELECT count(*) FROM film_file JOIN file ON file.id = file_id
			WHERE file.storage_key = 'posters/own-file.jpg' AND sort_order = 1`)
	}
	assertDemoSeed()

	runScript(t, "seed/000014_real_posters.down.sql", "schema \"pg_temp\" does not exist")
	assertDemoSeed()

	seedTestExec(t, db, `
		INSERT INTO search_query (visit_id, query_text, result_count)
		SELECT min(id), 'new search on a demo visit', 1
		FROM visit WHERE visitor_id IN (SELECT id FROM visitor WHERE public_id <> 'visitor-outside-seed')
	`)
	runScript(t, "seed/rollback_seed.sql", "Dev seed rollback would change a row outside the seed in search_query")
	assertDemoSeed()
	seedTestCount(t, db, 1, `SELECT count(*) FROM search_query WHERE query_text = 'new search on a demo visit'`)
	seedTestExec(t, db, `DELETE FROM search_query WHERE query_text = 'new search on a demo visit'`)

	runScript(t, "seed/rollback_seed.sql", "")
	runScript(t, "seed/rollback_seed.sql", "")
	seedTestCount(t, db, 0, `SELECT count(*) FROM dev_seed_versions`)
	seedTestCount(t, db, 0, `SELECT count(*) FROM dev_seed_rows`)
	seedTestCount(t, db, 0, `SELECT count(*) FROM object_deletion_queue`)
	seedTestCount(t, db, 3, `SELECT count(*) FROM film`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM file JOIN film_file ON file.id = file_id
		WHERE storage_key = 'posters/own-file.jpg' AND sort_order = 1`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM account JOIN file ON file.id = avatar_file_id
		WHERE username = 'outside-seed' AND storage_key = 'avatars/own-avatar.jpg'`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM person WHERE first_name = 'Тест' AND last_name = 'Фриман'`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM visitor WHERE public_id = 'visitor-outside-seed'`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM search_query WHERE query_text = 'existing search'`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM analytic_event`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM film_rating_daily WHERE stat_date = '2024-01-01'`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM event_type WHERE code = 'film_open'`)

	runScript(t, "seed/apply_seed.sql", "")
	assertDemoSeed()
}

func TestDevSeedRollbackRejectsLegacyInstallation(t *testing.T) {
	db, runScript := seedTestDatabase(t)
	seedTestExec(t, db, `
		CREATE TABLE dev_seed_versions (version integer PRIMARY KEY);
		INSERT INTO dev_seed_versions (version) VALUES (1);
		INSERT INTO visitor (public_id) VALUES ('vis_8fJ2kQpL4nR7xW0a');
	`)
	runScript(t, "seed/rollback_seed.sql", "The applied dev seed has no rollback journal")
	seedTestCount(t, db, 1, `SELECT count(*) FROM dev_seed_versions`)
	seedTestCount(t, db, 1, `SELECT count(*) FROM visitor`)
}

func seedTestDatabase(t *testing.T) (*sql.Conn, func(*testing.T, string, string)) {
	t.Helper()

	dsn := os.Getenv("MIGRATIONS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MIGRATIONS_TEST_DATABASE_URL for the PostgreSQL integration test")
	}

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	testutil.EnsureBtreeGist(t, db)

	conn, err := db.Conn(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	schema := "seed_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	seedTestExec(t, conn, "CREATE SCHEMA "+schema)
	t.Cleanup(func() {
		_, err := conn.ExecContext(context.WithoutCancel(t.Context()), "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	})

	searchPath := schema + ",public"
	seedTestExec(t, conn, "SET search_path TO "+searchPath)

	root, err := filepath.Abs("../../db")
	require.NoError(t, err)

	runScript := func(t *testing.T, name, expectedError string) {
		t.Helper()

		script := exec.CommandContext(t.Context(), "psql", "-X", "-q", "-v", "ON_ERROR_STOP=1",
			"--dbname", dsn, "-f", filepath.Join(root, name))

		script.Env = append(os.Environ(), "PGOPTIONS=-c search_path="+searchPath)
		output, err := script.CombinedOutput()

		if expectedError != "" {
			require.Errorf(t, err, "%s", output)
			require.Contains(t, string(output), expectedError)

			return
		}

		require.NoError(t, err, "%s", output)
	}

	runScript(t, "apply_all.sql", "")

	return conn, runScript
}

func seedTestExec(t *testing.T, db *sql.Conn, query string) {
	t.Helper()

	_, err := db.ExecContext(t.Context(), query)
	require.NoError(t, err)
}

func seedTestCount(t *testing.T, db *sql.Conn, expected int, query string) {
	t.Helper()

	var count int
	require.NoError(t, db.QueryRowContext(t.Context(), query).Scan(&count), "%s", query)
	require.Equal(t, expected, count, "%s", query)
}
