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
	"github.com/go-park-mail-ru/2026_2_OnlySeans/tests/testutil"
)

func isolatedCalendarDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()

	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	testutil.EnsureBtreeGist(t, admin)

	schema := fmt.Sprintf("calendar_test_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, err)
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

	root := filepath.Join(filepath.Dir(file), "../../../..")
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

	db := cleanupDB(t)
	runCatalogMigrations(t, db, "000026_drop_film_release.down.sql")

	for _, date := range []any{"2027-01-15", nil} {
		execCleanup(t, db, `UPDATE film SET world_premiere_date=$1,russia_premiere_date=$1 WHERE id=2`, date)

		roundTripLegacyCalendar(t, db)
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
	runCatalogMigrations(t, db, "000026_drop_film_release.down.sql")
	execCleanup(t, db, `UPDATE film SET russia_premiere_date=(now() AT TIME ZONE 'Europe/Moscow')::date WHERE id=2`)
	execCleanup(t, db, `INSERT INTO release_subscription(account_id,film_id,created_at) VALUES(1,2,now()-interval '2 days') ON CONFLICT DO NOTHING`)
	execCleanup(t, db, `INSERT INTO release_subscription_reminder VALUES(1,2,0)`)
	repo := postgres.NewReleaseRepo(db, nil)
	today := time.Now().In(domain.ReleaseLocation)
	morning := time.Date(today.Year(), today.Month(), today.Day(), 9, 0, 0, 0, domain.ReleaseLocation)
	_, err := repo.DeliverReminders(t.Context(), morning)
	require.NoError(t, err)
	var before int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification WHERE account_id=1 AND film_id=2 AND notification_type='release_reminder'`).Scan(&before))
	require.Equal(t, 1, before)

	roundTripLegacyCalendar(t, db)

	_, err = repo.DeliverReminders(t.Context(), morning)
	require.NoError(t, err)
	var after int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification WHERE account_id=1 AND film_id=2 AND notification_type='release_reminder'`).Scan(&after))
	require.Equal(t, before, after)
}

func roundTripLegacyCalendar(t *testing.T, db *sql.DB) {
	t.Helper()
	execCleanup(t, db, `DROP TRIGGER film_release_revision ON film`)
	runCatalogMigrations(t, db, "000035_reminder_delivery.down.sql", "000021_preserve_release_history.down.sql",
		"000019_release_calendar.down.sql", "000019_release_calendar.up.sql",
		"000021_preserve_release_history.up.sql", "000035_reminder_delivery.up.sql")
	execCleanup(t, db, `CREATE TRIGGER film_release_revision
		BEFORE UPDATE OF world_premiere_date,russia_premiere_date ON film
		FOR EACH ROW EXECUTE FUNCTION bump_film_release_revision()`)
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
	command := exec.Command("sh", filepath.Join(filepath.Dir(file), "../../../../db/upgrade_calendar.sh"))

	command.Env = psqlEnvironment(parsed)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "upgrade: %s", output)
}
func TestFreshAndUnregisteredInstallationsCanUpgradeRepeatedly(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `INSERT INTO release_subscription (account_id, film_id) VALUES (1, 2)`)
	execCleanup(t, db, `INSERT INTO release_subscription_reminder VALUES (1, 2, 1)`)
	runUpgrade(t, db)
	runUpgrade(t, db)
	execCleanup(t, db, `DROP TABLE calendar_schema_migrations`)
	runUpgrade(t, db)
	runUpgrade(t, db)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM calendar_schema_migrations WHERE version IN(19,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39)`).Scan(&count))
	require.Equal(t, 20, count)
	var days string
	require.NoError(t, db.QueryRow(`
		SELECT string_agg(remind_before_days::text, ',' ORDER BY remind_before_days)
		FROM release_subscription_reminder WHERE account_id=1 AND film_id=2
	`).Scan(&days))
	require.Equal(t, "1", days)
}

func TestReleaseReminderMigrationUpgradesFromVersion30(t *testing.T) {
	db := cleanupDB(t)
	var registered bool
	require.NoError(t, db.QueryRow(`SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=31)`).Scan(&registered))
	require.True(t, registered)

	runCatalogMigrations(t, db, "000031_release_notifications.down.sql")
	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=31`)
	execCleanup(t, db, `INSERT INTO release_subscription (account_id, film_id) VALUES (1, 2)`)

	runUpgrade(t, db)
	runUpgrade(t, db)
	var days string
	require.NoError(t, db.QueryRow(`
		SELECT string_agg(remind_before_days::text, ',' ORDER BY remind_before_days)
		FROM release_subscription_reminder WHERE account_id=1 AND film_id=2
	`).Scan(&days))
	require.Equal(t, "3,7", days)

	for _, invalidDay := range []int{-1, 31} {
		_, err := db.Exec(`INSERT INTO release_subscription_reminder VALUES (1, 2, $1)`, invalidDay)
		require.ErrorContains(t, err, "SQLSTATE 23514")
	}

	_, err := db.Exec(`INSERT INTO release_subscription_reminder VALUES (1, 2, 7)`)
	require.ErrorContains(t, err, "SQLSTATE 23505")
	execCleanup(t, db, `DELETE FROM release_subscription WHERE account_id=1 AND film_id=2`)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_subscription_reminder`).Scan(&count))
	require.Zero(t, count)
}
func TestObjectDeletionDowngradeWithoutJournal(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `DROP TABLE calendar_schema_migrations`)

	_, file, _, _ := runtime.Caller(0)
	for _, name := range []string{"000024_storage_endpoint.down.sql", "000023_object_deletion.down.sql"} {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../db/migrations", name))
		require.NoError(t, err)
		execCleanup(t, db, string(data))
	}

	runUpgrade(t, db)
}

func psqlEnvironment(address *url.URL) []string {
	password, _ := address.User.Password()
	return append(os.Environ(), "PGHOST="+address.Hostname(), "PGPORT="+address.Port(), "PGUSER="+address.User.Username(), "PGPASSWORD="+password, "PGDATABASE="+strings.TrimPrefix(address.Path, "/"), "PGSSLMODE="+address.Query().Get("sslmode"), "PGOPTIONS=-c search_path="+address.Query().Get("search_path"))
}

func TestDiscussionUpgradePreservesThreadsWithoutJournal(t *testing.T) {
	db := cleanupDB(t)
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)

	down, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../db/migrations/000044_discussions.down.sql"))
	require.NoError(t, err)
	execCleanup(t, db, string(down))
	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=44;
 INSERT INTO film_discussion (film_id) VALUES (1);
 INSERT INTO discussion_message (discussion_id,account_id,message_text) VALUES (1,1,'original')`)

	runUpgrade(t, db)
	execCleanup(t, db, `INSERT INTO film_discussion (film_id,topic) VALUES (1,'Second');
 INSERT INTO discussion_message (discussion_id,account_id,message_text,quote_id) VALUES (1,1,'reply',1);
 INSERT INTO discussion_reaction (message_id,account_id,emoji) VALUES (2,1,'👍');
 DROP TABLE calendar_schema_migrations`)
	runUpgrade(t, db)
	runUpgrade(t, db)

	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM film_discussion WHERE film_id=1`).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM calendar_schema_migrations WHERE version=44`).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM discussion_message reply
 JOIN discussion_message original ON original.id=reply.quote_id
 JOIN discussion_reaction r ON r.message_id=reply.id
 WHERE original.message_text='original' AND reply.message_text='reply' AND r.emoji='👍'`).Scan(&count))
	require.Equal(t, 1, count)
}
