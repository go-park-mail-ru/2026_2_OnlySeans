package releasecalendar_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReminderProcessingSurvivesUnsubscribe(t *testing.T) {
	db := cleanupDB(t)
	execCleanup(t, db, `INSERT INTO release_subscription VALUES(1,2,now())`)
	execCleanup(t, db, `INSERT INTO release_reminder_processing
		(account_id,film_id,release_revision,remind_before_days) VALUES(1,2,0,3)`)
	execCleanup(t, db, `DELETE FROM release_subscription WHERE account_id=1 AND film_id=2`)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_reminder_processing`).Scan(&count))
	require.Equal(t, 1, count)

	_, err := db.Exec(`INSERT INTO release_reminder_processing
		(account_id,film_id,release_revision,remind_before_days) VALUES(1,2,0,3)`)
	require.ErrorContains(t, err, "SQLSTATE 23505")
	execCleanup(t, db, `INSERT INTO release_reminder_processing
		(account_id,film_id,release_revision,remind_before_days) VALUES(1,2,1,3),(1,2,0,7)`)

	for _, invalid := range []struct {
		revision int
		day      int
	}{{-1, 3}, {0, -1}, {0, 31}} {
		_, err = db.Exec(`INSERT INTO release_reminder_processing
			(account_id,film_id,release_revision,remind_before_days) VALUES(1,2,$1,$2)`, invalid.revision, invalid.day)
		require.ErrorContains(t, err, "SQLSTATE 23514")
	}

	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=33`)
	runUpgrade(t, db)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM release_reminder_processing`).Scan(&count))
	require.Equal(t, 3, count)
	runCatalogMigrations(t, db, "000033_release_reminder_processing.down.sql", "000033_release_reminder_processing.up.sql")
}
