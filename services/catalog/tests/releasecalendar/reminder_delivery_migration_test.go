package releasecalendar_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReminderDeliveryMigrationIdentityAndUpgrade(t *testing.T) {
	db := cleanupDB(t)
	insert := `INSERT INTO notification(account_id,film_id,message,notification_type,release_revision,remind_before_days)
		VALUES(1,2,'Reminder','release_reminder',$1,$2)`
	execCleanup(t, db, insert, nil, nil)
	_, err := db.Exec(insert, nil, nil)
	require.ErrorContains(t, err, "SQLSTATE 23505")

	for _, identity := range [][2]int{{1, 7}, {1, 3}, {2, 3}} {
		execCleanup(t, db, insert, identity[0], identity[1])
	}

	_, err = db.Exec(insert, 1, 3)
	require.ErrorContains(t, err, "SQLSTATE 23505")
	execCleanup(t, db, `DELETE FROM calendar_schema_migrations WHERE version=35`)
	runUpgrade(t, db)
	runUpgrade(t, db)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification`).Scan(&count))
	require.Equal(t, 4, count)

	_, file, _, _ := runtime.Caller(0)
	down, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../db/migrations/000035_reminder_delivery.down.sql"))
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.ErrorContains(t, err, "cannot restore legacy uniqueness")
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification`).Scan(&count))
	require.Equal(t, 4, count)
	execCleanup(t, db, `DELETE FROM notification WHERE release_revision IS NOT NULL`)
	runCatalogMigrations(t, db, "000035_reminder_delivery.down.sql", "000035_reminder_delivery.up.sql")
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM notification`).Scan(&count))
	require.Equal(t, 1, count)
}
