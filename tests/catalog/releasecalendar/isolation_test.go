package releasecalendar_test

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/domain"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/repository/postgres"
)

func isolatedCalendarDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)

	schema := fmt.Sprintf("calendar_test_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, err)
		require.NoError(t, admin.Close())
	})

	parsed, err := url.Parse(dsn)
	require.NoError(t, err)

	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	db, err := sql.Open("pgx", parsed.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	root := filepath.Join(filepath.Dir(file), "../../..")
	command := exec.Command("psql", "--no-psqlrc", "--set", "ON_ERROR_STOP=1", "--file", filepath.Join(root, "db/apply_all.sql"))

	command.Env = psqlEnvironment(parsed)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "schema installation: %s", output)

	return db
}

func TestPremiereDatesSurviveMigrationRoundTrip(t *testing.T) {
	dsn := os.Getenv("RELEASE_CALENDAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set RELEASE_CALENDAR_TEST_DSN for PostgreSQL integration")
	}

	db := isolatedCalendarDatabase(t, dsn)
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS calendar_schema_migrations (version integer PRIMARY KEY)`)
	require.NoError(t, err)

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	root := filepath.Join(filepath.Dir(file), "../../../services/catalog/db/migrations")

	for _, date := range []any{"2027-01-15", nil} {
		_, err = db.Exec(`UPDATE film SET world_premiere_date=$1,russia_premiere_date=$1 WHERE id=2`, date)
		require.NoError(t, err)

		for _, migration := range []string{"000021_preserve_release_history.down.sql", "000019_release_calendar.down.sql", "000019_release_calendar.up.sql", "000021_preserve_release_history.up.sql"} {
			source, err := os.ReadFile(filepath.Join(root, migration))
			require.NoError(t, err)
			_, err = db.Exec(string(source))
			require.NoError(t, err, migration)
		}
		var world, russia sql.NullString
		require.NoError(t, db.QueryRow(`SELECT world_premiere_date::text,russia_premiere_date::text FROM film WHERE id=2`).Scan(&world, &russia))

		if date == nil {
			require.False(t, world.Valid)
			require.False(t, russia.Valid)
		} else {
			require.Equal(t, date, world.String)
			require.Equal(t, date, russia.String)
		}
	}
}

func TestReleaseRangeIncludesLastSupportedDate(t *testing.T) {
	end, err := domain.ParseReleaseRangeEnd("2200-01-02")
	require.NoError(t, err)
	require.Equal(t, "2200-01-02", end.Format(time.DateOnly))

	_, err = domain.ParseReleaseDate("2200-01-02")
	require.ErrorIs(t, err, domain.ErrInvalidRelease)
}

func TestDeliveredNotificationSurvivesCalendarRoundTrip(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `CREATE TABLE IF NOT EXISTS calendar_schema_migrations(version integer PRIMARY KEY)`)
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=(now() AT TIME ZONE 'Europe/Moscow')::date WHERE id=2`)
	execCleanup(t, db, `INSERT INTO release_subscription(account_id,film_id,created_at) VALUES(1,2,now()-interval '2 days') ON CONFLICT DO NOTHING`)
	repo := postgres.NewReleaseRepo(db, nil)
	_, err := repo.DeliverReminders(t.Context(), time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	var before int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification WHERE account_id=1 AND film_id=2 AND notification_type='release_reminder'`).Scan(&before))
	require.Equal(t, 1, before)

	_, file, _, _ := runtime.Caller(0)
	for _, name := range []string{"000019_release_calendar.down.sql", "000019_release_calendar.up.sql"} {
		source, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../services/catalog/db/migrations", name))
		require.NoError(t, err)
		execCleanup(t, db, string(source))
	}

	_, err = repo.DeliverReminders(t.Context(), time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	var after int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification WHERE account_id=1 AND film_id=2 AND notification_type='release_reminder'`).Scan(&after))
	require.Equal(t, before, after)
}

func runUpgrade(t *testing.T, db *sql.DB) {
	t.Helper()
	var schema string
	require.NoError(t, db.QueryRow(`SELECT current_schema()`).Scan(&schema))

	parsed, err := url.Parse(os.Getenv("RELEASE_CALENDAR_TEST_DSN"))
	require.NoError(t, err)

	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	_, file, _, _ := runtime.Caller(0)
	command := exec.Command("psql", "--no-psqlrc", "--set", "ON_ERROR_STOP=1", "--file", filepath.Join(filepath.Dir(file), "../../../db/upgrade_calendar.sql"))

	command.Env = psqlEnvironment(parsed)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "upgrade: %s", output)
}
func TestFreshAndUnregisteredInstallationsCanUpgradeRepeatedly(t *testing.T) {
	db := cleanupDB(t)
	runUpgrade(t, db)
	runUpgrade(t, db)
	execCleanup(t, db, `DROP TABLE calendar_schema_migrations`)
	runUpgrade(t, db)
	runUpgrade(t, db)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM calendar_schema_migrations WHERE version IN(19,21,22,23,24)`).Scan(&count))
	require.Equal(t, 5, count)
}
func TestObjectDeletionDowngradeWithoutJournal(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `DROP TABLE calendar_schema_migrations`)

	_, file, _, _ := runtime.Caller(0)
	for _, name := range []string{"000024_storage_endpoint.down.sql", "000023_object_deletion.down.sql"} {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../db/migrations", name))
		require.NoError(t, err)
		execCleanup(t, db, string(data))
	}

	runUpgrade(t, db)
}

func psqlEnvironment(address *url.URL) []string {
	password, _ := address.User.Password()
	return append(os.Environ(), "PGHOST="+address.Hostname(), "PGPORT="+address.Port(), "PGUSER="+address.User.Username(), "PGPASSWORD="+password, "PGDATABASE="+strings.TrimPrefix(address.Path, "/"), "PGSSLMODE="+address.Query().Get("sslmode"), "PGOPTIONS=-c search_path="+address.Query().Get("search_path"))
}
